package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func nativeList(t *testing.T, dir string) string {
	t.Helper()
	chdir(t, dir)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"list"}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("list code=%d stderr=%q", code, stderr.String())
	}
	return stdout.String()
}

func TestNativeListLinkedParity(t *testing.T) {
	repo := makeRepo(t)
	linked := filepath.Join(t.TempDir(), "linked-wt")
	runGit(t, repo, "worktree", "add", "-q", "-b", "linkedbr", linked)
	want := runGit(t, repo, "worktree", "list")
	if got := nativeList(t, repo); got != want {
		t.Fatalf("from main parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if got := nativeList(t, linked); got != want {
		t.Fatalf("from linked parity\nours:\n%s\nnative:\n%s", got, want)
	}
}

func TestNativeListDetachedFallbackParity(t *testing.T) {
	repo := makeRepo(t)
	linked := filepath.Join(t.TempDir(), "det-wt")
	runGit(t, repo, "worktree", "add", "-q", "--detach", linked)
	want := runGit(t, repo, "worktree", "list")
	got := nativeList(t, repo)
	if got != want {
		t.Fatalf("detached parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if !strings.Contains(got, "(detached HEAD)") {
		t.Fatalf("expected detached marker: %q", got)
	}
}

func TestNativeListLockedFallbackParity(t *testing.T) {
	repo := makeRepo(t)
	linked := filepath.Join(t.TempDir(), "lock-wt")
	runGit(t, repo, "worktree", "add", "-q", "-b", "lockbr", linked)
	runGit(t, repo, "worktree", "lock", "--reason", "test reason", linked)
	want := runGit(t, repo, "worktree", "list")
	got := nativeList(t, repo)
	if got != want {
		t.Fatalf("locked parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if !strings.Contains(got, "locked") {
		t.Fatalf("expected locked marker: %q", got)
	}
}
