package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v\n%s", name, strings.Join(args, " "), err, out)
	}
	return string(out)
}

func buildBin(t *testing.T) string {
	t.Helper()
	binName := "git-coworktree"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	bin := filepath.Join(t.TempDir(), binName)
	build := exec.Command("go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func makeRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "config", "user.email", "test@example.invalid")
	run(t, repo, "git", "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, repo, "git", "add", "f.txt")
	run(t, repo, "git", "commit", "-q", "-m", "init")
	return repo
}

func TestPassthroughListMatchesNative(t *testing.T) {
	bin := buildBin(t)
	repo := makeRepo(t)
	ours := run(t, repo, bin, "list")
	native := run(t, repo, "git", "worktree", "list")
	if ours != native {
		t.Fatalf("passthrough mismatch\nours:\n%s\nnative:\n%s", ours, native)
	}
	if !strings.Contains(ours, repo) {
		t.Fatalf("output missing repo path:\n%s", ours)
	}
}

func TestPassthroughPreservesExitCode(t *testing.T) {
	bin := buildBin(t)
	repo := makeRepo(t)
	cmd := exec.Command(bin, "list", "--bogus-flag-xyz")
	cmd.Dir = repo
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected nonzero exit, output:\n%s", out)
	}
}

func TestAddViaBinary(t *testing.T) {
	bin := buildBin(t)
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	out := run(t, repo, bin, "add", "-b", "via-bin", dst)
	if strings.Count(out, "\n") != 1 {
		t.Fatalf("report must be one line: %q", out)
	}
	if !strings.Contains(out, "files=1") {
		t.Fatalf("report = %q", out)
	}
	if !strings.HasPrefix(out, "(reflinked)") && !strings.HasPrefix(out, "(full copy)") {
		t.Fatalf("report prefix = %q", out)
	}
	status := run(t, dst, "git", "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}
