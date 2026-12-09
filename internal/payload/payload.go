package payload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"sync"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

type Options struct {
	SourceRoot string
	DestRoot   string
	Strict     bool
	Log        io.Writer
	Prepared   *Prepared
}

type Result struct {
	Mode      engine.Mode
	Files     int
	Bytes     int64
	Skipped   int
	VenvBuilt bool
}

type Prepared struct {
	selected []string
	missing  bool
	err      error
}

func applyTinyMemoryPolicy(rels int) {
	if rels < 256 {
		runtime.GOMAXPROCS(1)
		debug.SetGCPercent(5)
		debug.SetMemoryLimit(2 << 20)
	}
}

func Prepare(ctx context.Context, repo gitx.Repo, sourceRoot string) *Prepared {
	if _, err := os.Stat(filepath.Join(sourceRoot, ".worktreeinclude")); err != nil {
		if os.IsNotExist(err) {
			return &Prepared{missing: true}
		}
		return &Prepared{err: err}
	}
	selected, err := selectedPaths(ctx, repo, sourceRoot)
	if err == nil {
		applyTinyMemoryPolicy(len(selected))
	}
	return &Prepared{selected: selected, err: err}
}

func nextRecordZ(data []byte, off int) ([]byte, int) {
	if off >= len(data) {
		return nil, off
	}
	end := bytes.IndexByte(data[off:], 0)
	if end == -1 {
		return data[off:], len(data)
	}
	return data[off : off+end], off + end + 1
}

func mergeIntersectionZ(a, b []byte) []string {
	var out []string
	ai, bi := 0, 0
	for ai != len(a) && bi != len(b) {
		ra, na := nextRecordZ(a, ai)
		rb, nb := nextRecordZ(b, bi)
		if len(ra) == 0 {
			ai = na
			continue
		}
		if len(rb) == 0 {
			bi = nb
			continue
		}
		switch bytes.Compare(ra, rb) {
		case 0:
			out = append(out, string(ra))
			ai, bi = na, nb
		case -1:
			ai = na
		default:
			bi = nb
		}
	}
	return out
}
func isSortedZ(data []byte) bool {
	var prev []byte
	off := 0
	for off != len(data) {
		rec, next := nextRecordZ(data, off)
		if prev != nil && bytes.Compare(prev, rec) == 1 {
			return false
		}
		prev = rec
		off = next
	}
	return true
}

func mapIntersectionZ(a, b []byte) []string {
	set := map[string]bool{}
	off := 0
	for off != len(b) {
		rec, next := nextRecordZ(b, off)
		if len(rec) != 0 {
			set[string(rec)] = true
		}
		off = next
	}
	var out []string
	seen := map[string]bool{}
	off = 0
	for off != len(a) {
		rec, next := nextRecordZ(a, off)
		if len(rec) != 0 {
			s := string(rec)
			if set[s] && !seen[s] {
				seen[s] = true
				out = append(out, s)
			}
		}
		off = next
	}
	sort.Strings(out)
	return out
}

func selectedPaths(ctx context.Context, repo gitx.Repo, sourceRoot string) ([]string, error) {
	includeFile := filepath.Join(sourceRoot, ".worktreeinclude")
	var ignoredOut, includedOut []byte
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		ignoredOut, errs[0] = repo.Output(ctx, "ls-files", "-o", "-i", "--exclude-standard", "-z")
	}()
	go func() {
		defer wg.Done()
		includedOut, errs[1] = repo.Output(ctx, "ls-files", "-o", "-i", "--exclude-from="+includeFile, "-z")
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	if isSortedZ(ignoredOut) && isSortedZ(includedOut) {
		return mergeIntersectionZ(ignoredOut, includedOut), nil
	}
	return mapIntersectionZ(ignoredOut, includedOut), nil
}

func dirPerm(mode fs.FileMode) fs.FileMode {
	return mode & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
}

func underRoot(rel string, root string) bool {
	return rel == root || strings.HasPrefix(rel, root+"/")
}

