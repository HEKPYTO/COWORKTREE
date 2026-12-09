package payload

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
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

func writeFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func initRepo(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-q")
	runGit(t, dir, "config", "user.email", "test@example.invalid")
	runGit(t, dir, "config", "user.name", "Test")
}

func commitAll(t *testing.T, dir string) {
	t.Helper()
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
}

func place(t *testing.T, src string, dst string, strict bool, log *bytes.Buffer) (Result, error) {
	t.Helper()
	return Place(context.Background(), gitx.New(src), Options{SourceRoot: src, DestRoot: dst, Strict: strict, Log: log})
}

func readDest(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func assertAbsent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); err == nil {
		t.Fatalf("%s must be absent", path)
	}
}

func TestPlaceSelectsOnlyIgnoredAndListed(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "*.log\npayload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "# comment\n\npayload/\nlisted-only.txt\ntracked.txt\nfoo/new.log\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	writeFile(t, filepath.Join(src, "foo", "keep.txt"), "keep\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payload", "a.txt"), "aaa\n")
	writeFile(t, filepath.Join(src, "payload", "b.log"), "bbb\n")
	writeFile(t, filepath.Join(src, "x.log"), "ignored only\n")
	writeFile(t, filepath.Join(src, "listed-only.txt"), "listed only\n")
	writeFile(t, filepath.Join(src, "foo", "new.log"), "newlog\n")
	writeFile(t, filepath.Join(dst, "foo", "keep.txt"), "keep\n")
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 3 {
		t.Fatalf("files = %d want 3 log=%q", res.Files, log.String())
	}
	if got := readDest(t, filepath.Join(dst, "payload", "a.txt")); got != "aaa\n" {
		t.Fatalf("payload a = %q", got)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "b.log")); got != "bbb\n" {
		t.Fatalf("payload b = %q", got)
	}
	if got := readDest(t, filepath.Join(dst, "foo", "new.log")); got != "newlog\n" {
		t.Fatalf("foo new log = %q", got)
	}
	if got := readDest(t, filepath.Join(dst, "foo", "keep.txt")); got != "keep\n" {
		t.Fatalf("foo keep = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "x.log"))
	assertAbsent(t, filepath.Join(dst, "listed-only.txt"))
	assertAbsent(t, filepath.Join(dst, "tracked.txt"))
}

func TestPlaceExistingFileSkippedWithNotice(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payload", "one.txt"), "new\n")
	writeFile(t, filepath.Join(src, "payload", "two.txt"), "two\n")
	writeFile(t, filepath.Join(dst, "payload", "one.txt"), "orig\n")
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 {
		t.Fatalf("files = %d want 1", res.Files)
	}
	if res.Skipped != 1 {
		t.Fatalf("skipped = %d want 1", res.Skipped)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "one.txt")); got != "orig\n" {
		t.Fatalf("existing file changed: %q", got)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "two.txt")); got != "two\n" {
		t.Fatalf("two = %q", got)
	}
	if !strings.Contains(log.String(), "payload/one.txt exists") {
		t.Fatalf("log missing skip notice: %q", log.String())
	}
}

func TestPlaceWithoutIncludeFile(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 0 {
		t.Fatalf("files = %d want 0", res.Files)
	}
}

func TestSourceAncestorUnsafeSymlink(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "real"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "real", "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if got := sourceAncestorUnsafe(root, "link/file.txt"); got == "" {
		t.Fatal("symlink ancestor was not detected")
	}
	if got := sourceAncestorUnsafe(root, "real/file.txt"); got != "" {
		t.Fatalf("safe ancestor reported %q", got)
	}
}

