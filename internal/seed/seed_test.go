package seed

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "filter.custom.smudge", "cat")
	writeFile(t, filepath.Join(dir, ".gitattributes"), "filtered.bin filter=custom\n")
	writeFile(t,
		filepath.Join(dir, "tracked.txt"), "tracked\n")
	writeFile(t,
		filepath.Join(dir, "dirty.txt"), "committed\n")
	writeFile(t, filepath.Join(dir, "exec.sh"), "#!/bin/sh\necho hi\n")
	writeFile(t, filepath.Join(dir, "a.bin"), "shared-data\n")
	writeFile(t,
		filepath.Join(dir, "filtered.bin"), "filtered-data\n")
	writeFile(t, filepath.Join(dir, "skip.txt"), "skipme\n")
	if err := os.Link(filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("tracked.txt", filepath.Join(dir, "link.txt")); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, "exec.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	writeFile(t, filepath.Join(dir, "dirty.txt"), "dirty-change\n")
	runGit(t, dir, "update-index", "--skip-worktree", "skip.txt")
	return dir
}

func TestAddSeedsQualifiedFiles(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "feature1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != engine.Reflinked && res.Mode != engine.FullCopy {
		t.Fatalf("mode = %v", res.Mode)
	}
	if res.Files != 5 {
		t.Fatalf("files = %d want 4 (.gitattributes, tracked, exec, a.bin, b.bin)", res.Files)
	}
	wantBytes := int64(len("filtered.bin filter=custom\n") + len("tracked\n") + len("#!/bin/sh\necho hi\n") + len("shared-data\n")*2)
	if res.Apparent != wantBytes {
		t.Fatalf("apparent = %d want %d", res.Apparent, wantBytes)
	}
	tracked, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(tracked) != "tracked\n" {
		t.Fatalf("tracked = %q", tracked)
	}
	dirty, err := os.ReadFile(filepath.Join(dst, "dirty.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(dirty) != "committed\n" {
		t.Fatalf("dirty in new wt = %q want committed version", dirty)
	}
	filtered, err := os.ReadFile(filepath.Join(dst, "filtered.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(filtered) != "filtered-data\n" {
		t.Fatalf("filtered = %q", filtered)
	}
	ai, err := os.Stat(filepath.Join(dst, "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(filepath.Join(dst, "b.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if ai.Size() != bi.Size() {
		t.Fatalf("hardlink sizes differ %d %d", ai.Size(), bi.Size())
	}
	if runtime.GOOS != "windows" {
		if !os.SameFile(ai, bi) {
			t.Fatal("hardlink group not preserved in destination")
		}
	}
	if runtime.GOOS != "windows" {
		if _, err := os.Lstat(filepath.Join(dst, "link.txt")); err != nil {
			t.Fatalf("symlink missing in destination: %v", err)
		}
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("destination status not clean: %q", status)
	}
}

func TestAddHookFailureCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-fail")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	if runtime.GOOS == "windows" {
		t.Skip("hook script requires unix")
	}
	writeFile(t, hookPath, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hookPath, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Add(context.Background(), repo, Request{Path: dst, Branch: "doomed"})
	if err == nil {
		t.Fatal("expected hook failure")
	}
	if _, serr := os.Stat(dst); serr == nil {
		t.Fatal("destination directory left behind")
	}
	out := runGit(t, repo, "branch", "--list", "doomed")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch doomed left behind: %q", out)
	}
}

func TestAddFromNestedSubdir(t *testing.T) {
	repo := makeRepo(t)
	deep := filepath.Join(repo, "sub", "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Add(context.Background(), deep, Request{Path: "rel-wt", Branch: "nested1"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 5 {
		t.Fatalf("files = %d want 5 seeded from repo root", res.Files)
	}
	dst := filepath.Join(deep, "rel-wt")
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("tracked = %q", data)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("destination status not clean: %q", status)
	}
}

func TestAddHookFailureWithoutBranchCleansPathBranch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook script requires unix")
	}
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wtpathbr")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	writeFile(t, hookPath, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hookPath, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Add(context.Background(), repo, Request{Path: dst})
	if err == nil {
		t.Fatal("expected hook failure")
	}
	if _, serr := os.Stat(dst); serr == nil {
		t.Fatal("destination directory left behind")
	}
	out := runGit(t, repo, "branch", "--list", "wtpathbr")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("path-named branch left behind: %q", out)
	}
}

func TestCleanupWithCanceledContext(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-cancel")
	runGit(t, repo, "worktree", "add", "--detach", dst, "HEAD")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cleanup(ctx, gitx.New(repo), dst, nil, true)
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("destination left behind after cleanup with canceled context")
	}
}

func TestAddCanceledContextRefuses(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-canceled")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Add(ctx, repo, Request{Path: dst, Branch: "cancelbr"})
	if err == nil {
		t.Fatal("expected cancellation error")
	}
	if _, serr := os.Stat(dst); serr == nil {
		t.Fatal("destination left behind")
	}
	out := runGit(t, repo, "branch", "--list", "cancelbr")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
}

func TestDiffBranchesUnknownBeforeSetDeletesNothing(t *testing.T) {
	before := make(map[string]bool)
	after := []string{"main", "keepme", "alsokeep"}
	got := diffBranches(before, after, false)
	if len(got) != 0 {
		t.Fatalf("unknown before-set must never report branches for deletion, got %v", got)
	}
}

func TestDiffBranchesKnownBeforeSet(t *testing.T) {
	before := map[string]bool{"main": true, "keepme": true}
	after := []string{"main", "keepme", "newbr"}
	got := diffBranches(before, after, true)
	if len(got) != 1 || got[0] != "newbr" {
		t.Fatalf("created = %v want [newbr]", got)
	}
}

func TestAddUnlockFailureIsFatal(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook script requires unix")
	}
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-unlockfail")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	writeFile(t, hookPath, "#!/bin/sh\ngit worktree unlock \"$PWD\"\n")
	if err := os.Chmod(hookPath, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := Add(context.Background(), repo, Request{Path: dst, Branch: "unlockbr"})
	if err == nil {
		t.Fatal("expected unlock failure to be fatal")
	}
	if _, serr := os.Stat(dst); serr == nil {
		t.Fatal("destination directory left behind")
	}
	out := runGit(t, repo, "branch", "--list", "unlockbr")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
}

func TestCleanupPrunesStaleAdminEntry(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-stale")
	runGit(t, repo, "worktree", "add", "--detach", dst, "HEAD")
	if err := os.RemoveAll(dst); err != nil {
		t.Fatal(err)
	}
	cleanup(context.Background(), gitx.New(repo), dst, nil, true)
	entries, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "wt-stale" {
			t.Fatal("stale worktree admin entry left behind")
		}
	}
}

func TestAddFailureReturnsError(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "existing-plain")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dst, "keep.txt")
	if err := os.WriteFile(keep, []byte("keepme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Add(context.Background(), repo, Request{Path: dst})
	if err == nil {
		t.Fatal("seed.Add must return the native worktree-add error, got nil")
	}
	data, serr := os.ReadFile(keep)
	if serr != nil {
		t.Fatal(serr)
	}
	if string(data) != "keepme\n" {
		t.Fatalf("pre-existing directory contents changed: %q", data)
	}
	out := runGit(t, repo, "branch", "--list", "existing-plain")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
}
