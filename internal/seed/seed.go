package seed

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"coworktree/internal/disk"
	"coworktree/internal/engine"
	"coworktree/internal/gitx"
	"coworktree/internal/payload"
	"coworktree/internal/policy"
)

type Request struct {
	Path        string
	Commit      string
	Branch      string
	BranchForce bool
	Detach      bool
	Force       bool
	Strict      bool
	FastIndex   *bool
	Log         io.Writer
}

type Result struct {
	Mode            engine.Mode
	Files           int
	PayloadFiles    int
	Apparent        int64
	PayloadApparent int64
	DiskBefore      uint64
	DiskAfter       uint64
	fastIndexed     bool
}

func (r Result) DiskUsed() uint64 {
	if r.DiskBefore > r.DiskAfter {
		return r.DiskBefore - r.DiskAfter
	}
	return 0
}

func (r Result) Summary() string {
	return fmt.Sprintf("(%s) files=%d payload_files=%d apparent=%dB payload_apparent=%dB disk=%dB\n", r.Mode.String(), r.Files, r.PayloadFiles, r.Apparent, r.PayloadApparent, r.DiskUsed())
}

type lockedWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

type cfgEntry struct {
	raw       string
	valueless bool
	present   bool
}

func fetchAddConfig(ctx context.Context, repo gitx.Repo) (map[string]cfgEntry, error) {
	out, err := repo.Output(ctx, "config", "-z", "--get-regexp", `^(coworktree\.strict|coworktree\.fastindex|core\.autocrlf|core\.eol|core\.hookspath)$`)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && len(out) == 0 {
			return map[string]cfgEntry{}, nil
		}
		return nil, err
	}
	m := make(map[string]cfgEntry)
	for _, rec := range strings.Split(string(out), "\x00") {
		if rec == "" {
			continue
		}
		if i := strings.IndexByte(rec, '\n'); i >= 0 {
			m[rec[:i]] = cfgEntry{raw: rec[i+1:], present: true}
		} else {
			m[rec] = cfgEntry{valueless: true, present: true}
		}
	}
	return m, nil
}

func configBoolEntry(e cfgEntry, key string) (bool, error) {
	if !e.present {
		return false, nil
	}
	if e.valueless {
		return true, nil
	}
	v := strings.ToLower(strings.TrimSpace(e.raw))
	switch v {
	case "true", "yes", "on":
		return true, nil
	case "false", "no", "off", "":
		return false, nil
	}
	sv := v
	if strings.HasPrefix(sv, "+") || strings.HasPrefix(sv, "-") {
		sv = sv[1:]
	}
	if strings.Contains(sv, "_") || (len(sv) >= 2 && sv[0] == '0' && (sv[1] == 'b' || sv[1] == 'B' || sv[1] == 'o' || sv[1] == 'O')) {
		return false, fmt.Errorf("bad boolean config value %q for %q", e.raw, key)
	}
	if n, err := strconv.ParseInt(v, 0, 64); err == nil {
		return n != 0, nil
	}
	return false, fmt.Errorf("bad boolean config value %q for %q", e.raw, key)
}

func resolveFastIndex(req Request, logw io.Writer, cfg map[string]cfgEntry, cfgErr error) bool {
	if req.FastIndex != nil {
		return *req.FastIndex
	}
	if v := os.Getenv("COWORKTREE_FAST_INDEX"); v != "" {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		}
		fmt.Fprintf(logw, "coworktree: fast index: invalid COWORKTREE_FAST_INDEX %q\n", v)
		return true
	}
	if cfgErr != nil {
		fmt.Fprintf(logw, "coworktree: fast index: %v\n", cfgErr)
		return true
	}
	fastEntry := cfg["coworktree.fastindex"]
	if !fastEntry.present {
		return true
	}
	v, err := configBoolEntry(fastEntry, "coworktree.fastindex")
	if err != nil {
		fmt.Fprintf(logw, "coworktree: fast index: %v\n", err)
		return true
	}
	return v
}
func shouldSkipPostCheckout(e cfgEntry, commonDir func() (string, error)) bool {
	var hookFile string
	if !e.present {
		cd, err := commonDir()
		if err != nil {
			return false
		}
		hookFile = filepath.Join(cd, "hooks", "post-checkout")
	} else {
		v := strings.TrimSpace(e.raw)
		if v == "" || !filepath.IsAbs(v) {
			return false
		}
		hookFile = filepath.Join(v, "post-checkout")
	}
	_, err := os.Lstat(hookFile)
	return os.IsNotExist(err)
}