func underAnyRoot(rel string, roots []string) bool {
	for _, root := range roots {
		if underRoot(rel, root) {
			return true
		}
	}
	return false
}

func canonicalDir(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	if abs, err := filepath.Abs(path); err == nil {
		return abs
	}
	return filepath.Clean(path)
}

func sourceAncestorUnsafe(sourceRoot, rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return ""
	}
	cur := sourceRoot
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, filepath.FromSlash(part))
		info, err := os.Lstat(cur)
		if err != nil {
			return "unresolved ancestor"
		}
		if info.Mode()&fs.ModeSymlink != 0 || hasReparse(cur) {
			return "symlink or reparse ancestor"
		}
	}
	return ""
}

func symlinkUnsafe(sourceRoot, link string) string {
	root := canonicalDir(sourceRoot)
	base := canonicalDir(filepath.Dir(link))
	seen := map[string]bool{filepath.Clean(link): true}
	cur := link
	for range 40 {
		target, err := os.Readlink(cur)
		if err != nil {
			return "unresolved symlink"
		}
		var next string
		if filepath.IsAbs(target) {
			next = filepath.Clean(target)
		} else {
			next = filepath.Clean(filepath.Join(base, target))
		}
		next = filepath.Join(canonicalDir(filepath.Dir(next)), filepath.Base(next))
		rel, err := filepath.Rel(root, next)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "target outside source tree"
		}
		if seen[next] {
			return "symlink loop"
		}
		seen[next] = true
		info, err := os.Lstat(next)
		if err != nil {
			if os.IsNotExist(err) {
				return ""
			}
			return "unresolved symlink"
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			return ""
		}
		cur = next
		base = filepath.Dir(next)
	}
	return "symlink loop"
}

func cloneOne(eng engine.Engine, src string, dst string, info fs.FileInfo, groups map[string]string, groupModes map[string]engine.Mode) (engine.Mode, error) {
	pending := ""
	if id, links, ok := engine.HardlinkID(eng, src, info); ok && links > 1 {
		if first, exists := groups[id]; exists {
			if err := os.Link(first, dst); err == nil {
				return groupModes[id], nil
			}
		} else {
			pending = id
		}
	}
	mode, err := engine.CloneFileMode(eng, src, dst, info.Mode())
	if err != nil {
		return mode, err
	}
	if pending != "" {
		groups[pending] = dst
		groupModes[pending] = mode
	}
	return mode, nil
}

type topResult struct {
	files   int
	bytes   int64
	special int
	mode    engine.Mode
	absent  bool
}

func parentDirs(rel string, top string, out map[string]bool) {
	dir := rel
	for {
		i := strings.LastIndex(dir, "/")
		if i == -1 {
			break
		}
		dir = dir[:i]
		out[dir] = true
		if dir == top {
			break
		}
	}
	out[top] = true
}

