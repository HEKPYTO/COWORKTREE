package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseAddValid(t *testing.T) {
	req, ok := parseAdd([]string{"-b", "feat", "--detach", "-f", "wt-path", "abc123"})
	if !ok {
		t.Fatal("expected ok")
	}
	if req.Branch != "feat" || !req.Detach || !req.Force || req.Path != "wt-path" || req.Commit != "abc123" {
		t.Fatalf("req = %+v", req)
	}
	req, ok = parseAdd([]string{"-B", "feat", "wt-path"})
	if !ok || !req.BranchForce || req.Branch != "feat" {
		t.Fatalf("force branch req = %+v ok=%v", req, ok)
	}
	req, ok = parseAdd([]string{"--", "-dash-path"})
	if !ok || req.Path != "-dash-path" {
		t.Fatalf("dash path req = %+v ok=%v",
			req, ok)
	}
	req, ok = parseAdd(
		[]string{"--force", "wt-path"})
	if !ok || !req.Force {
		t.Fatalf("force req = %+v ok=%v", req, ok)
	}
	req, ok = parseAdd([]string{"--strict", "wt-path"})
	if !ok || !req.Strict {
		t.Fatalf("strict req = %+v ok=%v", req, ok)
	}
	req, ok = parseAdd([]string{"--no-fast-index", "wt-path"})
	if !ok || req.FastIndex == nil || *req.FastIndex {
		t.Fatalf("no-fast-index req = %+v ok=%v", req, ok)
	}
}

func TestParseAddPassthroughCases(t *testing.T) {
	cases := [][]string{
		{"--lock", "wt-path"},
		{"--no-checkout", "wt-path"},
		{"--orphan", "br", "wt-path"},
		{"--det", "wt-path"},
		{"-fb", "wt-path"},
		{"--detach=true", "wt-path"},
		{"-b"},
		{"-b", "-x", "wt-path"},
		{"wt-path", "commit", "extra"},
		{},
		{"--unknown-flag", "wt-path"},
	}
	for _, tc := range cases {
		if _, ok := parseAdd(tc); ok {
			t.Fatalf("args %v must not parse as supported", tc)
		}
	}
}

func TestPassthroughDecisionMatrix(t *testing.T) {
	add := []string{"add", "wt-path"}
	if passthroughDecision(add, false, true, false) {
		t.Fatal("supported add must not pass through")
	}
	if !passthroughDecision(add, true, true, false) {
		t.Fatal("GIT_INDEX_FILE must pass through")
	}
	if !passthroughDecision(add, false, false, false) {
		t.Fatal("old git must pass through")
	}
	if !passthroughDecision(add, false, true, true) {
		t.Fatal("sparse must pass through")
	}
	if !passthroughDecision([]string{"list"}, false, true, false) {
		t.Fatal("list must pass through")
	}
	if !passthroughDecision([]string{"add", "--lock", "wt-path"}, false, true, false) {
		t.Fatal("--lock must pass through")
	}
	if !passthroughDecision(nil, false, true, false) {
		t.Fatal("no args must pass through")
	}
}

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

func makeRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "f.txt")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestRunAddReportFormat(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"add", "-b", "br1", dst}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	line := stdout.String()
	if strings.Count(line, "\n") != 1 {
		t.Fatalf("report must be one line: %q", line)
	}
	if !strings.HasPrefix(line, "(reflinked)") && !strings.HasPrefix(line, "(full copy)") {
		t.Fatalf("report prefix = %q", line)
	}
	if !strings.Contains(line, "files=1") || !strings.Contains(line, "payload_files=0") || !strings.Contains(line, "apparent=6B") || !strings.Contains(line, "payload_apparent=0B") || !strings.Contains(line, "disk=") {
		t.Fatalf("report = %q", line)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}

func TestRunListParityAndExitCode(t *testing.T) {
	repo := makeRepo(t)
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"list"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("list code = %d", code)
	}
	native := runGit(t, repo, "worktree", "list")
	if stdout.String() != native {
		t.Fatalf("list parity\nours:\n%s\nnative:\n%s", stdout.String(), native)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"list", "--bogus-flag-xyz"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatal("bogus flag must preserve nonzero exit")
	}
}

