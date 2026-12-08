package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHashTreeEqual(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	mk := func(base, rel, content string) {
		p := filepath.Join(base, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(src, "a.txt", "alpha\n")
	mk(dst, "a.txt", "alpha\n")
	mk(src, "sub/b.bin", "beta\n")
	mk(dst, "sub/b.bin", "beta\n")
	if !hashTreeEqual(src, dst) {
		t.Fatal("equal trees must match")
	}
	mk(dst, "sub/b.bin", "wrong\n")
	if hashTreeEqual(src, dst) {
		t.Fatal("differing content must fail")
	}
	mk(dst, "sub/b.bin", "beta\n")
	mk(src, "extra.txt", "extra\n")
	if hashTreeEqual(src, dst) {
		t.Fatal("missing counterpart must fail")
	}
}