func conversionRewrites(cfg map[string]cfgEntry, cfgErr error) bool {
	if cfgErr != nil {
		return true
	}
	ac := cfg["core.autocrlf"]
	acVal := ""
	if ac.present && ac.valueless {
		acVal = "true"
	} else if ac.present {
		acVal = ac.raw
	}
	v := strings.ToLower(strings.TrimSpace(acVal))
	if v != "" && v != "false" && v != "no" && v != "off" && v != "0" {
		return true
	}
	eol := cfg["core.eol"]
	eolVal := ""
	if eol.present && !eol.valueless {
		eolVal = eol.raw
	}
	return strings.ToLower(strings.TrimSpace(eolVal)) == "crlf"
}

var probeDestination = func(eng engine.Engine, dst string) error {
	return eng.Probe(dst)
}
var cloneDirQualifiedFn = func(eng engine.Engine, srcRoot, dstRoot string, rels []string) (engine.Stats, error) {
	return engine.CloneQualified(eng, srcRoot, dstRoot, rels)
}

var afterClone = func(dst string) {}
var qualifyFn = func(ctx context.Context, repo gitx.Repo, srcRoot string) ([]string, error) {
	return policy.Qualified(ctx, repo, srcRoot)
}
var worktreeAddFn = func(ctx context.Context, repo gitx.Repo, path, commit, branch string, branchForce, detach, force bool) error {
	return repo.WorktreeAddNoCheckoutLocked(ctx, path, commit, branch, branchForce, detach, force)
}

var resetHardFn = func(ctx context.Context, repo gitx.Repo) error {
	return repo.ResetHard(ctx)
}

func isBlocked(rel string, files map[string]bool, dirs map[string]bool) bool {
	if files[rel] {
		return true
	}
	if dirs["."] {
		return true
	}
	dir := rel
	for {
		i := strings.LastIndex(dir, "/")
		if i == -1 {
			return false
		}
		dir = dir[:i]
		if dirs[dir] {
			return true
		}
	}
}

