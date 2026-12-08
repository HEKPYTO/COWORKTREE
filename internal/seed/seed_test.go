package seed

import (
	"bytes"
	"context"
	"errors"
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
	runGit(t, dir, "config", "core.autocrlf", "false")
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

func TestAddWithoutBranchCreatesPathBranch(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "plainwt")
	if _, err := Add(context.Background(), repo, Request{Path: dst}); err != nil {
		t.Fatal(err)
	}
	head := strings.TrimSpace(runGit(t, dst, "symbolic-ref", "--short", "HEAD"))
	if head != "plainwt" {
		t.Fatalf("HEAD branch = %q want path branch plainwt", head)
	}
}

func TestAddDetachWithoutBranchStaysDetached(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "detachwt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Detach: true}); err != nil {
		t.Fatal(err)
	}
	c := exec.Command("git", "-C", dst, "symbolic-ref", "--short", "HEAD")
	if out, err := c.CombinedOutput(); err == nil {
		t.Fatalf("detached HEAD must not resolve to a branch, got %q", out)
	}
	out := runGit(t, repo, "branch", "--list", "detachwt")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("--detach created path branch: %q", out)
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

func makePayloadRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "core.autocrlf", "false")
	writeFile(t, filepath.Join(dir, ".gitignore"), "*.log\npayload/\n")
	writeFile(t, filepath.Join(dir, ".worktreeinclude"), "payload/\nfoo/new.log\n")
	writeFile(t, filepath.Join(dir, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(dir, "foo", "keep.txt"), "keep\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	writeFile(t, filepath.Join(dir, "payload", "env.txt"), "env\n")
	writeFile(t, filepath.Join(dir, "foo", "new.log"), "newlog\n")
	return dir
}

func TestAddPlacesPayload(t *testing.T) {
	repo := makePayloadRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "payloadbr", Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if res.PayloadFiles != 2 {
		t.Fatalf("payload files = %d want 2 log=%q", res.PayloadFiles, log.String())
	}
	if res.PayloadApparent != int64(len("env\n")+len("newlog\n")) {
		t.Fatalf("payload apparent = %d", res.PayloadApparent)
	}
	for path, want := range map[string]string{
		filepath.Join(dst, "payload", "env.txt"): "env\n",
		filepath.Join(dst, "foo", "new.log"):     "newlog\n",
		filepath.Join(dst, "foo", "keep.txt"):    "keep\n",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("%s = %q want %q", path, data, want)
		}
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}

func TestAddTrackedSymlinkKeepsLogClean(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tracked symlink requires unix")
	}
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "symlinkbr", Log: &log}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "refresh") {
		t.Fatalf("log must stay clean for tracked symlink: %q", log.String())
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}

func failProbe(t *testing.T) {
	t.Helper()
	original := probeDestination
	probeDestination = func(eng engine.Engine, dst string) error {
		return errors.New("injected probe failure")
	}
	t.Cleanup(func() { probeDestination = original })
}

func TestAddStrictProbeFailureRefuses(t *testing.T) {
	repo := makePayloadRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	failProbe(t)
	var log bytes.Buffer
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "strictbr", Strict: true, Log: &log}); err == nil {
		t.Fatal("strict probe failure must refuse")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("strict refusal left destination behind")
	}
	out := runGit(t, repo, "branch", "--list", "strictbr")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
}

func TestAddStrictConfigProbeFailureRefuses(t *testing.T) {
	repo := makePayloadRepo(t)
	runGit(t, repo, "config", "coworktree.strict", "true")
	dst := filepath.Join(t.TempDir(), "wt")
	failProbe(t)
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "strictcfg"}); err == nil {
		t.Fatal("config strict probe failure must refuse")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("strict refusal left destination behind")
	}
}