func TestPlacePreservesHardlinkSymlinkExecSparse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink and mode checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	payloadDir := filepath.Join(src, "payload")
	writeFile(t, filepath.Join(payloadDir, "a.bin"), "shared\n")
	if err := os.Link(filepath.Join(payloadDir, "a.bin"), filepath.Join(payloadDir, "b.bin")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(payloadDir, "exec.sh"), "#!/bin/sh\necho hi\n")
	if err := os.Chmod(filepath.Join(payloadDir, "exec.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.bin", filepath.Join(payloadDir, "link_rel")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(payloadDir, "a.bin"), filepath.Join(payloadDir, "link_abs")); err != nil {
		t.Fatal(err)
	}
	sparsePath := filepath.Join(payloadDir, "sparse.dat")
	sparseFile, err := os.Create(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := sparseFile.Truncate(1024 * 1024); err != nil {
		t.Fatal(err)
	}
	if err := sparseFile.Close(); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 4 {
		t.Fatalf("files = %d want 4 log=%q", res.Files, log.String())
	}
	ai, err := os.Stat(filepath.Join(dst, "payload", "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(filepath.Join(dst, "payload", "b.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(ai, bi) {
		t.Fatal("hardlink group not preserved")
	}
	ci, err := os.Stat(filepath.Join(dst, "payload", "exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if ci.Mode().Perm()&0o111 == 0 {
		t.Fatalf("exec mode = %o", ci.Mode().Perm())
	}
	relTarget, err := os.Readlink(filepath.Join(dst, "payload", "link_rel"))
	if err != nil || relTarget != "a.bin" {
		t.Fatalf("link_rel = %q err %v", relTarget, err)
	}
	absTarget, err := os.Readlink(filepath.Join(dst, "payload", "link_abs"))
	if err != nil || absTarget != filepath.Join(payloadDir, "a.bin") {
		t.Fatalf("link_abs = %q err %v", absTarget, err)
	}
	dstSparse := filepath.Join(dst, "payload", "sparse.dat")
	si, err := os.Stat(dstSparse)
	if err != nil {
		t.Fatal(err)
	}
	if si.Size() != 1024*1024 {
		t.Fatalf("sparse size = %d", si.Size())
	}
	f, err := os.Open(dstSparse)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	if _, err := f.ReadAt(buf, 500000); err != nil {
		t.Fatal(err)
	}
	f.Close()
	for _, b := range buf {
		if b != 0 {
			t.Fatal("sparse hole content is not zero")
		}
	}
}

func assertNoStaging(t *testing.T, dst string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dst, ".coworktree-stage-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("staging left behind: %v", matches)
	}
}

func TestPlaceAtomicFailureSkipsTopAndCleansStaging(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission failure requires unix")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read mode 0000 files")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "badpayload/\ngoodpayload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "badpayload/\ngoodpayload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "badpayload", "secret.txt"), "secret\n")
	writeFile(t, filepath.Join(src, "goodpayload", "ok.txt"), "ok\n")
	secret := filepath.Join(src, "badpayload", "secret.txt")
	if err := os.Chmod(secret, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(secret, 0o644) })
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 {
		t.Fatalf("files = %d want 1", res.Files)
	}
	if got := readDest(t, filepath.Join(dst, "goodpayload", "ok.txt")); got != "ok\n" {
		t.Fatalf("good = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "badpayload"))
	assertNoStaging(t, dst)
	if !strings.Contains(log.String(), "badpayload failed") {
		t.Fatalf("log missing failure notice: %q", log.String())
	}
	var strictLog bytes.Buffer
	dstStrict := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dstStrict, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := place(t, src, dstStrict, true, &strictLog); err == nil {
		t.Fatal("strict place must fail on unreadable payload")
	}
	assertAbsent(t, filepath.Join(dstStrict, "badpayload"))
	assertNoStaging(t, dstStrict)
}

func makeVenvSource(t *testing.T) (string, string) {
	t.Helper()
	return makeVenvSourceNamed(t, ".venv")
}

func makeVenvSourceNamed(t *testing.T, venvName string) (string, string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), venvName+"/\npayload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), venvName+"/\npayload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	venvSrc := filepath.Join(src, filepath.FromSlash(venvName))
	writeFile(t, filepath.Join(venvSrc, "pyvenv.cfg"), "home = /bin\n")
	writeFile(t, filepath.Join(venvSrc, "bin", "activate"), "activate\n")
	writeFile(t, filepath.Join(venvSrc, "bin", "tool"), "transplanted\n")
	writeFile(t, filepath.Join(src, "payload", "env.txt"), "env\n")
	return src, dst
}

func writeFakeUV(t *testing.T, script string) string {
	t.Helper()
	binDir := t.TempDir()
	writeFile(t, filepath.Join(binDir, "uv"), script)
	if err := os.Chmod(filepath.Join(binDir, "uv"), 0o755); err != nil {
		t.Fatal(err)
	}
	return binDir
}