func placeTop(ctx context.Context, eng engine.Engine, sourceRoot string, stagedTop string, top string, rels []string, groups map[string]string, groupModes map[string]engine.Mode, selectedCount int, log io.Writer) (topResult, error) {
	res := topResult{mode: engine.Reflinked}
	srcTop := filepath.Join(sourceRoot, filepath.FromSlash(top))
	topInfo, err := os.Lstat(srcTop)
	if err != nil {
		return res, err
	}
	if topInfo.Mode().IsRegular() {
		mode, err := cloneOne(eng, srcTop, stagedTop, topInfo, groups, groupModes)
		if err != nil {
			return res, err
		}
		if mode == engine.FullCopy {
			res.mode = engine.FullCopy
		}
		res.files++
		res.bytes += topInfo.Size()
		return res, nil
	}
	if topInfo.Mode()&fs.ModeSymlink != 0 {
		target, err := os.Readlink(srcTop)
		if err != nil {
			return res, err
		}
		if reason := symlinkUnsafe(sourceRoot, srcTop); reason != "" {
			fmt.Fprintf(log, "coworktree: payload: %s %s, skipping\n", top, reason)
			res.special++
			res.absent = true
			return res, nil
		}
		if err := os.Symlink(target, stagedTop); err != nil {
			return res, err
		}
		return res, nil
	}
	if isReparse(srcTop, topInfo) {
		fmt.Fprintf(log, "coworktree: payload: %s is a reparse point, skipping\n", top)
		_ = os.MkdirAll(stagedTop, 0o755)
		res.special++
		res.absent = true
		return res, nil
	}
	if !topInfo.IsDir() {
		fmt.Fprintf(log, "coworktree: payload: %s is a special file, skipping\n", top)
		res.special++
		res.absent = true
		return res, nil
	}
	fastRes, fastOK, fastErr := tryDirClone(ctx, eng, sourceRoot, stagedTop, top, rels, groups, groupModes, selectedCount)
	if fastErr != nil {
		return res, fastErr
	}
	if fastOK {
		return fastRes, nil
	}
	if err := os.MkdirAll(stagedTop, 0o755); err != nil {
		return res, err
	}
	sourceDirs := map[string]bool{}
	for _, rel := range rels {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		src := filepath.Join(sourceRoot, filepath.FromSlash(rel))
		sub := rel[len(top)+1:]
		dst := filepath.Join(stagedTop, filepath.FromSlash(sub))
		info, err := os.Lstat(src)
		if err != nil {
			return res, err
		}
		if reason := sourceAncestorUnsafe(sourceRoot, rel); reason != "" {
			_ = os.MkdirAll(filepath.Dir(dst), 0o755)
			fmt.Fprintf(log, "coworktree: payload: %s %s, skipping\n", rel, reason)
			res.special++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		if isReparse(src, info) {
			fmt.Fprintf(log, "coworktree: payload: %s is a reparse point, skipping\n", rel)
			res.special++
			continue
		}
		parentDirs(rel, top, sourceDirs)
		switch {
		case info.Mode().IsRegular():
			mode, err := cloneOne(eng, src, dst, info, groups, groupModes)
			if err != nil {
				return res, err
			}
			if mode == engine.FullCopy {
				res.mode = engine.FullCopy
			}
			res.files++
			res.bytes += info.Size()
		case info.Mode()&fs.ModeSymlink != 0:
			if reason := symlinkUnsafe(sourceRoot, src); reason != "" {
				fmt.Fprintf(log, "coworktree: payload: %s %s, skipping\n", rel, reason)
				res.special++
				continue
			}
			target, err := os.Readlink(src)
			if err != nil {
				return res, err
			}
			if err := os.Symlink(target, dst); err != nil {
				return res, err
			}
		case info.IsDir():
			if err := os.MkdirAll(dst, 0o755); err != nil {
				return res, err
			}
		default:
			fmt.Fprintf(log, "coworktree: payload: %s is a special file, skipping\n", rel)
			res.special++
		}
	}
	var dirs []string
	for dir := range sourceDirs {
		dirs = append(dirs, dir)
	}
	sort.Slice(dirs, func(i int, j int) bool {
		di := strings.Count(dirs[i], "/")
		dj := strings.Count(dirs[j], "/")
		if di != dj {
			return di > dj
		}
		return dirs[i] > dirs[j]
	})
	for _, dir := range dirs {
		srcDir := filepath.Join(sourceRoot, filepath.FromSlash(dir))
		info, err := os.Lstat(srcDir)
		if err != nil || !info.IsDir() {
			continue
		}
		var dstDir string
		if dir == top {
			dstDir = stagedTop
		} else {
			dstDir = filepath.Join(stagedTop, filepath.FromSlash(dir[len(top)+1:]))
		}
		if err := os.Chmod(dstDir, dirPerm(info.Mode())); err != nil {
			return res, err
		}
		if err := os.Chtimes(dstDir, info.ModTime(), info.ModTime()); err != nil {
			return res, err
		}
	}
	return res, nil
}

func updateGroups(groups map[string]string, stagedTop string, destTop string) {
	sep := string(filepath.Separator)
	for id, p := range groups {
		if p == stagedTop {
			groups[id] = destTop
		} else if strings.HasPrefix(p, stagedTop+sep) {
			groups[id] = destTop + p[len(stagedTop):]
		}
	}
}

type destKind uint8

const (
	destMissing destKind = iota
	destDir
	destSymlink
	destOther
)

func entryRootFor(destRoot string, rel string, cache map[string]destKind) (string, bool, bool) {
	parts := strings.Split(rel, "/")
	cur := destRoot
	prefix := ""
	last := len(parts) - 1
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		if prefix == "" {
			prefix = part
		} else {
			prefix = prefix + "/" + part
		}
		kind, hit := cache[prefix]
		if !hit {
			info, err := os.Lstat(cur)
			switch {
			case err != nil && os.IsNotExist(err):
				kind = destMissing
			case err != nil:
				kind = destOther
			case info.Mode()&fs.ModeSymlink != 0:
				kind = destSymlink
			case info.IsDir():
				kind = destDir
			default:
				kind = destOther
			}
			if cache != nil {
				cache[prefix] = kind
			}
		}
		if kind == destMissing {
			return prefix, true, false
		}
		if i == last {
			return "", false, false
		}
		if kind == destSymlink {
			return "", false, true
		}
		if kind != destDir {
			return "", false, false
		}
	}
	return "", false, false
}