func TestRunAddFromNestedSubdir(t *testing.T) {
	repo := makeRepo(t)
	deep := filepath.Join(repo, "sub", "deep")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	chdir(t, deep)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"add", "-b", "nestedcli", "../wt2"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	dst := filepath.Join(repo, "sub", "wt2")
	data, err := os.ReadFile(filepath.Join(dst, "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("f.txt = %q", data)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}

func TestRunAddFailureExitsNonzero(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "existing-plain-cli")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dst, "keep.txt"), []byte("keepme\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"add", dst}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("failed add must exit nonzero, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "(refused)") {
		t.Fatalf("stdout = %q want (refused) line", stdout.String())
	}
}

func TestRunDoctor(t *testing.T) {
	repo := makeRepo(t)
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("doctor code = %d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	out := stdout.String()
	wantSource := repo
	if resolved, err := filepath.EvalSymlinks(repo); err == nil {
		wantSource = resolved
	}
	if !strings.Contains(out, "git version:") || !strings.Contains(out, "strict: false") || !strings.Contains(out, wantSource) {
		t.Fatalf("doctor output = %q", out)
	}
	if !strings.Contains(out, "reflinked") && !strings.Contains(out, "full copy") {
		t.Fatalf("doctor output missing probe result: %q", out)
	}
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"doctor", repo}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("doctor path code = %d stderr=%q", code, stderr.String())
	}
	outside := t.TempDir()
	chdir(t, outside)
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("doctor outside repo must fail, stdout=%q", stdout.String())
	}
}

func TestRunDoctorInvalidStrictConfig(t *testing.T) {
	repo := makeRepo(t)
	runGit(t, repo, "config", "coworktree.strict", "maybe")
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code == 0 {
		t.Fatalf("doctor with invalid strict must fail, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stderr.String()+stdout.String(), "coworktree.strict") {
		t.Fatalf("doctor must surface strict config error, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunDoctorWarnsImmutableTrackedFile(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable flags are darwin only")
	}
	repo := makeRepo(t)
	target := filepath.Join(repo, "f.txt")
	if out, err := exec.Command("chflags", "uchg", target).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg unsupported: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("chflags", "nouchg", target).Run() })
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"doctor"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("doctor must preview warning without refusing, code=%d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "immutable") || !strings.Contains(stdout.String(), "f.txt") {
		t.Fatalf("doctor output missing immutable warning: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}

func TestRunAddWithPayloadReport(t *testing.T) {
	repo := makeRepo(t)
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte("payload/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".worktreeinclude"), []byte("payload/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", ".gitignore", ".worktreeinclude")
	runGit(t, repo, "commit", "-q", "-m", "payload config")
	if err := os.MkdirAll(filepath.Join(repo, "payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "payload", "env.txt"), []byte("envdata\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "wt")
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"add", "-b", "clipayload", dst}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	line := stdout.String()
	if !strings.Contains(line, "payload_files=1") || !strings.Contains(line, "payload_apparent=8B") {
		t.Fatalf("report = %q", line)
	}
	data, err := os.ReadFile(filepath.Join(dst, "payload", "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "envdata\n" {
		t.Fatalf("payload = %q", data)
	}
}

func TestRunAddDashPath(t *testing.T) {
	repo := makeRepo(t)
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"add", "--detach", "--", "-dashwt"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code = %d stderr=%q stdout=%q", code, stderr.String(), stdout.String())
	}
	dst := filepath.Join(repo, "-dashwt")
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dst, "f.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello\n" {
		t.Fatalf("f.txt = %q", data)
	}
}

func TestRunLifecycleAndHookDispatch(t *testing.T) {
	repo := makeRepo(t)
	chdir(t, repo)
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), []string{"list", "--sizes"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("list --sizes code=%d stderr=%q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "path\tbranch.head\tapparent_bytes\tdisk_bytes\n") {
		t.Fatalf("sizes output = %q", stdout.String())
	}
	resolvedRepo := repo
	if r, err := filepath.EvalSymlinks(repo); err == nil {
		resolvedRepo = r
	}
	if !strings.Contains(filepath.ToSlash(stdout.String()), filepath.ToSlash(resolvedRepo)) {
		t.Fatalf("sizes missing repo: %q", stdout.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"prune", "--merged"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 || stdout.String() != "" {
		t.Fatalf("prune without dry-run code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"prune", "--dry-run", "--merged"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("prune dry-run code=%d stderr=%q", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "path\tverdict\treason\tapparent_bytes\tdisk_bytes\n") {
		t.Fatalf("prune output = %q", stdout.String())
	}
	inputData, err := json.Marshal(map[string]string{"hook_event_name": "WorktreeCreate", "cwd": repo, "name": "clihk"})
	if err != nil {
		t.Fatal(err)
	}
	input := string(inputData)
	stdout.Reset()
	stderr.Reset()
	code = Run(context.Background(), []string{"claude-worktree-create"}, strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("hook dispatch code=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	want := filepath.Join(resolvedRepo, ".claude", "worktrees", "clihk")
	got := strings.TrimSpace(stdout.String())
	if r, err := filepath.EvalSymlinks(got); err == nil {
		got = r
	}
	if got != want {
		t.Fatalf("hook path = %q want %q", got, want)
	}
	status := runGit(t, want, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("hook tree status not clean: %q", status)
	}
}
