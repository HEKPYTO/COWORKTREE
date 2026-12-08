package seed

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"coworktree/internal/engine"
	"coworktree/internal/gitx"
)

func assertNoRemains(t *testing.T, repo, dst, branch string) {
	t.Helper()
	if _, err := os.Lstat(dst); !os.IsNotExist(err) {
		t.Fatalf("destination remains: %s (err=%v)", dst, err)
	}
	if branch != "" {
		out := runGit(t, repo, "branch", "--list", branch)
		if strings.TrimSpace(out) != "" {
			t.Fatalf("branch remains: %s: %q", branch, out)
		}
	}
	staging, err := filepath.Glob(filepath.Join(filepath.Dir(dst), ".coworktree-stage-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(staging) != 0 {
		t.Fatalf("staging remains: %v", staging)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(dst) {
			t.Fatalf("stale worktree admin entry remains: %s", e.Name())
		}
	}
}

func TestAddFailureAfterRegistrationCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	orig := worktreeAddFn
	worktreeAddFn = func(ctx context.Context, r gitx.Repo, path, commit, branch string, branchForce, detach, force bool) error {
		if err := orig(ctx, r, path, commit, branch, branchForce, detach, force); err != nil {
			return err
		}
		return errors.New("injected post-registration add failure")
	}
	t.Cleanup(func() { worktreeAddFn = orig })
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "regfail"}); err == nil {
		t.Fatal("expected post-registration add failure")
	}
	assertNoRemains(t, repo, dst, "regfail")
}
func TestAddInterruptAfterRegistrationCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orig := worktreeAddFn
	worktreeAddFn = func(cctx context.Context, r gitx.Repo, path, commit, branch string, branchForce, detach, force bool) error {
		err := orig(cctx, r, path, commit, branch, branchForce, detach, force)
		cancel()
		return err
	}
	t.Cleanup(func() { worktreeAddFn = orig })
	if _, err := Add(ctx, repo, Request{Path: dst, Branch: "regcancel"}); err == nil {
		t.Fatal("expected interrupt after registration to fail")
	}
	assertNoRemains(t, repo, dst, "regcancel")
}
func TestIsRegisteredWorktreeParsesPorcelainZ(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-registered")
	runGit(t, repo, "worktree", "add", "--detach", dst, "HEAD")
	if !isRegisteredWorktree(context.Background(), gitx.New(repo), dst) {
		t.Fatal("registered worktree not detected")
	}
	missing := filepath.Join(t.TempDir(), "wt-absent")
	if isRegisteredWorktree(context.Background(), gitx.New(repo), missing) {
		t.Fatal("absent worktree reported registered")
	}
}

func TestAddInterruptDuringCloneCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orig := cloneDirQualifiedFn
	cloneDirQualifiedFn = func(eng engine.Engine, srcRoot, dstRoot string, rels []string) (engine.Stats, error) {
		stats, _ := eng.CloneDirQualified(srcRoot, dstRoot, rels)
		cancel()
		return stats, errors.New("clone interrupted")
	}
	t.Cleanup(func() { cloneDirQualifiedFn = orig })
	if _, err := Add(ctx, repo, Request{Path: dst, Branch: "clonecancel"}); err == nil {
		t.Fatal("expected interrupt during clone to fail")
	}
	assertNoRemains(t, repo, dst, "clonecancel")
}

func TestAddInterruptDuringRefreshCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	orig := afterClone
	afterClone = func(dst string) { cancel() }
	t.Cleanup(func() { afterClone = orig })
	if _, err := Add(ctx, repo, Request{Path: dst, Branch: "refreshcancel"}); err == nil {
		t.Fatal("expected interrupt after clone to fail")
	}
	assertNoRemains(t, repo, dst, "refreshcancel")
}

