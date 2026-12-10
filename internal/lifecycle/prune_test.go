package lifecycle

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParsePruneArgs(t *testing.T) {
	opts, ext, err := ParsePruneArgs([]string{"--dry-run", "--merged"})
	if err != nil || !ext || !opts.DryRun || !opts.Merged {
		t.Fatalf("opts=%+v ext=%v err=%v", opts, ext, err)
	}
	opts, ext, err = ParsePruneArgs([]string{"--dry-run", "--older-than=1d", "--max-size", "2048"})
	if err != nil || !ext {
		t.Fatalf("ext=%v err=%v", ext, err)
	}
	if opts.OlderThan != 24*time.Hour {
		t.Fatalf("older = %v want 24h", opts.OlderThan)
	}
	if !opts.HasSize || opts.MaxSize != 2048 {
		t.Fatalf("size opts = %+v", opts)
	}
	_, ext, err = ParsePruneArgs([]string{"--dry-run"})
	if err != nil || ext {
		t.Fatalf("bare dry-run ext=%v err=%v", ext, err)
	}
	_, ext, err = ParsePruneArgs([]string{"--verbose"})
	if err != nil || ext {
		t.Fatalf("verbose ext=%v err=%v", ext, err)
	}
	bad := [][]string{
		{"--dry-run", "--merged", "--bogus"},
		{"--dry-run", "--older-than"},
		{"--dry-run", "--older-than", "junk"},
		{"--dry-run", "--max-size", "-5"},
		{"--dry-run", "--max-size=abc"},
	}
	for _, args := range bad {
		if _, _, err := ParsePruneArgs(args); err == nil {
			t.Fatalf("args %v must error", args)
		}
	}
}

func pruneFixture(t *testing.T) (string, string, string, string) {
	t.Helper()
	repo := t.TempDir()
	runGit(t, repo, "init", "-q")
	runGit(t, repo, "config", "user.email", "test@example.invalid")
	runGit(t, repo, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "a.txt")
	runGit(t, repo, "commit", "-q", "-m", "init")

	base := t.TempDir()
	merged := filepath.Join(base, "merged")
	dirty := filepath.Join(base, "dirty")
	unmerged := filepath.Join(base, "unmerged")
	runGit(t, repo, "worktree", "add", "-q", "-b", "oldmerged", merged, "HEAD")
	runGit(t, repo, "worktree", "add", "-q", "-b", "dirtybr", dirty, "HEAD")
	runGit(t, repo, "worktree", "add", "-q", "-b", "unmergedbr", unmerged, "HEAD")
	runGit(t, unmerged, "config", "user.email", "test@example.invalid")
	runGit(t, unmerged, "config", "user.name", "Test")
	if err := os.WriteFile(filepath.Join(unmerged, "u.txt"), []byte("u\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, unmerged, "add", "u.txt")
	runGit(t, unmerged, "commit", "-q", "-m", "extra")
	if err := os.WriteFile(filepath.Join(dirty, "a.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(merged, old, old); err != nil {
		t.Fatal(err)
	}
	return repo, merged, dirty, unmerged
}

func verdictFor(t *testing.T, verdicts []PruneVerdict, path string) PruneVerdict {
	t.Helper()
	want := resolved(t, path)
	for _, v := range verdicts {
		if resolved(t, v.Path) == want {
			return v
		}
	}
	t.Fatalf("no verdict for %s in %+v", path, verdicts)
	return PruneVerdict{}
}

func TestPruneDryRunMergedRefusals(t *testing.T) {
	repo, merged, dirty, unmerged := pruneFixture(t)
	verdicts, err := EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, Merged: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(verdicts) != 3 {
		t.Fatalf("verdicts = %d want 3: %+v", len(verdicts), verdicts)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "candidate" {
		t.Fatalf("merged verdict = %+v", v)
	}
	if v := verdictFor(t, verdicts, dirty); v.Verdict != "refused" || v.Reason != "dirty" {
		t.Fatalf("dirty verdict = %+v", v)
	}
	if v := verdictFor(t, verdicts, unmerged); v.Verdict != "excluded" || !strings.Contains(v.Reason, "merged") {
		t.Fatalf("unmerged verdict = %+v", v)
	}
	out := FormatPrune(verdicts)
	if !strings.HasPrefix(out, "path\tverdict\treason\tapparent_bytes\tdisk_bytes\n") {
		t.Fatalf("format header = %q", out)
	}
}

func TestPruneDryRunAgeAndSize(t *testing.T) {
	repo, merged, dirty, _ := pruneFixture(t)
	now := time.Now()
	verdicts, err := EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, HasAge: true, OlderThan: 24 * time.Hour}, now)
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "candidate" {
		t.Fatalf("age merged verdict = %+v", v)
	}
	if v := verdictFor(t, verdicts, dirty); v.Verdict != "refused" {
		t.Fatalf("age dirty verdict = %+v", v)
	}
	verdicts, err = EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, HasSize: true, MaxSize: 1099511627776}, now)
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "excluded" || !strings.Contains(v.Reason, "size") {
		t.Fatalf("size verdict = %+v", v)
	}
	verdicts, err = EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, HasSize: true, MaxSize: 1}, now)
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "candidate" {
		t.Fatalf("small threshold verdict = %+v", v)
	}
}

func TestPruneRefusesLocked(t *testing.T) {
	repo, merged, _, _ := pruneFixture(t)
	runGit(t, repo, "worktree", "lock", merged)
	old := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(merged, old, old); err != nil {
		t.Fatal(err)
	}
	verdicts, err := EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, Merged: true, HasAge: true, OlderThan: 24 * time.Hour}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "refused" || v.Reason != "locked" {
		t.Fatalf("locked verdict = %+v want refused/locked", v)
	}
}

func TestPruneDryRunPopulatesSizesWithoutSizeCriterion(t *testing.T) {
	repo, merged, _, _ := pruneFixture(t)
	verdicts, err := EvaluatePrune(context.Background(), repo, PruneOptions{DryRun: true, HasAge: true, OlderThan: 24 * time.Hour}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	v := verdictFor(t, verdicts, merged)
	if v.Verdict != "candidate" {
		t.Fatalf("age-only verdict = %+v want candidate", v)
	}
	if v.Row.Disk <= 0 || v.Row.Apparent <= 0 {
		t.Fatalf("age-only sizes = apparent %d disk %d, want both > 0", v.Row.Apparent, v.Row.Disk)
	}
}

func TestPruneMergedRootsAtMainWorktree(t *testing.T) {
	_, merged, _, unmerged := pruneFixture(t)
	verdicts, err := EvaluatePrune(context.Background(), unmerged, PruneOptions{DryRun: true, Merged: true}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if v := verdictFor(t, verdicts, merged); v.Verdict != "candidate" {
		t.Fatalf("merged verdict from unmerged cwd = %+v", v)
	}
	if v := verdictFor(t, verdicts, unmerged); v.Verdict != "excluded" || !strings.Contains(v.Reason, "merged") {
		t.Fatalf("unmerged verdict from its own cwd = %+v", v)
	}
}
