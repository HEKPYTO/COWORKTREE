package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunCompletionShells(t *testing.T) {
	cases := []struct {
		shell string
		want  string
	}{
		{"bash", "complete -F _git_coworktree git-coworktree"},
		{"zsh", "#compdef git-coworktree"},
		{"fish", "complete -c git-coworktree"},
	}
	for _, tc := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), []string{"completion", tc.shell}, strings.NewReader(""), &stdout, &stderr)
		if code != 0 {
			t.Fatalf("completion %s exit=%d stderr=%q", tc.shell, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), tc.want) {
			t.Fatalf("completion %s missing %q: %q", tc.shell, tc.want, stdout.String())
		}
		if !strings.Contains(stdout.String(), "claude-worktree-create") {
			t.Fatalf("completion %s missing subcommand: %q", tc.shell, stdout.String())
		}
		for i, line := range strings.Split(stdout.String(), "\n") {
			if !strings.HasPrefix(line, "#") {
				continue
			}
			if tc.shell == "zsh" && i == 0 && line == "#compdef git-coworktree" {
				continue
			}
			t.Fatalf("completion %s has comment line: %q", tc.shell, line)
		}
	}
}

func TestRunCompletionInvalid(t *testing.T) {
	for _, args := range [][]string{
		{"completion"},
		{"completion", "bash", "extra"},
		{"completion", "powershell"},
	} {
		var stdout, stderr bytes.Buffer
		code := Run(context.Background(), args, strings.NewReader(""), &stdout, &stderr)
		if code != 2 {
			t.Fatalf("args %v exit=%d want 2 stdout=%q", args, code, stdout.String())
		}
		if !strings.Contains(stderr.String(), "usage: git coworktree completion") {
			t.Fatalf("args %v stderr=%q", args, stderr.String())
		}
	}
}

func TestCompletionDoesNotPassthrough(t *testing.T) {
	if NeedsPassthrough(context.Background(), []string{"completion", "bash"}) {
		t.Fatal("completion must not pass through to native git worktree")
	}
	if !NeedsPassthrough(context.Background(), []string{"list"}) {
		t.Fatal("plain list must still pass through")
	}
}

func TestZshCompletionUsesDispatchName(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"completion", "zsh"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("completion zsh exit=%d stderr=%q", code, stderr.String())
	}
	for _, want := range []string{"_git-coworktree() {", "_git-coworktree \"$@\""} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("zsh completion missing %q: %q", want, stdout.String())
		}
	}
	if strings.Contains(stdout.String(), "_git_coworktree") {
		t.Fatalf("zsh completion must use dispatch name _git-coworktree: %q", stdout.String())
	}
}

func TestFishGitRulesGatedByCoworktreeTokens(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"completion", "fish"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("completion fish exit=%d stderr=%q", code, stderr.String())
	}
	for _, line := range strings.Split(stdout.String(), "\n") {
		if strings.HasPrefix(line, "complete -c git ") || strings.HasPrefix(line, "complete -c git\t") {
			if !strings.Contains(line, "__git_coworktree_tokens; and") {
				t.Fatalf("fish git rule not gated by coworktree tokens: %q", line)
			}
		}
	}
}