func freeBytes(path string) uint64 {
	p := path
	for {
		if _, err := os.Stat(p); err == nil {
			break
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	n, err := disk.Free(p)
	if err != nil {
		return 0
	}
	return n
}

func freshCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

func acquireWorktreeLock(ctx context.Context, repo gitx.Repo) (func(), error) {
	common, err := repo.CommonDir(ctx)
	if err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(common, "coworktree-worktree.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}
	if err := lockFileWait(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = unlockFile(f)
		_ = f.Close()
	}, nil
}

func cleanup(ctx context.Context, srcRepo gitx.Repo, dstAbs string, createdBranches []string, removeDir bool) {
	cctx, cancel := freshCtx(ctx)
	defer cancel()
	release, err := acquireWorktreeLock(cctx, srcRepo)
	if err != nil {
		return
	}
	defer release()
	_ = srcRepo.WorktreeUnlock(cctx, dstAbs)
	_ = srcRepo.WorktreeRemove(cctx, dstAbs)
	_ = srcRepo.WorktreePrune(cctx)
	for _, branch := range createdBranches {
		_ = srcRepo.BranchDelete(cctx, branch)
	}
	if removeDir {
		_ = os.RemoveAll(dstAbs)
	}
}

func diffBranches(before map[string]bool, after []string, known bool) []string {
	if !known {
		return nil
	}
	var created []string
	for _, branch := range after {
		if !before[branch] {
			created = append(created, branch)
		}
	}
	return created
}

func newBranches(ctx context.Context, repo gitx.Repo, before map[string]bool, known bool) []string {
	if !known {
		return nil
	}
	after, err := repo.Branches(ctx)
	if err != nil {
		return nil
	}
	return diffBranches(before, after, true)
}

func seedingMarkerPath(dstAbs string) string {
	return dstAbs + ".coworktree-seeding"
}

func registeredWorktreeState(ctx context.Context, repo gitx.Repo, dstAbs string) (string, bool, bool) {
	out, err := repo.Output(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return "", false, false
	}
	candidates := map[string]bool{
		normalizedWorktreePath(dstAbs):                               true,
		filepath.ToSlash(filepath.Clean(filepath.FromSlash(dstAbs))): true,
	}
	branch := ""
	locked := false
	matched := false
	for _, line := range strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 || r == '\n' }) {
		if strings.HasPrefix(line, "worktree ") {
			if matched {
				return branch, locked, true
			}
			branch = ""
			locked = false
			matched = candidates[normalizedWorktreePath(strings.TrimPrefix(line, "worktree "))]
			continue
		}
		if !matched {
			continue
		}
		if strings.HasPrefix(line, "branch refs/heads/") {
			branch = strings.TrimPrefix(line, "branch refs/heads/")
		}
		if line == "locked" || strings.HasPrefix(line, "locked ") {
			locked = true
		}
	}
	if matched {
		return branch, locked, true
	}
	return "", false, false
}

type seedingMarker struct {
	mode       string
	preExisted bool
	branch     string
}

func parseSeedingMarker(data []byte) (seedingMarker, bool) {
	lines := strings.Split(string(data), "\n")
	if len(lines) != 4 || lines[3] != "" {
		return seedingMarker{}, false
	}
	if lines[0] != "N" && lines[0] != "F" && lines[0] != "C" {
		return seedingMarker{}, false
	}
	if lines[1] != "0" && lines[1] != "1" {
		return seedingMarker{}, false
	}
	return seedingMarker{mode: lines[0], preExisted: lines[1] == "1", branch: lines[2]}, true
}

func writeSeedingMarker(dstAbs, mode string, preExisted bool, branch string) error {
	existed := "0"
	if preExisted {
		existed = "1"
	}
	path := seedingMarkerPath(dstAbs)
	tmp, err := os.CreateTemp(filepath.Dir(path), ".coworktree-seeding-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	done := false
	defer func() {
		if !done {
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(mode + "\n" + existed + "\n" + branch + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	done = true
	return nil
}

func seedingMarkerMode(req Request, before map[string]bool) string {
	if req.BranchForce && req.Branch != "" && before[req.Branch] {
		return "F"
	}
	return "N"
}

func branchWouldBeCreated(req Request, before map[string]bool) bool {
	if req.Branch != "" {
		return !(req.BranchForce && before[req.Branch])
	}
	return !req.Detach
}

func branchExists(ctx context.Context, repo gitx.Repo, branch string) bool {
	branches, err := repo.Branches(ctx)
	if err != nil {
		return true
	}
	for _, existing := range branches {
		if existing == branch {
			return true
		}
	}
	return false
}

func reclaimAbandonedSeed(ctx context.Context, repo gitx.Repo, dstAbs string) {
	markerPath := seedingMarkerPath(dstAbs)
	data, err := os.ReadFile(markerPath)
	if err != nil {
		return
	}
	marker, valid := parseSeedingMarker(data)
	if !valid {
		return
	}
	if marker.mode == "C" {
		_ = os.Remove(markerPath)
		return
	}
	release, err := acquireWorktreeLock(ctx, repo)
	if err != nil {
		return
	}
	branch, _, registered := registeredWorktreeState(ctx, repo, dstAbs)
	if !registered {
		ok := true
		if marker.branch != "" && marker.mode != "F" {
			_ = repo.BranchDelete(ctx, marker.branch)
			if branchExists(ctx, repo, marker.branch) {
				ok = false
			}
		}
		if !marker.preExisted {
			if err := os.RemoveAll(dstAbs); err != nil {
				ok = false
			}
			if _, err := os.Lstat(dstAbs); !os.IsNotExist(err) {
				ok = false
			}
		}
		_ = repo.WorktreePrune(ctx)
		release()
		if ok {
			_ = os.Remove(markerPath)
		}
		return
	}
	release()
	effectiveBranch := branch
	if effectiveBranch == "" {
		effectiveBranch = marker.branch
	}
	var created []string
	if effectiveBranch != "" && marker.mode != "F" {
		created = []string{effectiveBranch}
	}
	cleanup(ctx, repo, dstAbs, created, !marker.preExisted)
	if isRegisteredWorktree(ctx, repo, dstAbs) {
		return
	}
	if !marker.preExisted {
		if _, err := os.Lstat(dstAbs); !os.IsNotExist(err) {
			return
		}
	}
	for _, createdBranch := range created {
		if branchExists(ctx, repo, createdBranch) {
			return
		}
	}
	_ = os.Remove(markerPath)
}

func acquireDestinationLock(dstAbs string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return nil, err
	}
	lockPath := dstAbs + ".coworktree-lock"
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("destination %s lock: %w", dstAbs, err)
	}
	if err := lockFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("destination %s is already being added: %w", dstAbs, err)
	}
	return func() {
		_ = os.Remove(seedingMarkerPath(dstAbs))
		_ = unlockFile(f)
		_ = f.Close()
	}, nil
}
func normalizedWorktreePath(p string) string {
	p = filepath.Clean(filepath.FromSlash(p))
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		p = resolved
	}
	return filepath.ToSlash(p)
}
func isRegisteredWorktree(ctx context.Context, repo gitx.Repo, dstAbs string) bool {
	out, err := repo.Output(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return false
	}
	candidates := map[string]bool{
		normalizedWorktreePath(dstAbs):                               true,
		filepath.ToSlash(filepath.Clean(filepath.FromSlash(dstAbs))): true,
	}
	for _, record := range strings.Split(string(out), "\x00") {
		for _, line := range strings.Split(record, "\n") {
			if strings.HasPrefix(line, "worktree ") && candidates[normalizedWorktreePath(strings.TrimPrefix(line, "worktree "))] {
				return true
			}
		}
	}
	return false
}
func caseInsensitiveRoot(root string) bool {
	ancestor := root
	for {
		if info, err := os.Stat(ancestor); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return false
		}
		ancestor = parent
	}
	dir, err := os.MkdirTemp(ancestor, ".coworktree-case-*")
	if err != nil {
		return false
	}
	defer os.RemoveAll(dir)
	upper := filepath.Join(dir, "Case")
	if err := os.WriteFile(upper, nil, 0o600); err != nil {
		return false
	}
	_, err = os.Lstat(filepath.Join(dir, "case"))
	return err == nil
}

