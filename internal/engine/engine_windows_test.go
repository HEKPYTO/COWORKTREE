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
	if _, err := CloneFileMode(New(), src, dst, 0o644); err != nil {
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

func TestWindowsQualifiedCloneLabelAndSpaces(t *testing.T) {
	base := t.TempDir()
	srcRoot := filepath.Join(base, "src root")
	dstRoot := filepath.Join(base, "dst root")
	if err := os.MkdirAll(filepath.Join(srcRoot, "sub dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		"a.txt":         []byte("alpha\n"),
		"sub dir/b.txt": []byte("beta\n"),
	}
	var rels []string
	for rel, data := range files {
		rels = append(rels, rel)
		if err := os.WriteFile(filepath.Join(srcRoot, rel), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	probeErr := New().Probe(dstRoot)
	stats, err := New().CloneDirQualified(srcRoot, dstRoot, rels)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 2 {
		t.Fatalf("files = %d want 2", stats.Files)
	}
	if probeErr != nil && stats.Mode != FullCopy {
		t.Fatalf("probe failed but mode = %v want full copy", stats.Mode)
	}
	if probeErr == nil && stats.Mode != Reflinked && stats.Mode != FullCopy {
		t.Fatalf("mode = %v", stats.Mode)
	}
	for rel, data := range files {
		got, err := os.ReadFile(filepath.Join(dstRoot, rel))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(data) {
			t.Fatalf("%s = %q want %q", rel, got, data)
		}
	}
}

func TestWindowsCloneFileLongPathAndFallback(t *testing.T) {
	base := t.TempDir()
	srcDir := filepath.Join(base, "space dir", "source")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(srcDir, "payload.bin")
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte(i % 241)
	}
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	longDir := base
	for i := 0; i != 6; i++ {
		longDir = filepath.Join(longDir, "segment-with-some-length-0123456789")
	}
	if err := os.MkdirAll(longDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(longDir, "dst.bin")
	if _, err := CloneFileMode(New(), src, dst, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(data) {
		t.Fatalf("size = %d want %d", len(got), len(data))
	}
	for i := range data {
		if got[i] != data[i] {
			t.Fatalf("byte %d differs", i)
		}
	}
}

func TestWindowsCopyFullFileContent(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "full src.bin")
	dst := filepath.Join(dir, "full dst.bin")
	data := []byte("full-copy-payload\n")
	if err := os.WriteFile(src, data, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := copyFullFile(src, dst, 0o644, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("got = %q want %q", got, data)
	}
}
