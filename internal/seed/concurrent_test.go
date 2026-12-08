package seed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coworktree/internal/gitx"
)

func TestAddFailureDoesNotDeleteConcurrentBranch(t *testing.T) {
	repo := makeRepo(t)
	dstVictim := filepath.Join(t.TempDir(), "wt-victim")
	dstSurvivor := filepath.Join(t.TempDir(), "wt-survivor")
	victimAtReset := make(chan struct{}, 1)
	survivorAtReset := make(chan struct{}, 1)
	releaseVictim := make(chan struct{})
	releaseSurvivor := make(chan struct{})
	origReset := resetHardFn
	resetHardFn = func(ctx context.Context, r gitx.Repo) error {
		resolved := r.Dir
		if v, err := filepath.EvalSymlinks(r.Dir); err == nil {
			resolved = v
		}
		wantVictim := dstVictim
		if v, err := filepath.EvalSymlinks(dstVictim); err == nil {
			wantVictim = v
		}
		wantSurvivor := dstSurvivor
		if v, err := filepath.EvalSymlinks(dstSurvivor); err == nil {
			wantSurvivor = v
		}
		if resolved == wantVictim {
			victimAtReset <- struct{}{}
			<-releaseVictim
			return errors.New("injected reset failure")
		}
		if resolved == wantSurvivor {
			survivorAtReset <- struct{}{}
			<-releaseSurvivor
		}
		return origReset(ctx, r)
	}
	t.Cleanup(func() { resetHardFn = origReset })
	victimErr := make(chan error, 1)
	go func() {
		_, err := Add(context.Background(), repo, Request{Path: dstVictim, Branch: "victim"})
		victimErr <- err
	}()
	waitSignal := func(ch chan struct{}, what string) {
		t.Helper()
		select {
		case <-ch:
		case <-time.After(60 * time.Second):
			t.Fatalf("%s never reached reset", what)
		}
	}
	waitSignal(victimAtReset, "victim")
	survivorErr := make(chan error, 1)
	go func() {
		_, err := Add(context.Background(), repo, Request{Path: dstSurvivor, Branch: "survivor"})
		survivorErr <- err
	}()
	waitSignal(survivorAtReset, "survivor")
	close(releaseVictim)
	select {
	case err := <-victimErr:
		if err == nil {
			t.Fatal("victim add succeeded, want injected failure")
		}
	case <-time.After(60 * time.Second):
		t.Fatal("victim add never finished")
	}
	close(releaseSurvivor)
	select {
	case err := <-survivorErr:
		if err != nil {
			t.Fatalf("survivor add: %v", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("survivor add never finished")
	}
	if _, err := os.Lstat(dstVictim); !os.IsNotExist(err) {
		t.Fatalf("victim destination remains: %v", err)
	}
	if out := runGit(t, repo, "branch", "--list", "victim"); strings.TrimSpace(out) != "" {
		t.Fatalf("victim branch remains: %q", out)
	}
	if out := runGit(t, repo, "branch", "--list", "survivor"); strings.TrimSpace(out) == "" {
		t.Fatal("survivor branch deleted by victim cleanup")
	}
	status := runGit(t, dstSurvivor, "status", "--porcelain")
	if strings.TrimSpace(status) != "" {
		t.Fatalf("survivor status not clean: %q", status)
	}
	data, err := os.ReadFile(filepath.Join(dstSurvivor, "tracked.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "tracked\n" {
		t.Fatalf("survivor tracked = %q", data)
	}
	_, locked, registered := registeredWorktreeState(context.Background(), gitx.New(repo), dstSurvivor)
	if !registered || locked {
		t.Fatalf("survivor disturbed: locked=%v registered=%v", locked, registered)
	}
}
