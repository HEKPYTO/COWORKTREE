package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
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
func buildBinLdflags(t *testing.T, ldflags string) string {
	t.Helper()
	binName := "git-coworktree"
	if runtime.GOOS == "windows" {
		binName += ".exe"
	}
	bin := filepath.Join(t.TempDir(), binName)
	args := []string{"build", "-o", bin}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	args = append(args, ".")
	build := exec.Command("go", args...)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}
func TestVersionSourceBuild(t *testing.T) {
	bin := buildBin(t)
	out := run(t, ".", bin, "version")
	if got := strings.TrimSpace(out); got != "git-coworktree dev (dev)" {
		t.Fatalf("version output = %q, want %q", got, "git-coworktree dev (dev)")
	}
}
func TestVersionInjectedOutput(t *testing.T) {
	bin := buildBinLdflags(t, "-X main.version=0.1.0 -X main.commit=abc1234")
	out := run(t, ".", bin, "version")
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) != 3 {
		t.Fatalf("version output = %q, want 3 fields", out)
	}
	if fields[0] != "git-coworktree" || fields[1] != "0.1.0" || strings.Trim(fields[2], "()") != "abc1234" {
		t.Fatalf("version output = %q, want git-coworktree 0.1.0 (abc1234)", out)
	}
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
	run(t, repo, "git", "config", "core.autocrlf", "false")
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
	resolvedRepo := repo
	if r, err := filepath.EvalSymlinks(repo); err == nil {
		resolvedRepo = r
	}
	if !strings.Contains(filepath.ToSlash(ours), filepath.ToSlash(resolvedRepo)) && !strings.Contains(ours, filepath.Base(resolvedRepo)) {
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
func TestSignalDuringHookCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix signals")
	}
	bin := buildBin(t)
	repo := makeRepo(t)
	ready := filepath.Join(t.TempDir(), "hook-ready")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	script := "#!/bin/sh\n: > \"$COWORKTREE_READY\"\nexec sleep 30 >/dev/null 2>/dev/null\n"
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "wt-sig")
	cmd := exec.Command(bin, "add", "-b", "sigbr", dst)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "COWORKTREE_READY="+ready)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("hook never started, output: %s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	var exited atomic.Bool
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		exited.Store(true)
	}()
	exitDeadline := time.Now().Add(15 * time.Second)
	for !exited.Load() {
		if time.Now().After(exitDeadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("process did not exit after signal, output: %s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if waitErr == nil {
		t.Fatalf("expected nonzero exit after signal, output: %s", out.String())
	}
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination remains after signal: %v", err)
	}
	if brOut := run(t, repo, "git", "branch", "--list", "sigbr"); strings.TrimSpace(brOut) != "" {
		t.Fatalf("branch remains after signal: %q", brOut)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(dst) {
			t.Fatalf("stale admin entry remains: %s", e.Name())
		}
	}
}
func TestCompletionSmokeViaBinary(t *testing.T) {
	bin := buildBin(t)
	cases := []struct {
		shell string
		want  string
	}{
		{"bash", "complete -F _git_coworktree git-coworktree"},
		{"zsh", "#compdef git-coworktree"},
		{"fish", "complete -c git-coworktree"},
	}
	for _, tc := range cases {
		out := run(t, t.TempDir(), bin, "completion", tc.shell)
		if !strings.Contains(out, tc.want) {
			t.Fatalf("completion %s missing %q: %q", tc.shell, tc.want, out)
		}
		if _, err := exec.LookPath(tc.shell); err != nil {
			continue
		}
		script := filepath.Join(t.TempDir(), "completion-"+tc.shell)
		if err := os.WriteFile(script, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = run(t, t.TempDir(), tc.shell, "-n", script)
	}
}
func TestSigkillDuringHookRetrySucceeds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix signals")
	}
	bin := buildBin(t)
	repo := makeRepo(t)
	ready := filepath.Join(t.TempDir(), "hook-ready")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	script := "#!/bin/sh\n: > \"$COWORKTREE_READY\"\nexec sleep 30 >/dev/null 2>/dev/null\n"
	if err := os.WriteFile(hookPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "wt-kill")
	cmd := exec.Command(bin, "add", "-b", "killbr", dst)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "COWORKTREE_READY="+ready)
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("hook never started, output: %s", out.String())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatalf("expected killed process, output: %s", out.String())
	}
	_ = exec.Command("git", "-C", repo, "worktree", "unlock", dst).Run()
	_ = exec.Command("git", "-C", repo, "worktree", "remove", "--force", dst).Run()
	_ = exec.Command("git", "-C", repo, "branch", "-D", "killbr").Run()
	_ = exec.Command("git", "-C", repo, "worktree", "prune").Run()
	if err := os.Remove(hookPath); err != nil {
		t.Fatal(err)
	}
	retry := run(t, repo, bin, "add", "-b", "killretry", dst)
	if !strings.Contains(retry, "files=1") {
		t.Fatalf("retry report = %q", retry)
	}
	status := run(t, dst, "git", "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("retry status not clean: %q", status)
	}
}
func TestCompletionBehavioralBashAndZsh(t *testing.T) {
	bin := buildBin(t)
	if _, err := exec.LookPath("bash"); err == nil {
		out := run(t, t.TempDir(), bin, "completion", "bash")
		script := filepath.Join(t.TempDir(), "completion.bash")
		if err := os.WriteFile(script, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		cases := []struct {
			words string
			cword int
			want  string
		}{
			{"git-coworktree ''", 1, "add"},
			{"git-coworktree add --st", 2, "--strict"},
			{"git coworktree ''", 2, "doctor"},
			{"git coworktree add --no", 3, "--no-fast-index"},
			{"git-coworktree completion ba", 2, "bash"},
		}
		for _, tc := range cases {
			code := "source '" + script + "'; COMP_WORDS=(" + tc.words + "); COMP_CWORD=" + strconv.Itoa(tc.cword) + `; _git_coworktree; printf '%s\n' "${COMPREPLY[@]}"`
			got := run(t, t.TempDir(), "bash", "-c", code)
			if !strings.Contains(got, tc.want) {
				t.Fatalf("bash words=%s cword=%d missing %q, got %q", tc.words, tc.cword, tc.want, got)
			}
		}
	}
	if _, err := exec.LookPath("zsh"); err == nil {
		out := run(t, t.TempDir(), bin, "completion", "zsh")
		script := filepath.Join(t.TempDir(), "completion.zsh")
		if err := os.WriteFile(script, []byte(out), 0o644); err != nil {
			t.Fatal(err)
		}
		harness := "_describe() { print -l -- \"describe:$*\"; }\n_arguments() { print -l -- \"arguments:$*\"; }\n_values() { print -l -- \"values:$*\"; }\nsource '" + script + "'\nwords=(git-coworktree add --st); CURRENT=3; _git-coworktree\nwords=(git coworktree ''); CURRENT=3; _git-coworktree\n"
		got := run(t, t.TempDir(), "zsh", "-c", harness)
		if !strings.Contains(got, "arguments:") || !strings.Contains(got, "--strict") {
			t.Fatalf("zsh direct add missing arguments, got %q", got)
		}
		if !strings.Contains(got, "describe:") {
			t.Fatalf("zsh dispatch subcommand missing describe, got %q", got)
		}
	}
	fishOut := run(t, t.TempDir(), bin, "completion", "fish")
	if !strings.Contains(fishOut, "function __git_coworktree_tokens") {
		t.Fatalf("fish missing token helper: %q", fishOut)
	}
	dispatch := 0
	for _, line := range strings.Split(fishOut, "\n") {
		if !strings.HasPrefix(line, "complete -c git -n ") {
			continue
		}
		dispatch++
		if !strings.Contains(line, "\"__git_coworktree_tokens; and ") {
			t.Fatalf("fish dispatch condition not token-scoped: %q", line)
		}
		if strings.Contains(line, "__fish_seen_subcommand_from coworktree") {
			t.Fatalf("fish dispatch condition still unscoped: %q", line)
		}
	}
	if dispatch == 0 {
		t.Fatal("fish missing git dispatch registrations")
	}
}
