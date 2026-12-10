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
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\nabandoned\n"), 0o644); err != nil {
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

func TestAddReclaimsAbandonedUnlockedSeed(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-unlocked")
	srcRepo := gitx.New(repo)
	if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", "abandoned2", false, false, false); err != nil {
		t.Fatal(err)
	}
	if err := srcRepo.WorktreeUnlock(context.Background(), dst); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\nabandoned2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "abandoned2"}); err != nil {
		t.Fatalf("reclaiming add: %v", err)
	}
	if out := runGit(t, dst, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Fatalf("recovered status not clean: %q", out)
	}
	if _, err := os.Stat(filepath.Join(dst, "partial.txt")); !os.IsNotExist(err) {
		t.Fatalf("partial file remains: %v", err)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestAddReclaimsKillDuringRegistration(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-killreg")
	runGit(t, repo, "branch", "killreg", "HEAD")
	writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\nkillreg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "killreg"}); err != nil {
		t.Fatalf("reclaiming add: %v", err)
	}
	if out := runGit(t, dst, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Fatalf("recovered status not clean: %q", out)
	}
	if _, err := os.Stat(filepath.Join(dst, "partial.txt")); !os.IsNotExist(err) {
		t.Fatalf("partial file from killed attempt remains: %v", err)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestReclaimPreexistingDestinationPreservesDirectory(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-preexisting")
	runGit(t, repo, "branch", "orphanbr", "HEAD")
	writeFile(t, filepath.Join(dst, "keep.txt"), "keep\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n1\norphanbr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reclaimAbandonedSeed(context.Background(), gitx.New(repo), dst)
	data, err := os.ReadFile(filepath.Join(dst, "keep.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep\n" {
		t.Fatalf("pre-existing destination mutated: %q", data)
	}
	if out := runGit(t, repo, "branch", "--list", "orphanbr"); strings.TrimSpace(out) != "" {
		t.Fatalf("recorded branch remains: %q", out)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestReclaimForcePreexistingBranchPreserved(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-forcekeep")
	runGit(t, repo, "branch", "forcekeep", "HEAD")
	srcRepo := gitx.New(repo)
	if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", "forcekeep", true, false, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("F\n0\nforcekeep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reclaimAbandonedSeed(context.Background(), srcRepo, dst)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination remains: %v", err)
	}
	if out := runGit(t, repo, "branch", "--list", "forcekeep"); strings.TrimSpace(out) == "" {
		t.Fatal("pre-existing force branch deleted")
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestReclaimForceCreatedBranchDeleted(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-forcecreated")
	srcRepo := gitx.New(repo)
	if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", "forcecreated", true, false, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\nforcecreated\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reclaimAbandonedSeed(context.Background(), srcRepo, dst)
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination remains: %v", err)
	}
	if out := runGit(t, repo, "branch", "--list", "forcecreated"); strings.TrimSpace(out) != "" {
		t.Fatalf("branch created by failed force attempt remains: %q", out)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestReclaimCompletedMarkerPreservesWorktree(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-completed")
	srcRepo := gitx.New(repo)
	if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", "donebr", false, false, false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dst, "tracked.txt"), "tracked\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("C\n0\ndonebr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reclaimAbandonedSeed(context.Background(), srcRepo, dst)
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("completed worktree mutated: %q", data)
	}
	if out := runGit(t, repo, "branch", "--list", "donebr"); strings.TrimSpace(out) == "" {
		t.Fatal("completed branch deleted")
	}
	_, locked, registered := registeredWorktreeState(context.Background(), srcRepo, dst)
	if !registered || !locked {
		t.Fatalf("completed worktree disturbed: locked=%v registered=%v", locked, registered)
	}
	if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestReclaimLockFailureKeepsMarker(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "wt-lockfail")
	writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\nlockfailbr\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	badRepo := gitx.New(filepath.Join(t.TempDir(), "not-a-repo"))
	reclaimAbandonedSeed(context.Background(), badRepo, dst)
	if _, err := os.Stat(seedingMarkerPath(dst)); err != nil {
		t.Fatalf("marker must survive failed reclaim: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst, "partial.txt")); err != nil {
		t.Fatalf("destination must survive failed reclaim: %v", err)
	}
}

func TestCleanupLockFailurePreservesDestination(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "wt-cleanlockfail")
	writeFile(t, filepath.Join(dst, "keep.txt"), "keep\n")
	badRepo := gitx.New(filepath.Join(t.TempDir(), "not-a-repo"))
	cleanup(context.Background(), badRepo, dst, []string{"somebranch"}, true)
	data, err := os.ReadFile(filepath.Join(dst, "keep.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep\n" {
		t.Fatalf("destination mutated despite lock failure: %q", data)
	}
}

func TestSeedingMarkerModeForceOnlyForPreexistingBranch(t *testing.T) {
	before := map[string]bool{"existing": true}
	cases := []struct {
		req  Request
		want string
	}{
		{Request{Branch: "existing", BranchForce: true}, "F"},
		{Request{Branch: "fresh", BranchForce: true}, "N"},
		{Request{Branch: "existing"}, "N"},
		{Request{BranchForce: true}, "N"},
		{Request{}, "N"},
	}
	for _, tc := range cases {
		if got := seedingMarkerMode(tc.req, before); got != tc.want {
			t.Fatalf("seedingMarkerMode(%+v) = %q want %q", tc.req, got, tc.want)
		}
	}
}

func TestBranchWouldBeCreated(t *testing.T) {
	before := map[string]bool{"existing": true}
	cases := []struct {
		req  Request
		want bool
	}{
		{Request{Branch: "fresh"}, true},
		{Request{Branch: "existing", BranchForce: true}, false},
		{Request{Branch: "fresh", BranchForce: true}, true},
		{Request{}, true},
		{Request{Detach: true}, false},
		{Request{Branch: "fresh", Detach: true}, true},
	}
	for _, tc := range cases {
		if got := branchWouldBeCreated(tc.req, before); got != tc.want {
			t.Fatalf("branchWouldBeCreated(%+v) = %v want %v", tc.req, got, tc.want)
		}
	}
}

func TestReclaimTornMarkerPreservesPreexistingDestination(t *testing.T) {
	cases := []struct {
		name   string
		marker string
	}{
		{"empty", ""},
		{"mode_only", "N\n"},
		{"garbled_existed", "N\nx\nvictimbr\n"},
		{"unknown_mode", "X\n0\nvictimbr\n"},
		{"truncated_existed", "N\n1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := makeRepo(t)
			dst := filepath.Join(t.TempDir(), "wt-torn")
			runGit(t, repo, "branch", "victimbr", "HEAD")
			writeFile(t, filepath.Join(dst, "sentinel.txt"), "keep\n")
			if err := os.WriteFile(seedingMarkerPath(dst), []byte(tc.marker), 0o644); err != nil {
				t.Fatal(err)
			}
			reclaimAbandonedSeed(context.Background(), gitx.New(repo), dst)
			data, err := os.ReadFile(filepath.Join(dst, "sentinel.txt"))
			if err != nil {
				t.Fatalf("pre-existing destination lost: %v", err)
			}
			if string(data) != "keep\n" {
				t.Fatalf("pre-existing destination mutated: %q", data)
			}
			if out := runGit(t, repo, "branch", "--list", "victimbr"); strings.TrimSpace(out) == "" {
				t.Fatal("branch deleted by reclaim of torn marker")
			}
			if _, err := os.Stat(seedingMarkerPath(dst)); err != nil {
				t.Fatalf("torn marker must be left in place: %v", err)
			}
		})
	}
}