const fakeUVGood = "#!/bin/sh\ntarget=${UV_PROJECT_ENVIRONMENT:-$PWD/.venv}\nmkdir -p \"$target/bin\"\nprintf '#!/bin/sh\\necho %s\\n' \"$target\" > \"$target/bin/python\"\nchmod +x \"$target/bin/python\"\nprintf 'home = /bin\\n' > \"$target/pyvenv.cfg\"\n"

const fakeUVBadPrefix = "#!/bin/sh\ntarget=${UV_PROJECT_ENVIRONMENT:-$PWD/.venv}\nmkdir -p \"$target/bin\"\nprintf '#!/bin/sh\\necho /elsewhere/prefix\\n' > \"$target/bin/python\"\nchmod +x \"$target/bin/python\"\nprintf 'home = /bin\\n' > \"$target/pyvenv.cfg\"\n"

func TestPlaceVenvRebuiltWithFakeUV(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake uv script requires unix")
	}
	src, dst := makeVenvSource(t)
	binDir := writeFakeUV(t, fakeUVGood)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if !res.VenvBuilt {
		t.Fatalf("venv not built log=%q", log.String())
	}
	if got := readDest(t, filepath.Join(dst, "payload", "env.txt")); got != "env\n" {
		t.Fatalf("env = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, ".venv", "bin", "tool"))
	out, err := exec.Command(filepath.Join(dst, ".venv", "bin", "python"), "-c", "import sys; print(sys.prefix)").Output()
	if err != nil {
		t.Fatal(err)
	}
	gotPrefix := strings.TrimSpace(string(out))
	wantPrefix := filepath.Join(dst, ".venv")
	if resolvedGot, err := filepath.EvalSymlinks(gotPrefix); err == nil {
		gotPrefix = resolvedGot
	}
	if resolvedWant, err := filepath.EvalSymlinks(wantPrefix); err == nil {
		wantPrefix = resolvedWant
	}
	if gotPrefix != wantPrefix {
		t.Fatalf("prefix = %q want %q", gotPrefix, wantPrefix)
	}
}

func TestPlaceVenvSkippedWithoutUV(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("PATH manipulation requires unix")
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not on PATH")
	}
	src, dst := makeVenvSource(t)
	binDir := t.TempDir()
	if err := os.Symlink(gitPath, filepath.Join(binDir, "git")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.VenvBuilt {
		t.Fatal("venv must not be built without uv")
	}
	assertAbsent(t, filepath.Join(dst, ".venv"))
	if !strings.Contains(log.String(), "uv not on PATH") {
		t.Fatalf("log missing uv notice: %q", log.String())
	}
}

func TestPlaceVenvMismatchRemovesRebuilt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake uv script requires unix")
	}
	src, dst := makeVenvSource(t)
	binDir := writeFakeUV(t, fakeUVBadPrefix)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.VenvBuilt {
		t.Fatal("mismatched venv must not count as built")
	}
	assertAbsent(t, filepath.Join(dst, ".venv"))
	if !strings.Contains(log.String(), "verification failed") {
		t.Fatalf("log missing verification notice: %q", log.String())
	}
	srcStrict, dstStrict := makeVenvSource(t)
	var strictLog bytes.Buffer
	if _, err := place(t, srcStrict, dstStrict, true, &strictLog); err == nil {
		t.Fatal("strict mismatch must be fatal")
	}
	assertAbsent(t, filepath.Join(dstStrict, ".venv"))
}

