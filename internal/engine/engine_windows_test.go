//go:build windows

package engine

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWindowsDuplicateExtentsShape(t *testing.T) {
	if windows.FSCTL_DUPLICATE_EXTENTS_TO_FILE != 0x098344 {
		t.Fatalf("FSCTL = %#x want 0x098344", windows.FSCTL_DUPLICATE_EXTENTS_TO_FILE)
	}
	if got := unsafe.Sizeof(duplicateExtentsData{}); got != 32 {
		t.Fatalf("duplicateExtentsData size = %d want 32", got)
	}
}

func TestWindowsCloneFileContent(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.bin")
	payload := make([]byte, 8192)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "dst.bin")
	if err := New().CloneFile(src, dst, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(payload) {
		t.Fatalf("size = %d want %d", len(got), len(payload))
	}
	for i := range payload {
		if got[i] != payload[i] {
			t.Fatalf("byte %d differs", i)
		}
	}
}