func symlinkBelow(destRoot string, rel string) bool {
	cur := destRoot
	for _, part := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if err != nil {
			return false
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

func Place(ctx context.Context, repo gitx.Repo, opts Options) (Result, error) {
	log := opts.Log
	if log == nil {
		log = io.Discard
	}
	res := Result{Mode: engine.Reflinked}
	if err := ctx.Err(); err != nil {
		return res, err
	}
	prep := opts.Prepared
	if prep == nil {
		prep = Prepare(ctx, repo, opts.SourceRoot)
	}
	if prep.missing {
		return res, nil
	}
	if prep.err != nil {
		return res, prep.err
	}
	selected := prep.selected
	if len(selected) == 0 {
		return res, nil
	}
	byEntry := map[string][]string{}
	destCache := map[string]destKind{}
	var entries []string
	for _, rel := range selected {
		entry, ok, blocked := entryRootFor(opts.DestRoot, rel, destCache)
		if blocked {
			fmt.Fprintf(log, "coworktree: payload: %s under destination symlink, skipping\n", rel)
			res.Skipped++
			if opts.Strict {
				return res, fmt.Errorf("payload: %s under destination symlink", rel)
			}
			continue
		}
		if !ok {
			fmt.Fprintf(log, "coworktree: payload: %s exists, skipping\n", rel)
			res.Skipped++
			continue
		}
		if _, ok := byEntry[entry]; !ok {
			entries = append(entries, entry)
		}
		byEntry[entry] = append(byEntry[entry], rel)
	}
	sort.Strings(entries)
	venvRoots := findVenvRoots(selected)
	eng := engine.New()
	stageRoot, err := os.MkdirTemp(opts.DestRoot, ".coworktree-stage-*")
	if err != nil {
		return res, err
	}
	defer os.RemoveAll(stageRoot)
	groups := map[string]string{}
	groupModes := map[string]engine.Mode{}
	for _, top := range entries {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		destTop := filepath.Join(opts.DestRoot, filepath.FromSlash(top))
		var cloneRels []string
		for _, rel := range byEntry[top] {
			if !underAnyRoot(rel, venvRoots) {
				cloneRels = append(cloneRels, rel)
			}
		}
		if len(cloneRels) == 0 {
			continue
		}
		stagedTop := filepath.Join(stageRoot, filepath.FromSlash(top))
		if err := os.MkdirAll(filepath.Dir(stagedTop), 0o755); err != nil {
			fmt.Fprintf(log, "coworktree: payload: %s failed: %v\n", top, err)
			res.Skipped += len(cloneRels)
			if opts.Strict {
				return res, err
			}
			continue
		}
		tr, err := placeTop(ctx, eng, opts.SourceRoot, stagedTop, top, cloneRels, groups, groupModes, len(selected), log)
		res.Skipped += tr.special
		if err != nil {
			os.RemoveAll(stagedTop)
			fmt.Fprintf(log, "coworktree: payload: %s failed: %v\n", top, err)
			res.Skipped += len(cloneRels)
			if opts.Strict {
				return res, err
			}
			continue
		}
		if tr.absent {
			os.RemoveAll(stagedTop)
			continue
		}
		if err := os.Rename(stagedTop, destTop); err != nil {
			if _, serr := os.Lstat(destTop); serr == nil {
				fmt.Fprintf(log, "coworktree: payload: %s exists, skipping\n", top)
				res.Skipped += len(cloneRels)
				os.RemoveAll(stagedTop)
				continue
			}
			os.RemoveAll(stagedTop)
			fmt.Fprintf(log, "coworktree: payload: %s failed: %v\n", top, err)
			res.Skipped += len(cloneRels)
			if opts.Strict {
				return res, err
			}
			continue
		}
		updateGroups(groups, stagedTop, destTop)
		res.Files += tr.files
		res.Bytes += tr.bytes
		if tr.mode == engine.FullCopy {
			res.Mode = engine.FullCopy
		}
	}
	for _, venvRoot := range venvRoots {
		for _, rel := range selected {
			if underRoot(rel, venvRoot) {
				res.Skipped++
			}
		}
		if _, err := os.Lstat(filepath.Join(opts.DestRoot, filepath.FromSlash(venvRoot))); err == nil {
			fmt.Fprintf(log, "coworktree: payload: venv %s exists, skipping rebuild\n", venvRoot)
			continue
		}
		if symlinkBelow(opts.DestRoot, venvRoot) {
			fmt.Fprintf(log, "coworktree: payload: venv %s under destination symlink, skipping rebuild\n", venvRoot)
			if opts.Strict {
				return res, fmt.Errorf("payload: venv %s under destination symlink", venvRoot)
			}
			continue
		}
		built, err := rebuildVenv(ctx, opts, log, venvRoot)
		if err != nil {
			return res, err
		}
		if built {
			res.VenvBuilt = true
			res.Mode = engine.FullCopy
		}
	}
	return res, nil
}

var errDirCloneDisqualified = errors.New("payload dir clone disqualified")

func stagedJoin(stagedTop, top, rel string) string {
	sub := rel[len(top)+1:]
	return filepath.Join(stagedTop, filepath.FromSlash(sub))
}

func qualifyDirCloneParallel(ctx context.Context, eng engine.Engine, sourceRoot, top string, rels []string, groups map[string]string) (bool, int, int64, map[string][]string, error) {
	expected := make(map[string]bool, len(rels))
	for _, rel := range rels {
		expected[rel] = true
	}
	dirs := map[string]bool{}
	hard := map[string][]string{}
	files := 0
	var total int64
	srcTop := filepath.Join(sourceRoot, filepath.FromSlash(top))
	type statJob struct {
		path  string
		slash string
		d     fs.DirEntry
	}
	var jobs []statJob
	walkErr := filepath.WalkDir(srcTop, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errDirCloneDisqualified
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if !strings.HasPrefix(path, srcTop) {
			return errDirCloneDisqualified
		}
		slash := top + filepath.ToSlash(strings.TrimPrefix(path, srcTop))
		if d.IsDir() {
			dirs[slash] = true
			return nil
		}
		if !expected[slash] {
			return errDirCloneDisqualified
		}
		if d.Type()&fs.ModeSymlink != 0 && symlinkUnsafe(sourceRoot, path) != "" {
			return errDirCloneDisqualified
		}
		jobs = append(jobs, statJob{path: path, slash: slash, d: d})
		return nil
	})
	if walkErr != nil {
		if errors.Is(walkErr, errDirCloneDisqualified) {
			return false, 0, 0, nil, nil
		}
		return false, 0, 0, nil, walkErr
	}
	if len(jobs) != len(expected) {
		return false, 0, 0, nil, nil
	}
	infos := make([]fs.FileInfo, len(jobs))
	errs := make([]error, len(jobs))
	workers := runtime.GOMAXPROCS(0) * 2
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers > 0 {
		ch := make(chan int)
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range ch {
					if cerr := ctx.Err(); cerr != nil {
						errs[idx] = cerr
						continue
					}
					infos[idx], errs[idx] = jobs[idx].d.Info()
				}
			}()
		}
		for idx := range jobs {
			ch <- idx
		}
		close(ch)
		wg.Wait()
	}
	if cerr := ctx.Err(); cerr != nil {
		return false, 0, 0, nil, cerr
	}
	matched := 0
	for idx, job := range jobs {
		if errs[idx] != nil {
			return false, 0, 0, nil, nil
		}
		info := infos[idx]
		matched++
		if info.Mode().IsRegular() {
			files++
			total += info.Size()
			if id, links, ok := engine.HardlinkID(eng, job.path, info); ok {
				if links > 1 {
					if _, exists := groups[id]; exists {
						return false, 0, 0, nil, nil
					}
					hard[id] = append(hard[id], job.slash)
				}
			}
			continue
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			continue
		}
		return false, 0, 0, nil, nil
	}
	if matched != len(expected) {
		return false, 0, 0, nil, nil
	}
	parents := map[string]bool{top: true}
	for rel := range expected {
		dir := rel
		for {
			i := strings.LastIndex(dir, "/")
			if i == -1 {
				break
			}
			dir = dir[:i]
			parents[dir] = true
			if dir == top {
				break
			}
		}
	}
	for dir := range dirs {
		if !parents[dir] {
			return false, 0, 0, nil, nil
		}
	}
	return true, files, total, hard, nil
}

