package policy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"coworktree/internal/gitx"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	c := exec.Command("git", args...)
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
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
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func TestInspectReportsProbeAndStrict(t *testing.T) {
	repo := makeRepo(t)
	rep, err := Inspect(context.Background(), Request{RepoRoot: repo, Dest: filepath.Dir(repo), Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.GitOK {
		t.Fatalf("git not ok: %+v", rep)
	}
	if rep.GitVersion == "" {
		t.Fatal("empty git version")
	}
	if rep.SourceFS == "" || rep.SourceFS == "unknown" {
		t.Fatalf("source fs = %q", rep.SourceFS)
	}
	if rep.DestFS == "" || rep.DestFS == "unknown" {
		t.Fatalf("dest fs = %q", rep.DestFS)
	}
	if !rep.Strict {
		t.Fatal("strict not reported")
	}
	if len(rep.Warnings) != 0 {
		t.Fatalf("warnings = %v", rep.Warnings)
	}
}

func TestBlockedSkipsGitDir(t *testing.T) {
	root := t.TempDir()
	gitSub := filepath.Join(root, ".git", "sub")
	if err := os.MkdirAll(gitSub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(gitSub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(gitSub, 0o755) })
	if err := os.WriteFile(filepath.Join(root, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, warnings, err := Blocked(root, []string{"f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v want none from .git", warnings)
	}
}

func TestBlockedReadonlyDirWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owner write bit requires unix")
	}
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "f.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })
	_, dirs, warnings, err := Blocked(root, []string{"sub/f.txt"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "not owner-writable") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v", warnings)
	}
	if !dirs["sub"] {
		t.Fatal("readonly ancestor dir must be blocked")
	}
}

func TestBlockedImmutableDarwin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable flags are darwin only")
	}
	root := t.TempDir()
	target := filepath.Join(root, "locked.txt")
	if err := os.WriteFile(target, []byte("locked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("chflags", "uchg", target).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg unsupported: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("chflags", "nouchg", target).Run() })
	files, _, warnings, err := Blocked(root, []string{"locked.txt"})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range warnings {
		if strings.Contains(w, "immutable") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v want immutable", warnings)
	}
	if !files["locked.txt"] {
		t.Fatal("immutable qualified file must be blocked")
	}
}

func TestBlockedIgnoresUnqualifiedImmutable(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable flags are darwin only")
	}
	root := t.TempDir()
	target := filepath.Join(root, "cache.bin.log")
	if err := os.WriteFile(target, []byte("ignored\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("chflags", "uchg", target).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg unsupported: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("chflags", "nouchg", target).Run() })
	files, _, warnings, err := Blocked(root, []string{"tracked.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v want none for unqualified file", warnings)
	}
	if files["cache.bin.log"] {
		t.Fatal("unqualified file must not be blocked")
	}
	files, _, warnings, err = Blocked(root, []string{"cache.bin.log"})
	if err != nil {
		t.Fatal(err)
	}
	if !files["cache.bin.log"] || len(warnings) == 0 {
		t.Fatalf("qualified immutable must block: files=%v warnings=%v", files, warnings)
	}
}

func TestInspectDestFilesystemForMissingPath(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("fsName unsupported on this platform")
	}
	repo := makeRepo(t)
	dest := filepath.Join(t.TempDir(), "nope", "deeper", "wt")
	rep, err := Inspect(context.Background(), Request{RepoRoot: repo, Dest: dest})
	if err != nil {
		t.Fatal(err)
	}
	if rep.DestFS == "" || rep.DestFS == "unknown" {
		t.Fatalf("dest fs for missing path = %q", rep.DestFS)
	}
}

func TestQualifiedDeletedGitattributesFailsClosed(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitattributes"), []byte("*.txt filter=custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	if err := os.Remove(filepath.Join(dir, ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	got, err := Qualified(context.Background(), gitx.New(dir), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Qualified = %v, want [] (index .gitattributes filter=custom must exclude tracked.txt via spawn check-attr)", got)
	}
}

func TestBlockedParallelOrder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	var qualified []string
	for i := 0; i < 70; i++ {
		name := fmt.Sprintf("f%02d.txt", i)
		qualified = append(qualified, name)
		if i != 10 && i != 65 {
			if err := os.WriteFile(filepath.Join(root, name), []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if i == 3 && runtime.GOOS != "windows" {
			if err := os.Symlink("f00.txt", filepath.Join(root, "link.txt")); err != nil {
				t.Fatal(err)
			}
			qualified = append(qualified, "link.txt")
		}
		if i == 5 && runtime.GOOS != "windows" {
			sub := filepath.Join(root, "sub")
			if err := os.MkdirAll(sub, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(sub, "ro.txt"), []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(sub, 0o555); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(sub, 0o755) })
			qualified = append(qualified, "sub/ro.txt")
		}
	}
	files, dirs, warnings, err := Blocked(root, qualified)
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	if runtime.GOOS != "windows" {
		want = append(want, "source directory not owner-writable: sub")
	}
	want = append(want, "cannot inspect source path: f10.txt", "cannot inspect source path: f65.txt")
	if len(warnings) != len(want) {
		t.Fatalf("warnings = %v, want %v", warnings, want)
	}
	for i := range want {
		if warnings[i] != want[i] {
			t.Fatalf("warnings = %v, want %v", warnings, want)
		}
	}
	if len(files) != 0 {
		t.Fatalf("files = %v, want empty", files)
	}
	if runtime.GOOS != "windows" && !dirs["sub"] {
		t.Fatal("readonly subdir must be blocked")
	}
}

func TestQualifiedManyFiles(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	var want []string
	for i := 0; i < 70; i++ {
		name := fmt.Sprintf("f%02d.txt", i)
		want = append(want, name)
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	got, err := Qualified(context.Background(), gitx.New(dir), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("Qualified len = %d (%v), want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("Qualified[%d] = %q, want %q (all: %v)", i, got[i], want[i], got)
		}
	}
}
