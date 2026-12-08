//go:build darwin

package engine

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestCloneQualifiedPreservesXattr(t *testing.T) {
	root := t.TempDir()
	srcRoot := filepath.Join(root, "repo")
	src := filepath.Join(srcRoot, "src")
	mtime := time.Unix(1700000000, 0)
	rels := make([]string, 0, 128)
	for i := range 128 {
		name := "f" + strconv.Itoa(i)
		writeSrc(t, filepath.Join(src, name), "x", 0o644, mtime)
		rels = append(rels, "src/"+name)
	}
	tagged := filepath.Join(src, "f0")
	if err := unix.Setxattr(tagged, "user.coworktree.dirclone", []byte("yes"), 0); err != nil {
		t.Skipf("xattrs unsupported here: %v", err)
	}
	dst := filepath.Join(root, "dst")
	stats, err := CloneQualified(New(), srcRoot, dst, rels)
	if err != nil {
		t.Skipf("dir clone unsupported here: %v", err)
	}
	if stats.Mode != Reflinked || stats.Files != 128 {
		t.Fatalf("stats = %+v", stats)
	}
	buf := make([]byte, 16)
	n, err := unix.Getxattr(filepath.Join(dst, "src", "f0"), "user.coworktree.dirclone", buf)
	if err != nil {
		t.Fatalf("getxattr on qualified dir clone: %v", err)
	}
	if string(buf[:n]) != "yes" {
		t.Fatalf("xattr = %q", buf[:n])
	}
}

func TestCloneDirModePreservesTree(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src")
	sub := filepath.Join(src, "sub")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	mtime := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	writeSrc(t, filepath.Join(sub, "exec.sh"), "hi\n", 0o755, mtime)
	writeSrc(t, filepath.Join(src, "plain.txt"), "plain\n", 0o640, mtime)
	if err := os.Symlink("plain.txt", filepath.Join(src, "link_rel")); err != nil {
		t.Fatal(err)
	}
	sparsePath := filepath.Join(src, "sparse.dat")
	sf, err := os.Create(sparsePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := sf.Truncate(4 * 1024 * 1024); err != nil {
		t.Fatal(err)
	}
	if err := sf.Close(); err != nil {
		t.Fatal(err)
	}
	xerr := unix.Setxattr(filepath.Join(sub, "exec.sh"), "user.coworktree.test", []byte("yes"), 0)
	dst := filepath.Join(dir, "dst")
	mode, err := CloneDirMode(New(), src, dst)
	if err != nil {
		t.Skipf("dir clone unsupported here: %v", err)
	}
	if mode != Reflinked {
		t.Fatalf("mode = %v want reflinked", mode)
	}
	execInfo, err := os.Stat(filepath.Join(dst, "sub", "exec.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if execInfo.Mode().Perm() != 0o755 {
		t.Fatalf("exec mode = %o want 0755", execInfo.Mode().Perm())
	}
	if !execInfo.ModTime().Equal(mtime) {
		t.Fatalf("exec mtime = %v want %v", execInfo.ModTime(), mtime)
	}
	plainInfo, err := os.Stat(filepath.Join(dst, "plain.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if plainInfo.Mode().Perm() != 0o640 {
		t.Fatalf("plain mode = %o want 0640", plainInfo.Mode().Perm())
	}
	target, err := os.Readlink(filepath.Join(dst, "link_rel"))
	if err != nil || target != "plain.txt" {
		t.Fatalf("link_rel = %q err %v", target, err)
	}
	sparseInfo, err := os.Stat(filepath.Join(dst, "sparse.dat"))
	if err != nil {
		t.Fatal(err)
	}
	if sparseInfo.Size() != 4*1024*1024 {
		t.Fatalf("sparse size = %d", sparseInfo.Size())
	}
	if st, ok := sparseInfo.Sys().(*syscall.Stat_t); ok {
		if st.Blocks*512 >= sparseInfo.Size() {
			t.Fatalf("reflinked sparse occupies %d bytes", st.Blocks*512)
		}
	}
	if xerr == nil {
		buf := make([]byte, 16)
		n, err := unix.Getxattr(filepath.Join(dst, "sub", "exec.sh"), "user.coworktree.test", buf)
		if err != nil {
			t.Fatalf("getxattr on dir clone: %v", err)
		}
		if string(buf[:n]) != "yes" {
			t.Fatalf("xattr = %q", buf[:n])
		}
	}
	subInfo, err := os.Stat(filepath.Join(dst, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	if subInfo.Mode().Perm() != 0o750 {
		t.Fatalf("sub mode = %o want 0750", subInfo.Mode().Perm())
	}
}

func TestCloneDirModeMissingSource(t *testing.T) {
	dir := t.TempDir()
	if _, err := CloneDirMode(New(), filepath.Join(dir, "missing"), filepath.Join(dir, "dst")); err == nil {
		t.Fatal("missing source must fail dir clone")
	}
}