const parallelQualifyRelLimit = 10000

func parallelQualifyForRels(rels int) bool {
	return rels > parallelQualifyRelLimit
}

func qualifyDirCloneSequential(ctx context.Context, eng engine.Engine, sourceRoot, top string, rels []string, groups map[string]string) (bool, int, int64, map[string][]string, error) {
	expected := make(map[string]bool, len(rels))
	for _, rel := range rels {
		expected[rel] = true
	}
	matched := 0
	dirs := map[string]bool{}
	hard := map[string][]string{}
	files := 0
	var total int64
	srcTop := filepath.Join(sourceRoot, filepath.FromSlash(top))
	walkErr := filepath.WalkDir(srcTop, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errDirCloneDisqualified
		}
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if !strings.HasPrefix(path, srcTop) {
			return errDirCloneDisqualified
		}
		slash := top + filepath.ToSlash(strings.TrimPrefix(path, srcTop))
		if d.IsDir() {
			dirs[slash] = true
			return nil
		}
		if !expected[slash] {
			return errDirCloneDisqualified
		}
		if d.Type()&fs.ModeSymlink != 0 && symlinkUnsafe(sourceRoot, path) != "" {
			return errDirCloneDisqualified
		}
		info, ierr := d.Info()
		if ierr != nil {
			return errDirCloneDisqualified
		}
		matched++
		if info.Mode().IsRegular() {
			files++
			total += info.Size()
			if id, links, ok := engine.HardlinkID(eng, path, info); ok {
				if links > 1 {
					if _, exists := groups[id]; exists {
						return errDirCloneDisqualified
					}
					hard[id] = append(hard[id], slash)
				}
			}
			return nil
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return nil
		}
		return errDirCloneDisqualified
	})
	if walkErr != nil {
		if errors.Is(walkErr, errDirCloneDisqualified) {
			return false, 0, 0, nil, nil
		}
		return false, 0, 0, nil, walkErr
	}
	if matched != len(expected) {
		return false, 0, 0, nil, nil
	}
	parents := map[string]bool{top: true}
	for rel := range expected {
		dir := rel
		for {
			i := strings.LastIndex(dir, "/")
			if i == -1 {
				break
			}
			dir = dir[:i]
			parents[dir] = true
			if dir == top {
				break
			}
		}
	}
	for dir := range dirs {
		if !parents[dir] {
			return false, 0, 0, nil, nil
		}
	}
	return true, files, total, hard, nil
}

