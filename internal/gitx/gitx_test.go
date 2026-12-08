package gitx

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestParseVersionOutput(t *testing.T) {
	cases := []struct {
		in   string
		want Version
		seed bool
	}{
		{"git version 2.56.1\n", Version{2, 56, 1}, true},
		{"git version 2.36.0\n", Version{2, 36, 0}, true},
		{"git version 2.35.0\n", Version{2, 35, 0}, false},
		{"git version 2.50.1.windows.1\n", Version{2, 50, 1}, true},
		{"git version 3.0.0\n", Version{3, 0, 0}, true},
	}
	for _, tc := range cases {
		got, err := ParseVersionOutput(tc.in)
		if err != nil {
			t.Fatalf("%q: %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("%q: got %v want %v", tc.in, got, tc.want)
		}
		if SupportsSeed(got) != tc.seed {
			t.Fatalf("%q: SupportsSeed=%v want %v", tc.in, SupportsSeed(got), tc.seed)
		}
	}
	if _, err := ParseVersionOutput("no version here"); err == nil {
		t.Fatal("expected error")
	}
}

func TestParseStatusPorcelainZ(t *testing.T) {
	data := []byte(" M dirty.txt\x00?? new.txt\x00R  renamed.txt\x00dirty.txt\x00A  staged.txt\x00")
	m := parseStatusPorcelainZ(data)
	if m["dirty.txt"] != " M" {
		t.Fatalf("dirty.txt = %q", m["dirty.txt"])
	}
	if _, ok := m["new.txt"]; ok {
		t.Fatal("untracked must be excluded")
	}
	if m["renamed.txt"] != "R " {
		t.Fatalf("renamed.txt = %q", m["renamed.txt"])
	}
	if m["staged.txt"] != "A " {
		t.Fatalf("staged.txt = %q", m["staged.txt"])
	}
}

func TestParseLsFilesModesFlags(t *testing.T) {
	data := []byte("H 100644 abc123 0\tnormal.txt\x00S 100755 def456 0\tskip.txt\x00h 100644 abc123 0\tassume.txt\x00s 100644 abc123 0\tboth.txt\x00")
	modes, m := parseLsFilesModesFlags(data)
	if modes["normal.txt"] != "100644" || modes["skip.txt"] != "100755" {
		t.Fatalf("modes = %q %q", modes["normal.txt"], modes["skip.txt"])
	}
	if m["normal.txt"].SkipWorktree || m["normal.txt"].AssumeUnchanged {
		t.Fatalf("normal = %+v", m["normal.txt"])
	}
	if !m["skip.txt"].SkipWorktree || m["skip.txt"].AssumeUnchanged {
		t.Fatalf("skip = %+v", m["skip.txt"])
	}
	if m["assume.txt"].SkipWorktree || !m["assume.txt"].AssumeUnchanged {
		t.Fatalf("assume = %+v", m["assume.txt"])
	}
	if !m["both.txt"].SkipWorktree || !m["both.txt"].AssumeUnchanged {
		t.Fatalf("both = %+v", m["both.txt"])
	}
}

func TestParseCheckAttrZ(t *testing.T) {
	data := []byte("a.txt\x00filter\x00unspecified\x00a.txt\x00eol\x00lf\x00b.bin\x00filter\x00lfs\x00")
	m := parseCheckAttrZ(data)
	if m["a.txt"]["filter"] != "unspecified" {
		t.Fatalf("a filter = %q", m["a.txt"]["filter"])
	}
	if m["a.txt"]["eol"] != "lf" {
		t.Fatalf("a eol = %q", m["a.txt"]["eol"])
	}
	if m["b.bin"]["filter"] != "lfs" {
		t.Fatalf("b filter = %q", m["b.bin"]["filter"])
	}
}

func TestRepoIntegration(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	r := New(dir)
	ctx := context.Background()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "f.txt")
	runGit(t, dir, "commit", "-q", "-m", "init")
	modes, flags, err := r.LsFilesModesFlags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if modes["f.txt"] != "100644" {
		t.Fatalf("mode = %q", modes["f.txt"])
	}
	if flags["f.txt"].SkipWorktree || flags["f.txt"].AssumeUnchanged {
		t.Fatalf("flags = %+v", flags["f.txt"])
	}
	attrs, err := r.CheckAttrs(ctx, []string{"f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if attrs["f.txt"]["filter"] != "unspecified" {
		t.Fatalf("filter = %q", attrs["f.txt"]["filter"])
	}
	if err := os.WriteFile(filepath.Join(dir, "untracked.txt"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirty, err := r.StatusPorcelainZ(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := dirty["untracked.txt"]; ok {
		t.Fatal("untracked file must not appear in tracked-dirt status")
	}
	active, err := r.SparseCheckoutActive(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active {
		t.Fatal("sparse must be inactive")
	}
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestUpdateIndexRefreshIgnoresExitOneWithoutStderr(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tracked.txt", filepath.Join(dir, "link.txt")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	dst := filepath.Join(t.TempDir(), "wt")
	runGit(t, dir, "worktree", "add", "--no-checkout", "--detach", dst, "HEAD")
	dstRepo := New(dst)
	if err := dstRepo.ReadTree(ctx); err != nil {
		t.Fatal(err)
	}
	if err := dstRepo.UpdateIndexRefresh(ctx); err != nil {
		t.Fatalf("refresh with unquoted symlink must succeed: %v", err)
	}
}

func TestConfigBool(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	repo := New(dir)
	got, err := repo.ConfigBool(ctx, "coworktree.strict")
	if err != nil || got {
		t.Fatalf("absent strict = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.strict", "true")
	got, err = repo.ConfigBool(ctx, "coworktree.strict")
	if err != nil || !got {
		t.Fatalf("true strict = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.strict", "1")
	got, err = repo.ConfigBool(ctx, "coworktree.strict")
	if err != nil || !got {
		t.Fatalf("one strict = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.strict", "false")
	got, err = repo.ConfigBool(ctx, "coworktree.strict")
	if err != nil || got {
		t.Fatalf("false strict = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.strict", "maybe")
	got, err = repo.ConfigBool(ctx, "coworktree.strict")
	if err == nil {
		t.Fatalf("invalid strict = %v want error", got)
	}
}

func TestWorktreeAddDashPath(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	repo := New(dir)
	if err := repo.WorktreeAddNoCheckoutLocked(ctx, "-dashwt", "HEAD", "", false, true, false); err != nil {
		t.Fatalf("dash path add must succeed: %v", err)
	}
	dst := filepath.Join(dir, "-dashwt")
	if _, err := os.Stat(filepath.Join(dst, ".git")); err != nil {
		t.Fatalf("dash worktree missing: %v", err)
	}
	if err := repo.WorktreeUnlock(ctx, dst); err != nil {
		t.Fatal(err)
	}
	if err := repo.WorktreeRemove(ctx, dst); err != nil {
		t.Fatal(err)
	}
}
func TestLsFilesModesFlagsSkipAssume(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	r := New(dir)
	ctx := context.Background()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	for _, name := range []string{"normal.txt", "skip.txt", "assume.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", ".")
	runGit(t, dir, "commit", "-q", "-m", "init")
	runGit(t, dir, "update-index", "--skip-worktree", "skip.txt")
	runGit(t, dir, "update-index", "--assume-unchanged", "assume.txt")
	modes, flags, err := r.LsFilesModesFlags(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"normal.txt", "skip.txt", "assume.txt"} {
		if modes[name] != "100644" {
			t.Fatalf("mode[%s] = %q, want 100644", name, modes[name])
		}
	}
	if flags["normal.txt"].SkipWorktree || flags["normal.txt"].AssumeUnchanged {
		t.Fatalf("normal flags = %+v", flags["normal.txt"])
	}
	if !flags["skip.txt"].SkipWorktree || flags["skip.txt"].AssumeUnchanged {
		t.Fatalf("skip flags = %+v", flags["skip.txt"])
	}
	if flags["assume.txt"].SkipWorktree || !flags["assume.txt"].AssumeUnchanged {
		t.Fatalf("assume flags = %+v", flags["assume.txt"])
	}
}