func TestAddResetFailureCleansUp(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt")
	orig := afterClone
	afterClone = func(dst string) {
		data, err := os.ReadFile(filepath.Join(dst, ".git"))
		if err != nil {
			t.Fatalf("read worktree git file: %v", err)
		}
		line := strings.TrimSpace(string(data))
		gitdir := strings.TrimPrefix(line, "gitdir: ")
		if gitdir == line {
			t.Fatalf("unexpected git file: %q", line)
		}
		writeFile(t, filepath.Join(gitdir, "index.lock"), "")
	}
	t.Cleanup(func() { afterClone = orig })
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "resetfail"}); err == nil {
		t.Fatal("expected reset failure to be fatal")
	}
	assertNoRemains(t, repo, dst, "resetfail")
}

func TestAddCloneErrorMidTreeResetsClean(t *testing.T) {
	repo := makeRepo(t)
	orig := cloneDirQualifiedFn
	cloneDirQualifiedFn = func(eng engine.Engine, srcRoot, dstRoot string, rels []string) (engine.Stats, error) {
		if len(rels) == 0 {
			return engine.Stats{}, errors.New("no rels")
		}
		stats, _ := eng.CloneDirQualified(srcRoot, dstRoot, rels[:1])
		return stats, errors.New("injected mid-tree clone failure")
	}
	t.Cleanup(func() { cloneDirQualifiedFn = orig })
	dst := filepath.Join(t.TempDir(), "wt")
	res, err := Add(context.Background(), repo, Request{Path: dst, Branch: "midclone"})
	if err != nil {
		t.Fatal(err)
	}
	if res.fastIndexed {
		t.Fatal("fast index must stay off after mid-tree clone error")
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean after mid-tree clone error: %q", status)
	}
	for path, want := range map[string]string{
		"tracked.txt": "tracked\n",
		"exec.sh":     "#!/bin/sh\necho hi\n",
		"a.bin":       "shared-data\n",
		"b.bin":       "shared-data\n",
		"dirty.txt":   "committed\n",
	} {
		data, err := os.ReadFile(filepath.Join(dst, path))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != want {
			t.Fatalf("%s = %q want %q", path, data, want)
		}
	}
}

func TestAddPayloadFailureCleansUp(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("tracked symlink requires unix")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	writeFile(t, filepath.Join(repo, ".gitignore"), "*.log\n")
	writeFile(t, filepath.Join(repo, ".worktreeinclude"), "data/\n")
	writeFile(t, filepath.Join(repo, "tracked.txt"), "tracked\n")
	if err := os.Symlink(outside, filepath.Join(repo, "data")); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "-A")
	runGit(t, repo, "commit", "-q", "-m", "init")
	if err := os.Remove(filepath.Join(repo, "data")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(repo, "data", "note.log"), "escaped\n")
	dst := filepath.Join(t.TempDir(), "wt-payfail")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "payfail", Strict: true}); err == nil {
		t.Fatal("expected strict payload failure")
	}
	assertNoRemains(t, repo, dst, "payfail")
	if _, err := os.Lstat(filepath.Join(outside, "note.log")); err == nil {
		t.Fatal("payload escaped through destination symlink")
	}
}

func TestAddHookFailureLeavesNoRemains(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook script requires unix")
	}
	repo := makePayloadRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-hookfail")
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	writeFile(t, hookPath, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hookPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "hookfail"}); err == nil {
		t.Fatal("expected hook failure")
	}
	assertNoRemains(t, repo, dst, "hookfail")
}

func TestAddFailureRestoresEmptyDestination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook script requires unix")
	}
	repo := makePayloadRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-emptyfail")
	if err := os.MkdirAll(dst, 0o750); err != nil {
		t.Fatal(err)
	}
	hookPath := filepath.Join(repo, ".git", "hooks", "post-checkout")
	writeFile(t, hookPath, "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(hookPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "emptyfail"}); err == nil {
		t.Fatal("expected hook failure")
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatal("pre-existing empty destination must be restored")
	}
	if !info.IsDir() {
		t.Fatalf("restored destination is not a directory: %v", info.Mode())
	}
	entries, err := os.ReadDir(dst)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("restored destination must be empty, got %v", entries)
	}
	out := runGit(t, repo, "branch", "--list", "emptyfail")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch remains: %q", out)
	}
}

