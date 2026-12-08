package gitx

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func makePatchFixture(t *testing.T) (string, string, Repo) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "inner.txt"), []byte("inner\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.txt"), []byte("other\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("tracked.txt", filepath.Join(dir, "link.txt")); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	dst := filepath.Join(t.TempDir(), "wt")
	runGit(t, dir, "worktree", "add", "--no-checkout", "--detach", dst, "HEAD")
	dstRepo := New(dst)
	if err := dstRepo.ReadTree(ctx); err != nil {
		t.Fatal(err)
	}
	return dir, dst, dstRepo
}

func copyInto(t *testing.T, srcRoot, dstRoot, rel string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(srcRoot, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dstRoot, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func indexVersionOf(t *testing.T, repo Repo) uint32 {
	t.Helper()
	path, err := repo.IndexPath(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || len(data) > 11 == false {
		t.Fatalf("index too small: %d", len(data))
	}
	return binary.BigEndian.Uint32(data[4:8])
}
func TestPatchAndVerifyIndexCleanStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	if v := indexVersionOf(t, dstRepo); v != 2 {
		t.Fatalf("index version = %d want 2", v)
	}
	copyInto(t, src, dst, "tracked.txt")
	copyInto(t, src, dst, "sub/inner.txt")
	qualified := map[string]bool{"tracked.txt": true, "sub/inner.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err != nil {
		t.Fatal(err)
	}
	status := gitStatus(t, dst)
	if strings.Contains(status, "tracked.txt") {
		t.Fatalf("patched tracked.txt dirty: %q", status)
	}
	if strings.Contains(status, "inner.txt") {
		t.Fatalf("patched sub/inner.txt dirty: %q", status)
	}
	if runtime.GOOS != "windows" {
		if !strings.Contains(status, "link.txt") {
			t.Fatalf("unqualified symlink must remain for reset: %q", status)
		}
	}
	if err := dstRepo.ResetHard(ctx); err != nil {
		t.Fatal(err)
	}
	status = gitStatus(t, dst)
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status after reset not clean: %q", status)
	}
}
func TestPatchAndVerifyIndexCorruptTrailer(t *testing.T) {
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	path, err := dstRepo.IndexPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] = data[len(data)-1] ^ 0xff
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err == nil {
		t.Fatal("corrupt trailer must fail patch")
	}
}

func TestPatchLeavesUnqualifiedEntryUntouched(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	path, err := dstRepo.IndexPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(before, []byte("other.txt"))
	if at == -1 || at == 0 {
		t.Fatalf("other.txt entry not found at %d", at)
	}
	start := at - 62
	if !bytes.Equal(before[start:start+62], after[start:start+62]) {
		t.Fatal("unqualified other.txt entry changed")
	}
	status := gitStatus(t, dst)
	if !strings.Contains(status, "other.txt") {
		t.Fatalf("unqualified other.txt must remain deleted: %q", status)
	}
}
func TestPatchAndVerifyIndexRejectsV4(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	runGit(t, dst, "update-index", "--index-version", "4")
	if v := indexVersionOf(t, dstRepo); v != 4 {
		t.Skipf("git wrote version %d not 4", v)
	}
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err == nil {
		t.Fatal("v4 index must fail patch")
	}
}

