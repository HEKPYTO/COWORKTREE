package engine

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

type Mode int

const (
	Reflinked Mode = iota
	FullCopy
	Refused
)

func (m Mode) String() string {
	switch m {
	case Reflinked:
		return "reflinked"
	case FullCopy:
		return "full copy"
	case Refused:
		return "refused"
	default:
		return "refused"
	}
}

type Stats struct {
	Mode  Mode
	Files int
	Bytes int64
}

type Engine interface {
	Probe(dst string) error
	CloneFile(src, dst string, perm fs.FileMode) error
	CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error)
}

type platformOps interface {
	Engine
	cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error)
	hardlinkID(src string, info fs.FileInfo) (string, uint64, bool)
	fileTimes(info fs.FileInfo) (atime, mtime time.Time)
}

func CloneFileMode(e Engine, src, dst string, perm fs.FileMode) (Mode, error) {
	ops, ok := e.(platformOps)
	if !ok {
		return Refused, fmt.Errorf("engine without platform operations")
	}
	return ops.cloneFileMode(src, dst, perm)
}

func HardlinkID(e Engine, src string, info fs.FileInfo) (string, uint64, bool) {
	ops, ok := e.(platformOps)
	if !ok {
		return "", 0, false
	}
	return ops.hardlinkID(src, info)
}

type dirCloneOps interface {
	cloneDirMode(src, dst string) (Mode, error)
}

func CloneDirMode(e Engine, src, dst string) (Mode, error) {
	ops, ok := e.(dirCloneOps)
	if !ok {
		return FullCopy, fmt.Errorf("engine without directory clone")
	}
	return ops.cloneDirMode(src, dst)
}
func SupportsDirClone(e Engine) bool {
	_, ok := e.(dirCloneOps)
	return ok
}

func cleanPerm(perm fs.FileMode) fs.FileMode {
	return perm & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
}

func existingAncestor(path string) string {
	p := path
	for {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return "."
		}
		p = parent
	}
}

func probeTempDir(dst string) (string, error) {
	return os.MkdirTemp(existingAncestor(dst), ".coworktree-probe-*")
}

func copyFullFile(src, dst string, perm fs.FileMode, atime, mtime time.Time) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	if cleanPerm(perm) != 0 {
		if err := os.Chmod(dst, cleanPerm(perm)); err != nil {
			return err
		}
	}
	return os.Chtimes(dst, atime, mtime)
}

func finishClone(dst string, perm fs.FileMode, atime, mtime time.Time) error {
	if cleanPerm(perm) != 0 {
		if err := os.Chmod(dst, cleanPerm(perm)); err != nil {
			return err
		}
	}
	return os.Chtimes(dst, atime, mtime)
}

func cloneQualified(e Engine, srcRoot, dstRoot string, rels []string) (Stats, error) {
	ops, ok := e.(platformOps)
	if !ok {
		return Stats{Mode: FullCopy}, fmt.Errorf("engine without platform operations")
	}
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		return Stats{Mode: FullCopy}, err
	}
	probeErr := e.Probe(dstRoot)
	stats := Stats{Mode: FullCopy}
	type job struct {
		src, dst string
		size     int64
		perm     fs.FileMode
		relIdx   int
		group    string
		leader   int // job index of group leader, -1 when ungrouped
	}
	var jobs []job
	preErr := make([]error, len(rels))
	dirs := map[string]bool{}
	leaders := map[string]int{}
	for relIdx, rel := range rels {
		src := filepath.Join(srcRoot, rel)
		info, err := os.Lstat(src)
		if err != nil {
			preErr[relIdx] = err
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		dst := filepath.Join(dstRoot, rel)
		dirs[filepath.Dir(dst)] = true
		j := job{src: src, dst: dst, size: info.Size(), perm: info.Mode(), relIdx: relIdx, leader: -1}
		if id, links, ok := ops.hardlinkID(src, info); ok && links > 1 {
			j.group = id
			if leader, exists := leaders[id]; exists {
				j.leader = leader
			} else {
				j.leader = len(jobs)
				leaders[id] = j.leader
			}
		}
		jobs = append(jobs, j)
	}
	dirList := make([]string, 0, len(dirs))
	for dir := range dirs {
		dirList = append(dirList, dir)
	}
	sort.Slice(dirList, func(i, j int) bool {
		di, dj := strings.Count(dirList[i], string(filepath.Separator)), strings.Count(dirList[j], string(filepath.Separator))
		if di != dj {
			return dj-di > 0
		}
		return strings.Compare(dirList[i], dirList[j]) == -1
	})
	for _, dir := range dirList {
		_ = os.MkdirAll(dir, 0o755)
	}
	type result struct {
		ok       bool
		fallback bool
		err      error
	}
	results := make([]result, len(jobs))
	leaderOK := make([]bool, len(jobs))
	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers > len(jobs) {
		workers = len(jobs)
	}
	if workers == 0 {
		workers = 1
	}
	runPhase := func(indices []int, work func(i int)) {
		if len(indices) == 0 {
			return
		}
		var mu sync.Mutex
		next := 0
		var wg sync.WaitGroup
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					mu.Lock()
					if next > len(indices)-1 {
						mu.Unlock()
						return
					}
					idx := indices[next]
					next++
					mu.Unlock()
					work(idx)
				}
			}()
		}
		wg.Wait()
	}
	var first, rest []int
	for i, j := range jobs {
		if j.group == "" || j.leader == i {
			first = append(first, i)
		} else {
			rest = append(rest, i)
		}
	}
	cloneOne := func(i int) {
		j := jobs[i]
		mode, err := ops.cloneFileMode(j.src, j.dst, j.perm)
		if err != nil {
			results[i].err = err
			return
		}
		results[i].ok = true
		if mode == FullCopy {
			results[i].fallback = true
		}
	}
	runPhase(first, func(i int) {
		cloneOne(i)
		if jobs[i].group != "" {
			leaderOK[i] = results[i].ok
		}
	})
	runPhase(rest, func(i int) {
		j := jobs[i]
		if leaderOK[j.leader] {
			if err := os.Link(jobs[j.leader].dst, j.dst); err == nil {
				results[i].ok = true
				return
			} else {
				results[i].err = err
			}
		}
		cloneOne(i)
	})
	fallbacks := 0
	for i, j := range jobs {
		if results[i].err != nil {
			preErr[j.relIdx] = results[i].err
		}
		if results[i].ok {
			stats.Files++
			stats.Bytes += j.size
		}
		if results[i].fallback {
			fallbacks++
		}
	}
	var firstErr error
	for _, err := range preErr {
		if err != nil {
			firstErr = err
			break
		}
	}
	if stats.Files > 0 && probeErr == nil && fallbacks == 0 {
		stats.Mode = Reflinked
	} else {
		stats.Mode = FullCopy
	}
	return stats, firstErr
}
