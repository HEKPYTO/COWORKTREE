package payload

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

type Options struct {
	SourceRoot string
	DestRoot   string
	Strict     bool
	Log        io.Writer
}

type Result struct {
	Mode      engine.Mode
	Files     int
	Bytes     int64
	Skipped   int
	VenvBuilt bool
}

func lsFilesZ(ctx context.Context, repo gitx.Repo, args ...string) ([]string, error) {
	out, err := repo.Output(ctx, args...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func selectedPaths(ctx context.Context, repo gitx.Repo, sourceRoot string) ([]string, error) {
	ignored, err := lsFilesZ(ctx, repo, "ls-files", "-o", "-i", "--exclude-standard", "-z")
	if err != nil {
		return nil, err
	}
	includeFile := filepath.Join(sourceRoot, ".worktreeinclude")
	included, err := lsFilesZ(ctx, repo, "ls-files", "-o", "-i", "--exclude-from="+includeFile, "-z")
	if err != nil {
		return nil, err
	}
	includedSet := make(map[string]bool, len(included))
	for _, p := range included {
		includedSet[p] = true
	}
	var selected []string
	for _, p := range ignored {
		if includedSet[p] {
			selected = append(selected, p)
		}
	}
	sort.Strings(selected)
	return selected, nil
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

func firstComponent(rel string) string {
	if i := strings.Index(rel, "/"); i >= 0 {
		return rel[:i]
	}
	return rel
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

func placeTop(ctx context.Context, eng engine.Engine, sourceRoot string, stagedTop string, top string, rels []string, groups map[string]string, groupModes map[string]engine.Mode, log io.Writer) (topResult, error) {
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
		if err := os.Symlink(target, stagedTop); err != nil {
			return res, err
		}
		return res, nil
	}
	if !topInfo.IsDir() {
		fmt.Fprintf(log, "coworktree: payload: %s is a special file, skipping\n", top)
		res.special++
		return res, nil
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
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return res, err
		}
		info, err := os.Lstat(src)
		if err != nil {
			return res, err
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

func entryRootFor(destRoot string, rel string) (string, bool, bool) {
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
		info, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				return prefix, true, false
			}
			return "", false, false
		}
		if i == last {
			return "", false, false
		}
		if info.Mode()&fs.ModeSymlink != 0 {
			return "", false, true
		}
		if !info.IsDir() {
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
	if _, err := os.Stat(filepath.Join(opts.SourceRoot, ".worktreeinclude")); err != nil {
		if os.IsNotExist(err) {
			return res, nil
		}
		return res, err
	}
	selected, err := selectedPaths(ctx, repo, opts.SourceRoot)
	if err != nil {
		return res, err
	}
	if len(selected) == 0 {
		return res, nil
	}
	byEntry := map[string][]string{}
	var entries []string
	for _, rel := range selected {
		entry, ok, blocked := entryRootFor(opts.DestRoot, rel)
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
		tr, err := placeTop(ctx, eng, opts.SourceRoot, stagedTop, top, cloneRels, groups, groupModes, log)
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
