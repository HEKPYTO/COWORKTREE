package main

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func soakContent(dir, file, repeat int) string {
	return strings.Repeat(fmt.Sprintf("soak-%02d-%03d\n", dir, file), repeat)
}

func makeSoakRepo(t *testing.T, dirs, perDir, repeat int) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	repo := t.TempDir()
	run(t, repo, "git", "init", "-q")
	run(t, repo, "git", "config", "user.email", "test@example.invalid")
	run(t, repo, "git", "config", "user.name", "Test")
	run(t, repo, "git", "config", "core.autocrlf", "false")
	for d := 0; d < dirs; d++ {
		dirPath := filepath.Join(repo, fmt.Sprintf("d%02d", d))
		if err := os.MkdirAll(dirPath, 0o755); err != nil {
			t.Fatal(err)
		}
		for f := 0; f < perDir; f++ {
			p := filepath.Join(dirPath, fmt.Sprintf("f%03d.txt", f))
			if err := os.WriteFile(p, []byte(soakContent(d, f, repeat)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	run(t, repo, "git", "add", "-A")
	run(t, repo, "git", "commit", "-q", "-m", "init")
	return repo
}

func countSoakFiles(t *testing.T, dst string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(dst, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".txt") {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dst, err)
	}
	return count
}

func assertSoakWorktree(t *testing.T, dst string, dirs, perDir, repeat int) {
	t.Helper()
	status := run(t, dst, "git", "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("worktree %s not clean: %q", dst, status)
	}
	if got := countSoakFiles(t, dst); got != dirs*perDir {
		t.Fatalf("worktree %s files = %d want %d", dst, got, dirs*perDir)
	}
	samples := [][2]int{{0, 0}, {dirs / 2, perDir / 2}, {dirs - 1, 0}, {dirs - 1, perDir - 1}}
	for _, s := range samples {
		p := filepath.Join(dst, fmt.Sprintf("d%02d", s[0]), fmt.Sprintf("f%03d.txt", s[1]))
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if want := soakContent(s[0], s[1], repeat); string(data) != want {
			t.Fatalf("%s content mismatch: got %d bytes want %d", p, len(data), len(want))
		}
	}
}

func worktreeRecord(t *testing.T, repo, dst string) string {
	t.Helper()
	resolved := dst
	if r, err := filepath.EvalSymlinks(dst); err == nil {
		resolved = r
	}
	want := "worktree " + filepath.ToSlash(resolved)
	out := run(t, repo, "git", "worktree", "list", "--porcelain")
	for _, rec := range strings.Split(out, "\n\n") {
		if strings.Contains(rec, want) {
			return rec
		}
	}
	t.Fatalf("no porcelain record for %s in:\n%s", dst, out)
	return ""
}

func runAddBinary(t *testing.T, repo, bin, branch, dst string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "add", "-b", branch, dst)
	cmd.Dir = repo
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	err := cmd.Run()
	return buf.String(), err
}

func TestSigkillDuringSeedingRetrySucceeds(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix signals")
	}
	const dirs = 30
	const perDir = 100
	const repeat = 200
	const total = dirs * perDir
	bin := buildBin(t)
	repo := makeSoakRepo(t, dirs, perDir, repeat)
	outDir := t.TempDir()
	for attempt := 0; attempt < 3; attempt++ {
		dst := filepath.Join(outDir, fmt.Sprintf("wt-kill-%d", attempt))
		branch := fmt.Sprintf("killseed-%d", attempt)
		outPath := filepath.Join(t.TempDir(), "kill-add.out")
		outFile, err := os.Create(outPath)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(bin, "add", "-b", branch, dst)
		cmd.Dir = repo
		cmd.Stdout = outFile
		cmd.Stderr = outFile
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		waitCh := make(chan error, 1)
		go func() { waitCh <- cmd.Wait() }()
		firstSeeded := filepath.Join(dst, "d00", "f000.txt")
		deadline := time.Now().Add(60 * time.Second)
		for {
			select {
			case werr := <-waitCh:
				_ = outFile.Close()
				out, _ := os.ReadFile(outPath)
				t.Fatalf("attempt %d: process exited (%v) before seeding visible, output: %s", attempt, werr, out)
			default:
			}
			if _, err := os.Stat(firstSeeded); err == nil {
				break
			}
			if time.Now().After(deadline) {
				_ = cmd.Process.Kill()
				<-waitCh
				_ = outFile.Close()
				out, _ := os.ReadFile(outPath)
				t.Fatalf("attempt %d: seeding never became visible, output: %s", attempt, out)
			}
			time.Sleep(2 * time.Millisecond)
		}
		select {
		case werr := <-waitCh:
			_ = outFile.Close()
			out, _ := os.ReadFile(outPath)
			t.Fatalf("attempt %d: process already exited (%v) before kill, output: %s", attempt, werr, out)
		default:
		}
		if seeded := countSoakFiles(t, dst); seeded >= total {
			_ = cmd.Process.Kill()
			<-waitCh
			_ = outFile.Close()
			t.Fatalf("attempt %d: seeding completed (%d files) before kill", attempt, seeded)
		}
		if err := cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if werr := <-waitCh; werr == nil {
			_ = outFile.Close()
			out, _ := os.ReadFile(outPath)
			t.Fatalf("attempt %d: expected killed process, output: %s", attempt, out)
		}
		_ = outFile.Close()
		rec := worktreeRecord(t, repo, dst)
		if !strings.Contains(rec, "\nlocked") {
			t.Fatalf("attempt %d: killed attempt left no locked stale record:\n%s", attempt, rec)
		}
		if _, err := os.Stat(dst + ".coworktree-lock"); err != nil {
			t.Fatalf("attempt %d: destination lock file missing: %v", attempt, err)
		}
		retryOut, rerr := runAddBinary(t, repo, bin, branch, dst)
		if rerr != nil {
			t.Fatalf("attempt %d: retry add failed: %v\n%s", attempt, rerr, retryOut)
		}
		if !strings.Contains(retryOut, fmt.Sprintf("files=%d", total)) {
			t.Fatalf("attempt %d: retry report = %q", attempt, retryOut)
		}
		assertSoakWorktree(t, dst, dirs, perDir, repeat)
		rec = worktreeRecord(t, repo, dst)
		if strings.Contains(rec, "\nlocked") {
			t.Fatalf("attempt %d: recovered worktree still locked:\n%s", attempt, rec)
		}
		if strings.Contains(rec, "prunable") {
			t.Fatalf("attempt %d: recovered worktree prunable:\n%s", attempt, rec)
		}
		if _, err := os.Stat(dst + ".coworktree-seeding"); !os.IsNotExist(err) {
			t.Fatalf("attempt %d: seeding marker remains after recovery: %v", attempt, err)
		}
		if out := run(t, repo, "git", "branch", "--list", branch); strings.TrimSpace(out) == "" {
			t.Fatalf("attempt %d: recovered branch %s missing", attempt, branch)
		}
	}
}

