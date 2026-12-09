package seed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

func soakBudget(t *testing.T) (int, time.Duration) {
	t.Helper()
	if os.Getenv("COWORKTREE_SOAK") != "1" {
		t.Skip("soak disabled: set COWORKTREE_SOAK=1")
	}
	iters := 20
	if v := os.Getenv("COWORKTREE_SOAK_ITERATIONS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			t.Fatalf("invalid COWORKTREE_SOAK_ITERATIONS: %q", v)
		}
		iters = n
	}
	limit := 20 * time.Second
	if v := os.Getenv("COWORKTREE_SOAK_SECONDS"); v != "" {
		n, err := strconv.ParseFloat(v, 64)
		if err != nil || n <= 0 {
			t.Fatalf("invalid COWORKTREE_SOAK_SECONDS: %q", v)
		}
		limit = time.Duration(n * float64(time.Second))
	}
	return iters, limit
}

func soakLoop(t *testing.T, name string, fn func(t *testing.T, i int)) {
	t.Helper()
	iters, limit := soakBudget(t)
	deadline := time.Now().Add(limit)
	for i := range iters {
		if time.Now().After(deadline) {
			t.Logf("%s: stopped after %d of %d iterations at %s", name, i, iters, limit)
			return
		}
		fn(t, i)
	}
}

func soakStaging(t *testing.T, dst string) {
	t.Helper()
	staging, err := filepath.Glob(filepath.Join(filepath.Dir(dst), ".coworktree-stage-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(staging) != 0 {
		t.Fatalf("staging remains: %v", staging)
	}
}

func soakAdmin(t *testing.T, repo string, names ...string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	want := make(map[string]bool, len(names))
	for _, name := range names {
		want[name] = true
	}
	if len(entries) != len(want) {
		t.Fatalf("admin entries = %d want %d", len(entries), len(want))
	}
	for _, e := range entries {
		if !want[e.Name()] {
			t.Fatalf("unexpected admin entry: %s", e.Name())
		}
	}
}

func soakLocks(t *testing.T, repo, dst string) {
	t.Helper()
	paths := []string{dst + ".coworktree-lock", filepath.Join(repo, ".git", "coworktree-worktree.lock")}
	for _, path := range paths {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		if err := lockFile(f); err != nil {
			_ = f.Close()
			t.Fatalf("lock still held: %s: %v", path, err)
		}
		if err := unlockFile(f); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
		_ = f.Close()
	}
}

func soakBranches(t *testing.T, repo string, want ...string) {
	t.Helper()
	head := strings.TrimSpace(runGit(t, repo, "symbolic-ref", "--short", "HEAD"))
	expected := append([]string{head}, want...)
	got := strings.Fields(runGit(t, repo, "for-each-ref", "--format=%(refname:short)", "refs/heads/"))
	sort.Strings(got)
	sort.Strings(expected)
	if len(got) != len(expected) {
		t.Fatalf("branches = %v want %v", got, expected)
	}
	for i := range expected {
		if got[i] != expected[i] {
			t.Fatalf("branches = %v want %v", got, expected)
		}
	}
}

func soakClean(t *testing.T, repo string, dsts ...string) {
	t.Helper()
	names := make([]string, 0, len(dsts))
	for _, dst := range dsts {
		if out := runGit(t, dst, "status", "--porcelain"); strings.TrimSpace(out) != "" {
			t.Fatalf("destination not clean: %q", out)
		}
		if _, err := os.Stat(seedingMarkerPath(dst)); !os.IsNotExist(err) {
			t.Fatalf("seeding marker remains: %v", err)
		}
		soakStaging(t, dst)
		soakLocks(t, repo, dst)
		names = append(names, filepath.Base(dst))
	}
	soakAdmin(t, repo, names...)
}

func soakNoRemains(t *testing.T, repo, dst, branch string) {
	t.Helper()
	assertNoRemains(t, repo, dst, branch)
	soakLocks(t, repo, dst)
}

func TestSoakConcurrentDistinctPaths(t *testing.T) {
	soakLoop(t, "concurrent distinct", func(t *testing.T, i int) {
		repo := makeRepo(t)
		parent := t.TempDir()
		dsts := []string{filepath.Join(parent, "wt-a"), filepath.Join(parent, "wt-b")}
		prefix := "soak-distinct-" + strconv.Itoa(i) + "-"
		branches := []string{prefix + "a", prefix + "b"}
		errs := make([]error, len(dsts))
		var wg sync.WaitGroup
		for j := range dsts {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				_, errs[j] = Add(context.Background(), repo, Request{Path: dsts[j], Branch: branches[j]})
			}(j)
		}
		wg.Wait()
		for j, err := range errs {
			if err != nil {
				t.Fatalf("concurrent add %s: %v", dsts[j], err)
			}
			data, err := os.ReadFile(filepath.Join(dsts[j], "tracked.txt"))
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != "tracked\n" {
				t.Fatalf("tracked = %q", data)
			}
		}
		soakClean(t, repo, dsts...)
		soakBranches(t, repo, branches...)
	})
}

