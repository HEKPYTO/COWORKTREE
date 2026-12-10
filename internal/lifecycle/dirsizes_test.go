package lifecycle

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDirSizesCrossesFlushThreshold(t *testing.T) {
	root := t.TempDir()
	const fileCount = 2100
	var literal int64
	for i := 0; i < fileCount; i++ {
		size := i % 13
		name := fmt.Sprintf("f%04d.txt", i)
		if err := os.WriteFile(filepath.Join(root, name), []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
		literal += int64(size)
	}
	link := filepath.Join(root, "link.txt")
	if runtime.GOOS != "windows" {
		if err := os.Symlink("f0000.txt", link); err != nil {
			t.Fatal(err)
		}
		info, err := os.Lstat(link)
		if err != nil {
			t.Fatal(err)
		}
		literal += info.Size()
	}
	writeErr := os.MkdirAll(filepath.Join(root, ".git"), 0o755)
	if writeErr != nil {
		t.Fatal(writeErr)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "junk.bin"), []byte(strings.Repeat("g", 4096)), 0o644); err != nil {
		t.Fatal(err)
	}
	var wantApparent, wantDisk int64
	gitEntry := filepath.Join(root, ".git")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if path == gitEntry {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		wantApparent += info.Size()
		wantDisk += diskBytes(info)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	gotApparent, gotDisk := DirSizes(root)
	if gotApparent != literal {
		t.Fatalf("apparent = %d, want literal %d", gotApparent, literal)
	}
	if gotApparent != wantApparent {
		t.Fatalf("apparent = %d, want serial sum %d", gotApparent, wantApparent)
	}
	if gotDisk != wantDisk {
		t.Fatalf("disk = %d, want serial sum %d", gotDisk, wantDisk)
	}
}