func TestPlaceDoesNotWriteThroughDestinationSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("destination symlink requires unix")
	}
	for _, strict := range []bool{false, true} {
		outside := filepath.Join(t.TempDir(), "outside")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		src := filepath.Join(t.TempDir(), "src")
		dst := filepath.Join(t.TempDir(), "dst")
		if err := os.MkdirAll(dst, 0o755); err != nil {
			t.Fatal(err)
		}
		initRepo(t, src)
		writeFile(t, filepath.Join(src, ".gitignore"), "*.log\n")
		writeFile(t, filepath.Join(src, ".worktreeinclude"), "data/\n")
		writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
		if err := os.Symlink(outside, filepath.Join(src, "data")); err != nil {
			t.Fatal(err)
		}
		commitAll(t, src)
		if err := os.Remove(filepath.Join(src, "data")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(src, "data", "note.log"), "escaped\n")
		if err := os.Symlink(outside, filepath.Join(dst, "data")); err != nil {
			t.Fatal(err)
		}
		var log bytes.Buffer
		res, err := place(t, src, dst, strict, &log)
		if strict {
			if err == nil {
				t.Fatal("strict place through destination symlink must fail")
			}
		} else if err != nil {
			t.Fatalf("non-strict place: %v log=%q", err, log.String())
		}
		if res.Files != 0 {
			t.Fatalf("files = %d want 0 log=%q", res.Files, log.String())
		}
		assertAbsent(t, filepath.Join(outside, "note.log"))
		info, err := os.Lstat(filepath.Join(dst, "data"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Fatal("destination data must remain a symlink")
		}
	}
}

func TestPlaceVenvNamedDirRebuiltAtDetectedRoot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake uv script requires unix")
	}
	for _, name := range []string{"venv", "backend/.venv"} {
		src, dst := makeVenvSourceNamed(t, name)
		binDir := writeFakeUV(t, fakeUVGood)
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		var log bytes.Buffer
		res, err := place(t, src, dst, false, &log)
		if err != nil {
			t.Fatal(err)
		}
		if !res.VenvBuilt {
			t.Fatalf("%s venv not built log=%q", name, log.String())
		}
		venvDest := filepath.Join(dst, filepath.FromSlash(name))
		assertAbsent(t, filepath.Join(dst, ".venv"))
		assertAbsent(t, filepath.Join(venvDest, "bin", "tool"))
		out, err := exec.Command(filepath.Join(venvDest, "bin", "python"), "-c", "import sys; print(sys.prefix)").Output()
		if err != nil {
			t.Fatalf("%s python: %v log=%q", name, err, log.String())
		}
		gotPrefix := strings.TrimSpace(string(out))
		wantPrefix := venvDest
		if resolvedGot, err := filepath.EvalSymlinks(gotPrefix); err == nil {
			gotPrefix = resolvedGot
		}
		if resolvedWant, err := filepath.EvalSymlinks(wantPrefix); err == nil {
			wantPrefix = resolvedWant
		}
		if gotPrefix != wantPrefix {
			t.Fatalf("%s prefix = %q want %q", name, gotPrefix, wantPrefix)
		}
	}
}

func TestPlaceVenvNamedDirMismatchRemovesTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake uv script requires unix")
	}
	src, dst := makeVenvSourceNamed(t, "venv")
	binDir := writeFakeUV(t, fakeUVBadPrefix)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.VenvBuilt {
		t.Fatal("mismatched venv must not count as built")
	}
	assertAbsent(t, filepath.Join(dst, "venv"))
	assertAbsent(t, filepath.Join(dst, ".venv"))
	if !strings.Contains(log.String(), "verification failed") {
		t.Fatalf("log missing verification notice: %q", log.String())
	}
}

