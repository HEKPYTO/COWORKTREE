package hook

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func makeHookRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("payload.txt\n.claude/worktrees/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".worktreeinclude"), []byte("payload.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "a.txt", ".gitignore", ".worktreeinclude")
	runGit(t, repo, "commit", "-q", "-m", "init")
	if err := os.WriteFile(filepath.Join(repo, "payload.txt"), []byte("secret\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo
}

func resolvedPath(t *testing.T, path string) string {
	t.Helper()
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}
func hookInput(t *testing.T, fields map[string]string) string {
	t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestHookCreatesWorktreeWithPayload(t *testing.T) {
	repo := makeHookRepo(t)
	input := hookInput(t, map[string]string{"session_id": "s1", "transcript_path": "/tmp/t.jsonl", "cwd": repo, "hook_event_name": "WorktreeCreate", "name": "feature-auth"})
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	out := stdout.String()
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	last := lines[len(lines)-1]
	want := resolvedPath(t, filepath.Join(repo, ".claude", "worktrees", "feature-auth"))
	if resolvedPath(t, last) != want {
		t.Fatalf("last line = %q want %q stdout=%q", last, want, out)
	}
	if _, err := os.Stat(filepath.Join(want, "a.txt")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(want, "payload.txt"))
	if err != nil {
		t.Fatalf("payload missing: %v", err)
	}
	if string(data) != "secret\n" {
		t.Fatalf("payload = %q", data)
	}
	status := runGit(t, want, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("dst status not clean: %q", status)
	}
	branch := strings.TrimSpace(runGit(t, want, "rev-parse", "--abbrev-ref", "HEAD"))
	if branch != "worktree-feature-auth" {
		t.Fatalf("branch = %q", branch)
	}
}

func TestHookRejectsBadInput(t *testing.T) {
	repo := makeHookRepo(t)
	cases := []string{
		`not json`,
		hookInput(t, map[string]string{"hook_event_name": "WorktreeCreate", "cwd": repo}),
		hookInput(t, map[string]string{"hook_event_name": "WorktreeCreate", "cwd": repo, "name": "../evil"}),
		hookInput(t, map[string]string{"hook_event_name": "SomethingElse", "cwd": repo, "name": "x1"}),
	}
	for _, input := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), strings.NewReader(input), &stdout, &stderr)
		if code == 0 {
			t.Fatalf("input %q must fail", input)
		}
		if stdout.String() != "" {
			t.Fatalf("input %q stdout = %q want empty", input, stdout.String())
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ".claude")); !os.IsNotExist(err) {
		t.Fatalf(".claude must not exist, stat err = %v", err)
	}
}

func TestHookFailureLeavesNoPartialTree(t *testing.T) {
	repo := makeHookRepo(t)
	runGit(t, repo, "branch", "worktree-dup", "HEAD")
	input := hookInput(t, map[string]string{"hook_event_name": "WorktreeCreate", "cwd": repo, "name": "dup"})
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), strings.NewReader(input), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("existing branch must fail, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	dst := filepath.Join(repo, ".claude", "worktrees", "dup")
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatalf("partial dst remains, stat err = %v", err)
	}
}

func TestHookNestedFromInnerWorktreeStaysAtMainRoot(t *testing.T) {
	repo := makeHookRepo(t)
	root := resolvedPath(t, repo)
	runHook := func(cwd, name string) string {
		input := hookInput(t, map[string]string{"hook_event_name": "WorktreeCreate", "cwd": cwd, "name": name})
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), strings.NewReader(input), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("hook %s from %s code=%d stdout=%q stderr=%q", name, cwd, code, stdout.String(), stderr.String())
		}
		lines := strings.Split(strings.TrimRight(stdout.String(), "\n"), "\n")
		return lines[len(lines)-1]
	}
	outer := runHook(repo, "outer1")
	outerWant := filepath.Join(root, ".claude", "worktrees", "outer1")
	if resolvedPath(t, outer) != outerWant {
		t.Fatalf("outer = %q want %q", outer, outerWant)
	}
	inner := runHook(outer, "inner1")
	innerWant := filepath.Join(root, ".claude", "worktrees", "inner1")
	if resolvedPath(t, inner) != innerWant {
		t.Fatalf("inner = %q want %q", inner, innerWant)
	}
	if err := os.WriteFile(filepath.Join(innerWant, "wip.txt"), []byte("wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "worktree", "remove", "--force", outerWant)
	data, err := os.ReadFile(filepath.Join(innerWant, "wip.txt"))
	if err != nil {
		t.Fatalf("wip.txt lost after outer removal: %v", err)
	}
	if string(data) != "wip\n" {
		t.Fatalf("wip.txt = %q", data)
	}
}
