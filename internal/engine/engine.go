package engine

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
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
	groups := make(map[string]string)
	fallbacks := 0
	var firstErr error
	record := func(err error) {
		if firstErr == nil {
			firstErr = err
		}
	}
	for _, rel := range rels {
		src := filepath.Join(srcRoot, rel)
		info, err := os.Lstat(src)
		if err != nil {
			record(err)
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		dst := filepath.Join(dstRoot, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			record(err)
			continue
		}
		pendingID := ""
		if id, links, ok := ops.hardlinkID(src, info); ok && links > 1 {
			if first, exists := groups[id]; exists {
				if err := os.Link(first, dst); err == nil {
					stats.Files++
					stats.Bytes += info.Size()
					continue
				} else {
					record(err)
				}
			} else {
				pendingID = id
			}
		}
		mode, err := ops.cloneFileMode(src, dst, info.Mode())
		if err != nil {
			record(err)
			continue
		}
		if pendingID != "" {
			groups[pendingID] = dst
		}
		if mode == FullCopy {
			fallbacks++
		}
		stats.Files++
		stats.Bytes += info.Size()
	}
	if stats.Files > 0 && probeErr == nil && fallbacks == 0 {
		stats.Mode = Reflinked
	} else {
		stats.Mode = FullCopy
	}
	return stats, firstErr
}
