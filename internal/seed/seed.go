package seed

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"coworktree/internal/disk"
	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

type Request struct {
	Path        string
	Commit      string
	Branch      string
	BranchForce bool
	Detach      bool
	Force       bool
}

type Result struct {
	Mode       engine.Mode
	Files      int
	Apparent   int64
	DiskBefore uint64
	DiskAfter  uint64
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

func qualify(ctx context.Context, repo gitx.Repo, srcRoot string) ([]string, error) {
	dirty, err := repo.StatusPorcelainZ(ctx)
	if err != nil {
		return nil, err
	}
	modes, err := repo.LsFilesModes(ctx)
	if err != nil {
		return nil, err
	}
	flags, err := repo.LsFilesFlags(ctx)
	if err != nil {
		return nil, err
	}
	var candidates []string
	for path, mode := range modes {
		if mode != "100644" && mode != "100755" {
			continue
		}
		if _, isDirty := dirty[path]; isDirty {
			continue
		}
		f := flags[path]
		if f.SkipWorktree || f.AssumeUnchanged {
			continue
		}
		full := filepath.Join(srcRoot, filepath.FromSlash(path))
		rel, err := filepath.Rel(srcRoot, full)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		candidates = append(candidates, path)
	}
	sort.Strings(candidates)
	attrs, err := repo.CheckAttrs(ctx, candidates)
	if err != nil {
		return nil, err
	}
	var rels []string
	for _, path := range candidates {
		skip := false
		for _, name := range []string{"filter", "ident", "working-tree-encoding", "eol"} {
			v := attrs[path][name]
			if v != "" && v != "unspecified" {
				skip = true
				break
			}
		}
		if !skip {
			rels = append(rels, path)
		}
	}
	return rels, nil
}

func freshCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
}

func cleanup(ctx context.Context, srcRepo gitx.Repo, dstAbs string, createdBranches []string, removeDir bool) {
	cctx, cancel := freshCtx(ctx)
	defer cancel()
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

func Add(ctx context.Context, repoDir string, req Request) (Result, error) {
	callerDir, err := filepath.Abs(repoDir)
	if err != nil {
		return Result{Mode: engine.Refused}, err
	}
	top, err := gitx.New(callerDir).Toplevel(ctx)
	if err != nil {
		return Result{Mode: engine.Refused}, err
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
	before := freeBytes(dstAbs)
	eng := engine.New()
	_ = eng.Probe(dstAbs)
	srcRepo := gitx.New(srcRoot)
	beforeBranches := make(map[string]bool)
	branchesKnown := false
	if list, err := srcRepo.Branches(ctx); err == nil {
		branchesKnown = true
		for _, branch := range list {
			beforeBranches[branch] = true
		}
	}
	commit := req.Commit
	if commit == "" {
		commit = "HEAD"
	}
	dstExisted := false
	if _, err := os.Stat(dstAbs); err == nil {
		dstExisted = true
	}
	addErr := srcRepo.WorktreeAddNoCheckoutLocked(ctx, dstAbs, commit,
		req.Branch, req.BranchForce, req.Detach, req.Force)
	if addErr != nil {
		cctx, cancel := freshCtx(ctx)
		created := newBranches(cctx, srcRepo, beforeBranches, branchesKnown)
		cancel()
		cleanup(ctx, srcRepo, dstAbs, created, !dstExisted)
		return Result{Mode: engine.Refused}, addErr
	}
	dstRepo := gitx.New(dstAbs)
	fatal := func(err error) (Result, error) {
		cctx, cancel := freshCtx(ctx)
		created := newBranches(cctx, srcRepo, beforeBranches, branchesKnown)
		cancel()
		cleanup(ctx, srcRepo, dstAbs, created, true)
		return Result{Mode: engine.Refused}, err
	}
	if err := dstRepo.ReadTree(ctx); err != nil {
		return fatal(fmt.Errorf("read-tree: %w", err))
	}
	rels, qerr := qualify(ctx, srcRepo, srcRoot)
	if qerr != nil {
		fmt.Fprintf(os.Stderr, "coworktree: qualify: %v\n", qerr)
		rels = nil
	}
	stats, cerr := eng.CloneDirQualified(srcRoot, dstAbs, rels)
	if cerr != nil {
		fmt.Fprintf(os.Stderr, "coworktree: seed clone: %v\n", cerr)
	}
	if err := dstRepo.UpdateIndexRefresh(ctx); err != nil {
		fmt.Fprintf(os.Stderr, "coworktree: refresh: %v\n", err)
	}
	if err := dstRepo.ResetHard(ctx); err != nil {
		return fatal(fmt.Errorf("reset: %w", err))
	}
	head, herr := dstRepo.HeadOID(ctx)
	zeroOID := strings.Repeat("0", 40)
	headArg := "HEAD"
	if herr == nil && head != "" {
		zeroOID = strings.Repeat("0", len(head))
		headArg = head
	}
	if err := dstRepo.HookPostCheckout(ctx, zeroOID, headArg); err != nil {
		return fatal(fmt.Errorf("post-checkout hook: %w", err))
	}
	uctx, ucancel := freshCtx(ctx)
	unlockErr := dstRepo.WorktreeUnlock(uctx, dstAbs)
	ucancel()
	if unlockErr != nil {
		return fatal(fmt.Errorf("unlock: %w", unlockErr))
	}
	after := freeBytes(dstAbs)
	return Result{Mode: stats.Mode, Files: stats.Files, Apparent: stats.Bytes, DiskBefore: before, DiskAfter: after}, nil
}