func TestAddStrictImmutableDarwinRefuses(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable flags are darwin only")
	}
	repo := makePayloadRepo(t)
	target := filepath.Join(repo, "foo", "keep.txt")
	if out, err := exec.Command("chflags", "uchg", target).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg unsupported: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("chflags", "nouchg", target).Run() })
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "immbr", Strict: true}); err == nil {
		t.Fatal("strict immutable source must refuse")
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("strict refusal left destination behind")
	}
	var log bytes.Buffer
	dstWarn := filepath.Join(t.TempDir(), "wt-warn")
	if _, err := Add(context.Background(), repo, Request{Path: dstWarn, Branch: "immwarn", Log: &log}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "immutable") {
		t.Fatalf("log missing immutable warning: %q", log.String())
	}
	data, err := os.ReadFile(filepath.Join(dstWarn, "foo", "keep.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep\n" {
		t.Fatalf("keep = %q", data)
	}
}

func TestAddReadonlyDirNonStrictStillCreates(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owner write bit requires unix")
	}
	repo := makePayloadRepo(t)
	rodir := filepath.Join(repo, "rodir")
	writeFile(t, filepath.Join(rodir, "ro.txt"), "rodata\n")
	runGit(t, repo, "add", "rodir/ro.txt")
	runGit(t, repo, "commit", "-q", "-m", "add rodir")
	if err := os.Chmod(rodir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(rodir, 0o755) })
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "robr", Log: &log}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(log.String(), "not owner-writable") {
		t.Fatalf("log missing readonly warning: %q", log.String())
	}
	data, err := os.ReadFile(filepath.Join(dst, "rodir", "ro.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "rodata\n" {
		t.Fatalf("ro = %q", data)
	}
}

func TestAddDoesNotWriteThroughDestinationSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tracked symlink requires unix")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	writeFile(t, filepath.Join(repo, ".gitignore"), "*.log\n")
	writeFile(t, filepath.Join(repo, ".worktreeinclude"), "data/\n")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "tracked\n")
	if err := os.Symlink(outside, filepath.Join(repo, "data")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "init")
	if err := os.Remove(filepath.Join(repo, "data")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "data", "note.log"), "escaped\n")
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "escbr", Log: &log})
	if err != nil {
		t.Fatalf("non-strict add: %v log=%q", err, log.String())
	}
	if res.PayloadFiles != 0 {
		t.Fatalf("payload files = %d want 0 log=%q", res.PayloadFiles, log.String())
	}
	if _, err := os.Lstat(filepath.Join(outside, "note.log")); err == nil {
		t.Fatal("payload escaped through destination symlink")
	}
	info, err := os.Lstat(filepath.Join(dst, "data"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("destination data must remain a symlink")
	}
	dstStrict := filepath.Join(t.TempDir(), "wt-strict")
	if _, err := Add(context.Background(), repo, Request{Path: dstStrict, Branch: "escstrict", Strict: true}); err == nil {
		t.Fatal("strict add through destination symlink must fail")
	}
	if _, err := os.Lstat(filepath.Join(outside, "note.log")); err == nil {
		t.Fatal("strict payload escaped through destination symlink")
	}
}

func TestAddStrictIgnoresImmutableIgnoredFile(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable flags are darwin only")
	}
	repo := makePayloadRepo(t)
	target := filepath.Join(repo, "cache.bin.log")
	writeFile(t, target, "ignored\n")
	if out, err := exec.Command("chflags", "uchg", target).CombinedOutput(); err != nil {
		t.Skipf("chflags uchg unsupported: %v %s", err, out)
	}
	t.Cleanup(func() { _ = exec.Command("chflags", "nouchg", target).Run() })
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "ignbr", Strict: true, Log: &log}); err != nil {
		t.Fatalf("strict add must ignore unqualified immutable file: %v log=%q", err, log.String())
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("tracked = %q", data)
	}
}