func TestPatchAndVerifyIndexRejectsSHA256(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	c := exec.Command("git", "init", "-q", "--object-format=sha256")
	c.Dir = dir
	if out, err := c.CombinedOutput(); err != nil {
		t.Skipf("sha256 unsupported: %v %s", err, out)
	}
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	dst := filepath.Join(t.TempDir(), "wt")
	runGit(t, dir, "worktree", "add", "--no-checkout", "--detach", dst, "HEAD")
	dstRepo := New(dst)
	if err := dstRepo.ReadTree(ctx); err != nil {
		t.Fatal(err)
	}
	copyInto(t, dir, dst, "tracked.txt")
	format, err := dstRepo.ObjectFormat(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if format != "sha256" {
		t.Fatalf("object format = %q want sha256", format)
	}
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err == nil {
		t.Fatal("sha256 repo must fail patch")
	}
}

func TestPatchAndVerifyIndexMissingIndex(t *testing.T) {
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
	dst := filepath.Join(t.TempDir(), "wt")
	runGit(t, dir, "worktree", "add", "--no-checkout", "--detach", dst, "HEAD")
	dstRepo := New(dst)
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err == nil {
		t.Fatal("missing index must fail patch")
	}
}
func TestIndexProbesAndConfigDefault(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	repo := New(dir)
	format, err := repo.ObjectFormat(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if format != "sha1" {
		t.Fatalf("object format = %q want sha1", format)
	}
	got, err := repo.ConfigBoolOrDefault(ctx, "coworktree.fastIndex", true)
	if err != nil || !got {
		t.Fatalf("absent fastIndex default true = %v err %v", got, err)
	}
	got, err = repo.ConfigBoolOrDefault(ctx, "coworktree.fastIndex", false)
	if err != nil || got {
		t.Fatalf("absent fastIndex default false = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.fastIndex", "false")
	got, err = repo.ConfigBoolOrDefault(ctx, "coworktree.fastIndex", true)
	if err != nil || got {
		t.Fatalf("false fastIndex = %v err %v", got, err)
	}
	runGit(t, dir, "config", "coworktree.fastIndex", "maybe")
	if _, err := repo.ConfigBoolOrDefault(ctx, "coworktree.fastIndex", true); err == nil {
		t.Fatal("invalid fastIndex must error")
	}
	runGit(t, dir, "config", "coworktree.fastIndex", "true")
	if err := os.WriteFile(filepath.Join(dir, "tracked.txt"), []byte("tracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "-A")
	path, err := repo.IndexPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(path) {
		t.Fatalf("index path not absolute: %q", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("index path missing: %v", err)
	}
}
func gitStatus(t *testing.T, dir string) string {
	t.Helper()
	c := exec.Command("git", "status", "--porcelain")
	c.Dir = dir
	out, err := c.CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	return string(out)
}
func TestPatchMutatesStatFields(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	path, err := dstRepo.IndexPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	qualified := map[string]bool{"tracked.txt": true}
	if _, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(after, []byte("tracked.txt"))
	if at == -1 || at == 0 {
		t.Fatalf("tracked.txt entry not found at %d", at)
	}
	start := at - 62
	inoField := binary.BigEndian.Uint32(after[start+20 : start+24])
	sizeField := binary.BigEndian.Uint32(after[start+36 : start+40])
	beforeIno := binary.BigEndian.Uint32(before[start+20 : start+24])
	info, err := os.Stat(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	ino, ok := statIno(info)
	if !ok {
		t.Skip("no unix stat")
	}
	if inoField == 0 || inoField != uint32(ino) {
		t.Fatalf("ino field = %d want dest inode %d", inoField, ino)
	}
	if sizeField != 8 {
		t.Fatalf("size field = %d want 8", sizeField)
	}
	if beforeIno == inoField {
		t.Fatalf("ino field unchanged by patch: %d", inoField)
	}
}
func TestPatchAndVerifyIndexWrongBytes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	qualified := map[string]bool{"tracked.txt": true}
	if err := os.WriteFile(filepath.Join(src, "tracked.txt"), []byte("mutated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	copyInto(t, src, dst, "tracked.txt")
	old := time.Unix(946684800, 0)
	if err := os.Chtimes(filepath.Join(dst, "tracked.txt"), old, old); err != nil {
		t.Fatal(err)
	}
	mismatched, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified)
	if err != nil {
		t.Fatal(err)
	}
	if len(mismatched) != 1 || mismatched[0] != "tracked.txt" {
		t.Fatalf("mismatched = %v want [tracked.txt]", mismatched)
	}
	status := gitStatus(t, dst)
	if strings.Contains(status, "tracked.txt") {
		t.Fatalf("patched wrong bytes must fool status for this regression guard: %q", status)
	}
}

func TestPatchAndVerifyIndexCleanAndMissing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	qualified := map[string]bool{"tracked.txt": true, "sub/inner.txt": true}
	mismatched, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified)
	if err != nil {
		t.Fatal(err)
	}
	if len(mismatched) != 1 || mismatched[0] != "sub/inner.txt" {
		t.Fatalf("mismatched = %v want [sub/inner.txt]", mismatched)
	}
	copyInto(t, src, dst, "sub/inner.txt")
	mismatched, err = dstRepo.PatchAndVerifyIndex(ctx, dst, qualified)
	if err != nil {
		t.Fatal(err)
	}
	if len(mismatched) != 0 {
		t.Fatalf("mismatched = %v want none", mismatched)
	}
}
func TestConfigStringDefault(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	emptyConfig := filepath.Join(t.TempDir(), "empty-gitconfig")
	if err := os.WriteFile(emptyConfig, []byte{}, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", emptyConfig)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	ctx := context.Background()
	dir := t.TempDir()
	runGit(t, dir, "init", "-q")
	repo := New(dir)
	got, err := repo.ConfigString(ctx, "core.autocrlf")
	if err != nil || got != "" {
		t.Fatalf("absent autocrlf = %q err %v want empty", got, err)
	}
	runGit(t, dir, "config", "core.autocrlf", "input")
	got, err = repo.ConfigString(ctx, "core.autocrlf")
	if err != nil || got != "input" {
		t.Fatalf("autocrlf = %q err %v want input", got, err)
	}
	runGit(t, dir, "config", "core.eol", "crlf")
	got, err = repo.ConfigString(ctx, "core.eol")
	if err != nil || got != "crlf" {
		t.Fatalf("eol = %q err %v want crlf", got, err)
	}
}
func TestPatchAndVerifyIndexPreFlushError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	qualified := map[string]bool{"tracked.txt": true}
	path, err := dstRepo.IndexPath(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, flush, err := dstRepo.PatchAndVerifyIndexPre(ctx, dst, qualified, "sha1", path)
	if err != nil {
		t.Fatal(err)
	}
	if flush == nil {
		t.Fatal("flush must not be nil")
	}
	if err := flush(); err != nil {
		t.Fatalf("flush on existing index: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := flush(); err == nil {
		t.Fatal("flush on missing index must error")
	}
}
func TestPatchAndVerifyIndexSingleLstatFailClosed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("stat patch unsupported on windows")
	}
	ctx := context.Background()
	src, dst, dstRepo := makePatchFixture(t)
	copyInto(t, src, dst, "tracked.txt")
	copyInto(t, src, dst, "sub/inner.txt")
	qualified := map[string]bool{"tracked.txt": true, "sub/inner.txt": true}
	orig := indexLstat
	var calls atomic.Int64
	mutated := false
	indexLstat = func(path string) (os.FileInfo, error) {
		calls.Add(1)
		info, err := orig(path)
		if err == nil && strings.HasSuffix(path, "tracked.txt") && !mutated {
			mutated = true
			if werr := os.WriteFile(path, []byte("mutated\n"), 0o644); werr != nil {
				return nil, werr
			}
		}
		return info, err
	}
	t.Cleanup(func() { indexLstat = orig })
	mm, err := dstRepo.PatchAndVerifyIndex(ctx, dst, qualified)
	if err != nil {
		t.Fatal(err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("lstat calls = %d want 2", got)
	}
	if len(mm) != 1 || mm[0] != "tracked.txt" {
		t.Fatalf("mismatched = %v want [tracked.txt]", mm)
	}
}