var cloneDirModeFn = engine.CloneDirMode

func tryDirClone(ctx context.Context, eng engine.Engine, sourceRoot, stagedTop, top string, rels []string, groups map[string]string, groupModes map[string]engine.Mode, selectedCount int) (topResult, bool, error) {
	res := topResult{mode: engine.Reflinked}
	if !engine.SupportsDirClone(eng) {
		return res, false, nil
	}
	srcTop := filepath.Join(sourceRoot, filepath.FromSlash(top))
	type cloneResult struct {
		mode engine.Mode
		err  error
	}
	cloneCh := make(chan cloneResult, 1)
	go func() {
		mode, err := cloneDirModeFn(eng, srcTop, stagedTop)
		cloneCh <- cloneResult{mode: mode, err: err}
	}()
	qualify := qualifyDirCloneParallel
	if !parallelQualifyForRels(selectedCount) {
		qualify = qualifyDirCloneSequential
	}
	qualified, files, total, hard, err := qualify(ctx, eng, sourceRoot, top, rels, groups)
	cloned := <-cloneCh
	if err != nil {
		_ = os.RemoveAll(stagedTop)
		return res, false, err
	}
	if !qualified || cloned.err != nil {
		_ = os.RemoveAll(stagedTop)
		return res, false, nil
	}
	res.mode = cloned.mode
	if !verifyStagedTree(stagedTop, top, rels) {
		_ = os.RemoveAll(stagedTop)
		return res, false, nil
	}
	for _, members := range hard {
		sort.Strings(members)
		firstDst := stagedJoin(stagedTop, top, members[0])
		for _, rel := range members[1:] {
			dst := stagedJoin(stagedTop, top, rel)
			if err := os.Remove(dst); err != nil {
				_ = os.RemoveAll(stagedTop)
				return res, false, nil
			}
			if err := os.Link(firstDst, dst); err != nil {
				_ = os.RemoveAll(stagedTop)
				return res, false, nil
			}
		}
	}
	for id, members := range hard {
		sort.Strings(members)
		groups[id] = stagedJoin(stagedTop, top, members[0])
		groupModes[id] = cloned.mode
	}
	res.files = files
	res.bytes = total
	return res, true, nil
}
func verifyStagedTree(stagedTop, top string, rels []string) bool {
	expectedFiles := make(map[string]bool, len(rels))
	expectedDirs := map[string]bool{top: true}
	for _, rel := range rels {
		expectedFiles[rel] = true
		parentDirs(rel, top, expectedDirs)
	}
	seenFiles := 0
	seenDirs := 0
	walkErr := filepath.WalkDir(stagedTop, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return errDirCloneDisqualified
		}
		if !strings.HasPrefix(path, stagedTop) {
			return errDirCloneDisqualified
		}
		full := top + filepath.ToSlash(strings.TrimPrefix(path, stagedTop))
		if d.IsDir() {
			if !expectedDirs[full] {
				return errDirCloneDisqualified
			}
			seenDirs++
			return nil
		}
		typ := d.Type()
		if typ&fs.ModeSymlink == 0 && !typ.IsRegular() {
			return errDirCloneDisqualified
		}
		if !expectedFiles[full] {
			return errDirCloneDisqualified
		}
		seenFiles++
		return nil
	})
	if walkErr != nil {
		return false
	}
	if seenFiles != len(expectedFiles) {
		return false
	}
	return seenDirs == len(expectedDirs)
}
