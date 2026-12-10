//go:build !windows

package gitx

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestAttrsProvablyEmptyFIFOInfoAttributes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	infoAttr := filepath.Join(src, ".git", "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(infoAttr), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(infoAttr, 0o644); err != nil {
		t.Skipf("mkfifo unsupported: %v", err)
	}
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("zero-size FIFO info/attributes must disable fast path")
	}
}
