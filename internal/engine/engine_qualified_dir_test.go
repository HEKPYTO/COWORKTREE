package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

type dirCloneTestEngine struct {
	mu              sync.Mutex
	dirCalls        int
	fallbackRels    [][]string
	failDirClone    bool
	partialDirClone bool
	inodes          map[string]string
}

func newDirCloneTestEngine() *dirCloneTestEngine {
	return &dirCloneTestEngine{inodes: map[string]string{}}
}

func (e *dirCloneTestEngine) Probe(string) error { return nil }

func (e *dirCloneTestEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	e.mu.Lock()
	e.fallbackRels = append(e.fallbackRels, append([]string(nil), rels...))
	e.mu.Unlock()
	return cloneQualified(e, srcRoot, dstRoot, rels)
}

func (e *dirCloneTestEngine) cloneDirMode(src, dst string) (Mode, error) {
	e.mu.Lock()
	e.dirCalls++
	fail := e.failDirClone
	partial := e.partialDirClone
	e.mu.Unlock()
	if fail {
		if partial {
			_ = os.MkdirAll(dst, 0o755)
			_ = os.WriteFile(filepath.Join(dst, "partial"), []byte("x"), 0o644)
		}
		return FullCopy, errors.New("dir clone failed")
	}
	if err := copyDirTestTree(src, dst); err != nil {
		return FullCopy, err
	}
	return Reflinked, nil
}

func copyDirTestTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			info, err := d.Info()
			if err != nil {
				return err
			}
			return os.MkdirAll(target, info.Mode().Perm())
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.WriteFile(target, data, info.Mode().Perm()); err != nil {
			return err
		}
		if err := os.Chmod(target, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Chtimes(target, info.ModTime(), info.ModTime())
	})
}

func (e *dirCloneTestEngine) cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return Refused, err
	}
	if err := copyFullFile(src, dst, perm, info.ModTime(), info.ModTime()); err != nil {
		return FullCopy, err
	}
	return Reflinked, nil
}

func (e *dirCloneTestEngine) hardlinkID(src string, info fs.FileInfo) (string, uint64, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, path := range e.inodes {
		old, err := os.Lstat(path)
		if err == nil && os.SameFile(old, info) {
			return id, 2, true
		}
	}
	id := fmt.Sprintf("h%d", len(e.inodes))
	e.inodes[id] = src
	return id, 2, true
}

func (e *dirCloneTestEngine) fileTimes(info fs.FileInfo) (time.Time, time.Time) {
	mtime := info.ModTime()
	return mtime, mtime
}

func exactDirFixture(t *testing.T, count int) (string, string, []string) {
	t.Helper()
	root := t.TempDir()
	srcRoot := filepath.Join(root, "repo")
	src := filepath.Join(srcRoot, "src")
	mtime := time.Unix(1700000000, 0)
	rels := make([]string, 0, count)
	for i := range count {
		name := fmt.Sprintf("f%04d", i)
		writeSrc(t, filepath.Join(src, name), "x", 0o644, mtime)
		rels = append(rels, "src/"+name)
	}
	return srcRoot, filepath.Join(root, "dst"), rels
}

