package payload

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"coworktree/internal/gitx"
)

func TestCommitPlaceRevalidatesAssumedDirs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("destination symlink requires unix")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(outside, "sentinel.txt"), "keep\n")
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "*.log\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "data/\ntop.log\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(src, "data", "keep.txt"), "keep-tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "data", "note.log"), "escaped\n")
	writeFile(t, filepath.Join(src, "top.log"), "top\n")
	if err := os.MkdirAll(filepath.Join(dst, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	opts := Options{SourceRoot: src, DestRoot: dst, Log: &log, AssumeDirs: []string{"data"}}
	st, _, err := StagePlace(context.Background(), gitx.New(src), opts)
	if err != nil {
		t.Fatalf("stage: %v log=%q", err, log.String())
	}
	if err := os.RemoveAll(filepath.Join(dst, "data")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dst, "data")); err != nil {
		t.Fatal(err)
	}
	res, err := CommitPlace(context.Background(), opts, st)
	if err != nil {
		t.Fatalf("commit: %v log=%q", err, log.String())
	}
	assertAbsent(t, filepath.Join(outside, "note.log"))
	if got := readDest(t, filepath.Join(outside, "sentinel.txt")); got != "keep\n" {
		t.Fatalf("outside sentinel = %q, want keep", got)
	}
	info, err := os.Lstat(filepath.Join(dst, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("destination data must remain a symlink")
	}
	if got := readDest(t, filepath.Join(dst, "top.log")); got != "top\n" {
		t.Fatalf("top.log = %q, want top", got)
	}
	if res.Files != 1 {
		t.Fatalf("files = %d, want 1 log=%q", res.Files, log.String())
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 log=%q", res.Skipped, log.String())
	}
}

func TestCommitPlaceRebuildsWhenDestDirAppears(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "*.log\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "data/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(src, "data", "keep.txt"), "keep-tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "data", "note.log"), "escaped\n")
	var log bytes.Buffer
	opts := Options{SourceRoot: src, DestRoot: dst, Log: &log}
	st, _, err := StagePlace(context.Background(), gitx.New(src), opts)
	if err != nil {
		t.Fatalf("stage: %v log=%q", err, log.String())
	}
	writeFile(t, filepath.Join(dst, "data", "other.txt"), "appeared\n")
	res, err := CommitPlace(context.Background(), opts, st)
	if err != nil {
		t.Fatalf("commit: %v log=%q", err, log.String())
	}
	if got := readDest(t, filepath.Join(dst, "data", "note.log")); got != "escaped\n" {
		t.Fatalf("note.log = %q, want escaped log=%q", got, log.String())
	}
	if got := readDest(t, filepath.Join(dst, "data", "other.txt")); got != "appeared\n" {
		t.Fatalf("other.txt = %q, want appeared", got)
	}
	if res.Files != 1 {
		t.Fatalf("files = %d, want 1 log=%q", res.Files, log.String())
	}
}

func TestCommitPlaceFallbackDoesNotRecountSpecial(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("destination symlink requires unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "*.log\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "data/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(src, "data", "keep.txt"), "keep-tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "data", "note.log"), "escaped\n")
	outside := filepath.Join(t.TempDir(), "outside.txt")
	writeFile(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(src, "data", "escape.log")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	opts := Options{SourceRoot: src, DestRoot: dst, Log: &log}
	st, stageRes, err := StagePlace(context.Background(), gitx.New(src), opts)
	if err != nil {
		t.Fatalf("stage: %v log=%q", err, log.String())
	}
	if stageRes.Skipped != 1 {
		t.Fatalf("stage skipped = %d, want 1 (unsafe symlink special) log=%q", stageRes.Skipped, log.String())
	}
	writeFile(t, filepath.Join(dst, "data", "other.txt"), "appeared\n")
	res, err := CommitPlace(context.Background(), opts, st)
	if err != nil {
		t.Fatalf("commit: %v log=%q", err, log.String())
	}
	if res.Files != 1 {
		t.Fatalf("files = %d, want 1 log=%q", res.Files, log.String())
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped = %d, want 1 (special counted once at stage, not again in fallback) log=%q", res.Skipped, log.String())
	}
}

func TestAssumedDirsRealBoundary(t *testing.T) {
	dest := t.TempDir()
	if !assumedDirsReal(dest, []string{"a/b"}, []string{"a/bc/file.txt"}) {
		t.Fatal("a/b matched a/bc/file.txt, want irrelevant")
	}
	if assumedDirsReal(dest, []string{"data"}, []string{"data"}) {
		t.Fatal("exact rel data absent on dest, want diverged")
	}
	if err := os.MkdirAll(filepath.Join(dest, "data"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !assumedDirsReal(dest, []string{"data"}, []string{"data/file.log"}) {
		t.Fatal("data/file.log under real dest data, want real")
	}
	if !assumedDirsReal(dest, []string{"nope"}, []string{"other/file.txt"}) {
		t.Fatal("irrelevant nope absent on dest, want ignored")
	}
	if !assumedDirsReal(dest, nil, []string{"data/file.log"}) {
		t.Fatal("empty assumed, want real")
	}
	if !assumedDirsReal(dest, []string{"data"}, nil) {
		t.Fatal("empty rels, want real")
	}
}

func BenchmarkAssumedDirsReal(b *testing.B) {
	dest := b.TempDir()
	assumed := make([]string, 0, 200)
	prefix := ""
	for i := 0; i < 200; i++ {
		if prefix == "" {
			prefix = "a"
		} else {
			prefix += "/a"
		}
		assumed = append(assumed, prefix)
	}
	if err := os.MkdirAll(filepath.Join(dest, filepath.FromSlash(assumed[199])), 0o755); err != nil {
		b.Fatal(err)
	}
	rels := make([]string, 0, 12000)
	for i := 0; i < 11800; i++ {
		rels = append(rels, fmt.Sprintf("z/f%05d.txt", i))
	}
	for _, d := range assumed {
		rels = append(rels, d+"/f.txt")
	}
	if len(rels) != 12000 || len(assumed) != 200 {
		b.Fatalf("fixture rels=%d assumed=%d, want 12000/200", len(rels), len(assumed))
	}
	if !strings.HasPrefix(rels[11999], assumed[199]+"/") {
		b.Fatal("fixture tail must reach deepest assumed dir")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !assumedDirsReal(dest, assumed, rels) {
			b.Fatal("assumed dirs diverged in benchmark fixture")
		}
	}
}