func TestAddExistingDestinationPreserved(t *testing.T) {
	repo := makeRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-existing")
	writeFile(t, filepath.Join(dst, "keep.txt"), "keep\n")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "preexisting"}); err == nil {
		t.Fatal("expected existing destination refusal")
	}
	data, err := os.ReadFile(filepath.Join(dst, "keep.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "keep\n" {
		t.Fatalf("existing destination mutated: %q", data)
	}
	out := runGit(t, repo, "branch", "--list", "preexisting")
	if strings.TrimSpace(out) != "" {
		t.Fatalf("branch left behind: %q", out)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".git", "worktrees"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == filepath.Base(dst) {
			t.Fatalf("stale worktree admin entry remains: %s", e.Name())
		}
	}
}

func TestConcurrentAddsDistinctPathsSucceed(t *testing.T) {
	repo := makeRepo(t)
	dsts := []string{
		filepath.Join(t.TempDir(), "wt-a"),
		filepath.Join(t.TempDir(), "wt-b"),
	}
	branches := []string{"conc-a", "conc-b"}
	errs := make([]error, len(dsts))
	var wg sync.WaitGroup
	for i := range dsts {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = Add(context.Background(), repo, Request{Path: dsts[i], Branch: branches[i]})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent add %s: %v", dsts[i], err)
		}
		status := runGit(t, dsts[i], "status", "--porcelain")
		if strings.TrimSpace(status) != "" {
			t.Fatalf("destination %s not clean: %q", dsts[i], status)
		}
		data, err := os.ReadFile(filepath.Join(dsts[i], "tracked.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "tracked\n" {
			t.Fatalf("tracked = %q", data)
		}
	}
}

func TestConcurrentAddsSamePathOneWinner(t *testing.T) {
	repo := makePayloadRepo(t)
	dst := filepath.Join(t.TempDir(), "wt-same")
	branches := []string{"same-a", "same-b"}
	errs := make([]error, len(branches))
	var wg sync.WaitGroup
	for i := range branches {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = Add(context.Background(), repo, Request{Path: dst, Branch: branches[i]})
		}(i)
	}
	wg.Wait()
	winner := -1
	for i, err := range errs {
		if err == nil {
			if winner != -1 {
				t.Fatalf("both concurrent adds succeeded: %v", errs)
			}
			winner = i
		}
	}
	if winner == -1 {
		t.Fatalf("no concurrent add succeeded: %v", errs)
	}
	loser := 1 - winner
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("winner not clean: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("winner tracked = %q", data)
	}
	payload, err := os.ReadFile(filepath.Join(dst, "payload", "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(payload) != "env\n" {
		t.Fatalf("winner payload = %q", payload)
	}
	if out := runGit(t, repo, "branch", "--list", branches[winner]); strings.TrimSpace(out) == "" {
		t.Fatal("winner branch missing")
	}
	if out := runGit(t, repo, "branch", "--list", branches[loser]); strings.TrimSpace(out) != "" {
		t.Fatalf("loser branch remains: %q", out)
	}
}

func TestAddSourceMutationAfterQualificationNotTorn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fast index unsupported on windows")
	}
	repo := makeRepo(t)
	orig := qualifyFn
	qualifyFn = func(ctx context.Context, r gitx.Repo, srcRoot string) ([]string, error) {
		rels, err := orig(ctx, r, srcRoot)
		if err != nil {
			return rels, err
		}
		if werr := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("mutated-after-qualification\n"), 0o644); werr != nil {
			return rels, werr
		}
		return rels, nil
	}
	t.Cleanup(func() { qualifyFn = orig })
	dst := filepath.Join(t.TempDir(), "wt-mutated")
	if _, err := Add(context.Background(), repo, Request{Path: dst, Branch: "mutqual"}); err != nil {
		t.Fatal(err)
	}
	status := runGit(t, dst, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("status not clean after source mutation: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dst, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("destination torn by source mutation: %q", data)
	}
	src, err := os.ReadFile(filepath.Join(repo, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(src) != "mutated-after-qualification\n" {
		t.Fatalf("source mutation lost: %q", src)
	}
}
