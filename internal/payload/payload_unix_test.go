//go:build darwin || linux

package payload

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPlacePreservesXattr(t *testing.T) {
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
	xpath := filepath.Join(src, "payload", "x.dat")
	writeFile(t, xpath, "xdata\n")
	if err := unix.Setxattr(xpath, "user.coworktree.test", []byte("yes"), 0); err != nil {
		t.Skipf("setxattr unsupported: %v", err)
	}
	var log bytes.Buffer
	if _, err := place(t, src, dst, false, &log); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, err := unix.Getxattr(filepath.Join(dst, "payload", "x.dat"), "user.coworktree.test", buf)
	if err != nil {
		t.Fatalf("getxattr on clone: %v", err)
	}
	if string(buf[:n]) != "yes" {
		t.Fatalf("xattr = %q", buf[:n])
	}
}

func TestPlaceSparseBlocksOnReflink(t *testing.T) {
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
	if err := os.MkdirAll(filepath.Join(src, "payload"), 0o755); err != nil {
		t.Fatal(err)
	}
	sparsePath := filepath.Join(src, "payload", "sparse.dat")
	f, err := os.Create(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(4 * 1024 * 1024); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	res, err := place(t, src, dst, false, &log)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dst, "payload", "sparse.dat"))
	if err != nil {
		t.Fatal(err)
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Skip("no unix stat")
	}
	if res.Mode.String() == "reflinked" && st.Blocks*512 >= info.Size() {
		t.Fatalf("reflinked sparse occupies %d bytes for %d apparent", st.Blocks*512, info.Size())
	}
}
