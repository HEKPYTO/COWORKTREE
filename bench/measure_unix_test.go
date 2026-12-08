//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFreeBytesPathWithSpaces(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "My Disk", "runs dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	n, err := freeBytes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("free bytes must be positive for a path with spaces")
	}
}