func TestSoakConcurrentSamePath(t *testing.T) {
	soakLoop(t, "concurrent same path", func(t *testing.T, i int) {
		repo := makePayloadRepo(t)
		dst := filepath.Join(t.TempDir(), "wt-same")
		prefix := "soak-same-" + strconv.Itoa(i) + "-"
		branches := []string{prefix + "a", prefix + "b"}
		errs := make([]error, len(branches))
		var wg sync.WaitGroup
		for j := range branches {
			wg.Add(1)
			go func(j int) {
				defer wg.Done()
				_, errs[j] = Add(context.Background(), repo, Request{Path: dst, Branch: branches[j]})
			}(j)
		}
		wg.Wait()
		winner := -1
		for j, err := range errs {
			if err == nil {
				if winner != -1 {
					t.Fatalf("both adds succeeded: %v", errs)
				}
				winner = j
			}
		}
		if winner == -1 {
			t.Fatalf("no add succeeded: %v", errs)
		}
		soakClean(t, repo, dst)
		payload, err := os.ReadFile(filepath.Join(dst, "payload", "env.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(payload) != "env\n" {
			t.Fatalf("payload = %q", payload)
		}
		soakBranches(t, repo, branches[winner])
	})
}

func soakInterruptOnce(t *testing.T, phase string, i int) {
	t.Helper()
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	branch := "soak-int-" + strconv.Itoa(i) + "-" + phase
	switch phase {
	case "clone":
		orig := cloneDirQualifiedFn
		cloneDirQualifiedFn = func(eng engine.Engine, srcRoot, dstRoot string, rels []string) (engine.Stats, error) {
			stats, err := eng.CloneDirQualified(srcRoot, dstRoot, rels)
			cancel()
			if err == nil {
				return stats, errors.New("soak clone interrupt")
			}
			return stats, err
		}
		defer func() { cloneDirQualifiedFn = orig }()
	case "refresh":
		orig := afterClone
		afterClone = func(string) { cancel() }
		defer func() { afterClone = orig }()
	case "registration":
		orig := worktreeAddFn
		worktreeAddFn = func(cctx context.Context, r gitx.Repo, path, commit, branchName string, branchForce, detach, force bool) error {
			err := orig(cctx, r, path, commit, branchName, branchForce, detach, force)
			cancel()
			return err
		}
		defer func() { worktreeAddFn = orig }()
	}
	if _, err := Add(ctx, repo, Request{Path: dst, Branch: branch}); err == nil {
		t.Fatalf("%s: expected interrupt failure", phase)
	}
	soakNoRemains(t, repo, dst, branch)
	soakBranches(t, repo)
}

func TestSoakInterruptCloneRefreshRegistration(t *testing.T) {
	phases := []string{"clone", "refresh", "registration"}
	soakLoop(t, "interrupt", func(t *testing.T, i int) {
		soakInterruptOnce(t, phases[i%len(phases)], i)
	})
}

func soakRecoverOnce(t *testing.T, kind string, i int) {
	t.Helper()
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	branch := "soak-rec-" + strconv.Itoa(i) + "-" + kind
	srcRepo := gitx.New(repo)
	switch kind {
	case "locked", "unlocked":
		if err := srcRepo.WorktreeAddNoCheckoutLocked(context.Background(), dst, "HEAD", branch, false, false, false); err != nil {
			t.Fatal(err)
		}
		if kind == "unlocked" {
			if err := srcRepo.WorktreeUnlock(context.Background(), dst); err != nil {
				t.Fatal(err)
			}
		}
		writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
	case "registration", "stale-lock":
		runGit(t, repo, "branch", branch, "HEAD")
		writeFile(t, filepath.Join(dst, "partial.txt"), "partial\n")
		if kind == "stale-lock" {
			f, err := os.OpenFile(dst+".coworktree-lock", os.O_CREATE|os.O_RDWR, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			if err := lockFile(f); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
			if err := unlockFile(f); err != nil {
				_ = f.Close()
				t.Fatal(err)
			}
			_ = f.Close()
		}
	case "orphan-marker":
	}
	if err := os.WriteFile(seedingMarkerPath(dst), []byte("N\n0\n"+branch+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: branch}); err != nil {
		t.Fatalf("%s: reclaim add: %v", kind, err)
	}
	soakClean(t, repo, dst)
	soakBranches(t, repo, branch)
}

func TestSoakKillStaleLockAndOrphanRecovery(t *testing.T) {
	kinds := []string{"locked", "unlocked", "registration", "stale-lock", "orphan-marker"}
	soakLoop(t, "recovery", func(t *testing.T, i int) {
		soakRecoverOnce(t, kinds[i%len(kinds)], i)
	})
}
