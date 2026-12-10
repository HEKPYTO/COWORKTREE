package lifecycle

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"coworktree/internal/seed"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	if r, err := filepath.EvalSymlinks(path); err == nil {
		return r
	}
	return filepath.Clean(path)
}

func findRow(t *testing.T, rows []Row, path string) Row {
	t.Helper()
	want := resolved(t, path)
	for _, row := range rows {
		if resolved(t, row.Path) == want {
			return row
		}
	}
	t.Fatalf("no row for %s in %+v", path, rows)
	return Row{}
}

func TestParsePorcelainZ(t *testing.T) {
	data := []byte("worktree /tmp/main\x00HEAD 0123456789abcdef\x00branch refs/heads/main\x00\x00worktree /tmp/det\x00HEAD fedcba9876543210\x00detached\x00\x00worktree /tmp/bare\x00bare\x00\x00")
	rows := ParsePorcelainZ(data)
	if len(rows) != 3 {
		t.Fatalf("rows = %d want 3", len(rows))
	}
	if rows[0].Path != "/tmp/main" || rows[0].Branch != "main" || rows[0].Head != "0123456789abcdef" {
		t.Fatalf("row0 = %+v", rows[0])
	}
	if !rows[1].Detached || rows[1].Branch != "" {
		t.Fatalf("row1 = %+v", rows[1])
	}
	if rows[1].Label() != "detached:fedcba9" {
		t.Fatalf("label1 = %q", rows[1].Label())
	}
	if !rows[2].Bare {
		t.Fatalf("row2 = %+v", rows[2])
	}
}

func TestParsePorcelainZLocked(t *testing.T) {
	data := []byte("worktree /tmp/locked1\x00HEAD 0123456789abcdef\x00branch refs/heads/locked1\x00locked\x00\x00worktree /tmp/locked2\x00HEAD fedcba9876543210\x00branch refs/heads/locked2\x00locked some reason\x00\x00worktree /tmp/open\x00HEAD 1111111111111111\x00branch refs/heads/open\x00\x00")
	rows := ParsePorcelainZ(data)
	if len(rows) != 3 {
		t.Fatalf("rows = %d want 3", len(rows))
	}
	if !rows[0].Locked || rows[0].Path != "/tmp/locked1" || rows[0].Branch != "locked1" || rows[0].Head != "0123456789abcdef" {
		t.Fatalf("row0 = %+v", rows[0])
	}
	if !rows[1].Locked || rows[1].Path != "/tmp/locked2" || rows[1].Branch != "locked2" || rows[1].Head != "fedcba9876543210" {
		t.Fatalf("row1 = %+v", rows[1])
	}
	if rows[2].Locked {
		t.Fatalf("row2 = %+v", rows[2])
	}
}

func TestListSizesCoworktreeFixture(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	runGit(t, repo, "config", "core.autocrlf", "false")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	big := make([]byte, 8192)
	for i := range big {
		big[i] = byte(i % 251)
	}
	if err := os.WriteFile(filepath.Join(repo, "big.bin"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "a.txt", "big.bin")
	runGit(t, repo, "commit", "-q", "-m", "init")
	linked := filepath.Join(t.TempDir(), "linked")
	if _, err := seed.Add(context.Background(), repo, seed.Request{Path: linked, Branch: "sizetest"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "a.txt"), []byte("divergent-content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", filepath.Join(linked, "link")); err != nil {
		t.Fatal(err)
	}
	rows, err := List(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d want 2: %+v", len(rows), rows)
	}
	main := findRow(t, rows, repo)
	if main.Apparent != 6+8192 {
		t.Fatalf("main apparent = %d want %d", main.Apparent, 6+8192)
	}
	if main.Branch == "" {
		t.Fatalf("main branch empty: %+v", main)
	}
	link := findRow(t, rows, linked)
	if link.Branch != "sizetest" {
		t.Fatalf("linked branch = %q", link.Branch)
	}
	wantLinked := int64(18 + 8192)
	if runtime.GOOS != "windows" {
		wantLinked += 5
	}
	if link.Apparent != wantLinked {
		t.Fatalf("linked apparent = %d want %d", link.Apparent, wantLinked)
	}
	for _, row := range rows {
		if row.Disk > row.Apparent+3*4096 {
			t.Fatalf("disk %d exceeds apparent %d by over 3 blocks", row.Disk, row.Apparent)
		}
	}
	if main.Disk == 0 {
		t.Fatal("main disk is zero")
	}
	out := Format(rows)
	if !strings.HasPrefix(out, "path\tbranch.head\tapparent_bytes\tdisk_bytes\n") {
		t.Fatalf("format header = %q", out)
	}
	if want := fmt.Sprintf("\tsizetest\t%d\t", wantLinked); !strings.Contains(out, want) {
		t.Fatalf("format missing linked row: %q", out)
	}
}