func caseCollisionPaths(ctx context.Context, repo gitx.Repo, fsRoot string) ([]string, error) {
	if !caseInsensitiveRoot(fsRoot) {
		return nil, nil
	}
	modes, _, err := repo.LsFilesModesFlags(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]string, len(modes))
	var collisions []string
	for path := range modes {
		key := strings.ToLower(filepath.ToSlash(path))
		if other, exists := seen[key]; exists && other != path {
			collisions = append(collisions, other, path)
			continue
		}
		seen[key] = path
	}
	sort.Strings(collisions)
	return collisions, nil
}
func Add(ctx context.Context, repoDir string, req Request) (Result, error) {
	callerDir, err := filepath.Abs(repoDir)
	if err != nil {
		return Result{Mode: engine.Refused}, err
	}
	top, fastOK := gitx.FastToplevel(callerDir)
	if !fastOK {
		var err error
		top, err = gitx.New(callerDir).Toplevel(ctx)
		if err != nil {
			return Result{Mode: engine.Refused}, err
		}
	}
	srcRoot := top
	if !filepath.IsAbs(srcRoot) {
		srcRoot = filepath.Join(callerDir, srcRoot)
	}
	srcRoot = filepath.Clean(srcRoot)
	if resolved, err := filepath.EvalSymlinks(srcRoot); err == nil {
		srcRoot = resolved
	}
	var dstAbs string
	if filepath.IsAbs(req.Path) {
		dstAbs = filepath.Clean(req.Path)
	} else {
		dstAbs = filepath.Join(callerDir, req.Path)
	}
	logw := req.Log
	if logw == nil {
		logw = os.Stderr
	}
	srcRepo := gitx.New(srcRoot)
	collisions, collideErr := caseCollisionPaths(ctx, srcRepo, dstAbs)
	if collideErr != nil {
		return Result{Mode: engine.Refused}, collideErr
	}
	if len(collisions) != 0 {
		return Result{Mode: engine.Refused}, fmt.Errorf("tracked paths collide on a case-insensitive filesystem: %s", strings.Join(collisions, ", "))
	}
	unlockDst, lockErr := acquireDestinationLock(dstAbs)
	if lockErr != nil {
		return Result{Mode: engine.Refused}, lockErr
	}
	defer unlockDst()
	reclaimAbandonedSeed(ctx, srcRepo, dstAbs)
	strict := req.Strict
	var addCfg map[string]cfgEntry
	var cfgErr error
	var fetchWG sync.WaitGroup
	fetchWG.Add(1)
	defer fetchWG.Wait()
	go func() {
		defer fetchWG.Done()
		addCfg, cfgErr = fetchAddConfig(ctx, srcRepo)
	}()
	var branchList []string
	var branchErr error
	var branchWG sync.WaitGroup
	branchWG.Add(1)
	defer branchWG.Wait()
	go func() {
		defer branchWG.Done()
		branchList, branchErr = srcRepo.Branches(ctx)
	}()
	var prepPrepared payload.Prepared
	var prepWG sync.WaitGroup
	prepWG.Add(1)
	defer prepWG.Wait()
	go func() {
		defer prepWG.Done()
		prepPrepared = *payload.Prepare(ctx, srcRepo, srcRoot)
	}()
	rels, qerr := qualifyFn(ctx, srcRepo, srcRoot)
	if qerr != nil {
		fmt.Fprintf(logw, "coworktree: qualify: %v\n", qerr)
		rels = nil
	}
	if len(rels) < 1000 {
		if current := debug.SetMemoryLimit(-1); current > 8<<20 {
			debug.SetMemoryLimit(8 << 20)
		}
	}
	blockedFiles, blockedDirs, preflightWarnings, _ := policy.Blocked(srcRoot, rels)
	fetchWG.Wait()
	if !req.Strict {
		if cfgErr != nil {
			return Result{Mode: engine.Refused}, fmt.Errorf("coworktree.strict: %w", cfgErr)
		}
		strictVal, strictErr := configBoolEntry(addCfg["coworktree.strict"], "coworktree.strict")
		if strictErr != nil {
			return Result{Mode: engine.Refused}, fmt.Errorf("coworktree.strict: %w", strictErr)
		}
		if strictVal {
			strict = true
		}
	}
	eng := engine.New()
	probeErr := probeDestination(eng, dstAbs)
	if strict && probeErr != nil {
		return Result{Mode: engine.Refused}, fmt.Errorf("strict probe: %w", probeErr)
	}
	if strict && len(preflightWarnings) != 0 {
		return Result{Mode: engine.Refused}, fmt.Errorf("strict preflight: %s", strings.Join(preflightWarnings, "; "))
	}
	for _, warning := range preflightWarnings {
		fmt.Fprintf(logw, "coworktree: preflight: %s\n", warning)
	}
	before := freeBytes(dstAbs)
	branchWG.Wait()
	beforeBranches := make(map[string]bool)
	branchesKnown := false
	if branchErr == nil {
		branchesKnown = true
		for _, branch := range branchList {
			beforeBranches[branch] = true
		}
	}
	dstExisted := false
	dstEmptyDir := false
	var dstPerm os.FileMode
	if info, err := os.Lstat(dstAbs); err == nil {
		dstExisted = true
		if info.IsDir() {
			dstEmptyDir = true
			dstPerm = info.Mode().Perm()
		}
	}
	if !branchesKnown && branchWouldBeCreated(req, beforeBranches) {
		return Result{Mode: engine.Refused}, fmt.Errorf("branch snapshot unavailable")
	}
	if err := writeSeedingMarker(dstAbs, seedingMarkerMode(req, beforeBranches), dstExisted, req.Branch); err != nil {
		return Result{Mode: engine.Refused}, err
	}
	releaseRepo, lockErr := acquireWorktreeLock(ctx, srcRepo)
	if lockErr != nil {
		return Result{Mode: engine.Refused}, lockErr
	}
	addErr := worktreeAddFn(ctx, srcRepo, dstAbs, req.Commit,
		req.Branch, req.BranchForce, req.Detach, req.Force)
	releaseRepo()
	if addErr != nil {
		cctx, cancel := freshCtx(ctx)
		releaseRepo, _ := acquireWorktreeLock(cctx, srcRepo)
		if !dstExisted {
			if _, serr := os.Lstat(dstAbs); serr == nil && isRegisteredWorktree(cctx, srcRepo, dstAbs) {
				_ = srcRepo.WorktreeUnlock(cctx, dstAbs)
				_ = srcRepo.WorktreeRemove(cctx, dstAbs)
				_ = srcRepo.WorktreePrune(cctx)
			}
		}
		for _, branch := range newBranches(cctx, srcRepo, beforeBranches, branchesKnown) {
			_ = srcRepo.BranchDelete(cctx, branch)
		}
		if !dstExisted {
			if _, serr := os.Lstat(dstAbs); serr == nil && !isRegisteredWorktree(cctx, srcRepo, dstAbs) {
				_ = os.RemoveAll(dstAbs)
			}
		}
		_ = srcRepo.WorktreePrune(cctx)
		if releaseRepo != nil {
			releaseRepo()
		}
		cancel()
		return Result{Mode: engine.Refused}, addErr
	}
	dstRepo := gitx.New(dstAbs)
	var flushWG sync.WaitGroup
	var flushErr error
	flushStarted := false
	fatal := func(err error) (Result, error) {
		if flushStarted {
			flushWG.Wait()
		}
		cctx, cancel := freshCtx(ctx)
		release, _ := acquireWorktreeLock(cctx, srcRepo)
		created := newBranches(cctx, srcRepo, beforeBranches, branchesKnown)
		if release != nil {
			release()
		}
		cancel()
		cleanup(ctx, srcRepo, dstAbs, created, true)
		if dstEmptyDir {
			_ = os.MkdirAll(dstAbs, dstPerm)
		}
		return Result{Mode: engine.Refused}, err
	}
	if err := dstRepo.ReadTree(ctx); err != nil {
		return fatal(fmt.Errorf("read-tree: %w", err))
	}
	var qualified []string
	for _, rel := range rels {
		if !isBlocked(rel, blockedFiles, blockedDirs) {
			qualified = append(qualified, rel)
		}
	}
	rels = qualified
	var resolvedFast, convRewrites bool
	var cfgWG sync.WaitGroup
	cfgWG.Add(2)
	go func() {
		defer cfgWG.Done()
		resolvedFast = resolveFastIndex(req, logw, addCfg, cfgErr)
	}()
	go func() {
		defer cfgWG.Done()
		convRewrites = conversionRewrites(addCfg, cfgErr)
	}()
	var idxFormat, idxPath string
	var idxFormatErr, idxPathErr error
	var idxWG sync.WaitGroup
	idxWG.Add(2)
	go func() {
		defer idxWG.Done()
		if format, ok := dstRepo.ObjectFormatFast(); ok {
			idxFormat = format
		} else {
			idxFormat, idxFormatErr = dstRepo.ObjectFormat(ctx)
		}
	}()
	go func() {
		defer idxWG.Done()
		if path, ok := dstRepo.IndexPathFast(); ok {
			idxPath = path
		} else {
			idxPath, idxPathErr = dstRepo.IndexPath(ctx)
		}
	}()
	stats, cerr := cloneDirQualifiedFn(eng, srcRoot, dstAbs, rels)
	cfgWG.Wait()
	idxWG.Wait()
	if cerr != nil {
		fmt.Fprintf(logw, "coworktree: seed clone: %v\n", cerr)
	}
	afterClone(dstAbs)
	prepWG.Wait()
	overlapPlace := len(rels) >= 10000
	placeOpts := payload.Options{SourceRoot: srcRoot, DestRoot: dstAbs, Strict: strict, Log: logw, Prepared: &prepPrepared}
	var staged *payload.Staged
	var stageErr error
	var stageWG sync.WaitGroup
	if overlapPlace {
		assumeSet := map[string]bool{}
		addAssumeParents := func(path string) {
			parts := strings.Split(path, "/")
			for i := 1; i < len(parts); i++ {
				assumeSet[strings.Join(parts[:i], "/")] = true
			}
		}
		for _, rel := range rels {
			addAssumeParents(rel)
		}
		for rel := range blockedFiles {
			addAssumeParents(rel)
		}
		assumeDirs := make([]string, 0, len(assumeSet))
		for d := range assumeSet {
			assumeDirs = append(assumeDirs, d)
		}
		placeOpts.AssumeDirs = assumeDirs
		syncLog := &lockedWriter{w: logw}
		placeOpts.Log = syncLog
		logw = syncLog
		stageWG.Add(1)
		go func() {
			defer stageWG.Done()
			staged, _, stageErr = payload.StagePlace(ctx, srcRepo, placeOpts)
		}()
	}
	qualifiedSet := make(map[string]bool, len(rels))
	for _, rel := range rels {
		qualifiedSet[rel] = true
	}
	fastIndex := resolvedFast
	if runtime.GOOS == "windows" {
		fastIndex = false
	}
	if cerr != nil {
		fastIndex = false
	}
	if fastIndex && convRewrites {
		fastIndex = false
	}
	refreshed := false
	fastUsed := false
	var mismatched []string
	var flushIndex func() error
	if fastIndex {
		idxErr := idxFormatErr
		if idxErr == nil {
			idxErr = idxPathErr
		}
		var mm []string
		var err error
		if idxErr != nil {
			err = idxErr
		} else {
			mm, flushIndex, err = dstRepo.PatchAndVerifyIndexPre(ctx, dstAbs, qualifiedSet, idxFormat, idxPath)
		}
		if flushIndex != nil && err == nil && len(mm) == 0 {
			flushWG.Add(1)
			go func() {
				defer flushWG.Done()
				flushErr = flushIndex()
			}()
			defer flushWG.Wait()
			flushStarted = true
		}
		if err != nil {
			fmt.Fprintf(logw, "coworktree: fast index: %v\n", err)
		} else if len(mm) != 0 {
			mismatched = mm
			fmt.Fprintf(logw, "coworktree: fast index verify: %d entries differ\n", len(mm))
		} else {
			refreshed = true
			fastUsed = true
		}
	}
	if !refreshed {
		if err := dstRepo.UpdateIndexRefresh(ctx); err != nil {
			fmt.Fprintf(logw, "coworktree: refresh: %v\n", err)
		}
	}
	for _, rel := range mismatched {
		_ = os.Remove(filepath.Join(dstAbs, filepath.FromSlash(rel)))
	}
	var payloadRes payload.Result
	if overlapPlace {
		stageWG.Wait()
		if stageErr != nil {
			return fatal(stageErr)
		}
		if err := resetHardFn(ctx, dstRepo); err != nil {
			return fatal(fmt.Errorf("reset: %w", err))
		}
		var perr error
		payloadRes, perr = payload.CommitPlace(ctx, placeOpts, staged)
		if perr != nil {
			return fatal(perr)
		}
	} else {
		if err := resetHardFn(ctx, dstRepo); err != nil {
			return fatal(fmt.Errorf("reset: %w", err))
		}
		var perr error
		payloadRes, perr = payload.Place(ctx, srcRepo, placeOpts)
		if perr != nil {
			return fatal(perr)
		}
	}
	head, herr := dstRepo.HeadOID(ctx)
	zeroOID := strings.Repeat("0", 40)
	headArg := "HEAD"
	if herr == nil && head != "" {
		zeroOID = strings.Repeat("0", len(head))
		headArg = head
	}
	skipHook := false
	if cfgErr == nil && runtime.GOOS != "windows" {
		skipHook = shouldSkipPostCheckout(addCfg["core.hookspath"], func() (string, error) {
			return dstRepo.CommonDir(ctx)
		})
	}
	if !skipHook {
		if err := dstRepo.HookPostCheckout(ctx, zeroOID, headArg); err != nil {
			return fatal(fmt.Errorf("post-checkout hook: %w", err))
		}
	}
	uctx, ucancel := freshCtx(ctx)
	releaseRepo, lockErr = acquireWorktreeLock(uctx, srcRepo)
	if lockErr != nil {
		ucancel()
		return fatal(fmt.Errorf("worktree lock: %w", lockErr))
	}
	if flushStarted {
		flushWG.Wait()
		if flushErr != nil {
			releaseRepo()
			ucancel()
			return fatal(fmt.Errorf("fast index sync: %w", flushErr))
		}
	}
	unlockErr := dstRepo.WorktreeUnlock(uctx, dstAbs)
	releaseRepo()
	ucancel()
	if unlockErr != nil {
		return fatal(fmt.Errorf("unlock: %w", unlockErr))
	}
	_ = writeSeedingMarker(dstAbs, "C", dstExisted, req.Branch)
	mode := stats.Mode
	if payloadRes.Files != 0 || payloadRes.VenvBuilt {
		if stats.Mode == engine.FullCopy || payloadRes.Mode == engine.FullCopy {
			mode = engine.FullCopy
		} else {
			mode = engine.Reflinked
		}
	}
	after := freeBytes(dstAbs)
	return Result{Mode: mode, Files: stats.Files, PayloadFiles: payloadRes.Files, Apparent: stats.Bytes, PayloadApparent: payloadRes.Bytes, DiskBefore: before, DiskAfter: after, fastIndexed: fastUsed}, nil
}
