package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func countTestRegular(t *testing.T, root string) int64 {
	t.Helper()
	var count int64
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type().IsRegular() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return count
}

func TestGenerateFixture(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	cfg := FixtureConfig{
		Tracked:      5,
		Payload:      10,
		TrackedBytes: 1024,
		PayloadBytes: 512,
		SparseBytes:  1024 * 1024,
	}
	if err := GenerateFixture(root, cfg); err != nil {
		t.Fatal(err)
	}
	if got := countTestRegular(t, filepath.Join(root, "src")); got != 5 {
		t.Fatalf("tracked count = %d, want 5", got)
	}
	if got := countTestRegular(t, filepath.Join(root, "node_modules")); got != ExpectedPayloadRegular(cfg) {
		t.Fatalf("payload count = %d, want %d", got, ExpectedPayloadRegular(cfg))
	}
	a, err := os.Stat(filepath.Join(root, "node_modules", "pkg", "f00000.dat"))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(filepath.Join(root, "node_modules", "pkg", "f00000_hardlink.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(a, b) {
		t.Fatal("hardlink twin is not same file")
	}
	if _, err := os.Lstat(filepath.Join(root, "node_modules", "pkg", "link_rel")); err == nil {
		rel, err := os.Readlink(filepath.Join(root, "node_modules", "pkg", "link_rel"))
		if err != nil || rel != "f00000.dat" {
			t.Fatalf("link_rel = %q err %v", rel, err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "node_modules", "pkg", "link_abs")); err == nil {
		abs, err := os.Readlink(filepath.Join(root, "node_modules", "pkg", "link_abs"))
		if err != nil || !filepath.IsAbs(abs) {
			t.Fatalf("link_abs = %q err %v", abs, err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "node_modules", "pkg", "sparse.dat"))
	if err != nil || info.Size() != cfg.SparseBytes {
		t.Fatalf("sparse size = %d err %v", info.Size(), err)
	}
	execInfo, err := os.Stat(filepath.Join(root, "node_modules", "pkg", "exec.sh"))
	if err != nil || (runtime.GOOS != "windows" && execInfo.Mode()&0o111 == 0) {
		t.Fatalf("exec.sh mode = %v err %v", execInfo.Mode(), err)
	}
	tool, err := os.ReadFile(filepath.Join(root, "venv", "bin", "tool"))
	if err != nil || !strings.HasPrefix(string(tool), "#!"+filepath.Join(root, "venv", "bin", "python")) {
		t.Fatalf("venv tool = %q err %v", tool, err)
	}
	activate, err := os.ReadFile(filepath.Join(root, "venv", "bin", "activate"))
	if err != nil || !strings.Contains(string(activate), "VIRTUAL_ENV=") {
		t.Fatalf("activate = %q err %v", activate, err)
	}
	pyvenv, err := os.ReadFile(filepath.Join(root, "venv", "pyvenv.cfg"))
	if err != nil || !strings.Contains(string(pyvenv), "home = ") {
		t.Fatalf("pyvenv.cfg = %q err %v", pyvenv, err)
	}
	env, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil || string(env) != "SECRET=fixture\n" {
		t.Fatalf(".env = %q err %v", env, err)
	}
	cmd := exec.Command("git", "-C", root, "status", "--porcelain")
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("status = %q err %v", out, err)
	}
}

func TestGenerateFixtureDeepPaths(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	cfg := FixtureConfig{
		Tracked:      8,
		Payload:      4,
		TrackedBytes: 64,
		PayloadBytes: 64,
		SparseBytes:  1024,
		DeepDepth:    3,
	}
	if err := GenerateFixture(root, cfg); err != nil {
		t.Fatal(err)
	}
	if got := countTestRegular(t, filepath.Join(root, "src")); got != 8 {
		t.Fatalf("tracked count = %d, want 8", got)
	}
	for _, rel := range []string{
		filepath.Join("d00", "d00", "d00", "tracked_0000.bin"),
		filepath.Join("d01", "d00", "d00", "tracked_0001.bin"),
		filepath.Join("d02", "d00", "d00", "tracked_0002.bin"),
	} {
		if _, err := os.Stat(filepath.Join(root, "src", rel)); err != nil {
			t.Fatalf("deep tracked path %s: %v", rel, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "src", "tracked_0001.bin")); !os.IsNotExist(err) {
		t.Fatalf("flat tracked path must not exist in deep mode: %v", err)
	}
	cmd := exec.Command("git", "-C", root, "status", "--porcelain")
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("status = %q err %v", out, err)
	}
}

func TestGenerateFixtureSizeMatrix(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	cfg := FixtureConfig{
		Tracked:      5,
		Payload:      5,
		TrackedBytes: 999,
		PayloadBytes: 999,
		SizeMatrix:   true,
	}
	if err := GenerateFixture(root, cfg); err != nil {
		t.Fatal(err)
	}
	want := []int64{0, 1, 4096, 128 * 1024, 1024 * 1024}
	for i, size := range want {
		tracked := filepath.Join(root, "src", fmt.Sprintf("tracked_%04d.bin", i))
		info, err := os.Stat(tracked)
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != size {
			t.Fatalf("%s size = %d, want %d", tracked, info.Size(), size)
		}
		name := fmt.Sprintf("f%05d.dat", i)
		info, err = os.Stat(filepath.Join(root, "node_modules", "pkg", name))
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() != size {
			t.Fatalf("%s size = %d, want %d", name, info.Size(), size)
		}
	}
}

func TestGenerateFixtureZeroByteFiles(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	cfg := FixtureConfig{
		Tracked:      3,
		Payload:      3,
		TrackedBytes: 0,
		PayloadBytes: 0,
		SparseBytes:  0,
	}
	if err := GenerateFixture(root, cfg); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		tracked := filepath.Join(root, "src", fmt.Sprintf("tracked_%04d.bin", i))
		payload := filepath.Join(root, "node_modules", "pkg", fmt.Sprintf("f%05d.dat", i))
		for _, path := range []string{tracked, payload} {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if info.Size() != 0 {
				t.Fatalf("%s size = %d, want 0", path, info.Size())
			}
		}
	}
	cmd := exec.Command("git", "-C", root, "status", "--porcelain")
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) != 0 {
		t.Fatalf("status = %q err %v", out, err)
	}
}
