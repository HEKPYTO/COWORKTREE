package seed

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"coworktree/internal/gitx"
)

func TestAddReclaimsAbandonedLockedSeed(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-abandoned")
	srcRepo := gitx.New(repo)
	if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", "abandoned", false, false, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dst, "tracked.txt"), "tracked\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "abandoned"}); err != nil {
		t.Fatalf("reclaiming add: %v", err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("recovered status not clean: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("tracked = %q", data)
	}
	branch, locked, registered := registeredWorktreeState(context.Background(), srcRepo, dst)
	if !registered || locked || branch != "abandoned" {
		t.Fatalf("state branch=%q locked=%v registered=%v", branch, locked, registered)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestAddPreservesLockedWorktreeWithoutMarker(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-manual")
	runGit(t, repo, "worktree", "add", "--lock", "-b", "manualbr", dst, "HEAD")
	writeFile(t, filepath.Join(dst, "manual.txt"), "keep\n")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "other"}); err == nil {
		t.Fatal("expected add over locked worktree to fail")
	}
	data, err := os.ReadFile(filepath.Join(dst, "manual.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep\n" {
		t.Fatalf("manual file = %q", data)
	}
	if out := runGit(t, repo, "branch", "--list", "manualbr"); strings.TrimSpace(out) == "" {
		t.Fatal("manual branch deleted")
	}
	_, locked, registered := registeredWorktreeState(context.Background(), gitx.New(repo), dst)
	if !registered || !locked {
		t.Fatalf("manual worktree disturbed: locked=%v registered=%v", locked, registered)
	}
}
