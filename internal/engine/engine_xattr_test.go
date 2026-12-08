//go:build darwin || linux

package engine

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestCloneFilePreservesXattr(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	writeSrc(t, src, "data\n", 0o644, time.Now())
	if err := unix.Setxattr(src, "user.coworktree.test", []byte("yes"), 0); err != nil {
		t.Skipf("setxattr unsupported: %v", err)
	}
	dst := filepath.Join(dir, "dst.txt")
	if _, err := CloneFileMode(New(), src, dst, 0o644); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	n, err := unix.Getxattr(dst, "user.coworktree.test", buf)
	if err != nil {
		t.Skipf("getxattr unsupported on clone: %v", err)
	}
	if string(buf[:n]) != "yes" {
		t.Fatalf("xattr = %q", buf[:n])
	}
}