func TestVenvProjectRoot(t *testing.T) {
	root := t.TempDir()
	backend := filepath.Join(root, "backend")
	if err := os.MkdirAll(backend, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(backend, "pyproject.toml"), "[project]\n")
	if got := venvProjectRoot(root, filepath.Join(backend, ".venv")); got != backend {
		t.Fatalf("backend project root = %q want %q", got, backend)
	}
	if got := venvProjectRoot(root, filepath.Join(root, "venv")); got != root {
		t.Fatalf("root project root = %q want %q", got, root)
	}
	writeFile(t, filepath.Join(root, "uv.lock"), "")
	if got := venvProjectRoot(root, filepath.Join(root, "venv")); got != root {
		t.Fatalf("lockfile project root = %q want %q", got, root)
	}
	if got := venvProjectRoot(root, filepath.Join(backend, ".venv")); got != backend {
		t.Fatalf("nearest project root = %q want %q", got, backend)
	}
}
func TestPlaceDirCloneTwinMutationIsolation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	payloadDir := filepath.Join(src, "payload")
	writeFile(t, filepath.Join(payloadDir, "a.bin"), "shared\n")
	if err := os.Link(filepath.Join(payloadDir, "a.bin"), filepath.Join(payloadDir, "b.bin")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(payloadDir, "other.dat"), "other\n")
	var log bytes.Buffer
	if _, err := place(t, src, dst, false, &log); err != nil {
		t.Fatal(err)
	}
	ai, err := os.Stat(filepath.Join(dst, "payload", "a.bin"))
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(filepath.Join(dst, "payload", "b.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(ai, bi) {
		t.Fatal("hardlink twin broken in destination")
	}
	if err := os.WriteFile(filepath.Join(dst, "payload", "a.bin"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "b.bin")); got != "changed\n" {
		t.Fatalf("destination twin = %q want changed via linked a.bin", got)
	}
	if got := readDest(t, filepath.Join(src, "payload", "a.bin")); got != "shared\n" {
		t.Fatalf("source mutated through destination: %q", got)
	}
}
func TestPlaceUnselectedFileNotCloned(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/selected.dat\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payload", "selected.dat"), "selected\n")
	writeFile(t, filepath.Join(src, "payload", "extra.dat"), "extra\n")
	var log bytes.Buffer
	if _, err := place(t, src, dst, false, &log); err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "selected.dat")); got != "selected\n" {
		t.Fatalf("selected = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "extra.dat"))
}

func TestPlaceCrossTopHardlinkGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payloadA/\npayloadB/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payloadA/\npayloadB/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payloadA", "one.dat"), "shared\n")
	if err := os.MkdirAll(filepath.Join(src, "payloadB"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(src, "payloadA", "one.dat"), filepath.Join(src, "payloadB", "two.dat")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	if _, err := place(t, src, dst, false, &log); err != nil {
		t.Fatal(err)
	}
	ai, err := os.Stat(filepath.Join(dst, "payloadA", "one.dat"))
	if err != nil {
		t.Fatal(err)
	}
	bi, err := os.Stat(filepath.Join(dst, "payloadB", "two.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(ai, bi) {
		t.Fatal("cross-top hardlink group not preserved")
	}
	if err := os.WriteFile(filepath.Join(dst, "payloadA", "one.dat"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payloadB", "two.dat")); got != "changed\n" {
		t.Fatalf("cross-top twin = %q", got)
	}
	if got := readDest(t, filepath.Join(src, "payloadA", "one.dat")); got != "shared\n" {
		t.Fatalf("source mutated: %q", got)
	}
}
func TestQualifyDirCloneHardlinksAndSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hardlink checks require unix")
	}
	srcRoot := t.TempDir()
	top := "payload"
	payloadDir := filepath.Join(srcRoot, top)
	writeFile(t, filepath.Join(payloadDir, "a.dat"), "shared\n")
	if err := os.Link(filepath.Join(payloadDir, "a.dat"), filepath.Join(payloadDir, "b.dat")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(payloadDir, "c.dat"), "other\n")
	if err := os.Symlink("a.dat", filepath.Join(payloadDir, "link")); err != nil {
		t.Fatal(err)
	}
	rels := []string{
		"payload/a.dat",
		"payload/b.dat",
		"payload/c.dat",
		"payload/link",
	}
	qualified, files, total, hard, err := qualifyDirCloneParallel(context.Background(), engine.New(), srcRoot, top, rels, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if !qualified {
		t.Fatal("directory clone disqualified")
	}
	if files != 3 {
		t.Fatalf("files = %d want 3", files)
	}
	if total != int64(2*len("shared\n")+len("other\n")) {
		t.Fatalf("total = %d want %d", total, 2*len("shared\n")+len("other\n"))
	}
	if len(hard) != 1 {
		t.Fatalf("hard groups = %d want 1", len(hard))
	}
	for _, members := range hard {
		sort.Strings(members)
		want := []string{"payload/a.dat", "payload/b.dat"}
		if !sameStrings(members, want) {
			t.Fatalf("hard members = %q want %q", members, want)
		}
	}
}

func stubDirCloneRace(t *testing.T, fn func(src string)) {
	t.Helper()
	orig := cloneDirModeFn
	cloneDirModeFn = func(e engine.Engine, src, dst string) (engine.Mode, error) {
		fn(src)
		return orig(e, src, dst)
	}
	t.Cleanup(func() { cloneDirModeFn = orig })
}

func TestPlaceDirCloneRaceCreateUnselected(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("directory clone is darwin only")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/selected.dat\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payload", "selected.dat"), "selected\n")
	stubDirCloneRace(t, func(cloneSrc string) {
		_ = os.WriteFile(filepath.Join(cloneSrc, "unselected.dat"), []byte("race\n"), 0o644)
	})
	var log bytes.Buffer
	if _, err := place(t, src, dst, false, &log); err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "selected.dat")); got != "selected\n" {
		t.Fatalf("selected = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "unselected.dat"))
	assertNoStaging(t, dst)
}

func TestPlaceDirCloneRaceDeletedSelected(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("directory clone is darwin only")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	writeFile(t, filepath.Join(src, "payload", "a.dat"), "aaa\n")
	writeFile(t, filepath.Join(src, "payload", "b.dat"), "bbb\n")
	stubDirCloneRace(t, func(cloneSrc string) {
		_ = os.Remove(filepath.Join(cloneSrc, "b.dat"))
	})
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 0 {
		t.Fatalf("files = %d want 0 after race fallback failure", res.Files)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "a.dat"))
	assertNoStaging(t, dst)
}
func TestPlaceSkipsEscapingSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	payloadDir := filepath.Join(src, "payload")
	writeFile(t, filepath.Join(payloadDir, "safe.dat"), "safe\n")
	outside := filepath.Join(filepath.Dir(src), "outside.bin")
	writeFile(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(payloadDir, "abs_escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "outside.bin"), filepath.Join(payloadDir, "rel_escape")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "safe.dat")); got != "safe\n" {
		t.Fatalf("safe = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "abs_escape"))
	assertAbsent(t, filepath.Join(dst, "payload", "rel_escape"))
	if res.Files != 1 || res.Skipped != 2 {
		t.Fatalf("files=%d skipped=%d want 1/2 log=%q", res.Files, res.Skipped, log.String())
	}
	if got := strings.Count(log.String(), "target outside source tree"); got != 2 {
		t.Fatalf("outside warnings = %d want 2 log=%q", got, log.String())
	}
}

func TestQualifyDirCloneRejectsEscapingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink checks require unix")
	}
	src := t.TempDir()
	top := "payload"
	srcTop := filepath.Join(src, top)
	if err := os.MkdirAll(srcTop, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(srcTop, "safe.dat"), "safe\n")
	outside := filepath.Join(filepath.Dir(src), "outside.bin")
	writeFile(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(srcTop, "escape")); err != nil {
		t.Fatal(err)
	}
	rels := []string{"payload/escape", "payload/safe.dat"}
	ok, _, _, _, err := qualifyDirCloneParallel(context.Background(), engine.New(), src, top, rels, map[string]string{})
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("dir clone qualified with escaping symlink")
	}
}

func TestPlaceSkipsSymlinkLoopsAndBrokenLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	payloadDir := filepath.Join(src, "payload")
	writeFile(t, filepath.Join(payloadDir, "safe.dat"), "safe\n")
	if err := os.Symlink("loop_b", filepath.Join(payloadDir, "loop_a")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("loop_a", filepath.Join(payloadDir, "loop_b")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing-inside.dat", filepath.Join(payloadDir, "broken_inside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "..", "missing-outside.dat"), filepath.Join(payloadDir, "broken_outside")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "safe.dat")); got != "safe\n" {
		t.Fatalf("safe = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "loop_a"))
	assertAbsent(t, filepath.Join(dst, "payload", "loop_b"))
	assertAbsent(t, filepath.Join(dst, "payload", "broken_outside"))
	target, err := os.Readlink(filepath.Join(dst, "payload", "broken_inside"))
	if err != nil || target != "missing-inside.dat" {
		t.Fatalf("broken_inside = %q err %v", target, err)
	}
	if res.Files != 1 || res.Skipped != 3 {
		t.Fatalf("files=%d skipped=%d want 1/3 log=%q", res.Files, res.Skipped, log.String())
	}
	if !strings.Contains(log.String(), "symlink loop") {
		t.Fatalf("no loop warning log=%q", log.String())
	}
}

func TestPlaceSkipsTopLevelEscapingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "escape\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "escape\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	outside := filepath.Join(t.TempDir(), "outside.bin")
	writeFile(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(src, "escape")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	assertAbsent(t, filepath.Join(dst, "escape"))
	if res.Files != 0 || res.Skipped != 1 {
		t.Fatalf("files=%d skipped=%d want 0/1 log=%q", res.Files, res.Skipped, log.String())
	}
	if !strings.Contains(log.String(), "target outside source tree") {
		t.Fatalf("no outside warning log=%q", log.String())
	}
}

func TestPlaceSkipsChainedEscapingSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink checks require unix")
	}
	src := filepath.Join(t.TempDir(), "src")
	dst := filepath.Join(t.TempDir(), "dst")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	initRepo(t, src)
	writeFile(t, filepath.Join(src, ".gitignore"), "payload/\n")
	writeFile(t, filepath.Join(src, ".worktreeinclude"), "payload/\n")
	writeFile(t, filepath.Join(src, "tracked.txt"), "tracked\n")
	commitAll(t, src)
	payloadDir := filepath.Join(src, "payload")
	writeFile(t, filepath.Join(payloadDir, "safe.dat"), "safe\n")
	outside := filepath.Join(filepath.Dir(src), "outside.bin")
	writeFile(t, outside, "secret\n")
	if err := os.Symlink(outside, filepath.Join(payloadDir, "outer")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("outer", filepath.Join(payloadDir, "mid")); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	if got := readDest(t, filepath.Join(dst, "payload", "safe.dat")); got != "safe\n" {
		t.Fatalf("safe = %q", got)
	}
	assertAbsent(t, filepath.Join(dst, "payload", "mid"))
	assertAbsent(t, filepath.Join(dst, "payload", "outer"))
	if res.Files != 1 || res.Skipped != 2 {
		t.Fatalf("files=%d skipped=%d want 1/2 log=%q", res.Files, res.Skipped, log.String())
	}
	if got := strings.Count(log.String(), "target outside source tree"); got != 2 {
		t.Fatalf("outside warnings = %d want 2 log=%q", got, log.String())
	}
}