func TestConcurrentAddsSameDestinationBinaryOneWinner(t *testing.T) {
	const dirs = 5
	const perDir = 40
	const repeat = 20
	bin := buildBin(t)
	repo := makeSoakRepo(t, dirs, perDir, repeat)
	dst := filepath.Join(t.TempDir(), "wt-same")
	const racers = 4
	branches := make([]string, racers)
	for i := range branches {
		branches[i] = fmt.Sprintf("same-%d", i)
	}
	errs := make([]error, racers)
	outs := make([]string, racers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, bin, "add", "-b", branches[i], dst)
			cmd.Dir = repo
			var buf bytes.Buffer
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			errs[i] = cmd.Run()
			outs[i] = buf.String()
		}(i)
	}
	close(start)
	wg.Wait()
	winner := -1
	for i, err := range errs {
		if err == nil {
			if winner != -1 {
				t.Fatalf("more than one concurrent add succeeded: %v outs %q %q", errs, outs[winner], outs[i])
			}
			winner = i
		}
	}
	if winner == -1 {
		t.Fatalf("no concurrent add succeeded: %v outs %q", errs, outs)
	}
	assertSoakWorktree(t, dst, dirs, perDir, repeat)
	for i, branch := range branches {
		out := run(t, repo, "git", "branch", "--list", branch)
		if i == winner && strings.TrimSpace(out) == "" {
			t.Fatalf("winner branch %s missing", branch)
		}
		if i != winner && strings.TrimSpace(out) != "" {
			t.Fatalf("loser branch %s remains: %q (exit %v, out %q)", branch, out, errs[i], outs[i])
		}
	}
	rec := worktreeRecord(t, repo, dst)
	if strings.Contains(rec, "\nlocked") {
		t.Fatalf("winner still locked:\n%s", rec)
	}
	if _, err := os.Stat(dst + ".coworktree-seeding"); !os.IsNotExist(err) {
		t.Fatalf("seeding marker remains: %v", err)
	}
}

func TestConcurrentAddsDistinctDestinationsSoak(t *testing.T) {
	const dirs = 4
	const perDir = 25
	const repeat = 20
	const rounds = 4
	const perRound = 6
	bin := buildBin(t)
	repo := makeSoakRepo(t, dirs, perDir, repeat)
	base := t.TempDir()
	for round := 0; round < rounds; round++ {
		dsts := make([]string, perRound)
		branches := make([]string, perRound)
		errs := make([]error, perRound)
		outs := make([]string, perRound)
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := 0; i < perRound; i++ {
			dsts[i] = filepath.Join(base, fmt.Sprintf("wt-r%d-%d", round, i))
			branches[i] = fmt.Sprintf("soak-r%d-%d", round, i)
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				<-start
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, bin, "add", "-b", branches[i], dsts[i])
				cmd.Dir = repo
				var buf bytes.Buffer
				cmd.Stdout = &buf
				cmd.Stderr = &buf
				errs[i] = cmd.Run()
				outs[i] = buf.String()
			}(i)
		}
		close(start)
		wg.Wait()
		for i := range dsts {
			if errs[i] != nil {
				t.Fatalf("round %d add %s failed: %v\n%s", round, branches[i], errs[i], outs[i])
			}
			assertSoakWorktree(t, dsts[i], dirs, perDir, repeat)
			if out := run(t, repo, "git", "branch", "--list", branches[i]); strings.TrimSpace(out) == "" {
				t.Fatalf("round %d branch %s missing", round, branches[i])
			}
		}
	}
	out := run(t, repo, "git", "worktree", "list", "--porcelain")
	if got := strings.Count(out, "\nworktree ") + 1; got != 1+rounds*perRound {
		t.Fatalf("porcelain worktree count = %d want %d:\n%s", got, 1+rounds*perRound, out)
	}
	if strings.Contains(out, "\nlocked") {
		t.Fatalf("soak left locked worktrees:\n%s", out)
	}
}
