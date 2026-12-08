package engine

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const minDirCloneFiles = 128

func CloneQualified(e Engine, srcRoot, dstRoot string, rels []string) (Stats, error) {
	if len(rels) < minDirCloneFiles || !SupportsDirClone(e) {
		return e.CloneDirQualified(srcRoot, dstRoot, rels)
	}
	tops := map[string][]string{}
	var rest []string
	for _, rel := range rels {
		top, ok := dirCloneTop(rel)
		if !ok {
			rest = append(rest, rel)
			continue
		}
		tops[top] = append(tops[top], rel)
	}
	if len(tops) == 0 {
		return e.CloneDirQualified(srcRoot, dstRoot, rels)
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return e.CloneDirQualified(srcRoot, dstRoot, rels)
	}
	names := make([]string, 0, len(tops))
	for top := range tops {
		names = append(names, top)
	}
	sort.Strings(names)
	cloned := map[string]map[string]int64{}
	groups := map[string][]string{}
	var clonedNames []string
	reflinked := true
	for _, top := range names {
		expected, topGroups, ok := qualifyDirCloneTop(e, srcRoot, top, tops[top])
		if !ok {
			rest = append(rest, tops[top]...)
			continue
		}
		srcTop := filepath.Join(srcRoot, filepath.FromSlash(top))
		dstTop := filepath.Join(dstRoot, filepath.FromSlash(top))
		if _, err := os.Lstat(dstTop); err == nil || !os.IsNotExist(err) {
			rest = append(rest, tops[top]...)
			continue
		}
		mode, err := CloneDirMode(e, srcTop, dstTop)
		if err != nil || !verifyClonedDir(dstTop, expected) {
			_ = os.RemoveAll(dstTop)
			return e.CloneDirQualified(srcRoot, dstRoot, rels)
		}
		if mode != Reflinked {
			reflinked = false
		}
		cloned[top] = expected
		for id, members := range topGroups {
			groups[id] = append(groups[id], members...)
		}
		clonedNames = append(clonedNames, top)
	}
	if len(clonedNames) == 0 {
		return e.CloneDirQualified(srcRoot, dstRoot, rels)
	}
	for _, rel := range rest {
		path := filepath.Join(srcRoot, filepath.FromSlash(rel))
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if id, links, ok := HardlinkID(e, path, info); ok && links > 1 {
			groups[id] = append(groups[id], rel)
		}
	}
	stats := Stats{Mode: FullCopy}
	if len(rest) != 0 {
		restStats, err := e.CloneDirQualified(srcRoot, dstRoot, rest)
		if err != nil {
			for _, top := range clonedNames {
				_ = os.RemoveAll(filepath.Join(dstRoot, filepath.FromSlash(top)))
			}
			return Stats{Mode: FullCopy}, err
		}
		stats.Files += restStats.Files
		stats.Bytes += restStats.Bytes
		if restStats.Mode != Reflinked {
			reflinked = false
		}
	}
	if err := relinkDirCloneHardlinks(dstRoot, groups); err != nil {
		for _, top := range clonedNames {
			_ = os.RemoveAll(filepath.Join(dstRoot, filepath.FromSlash(top)))
		}
		return e.CloneDirQualified(srcRoot, dstRoot, rels)
	}
	for _, top := range clonedNames {
		stats.Files += len(cloned[top])
		for _, size := range cloned[top] {
			stats.Bytes += size
		}
	}
	if reflinked {
		stats.Mode = Reflinked
	}
	return stats, nil
}

func dirCloneTop(rel string) (string, bool) {
	r := filepath.ToSlash(rel)
	if r == "" || strings.HasPrefix(r, "/") {
		return "", false
	}
	parts := strings.Split(r, "/")
	if len(parts) < 2 {
		return "", false
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return parts[0], true
}

func qualifyDirCloneTop(e Engine, srcRoot, top string, rels []string) (map[string]int64, map[string][]string, bool) {
	expected := make(map[string]int64, len(rels))
	expectedCount := 0
	prefix := top + "/"
	for _, rel := range rels {
		r := filepath.ToSlash(rel)
		if !strings.HasPrefix(r, prefix) {
			return nil, nil, false
		}
		sub := strings.TrimPrefix(r, prefix)
		if sub == "" {
			return nil, nil, false
		}
		bad := false
		for _, part := range strings.Split(sub, "/") {
			if part == ".." {
				bad = true
			}
		}
		if bad {
			return nil, nil, false
		}
		if _, exists := expected[sub]; exists {
			return nil, nil, false
		}
		expected[sub] = 0
		expectedCount++
	}
	if expectedCount < minDirCloneFiles {
		return nil, nil, false
	}
	groups := map[string][]string{}
	srcTop := filepath.Join(srcRoot, filepath.FromSlash(top))
	matched := 0
	err := filepath.WalkDir(srcTop, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		subPath, err := filepath.Rel(srcTop, path)
		if err != nil {
			return err
		}
		sub := filepath.ToSlash(subPath)
		if _, ok := expected[sub]; !ok {
			return fs.ErrNotExist
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return fs.ErrInvalid
		}
		expected[sub] = info.Size()
		if id, links, ok := HardlinkID(e, path, info); ok && links > 1 {
			groups[id] = append(groups[id], prefix+sub)
		}
		matched++
		return nil
	})
	if err != nil || matched != expectedCount {
		return nil, nil, false
	}
	return expected, groups, true
}

func verifyClonedDir(dstTop string, expected map[string]int64) bool {
	seen := 0
	err := filepath.WalkDir(dstTop, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		subPath, err := filepath.Rel(dstTop, path)
		if err != nil {
			return err
		}
		sub := filepath.ToSlash(subPath)
		if _, ok := expected[sub]; !ok {
			return fs.ErrInvalid
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		seen++
		return nil
	})
	return err == nil && seen == len(expected)
}

func relinkDirCloneHardlinks(dstRoot string, groups map[string][]string) error {
	for _, members := range groups {
		if len(members) < 2 {
			continue
		}
		sort.Strings(members)
		leader := filepath.Join(dstRoot, filepath.FromSlash(members[0]))
		for _, rel := range members[1:] {
			dst := filepath.Join(dstRoot, filepath.FromSlash(rel))
			if err := os.Remove(dst); err != nil {
				return err
			}
			if err := os.Link(leader, dst); err != nil {
				return err
			}
		}
	}
	return nil
}
