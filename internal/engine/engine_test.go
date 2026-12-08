package engine

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func writeSrc(t *testing.T, path, content string, perm os.FileMode, mtime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

func TestCloneFileContentModeTimeIsolation(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	mtime := time.Date(2024, 3, 4, 5, 6, 7, 0, time.UTC)
	writeSrc(t, src, "hello\n", 0o640, mtime)
	dst := filepath.Join(dir, "dst.txt")
	if _, err := CloneFileMode(New(), src, dst, 0o640); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("content = %q", data)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o640 {
		t.Fatalf("mode = %o want 0640", info.Mode().Perm())
	}
	if !info.ModTime().Equal(mtime) {
		t.Fatalf("mtime = %v want %v", info.ModTime(), mtime)
	}
	if err := os.WriteFile(dst, []byte("changed\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	back, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != "hello\n" {
		t.Fatalf("source mutated through clone: %q", back)
	}
}

func TestCloneFileEmpty(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "empty")
	writeSrc(t, src, "", 0o644, time.Now())
	dst := filepath.Join(dir, "dst")
	if _, err := CloneFileMode(New(), src, dst, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() != 0 {
		t.Fatalf("size = %d", info.Size())
	}
}

func TestCloneDirQualifiedHardlinkGroup(t *testing.T) {
	dir := t.TempDir()
	srcRoot := filepath.Join(dir, "src")
	dstRoot := filepath.Join(dir, "dst")
	mtime := time.Now()
	writeSrc(t, filepath.Join(srcRoot, "a.txt"), "shared\n", 0o644, mtime)
	writeSrc(t, filepath.Join(srcRoot, "c.txt"), "solo\n", 0o644, mtime)
	if err := os.Link(filepath.Join(srcRoot, "a.txt"), filepath.Join(srcRoot, "b.txt")); err != nil {
		t.Fatal(err)
	}
	stats, err := New().CloneDirQualified(srcRoot, dstRoot, []string{"a.txt", "b.txt", "c.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 3 {
		t.Fatalf("files = %d want 3", stats.Files)
	}
	if stats.Bytes != int64(len("shared\n")*2+len("solo\n")) {
		t.Fatalf("bytes = %d", stats.Bytes)
	}
	if stats.Mode != Reflinked && stats.Mode != FullCopy {
		t.Fatalf("mode = %v", stats.Mode)
	}
	ai, err := os.Stat(filepath.Join(dstRoot, "a.txt"))
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(filepath.Join(dstRoot, "b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(ai, bi) {
		t.Fatal("hardlink group not preserved")
	}
}

func TestProbeDoesNotLeaveFiles(t *testing.T) {
	dir := t.TempDir()
	_ = New().Probe(dir)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("probe left %d entries", len(entries))
	}
}

func TestCloneDirQualifiedHardlinkFirstCloneFails(t *testing.T) {
	dir := t.TempDir()
	srcRoot := filepath.Join(dir, "src")
	dstRoot := filepath.Join(dir, "dst")
	mtime := time.Now()
	writeSrc(t, filepath.Join(srcRoot, "a.txt"), "shared\n", 0o644, mtime)
	if err := os.Link(filepath.Join(srcRoot, "a.txt"), filepath.Join(srcRoot, "b.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dstRoot, "a.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstRoot, "a.txt", "inner"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	stats, err := New().CloneDirQualified(srcRoot, dstRoot, []string{"a.txt", "b.txt"})
	if err == nil {
		t.Fatal("expected first clone failure to be reported")
	}
	if stats.Files != 1 {
		t.Fatalf("files = %d want 1 (only b.txt cloned fresh)", stats.Files)
	}
	if stats.Mode != FullCopy {
		t.Fatalf("mode = %v want full copy after partial clone error", stats.Mode)
	}
	data, err := os.ReadFile(filepath.Join(dstRoot, "b.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "shared\n" {
		t.Fatalf("b.txt content = %q", data)
	}
}

type bareEngine struct{}

func (bareEngine) Probe(dst string) error { return nil }

func (bareEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	return Stats{}, nil
}

func TestCloneDirModeUnsupportedEngine(t *testing.T) {
	if _, err := CloneDirMode(bareEngine{}, "a", "b"); err == nil {
		t.Fatal("engine without directory clone must fail")
	}
}