func TestAddInvalidStrictConfigRefuses(t *testing.T) {
	repo := makePayloadRepo(t)
	runGit(t, repo, "config", "coworktree.strict", "maybe")
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "badcfg"}); err == nil {
		t.Fatal("invalid coworktree.strict must refuse")
	} else if !strings.Contains(err.Error(), "coworktree.strict") {
		t.Fatalf("error must name coworktree.strict: %v", err)
	}
	if _, err := os.Stat(dst); err == nil {
		t.Fatal("invalid config refusal left destination behind")
	}
}
func TestAddMutationIsolation(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "mutiso"}); err != nil {
		t.Fatal(err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
	if err := os.WriteFile(filepath.Join(dst, "tracked.txt"), []byte("mutated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	back, err := os.ReadFile(filepath.Join(repo, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(back) != "tracked\n" {
		t.Fatalf("source mutated through destination: %q", back)
	}
	if err := os.WriteFile(filepath.Join(dst, "a.bin"), []byte("changed-a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		bdata, err := os.ReadFile(filepath.Join(dst, "b.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if string(bdata) != "changed-a\n" {
			t.Fatalf("hardlink twin in destination not linked: %q", bdata)
		}
	}
	sdata, err := os.ReadFile(filepath.Join(repo, "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if string(sdata) != "shared-data\n" {
		t.Fatalf("source hardlink mutated: %q", sdata)
	}
}
func TestAddFastIndexDisabled(t *testing.T) {
	repo := makeRepo(t)
	runGit(t, repo, "config", "coworktree.fastIndex", "false")
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "nofastcfg"}); err != nil {
		t.Fatal(err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean with config disabled: %q", status)
	}
	off := false
	dst2 := filepath.Join(t.TempDir(), "wt2")
	if _, err := Add(context.Background(), repo, Request{Path: dst2, Branch: "nofastflag", FastIndex: &off}); err != nil {
		t.Fatal(err)
	}
	status = runGit(t, dst2, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean with flag disabled: %q", status)
	}
}

func TestAddProbeFailureStatusClean(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	failProbe(t)
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "fullcopybr"}); err != nil {
		t.Fatal(err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("full copy status not clean: %q", status)
	}
}
func TestAddSHA256RepoClean(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	c := exec.Command("git", "init", "-q", "--object-format=sha256")
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Skipf("sha256 unsupported: %v %s", err, out)
	}
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	writeFile(t, filepath.Join(dir, "tracked.txt"), "tracked\n")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), dir, Request{Path: dst, Branch: "sha256br"}); err != nil {
		t.Fatal(err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("sha256 status not clean: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("sha256 tracked = %q", data)
	}
}
func TestAddFastIndexExecutes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	var log bytes.Buffer
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "fastbr", Log: &log})
	if err != nil {
		t.Fatal(err)
	}
	if !res.fastIndexed {
		t.Fatalf("fast index path did not execute, log=%q", log.String())
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}

func TestAddFastIndexWrongBytesFallsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeRepo(t)
	orig := afterClone
	afterClone = func(dst string) {
		_ = os.WriteFile(filepath.Join(dst, "tracked.txt"), []byte("wrong-bytes\n"), 0o644)
		_ = os.Remove(filepath.Join(dst, "exec.sh"))
	}
	t.Cleanup(func() { afterClone = orig })
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "wrongbr"})
	if err != nil {
		t.Fatal(err)
	}
	if res.fastIndexed {
		t.Fatal("fast index must not be trusted with wrong bytes")
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("reset did not restore HEAD content: %q", data)
	}
	execData, err := os.ReadFile(filepath.Join(dst, "exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if string(execData) != "#!/bin/sh\necho hi\n" {
		t.Fatalf("missing cloned file not restored: %q", execData)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean after fallback: %q", status)
	}
}

