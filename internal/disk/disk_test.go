package disk

import (
	"path/filepath"
	"testing"
)

func TestFreeExistingDir(t *testing.T) {
	n, err := Free(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("free bytes is zero")
	}
}

func TestFreeMissingPath(t *testing.T) {
	_, err := Free(filepath.Join(t.TempDir(), "does-not-exist"))
	if err == nil {
		t.Fatal("expected error for missing path")
	}
}