func TestCloneQualifiedUsesDirectoryCloneForExactSet(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 1 {
		t.Fatalf("dir clone calls = %d want 1", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 0 {
		t.Fatalf("fallback rels = %v want none", eng.fallbackRels)
	}
	if stats.Mode != Reflinked || stats.Files != 128 || stats.Bytes != 128 {
		t.Fatalf("stats = %+v", stats)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "src", "f0127")); err != nil || string(data) != "x" {
		t.Fatalf("cloned file = %q err %v", data, err)
	}
}

func TestCloneQualifiedFallsBackOnExtraUntrackedFile(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	mtime := time.Unix(1700000000, 0)
	writeSrc(t, filepath.Join(srcRoot, "src", "extra"), "x", 0o644, mtime)
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 0 {
		t.Fatalf("dir clone calls = %d want 0", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 1 || len(eng.fallbackRels[0]) != len(rels) {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
	if stats.Files != 128 {
		t.Fatalf("files = %d want 128", stats.Files)
	}
	if _, err := os.Lstat(filepath.Join(dst, "src", "extra")); !os.IsNotExist(err) {
		t.Fatalf("untracked file copied: %v", err)
	}
}

func TestCloneQualifiedFallsBackOnMissingSelectedFile(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	rels = append(rels, "src/missing")
	_, err := CloneQualified(eng, srcRoot, dst, rels)
	if err == nil {
		t.Fatal("expected missing file error")
	}
	if eng.dirCalls != 0 {
		t.Fatalf("dir clone calls = %d want 0", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 1 || len(eng.fallbackRels[0]) != len(rels) {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
}

func TestCloneQualifiedPreservesHardlinkPair(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	first := filepath.Join(srcRoot, "src", "f0000")
	second := filepath.Join(srcRoot, "src", "f0001")
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(first, second); err != nil {
		t.Fatal(err)
	}
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 1 {
		t.Fatalf("dir clone calls = %d want 1", eng.dirCalls)
	}
	a, err := os.Lstat(filepath.Join(dst, "src", "f0000"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Lstat(filepath.Join(dst, "src", "f0001"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) {
		t.Fatal("hardlink pair not preserved")
	}
	if stats.Files != 128 {
		t.Fatalf("files = %d want 128", stats.Files)
	}
}

func TestCloneQualifiedFallsBackForSymlink(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	if err := os.Symlink("f0000", filepath.Join(srcRoot, "src", "link")); err != nil {
		t.Skipf("symlinks unsupported here: %v", err)
	}
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 0 {
		t.Fatalf("dir clone calls = %d want 0", eng.dirCalls)
	}
	if stats.Files != 128 {
		t.Fatalf("files = %d want 128", stats.Files)
	}
	if _, err := os.Lstat(filepath.Join(dst, "src", "link")); !os.IsNotExist(err) {
		t.Fatalf("symlink copied: %v", err)
	}
}

func TestCloneQualifiedFallsBackOnCloneError(t *testing.T) {
	eng := newDirCloneTestEngine()
	eng.failDirClone = true
	eng.partialDirClone = true
	srcRoot, dst, rels := exactDirFixture(t, 128)
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 1 {
		t.Fatalf("dir clone calls = %d want 1", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 1 || len(eng.fallbackRels[0]) != len(rels) {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
	if stats.Files != 128 {
		t.Fatalf("files = %d want 128", stats.Files)
	}
	if _, err := os.Lstat(filepath.Join(dst, "src", "partial")); !os.IsNotExist(err) {
		t.Fatalf("partial directory remains: %v", err)
	}
}

func TestCloneQualifiedClonesLeftoverFilesPerFile(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	mtime := time.Unix(1700000000, 0)
	writeSrc(t, filepath.Join(srcRoot, ".gitignore"), "*", 0o644, mtime)
	rels = append(rels, ".gitignore")
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 1 {
		t.Fatalf("dir clone calls = %d want 1", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 1 || len(eng.fallbackRels[0]) != 1 || eng.fallbackRels[0][0] != ".gitignore" {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
	if stats.Files != 129 || stats.Bytes != 129 {
		t.Fatalf("stats = %+v", stats)
	}
	if data, err := os.ReadFile(filepath.Join(dst, ".gitignore")); err != nil || string(data) != "*" {
		t.Fatalf("leftover file = %q err %v", data, err)
	}
}

func TestCloneQualifiedKeepsSmallFixturesOnPerFilePath(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 4)
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 0 {
		t.Fatalf("dir clone calls = %d want 0", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 1 || len(eng.fallbackRels[0]) != 4 {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
	if stats.Files != 4 {
		t.Fatalf("files = %d want 4", stats.Files)
	}
}

func TestCloneQualifiedClonesSafeSetOfDirectories(t *testing.T) {
	eng := newDirCloneTestEngine()
	srcRoot, dst, rels := exactDirFixture(t, 128)
	mtime := time.Unix(1700000000, 0)
	for i := range 128 {
		name := fmt.Sprintf("other_%04d", i)
		writeSrc(t, filepath.Join(srcRoot, "other", name), "x", 0o644, mtime)
		rels = append(rels, "other/"+name)
	}
	stats, err := CloneQualified(eng, srcRoot, dst, rels)
	if err != nil {
		t.Fatal(err)
	}
	if eng.dirCalls != 2 {
		t.Fatalf("dir clone calls = %d want 2", eng.dirCalls)
	}
	if len(eng.fallbackRels) != 0 {
		t.Fatalf("fallback rels = %v", eng.fallbackRels)
	}
	if stats.Files != 256 || stats.Bytes != 256 {
		t.Fatalf("stats = %+v", stats)
	}
}