func TestAddCloneErrorDisablesFastIndex(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeRepo(t)
	orig := cloneDirQualifiedFn
	cloneDirQualifiedFn = func(eng engine.Engine, srcRoot, dstRoot string, rels []string) (engine.Stats, error) {
		stats, _ := eng.CloneDirQualified(srcRoot, dstRoot, rels)
		return stats, errors.New("injected clone failure")
	}
	t.Cleanup(func() { cloneDirQualifiedFn = orig })
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "cloneerrbr"})
	if err != nil {
		t.Fatal(err)
	}
	if res.fastIndexed {
		t.Fatal("fast index must stay off after clone error")
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
}
func TestAddFastIndexSkipsConversionConfig(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	for _, tc := range []struct{ key, val, branch string }{
		{"core.autocrlf", "true", "autocrlfbr"},
		{"core.eol", "crlf", "eolbr"},
	} {
		repo := makeRepo(t)
		runGit(t, repo, "config", tc.key, tc.val)
		dst := filepath.Join(t.TempDir(), "wt")
		res, err := Add(context.Background(), repo, Request{Path: dst, Branch: tc.branch})
		if err != nil {
			t.Fatal(err)
		}
		if res.fastIndexed {
			t.Fatalf("fast index must stay off with %s=%s", tc.key, tc.val)
		}
		status := runGit(t, dst, "status", "--porcelain")
		if strings.TrimSpace(status) != "" {
			t.Fatalf("status not clean with %s=%s: %q", tc.key, tc.val, status)
		}
		data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "tracked") {
			t.Fatalf("tracked content wrong with %s=%s: %q", tc.key, tc.val, data)
		}
	}
}

func makeCleanRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "core.autocrlf", "false")
	writeFile(t, filepath.Join(dir, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(dir, "sub", "inner.txt"), "inner\n")
	writeFile(t, filepath.Join(dir, "exec.sh"), "#!/bin/sh\necho hi\n")
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(dir, "exec.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	return dir
}

func countResets(t *testing.T) *int {
	t.Helper()
	resets := new(int)
	orig := resetHardFn
	resetHardFn = func(ctx context.Context, repo gitx.Repo) error {
		n := *resets + 1
		*resets = n
		return orig(ctx, repo)
	}
	t.Cleanup(func() { resetHardFn = orig })
	return resets
}

func TestAddResetRunsWhenAllCovered(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeCleanRepo(t)
	resets := countResets(t)
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "allcoveredbr"})
	if err != nil {
		t.Fatal(err)
	}
	if !res.fastIndexed {
		t.Fatal("fast index path did not execute")
	}
	if *resets != 1 {
		t.Fatalf("reset ran %d times, want 1 even when every entry is covered", *resets)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean: %q", status)
	}
	info, err := os.Stat(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		t.Fatalf("tracked.txt mode = %v, want no exec bits", info.Mode().Perm())
	}
	info, err = os.Stat(filepath.Join(dst, "exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("exec.sh mode = %v, want exec bits", info.Mode().Perm())
	}
}

func TestAddResetRunsOnModeMismatch(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeCleanRepo(t)
	oid1 := strings.TrimSpace(runGit(t, repo, "rev-parse", "HEAD"))
	if err := os.Chmod(filepath.Join(repo, "tracked.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "tracked.txt")
	runGit(t, repo, "commit", "-q", "-m", "mode only")
	resets := countResets(t)
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "modebr", Commit: oid1})
	if err != nil {
		t.Fatal(err)
	}
	if !res.fastIndexed {
		t.Fatal("fast index path did not execute")
	}
	if *resets != 1 {
		t.Fatalf("reset ran %d times, want 1 on mode mismatch", *resets)
	}
	info, err := os.Stat(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		t.Fatalf("tracked.txt mode = %v, want reset to clear exec bits", info.Mode().Perm())
	}
	head := strings.TrimSpace(runGit(t, dst, "rev-parse", "HEAD"))
	if head != oid1 {
		t.Fatalf("dest HEAD = %q, want %q", head, oid1)
	}
}

func TestAddExplicitCommit(t *testing.T) {
	repo := makeCleanRepo(t)
	writeFile(t, filepath.Join(repo, "tracked.txt"), "v2\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "v2")
	oid1 := strings.TrimSpace(runGit(t, repo, "rev-parse", "HEAD~1"))
	dst := filepath.Join(t.TempDir(), "wt")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Commit: oid1}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("tracked at explicit commit = %q, want first-commit content", string(data))
	}
	head := strings.TrimSpace(runGit(t, dst, "rev-parse", "HEAD"))
	if head != oid1 {
		t.Fatalf("dest HEAD = %q, want explicit commit %q", head, oid1)
	}
}

