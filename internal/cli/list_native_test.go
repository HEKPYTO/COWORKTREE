package cli

import (
	"bytes"
	"context"
	"os"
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

func TestNativeListMultipleLinkedOrderParity(t *testing.T) {
	repo := makeRepo(t)
	base := t.TempDir()
	for _, name := range []string{"zzz-wt", "aaa-wt", "mmm-wt"} {
		runGit(t, repo, "worktree", "add", "-q", "-b", "br-"+name, filepath.Join(base, name))
	}
	want := runGit(t, repo, "worktree", "list")
	if got := nativeList(t, repo); got != want {
		t.Fatalf("multi parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if got := nativeList(t, filepath.Join(base, "mmm-wt")); got != want {
		t.Fatalf("multi from linked parity\nours:\n%s\nnative:\n%s", got, want)
	}
}

func TestNativeListCoreAbbrevParity(t *testing.T) {
	repo := makeRepo(t)
	runGit(t, repo, "config", "core.abbrev", "12")
	want := runGit(t, repo, "worktree", "list")
	fields := strings.Fields(strings.SplitN(want, "\n", 2)[0])
	if len(fields) > 1 && len(fields[1]) != 12 {
		t.Fatalf("expected 12-char abbrev in native output: %q", want)
	}
	if got := nativeList(t, repo); got != want {
		t.Fatalf("abbrev parity\nours:\n%s\nnative:\n%s", got, want)
	}
}

func TestNativeListSpacesSlashSymlinkParity(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "repo with spaces")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init", "-q", "-b", "main")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "f.txt")
	runGit(t, repo, "commit", "-q", "-m", "init")
	linked := filepath.Join(t.TempDir(), "wt slash")
	runGit(t, repo, "worktree", "add", "-q", "-b", "feat/slash-branch", linked)
	want := runGit(t, repo, "worktree", "list")
	if got := nativeList(t, repo); got != want {
		t.Fatalf("spaces slash parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if got := nativeList(t, linked); got != want {
		t.Fatalf("spaces slash linked parity\nours:\n%s\nnative:\n%s", got, want)
	}
	link := filepath.Join(t.TempDir(), "repo-link")
	if err := os.Symlink(repo, link); err == nil {
		if got := nativeList(t, link); got != want {
			t.Fatalf("symlink parity\nours:\n%s\nnative:\n%s", got, want)
		}
	}
}

func TestNativeListPathOrderParity(t *testing.T) {
	repo := makeRepo(t)
	base := t.TempDir()
	steps := []struct{ dir, branch string }{
		{"wt-zeta", "zeta"},
		{"wt-alpha", "alpha"},
		{"wt middle", "middle"},
	}
	for _, s := range steps {
		runGit(t, repo, "worktree", "add", "-q", "-b", s.branch, filepath.Join(base, s.dir))
	}
	want := runGit(t, repo, "worktree", "list")
	if got := nativeList(t, repo); got != want {
		t.Fatalf("path order parity\nours:\n%s\nnative:\n%s", got, want)
	}
	if got := nativeList(t, filepath.Join(base, "wt middle")); got != want {
		t.Fatalf("path order from linked parity\nours:\n%s\nnative:\n%s", got, want)
	}
}
