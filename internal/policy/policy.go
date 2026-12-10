package policy

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

type Request struct {
	RepoRoot string
	Dest     string
	Strict   bool
}

type Report struct {
	GitOK      bool
	GitVersion string
	SourceFS   string
	DestFS     string
	SourceCoW  bool
	DestCoW    bool
	Strict     bool
	Warnings   []string
}

func Blocked(repoRoot string, qualified []string) (map[string]bool, map[string]bool, []string, error) {
	files := map[string]bool{}
	dirs := map[string]bool{}
	var warnings []string
	rootInfo, err := os.Lstat(repoRoot)
	if err != nil {
		return files, dirs, warnings, err
	}
	checkDir := func(rel string, info fs.FileInfo) {
		immutable := hasImmutableFlags(info)
		if immutable {
			warnings = append(warnings, fmt.Sprintf("source path is immutable: %s", rel))
			dirs[rel] = true
		}
		if info.IsDir() && info.Mode().Perm()&0o200 == 0 {
			if !immutable {
				warnings = append(warnings, fmt.Sprintf("source directory not owner-writable: %s", rel))
			}
			dirs[rel] = true
		}
	}
	checkDir(".", rootInfo)
	checked := map[string]bool{".": true}
	fileInfos, fileErrs := parallelLstats(repoRoot, qualified)
	for idx, rel := range qualified {
		parts := strings.Split(rel, "/")
		for i := range parts {
			if i == 0 {
				continue
			}
			dirRel := strings.Join(parts[:i], "/")
			if checked[dirRel] {
				continue
			}
			checked[dirRel] = true
			info, err := os.Lstat(filepath.Join(repoRoot, filepath.FromSlash(dirRel)))
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("cannot inspect source path: %s", dirRel))
				continue
			}
			checkDir(dirRel, info)
		}
		info, err := fileInfos[idx], fileErrs[idx]
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("cannot inspect source path: %s", rel))
			continue
		}
		if hasImmutableFlags(info) {
			warnings = append(warnings, fmt.Sprintf("source path is immutable: %s", rel))
			if info.IsDir() {
				dirs[rel] = true
			} else {
				files[rel] = true
			}
		}
	}
	return files, dirs, warnings, nil
}

func parallelLstats(root string, rels []string) ([]os.FileInfo, []error) {
	infos := make([]os.FileInfo, len(rels))
	errs := make([]error, len(rels))
	run := func(i int) {
		infos[i], errs[i] = os.Lstat(filepath.Join(root, filepath.FromSlash(rels[i])))
	}
	if len(rels) < 64 {
		for i := range rels {
			run(i)
		}
		return infos, errs
	}
	workers := runtime.GOMAXPROCS(0) * 2
	if workers > len(rels) {
		workers = len(rels)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1) - 1)
				if i >= len(rels) {
					return
				}
				run(i)
			}
		}()
	}
	wg.Wait()
	return infos, errs
}

func parallelRegular(root string, rels []string) []bool {
	infos, errs := parallelLstats(root, rels)
	ok := make([]bool, len(rels))
	for i := range rels {
		ok[i] = errs[i] == nil && infos[i].Mode().IsRegular()
	}
	return ok
}

func Qualified(ctx context.Context, repo gitx.Repo, srcRoot string) ([]string, error) {
	var dirty map[string]string
	var modes map[string]string
	var flags map[string]gitx.LsFlags
	errs := make([]error, 2)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		dirty, errs[0] = repo.StatusPorcelainZ(ctx)
	}()
	go func() {
		defer wg.Done()
		modes, flags, errs[1] = repo.LsFilesModesFlags(ctx)
	}()
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	var checked []string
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
		checked = append(checked, path)
	}
	regular := parallelRegular(srcRoot, checked)
	var candidates []string
	for i, path := range checked {
		if regular[i] {
			candidates = append(candidates, path)
		}
	}
	sort.Strings(candidates)
	var deleted []string
	for path, xy := range dirty {
		if strings.Contains(xy, "D") {
			deleted = append(deleted, path)
		}
	}
	var attrs map[string]map[string]string
	if !repo.AttrsProvablyEmpty(srcRoot, candidates, deleted) {
		var err error
		attrs, err = repo.CheckAttrs(ctx, candidates)
		if err != nil {
			return nil, err
		}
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

func Inspect(ctx context.Context, req Request) (Report, error) {
	rep := Report{Strict: req.Strict}
	if err := ctx.Err(); err != nil {
		return rep, err
	}
	repo := gitx.New(req.RepoRoot)
	v, err := repo.Version(ctx)
	if err != nil {
		return rep, err
	}
	rep.GitVersion = fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	rep.GitOK = gitx.SupportsSeed(v)
	rep.SourceFS = fsName(existingAncestor(req.RepoRoot))
	dest := req.Dest
	if dest == "" {
		dest = req.RepoRoot
	}
	rep.DestFS = fsName(existingAncestor(dest))
	eng := engine.New()
	rep.SourceCoW = eng.Probe(req.RepoRoot) == nil
	rep.DestCoW = eng.Probe(dest) == nil
	rels, qerr := Qualified(ctx, repo, req.RepoRoot)
	if qerr != nil {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("cannot qualify tracked files: %v", qerr))
		rels = nil
	}
	_, _, warnings, _ := Blocked(req.RepoRoot, rels)
	rep.Warnings = append(rep.Warnings, warnings...)
	return rep, nil
}

func existingAncestor(p string) string {
	if p == "" {
		return "."
	}
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}