func TestResultSummaryAndDiskUsed(t *testing.T) {
	res := Result{Mode: engine.FullCopy, Files: 2, PayloadFiles: 3, Apparent: 40, PayloadApparent: 50, DiskBefore: 1000, DiskAfter: 250}
	want := "(full copy) files=2 payload_files=3 apparent=40B payload_apparent=50B disk=750B\n"
	if got := res.Summary(); got != want {
		t.Fatalf("Summary() = %q want %q", got, want)
	}
	grown := Result{Mode: engine.Refused, DiskBefore: 10, DiskAfter: 20}
	if got := grown.DiskUsed(); got != 0 {
		t.Fatalf("DiskUsed() = %d want 0 when free space grows", got)
	}
}

func caseInsensitiveAt(t *testing.T, dir string) bool {
	t.Helper()
	upper := filepath.Join(dir, "CaseProbe")
	if err := os.WriteFile(upper, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(upper)
	_, err := os.Lstat(filepath.Join(dir, "caseprobe"))
	return err == nil
}

func requireCaseInsensitive(t *testing.T, dir string) {
	t.Helper()
	if !caseInsensitiveAt(t, dir) {
		t.Skip("case-insensitive filesystem required")
	}
}

func makeCaseCollisionRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	runGit(t, dir, "config", "core.autocrlf", "false")
	writeFile(t, filepath.Join(dir, "Case.txt"), "upper\n")
	runGit(t, dir, "add", "Case.txt")
	runGit(t, dir, "commit", "-q", "-m", "upper")
	c := exec.Command("git", "hash-object", "-w", "--stdin")
	c.Dir = dir
	c.Stdin = strings.NewReader("lower\n")
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git hash-object: %v\n%s", err, out)
	}
	blob := strings.TrimSpace(string(out))
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "100644,"+blob+",case.txt")
	return dir
}

func TestAddRefusesCaseCollisionOnCaseInsensitiveFS(t *testing.T) {
	repo := makeCaseCollisionRepo(t)
	requireCaseInsensitive(t, repo)
	dst := filepath.Join(t.TempDir(), "wt")
	before := runGit(t, repo, "branch", "--list", "collision")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "collision"})
	if err == nil {
		t.Fatalf("Add succeeded on case-colliding index: %+v", res)
	}
	if res.Mode != engine.Refused {
		t.Fatalf("mode = %v want refused", res.Mode)
	}
	if !strings.Contains(res.Summary(), "refused") {
		t.Fatalf("summary = %q want refused", res.Summary())
	}
	if _, statErr := os.Lstat(dst); !os.IsNotExist(statErr) {
		t.Fatalf("destination exists after refusal: %v", statErr)
	}
	if after := runGit(t, repo, "branch", "--list", "collision"); after != before {
		t.Fatalf("branch created after refusal: %q", after)
	}
	tracked := runGit(t, repo, "ls-files")
	if !strings.Contains(tracked, "Case.txt") || !strings.Contains(tracked, "case.txt") {
		t.Fatalf("tracked paths changed after refusal: %q", tracked)
	}
	data, readErr := os.ReadFile(filepath.Join(repo, "Case.txt"))
	if readErr != nil || string(data) != "upper\n" {
		t.Fatalf("source content changed after refusal: %q %v", data, readErr)
	}
}

func TestAddAllowsCaseCollisionOnCaseSensitiveFS(t *testing.T) {
	if caseInsensitiveAt(t, t.TempDir()) {
		t.Skip("case-sensitive filesystem required")
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "core.autocrlf", "false")
	writeFile(t, filepath.Join(repo, "Case.txt"), "upper\n")
	writeFile(t, filepath.Join(repo, "case.txt"), "lower\n")
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "init")
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "casesensitive"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode != engine.Reflinked && res.Mode != engine.FullCopy {
		t.Fatalf("mode = %v want successful copy", res.Mode)
	}
	for _, name := range []string{"Case.txt", "case.txt"} {
		data, readErr := os.ReadFile(filepath.Join(dst, name))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if name == "Case.txt" && string(data) != "upper\n" {
			t.Fatalf("Case.txt = %q", data)
		}
		if name == "case.txt" && string(data) != "lower\n" {
			t.Fatalf("case.txt = %q", data)
		}
	}
}