func joinZ(recs ...string) []byte {
	var b []byte
	for _, r := range recs {
		b = append(b, r...)
		b = append(b, 0)
	}
	return b
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestMergeIntersectionZ(t *testing.T) {
	cases := []struct {
		name string
		a, b []string
		want []string
	}{
		{"sorted intersection", []string{"a.txt", "dir/b.txt", "z.txt"}, []string{"a.txt", "dir/b.txt", "m.txt"}, []string{"a.txt", "dir/b.txt"}},
		{"empty left", nil, []string{"a.txt"}, nil},
		{"empty right", []string{"a.txt"}, nil, nil},
		{"both empty", nil, nil, nil},
		{"disjoint", []string{"a.txt"}, []string{"b.txt"}, nil},
		{"identical", []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"}, []string{"a.txt", "b.txt"}},
		{"nested prefixes", []string{"mod/a", "mod/b", "mod-other/c"}, []string{"mod/b", "mod-other/c", "mod2/d"}, []string{"mod/b", "mod-other/c"}},
	}
	for _, tc := range cases {
		got := mergeIntersectionZ(joinZ(tc.a...), joinZ(tc.b...))
		if !sameStrings(got, tc.want) {
			t.Fatalf("%s: got %q want %q", tc.name, got, tc.want)
		}
		seen := map[string]bool{}
		for _, s := range got {
			if seen[s] {
				t.Fatalf("%s: duplicate in output %q", tc.name, got)
			}
			seen[s] = true
		}
	}
}

func TestMapIntersectionZUnsortedFallback(t *testing.T) {
	a := joinZ("z.txt", "a.txt", "m.txt", "a.txt")
	b := joinZ("m.txt", "a.txt", "q.txt")
	if isSortedZ(a) {
		t.Fatal("a must be unsorted for this test")
	}
	got := mapIntersectionZ(a, b)
	want := []string{"a.txt", "m.txt"}
	if !sameStrings(got, want) {
		t.Fatalf("fallback got %q want %q", got, want)
	}
	if !isSortedZ(joinZ("a.txt", "b.txt")) {
		t.Fatal("sorted input must pass isSortedZ")
	}
	if isSortedZ(joinZ("b.txt", "a.txt")) {
		t.Fatal("descending input must fail isSortedZ")
	}
}
