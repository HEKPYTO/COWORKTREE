package gitx

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFastToplevel(t *testing.T) {
	src, dst, _ := makePatchFixture(t)
	got, ok := FastToplevel(filepath.Join(src, "sub"))
	if !ok || got != src {
		t.Fatalf("FastToplevel(sub) = %q, %v; want %q, true", got, ok, src)
	}
	got, ok = FastToplevel(dst)
	if !ok || got != dst {
		t.Fatalf("FastToplevel(worktree) = %q, %v; want %q, true", got, ok, dst)
	}
	if _, ok := FastToplevel(t.TempDir()); ok {
		t.Fatal("FastToplevel(outside repo) reported ok")
	}
}

func TestHeadOIDFromFS(t *testing.T) {
	src, _, dstRepo := makePatchFixture(t)
	ctx := context.Background()
	want, err := New(src).Output(ctx, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	wantOID := strings.TrimSpace(string(want))
	got, err := New(src).HeadOID(ctx)
	if err != nil || got != wantOID {
		t.Fatalf("HeadOID(src) = %q, %v; want %q", got, err, wantOID)
	}
	got, err = dstRepo.HeadOID(ctx)
	if err != nil || got != wantOID {
		t.Fatalf("HeadOID(worktree) = %q, %v; want %q", got, err, wantOID)
	}
	if runtime.GOOS == "windows" {
		return
	}
	runGit(t, src, "pack-refs", "--all")
	got, err = New(src).HeadOID(ctx)
	if err != nil || got != wantOID {
		t.Fatalf("HeadOID(packed) = %q, %v; want %q", got, err, wantOID)
	}
}

func TestHeadOIDFromFSDirect(t *testing.T) {
	src, _, dstRepo := makePatchFixture(t)
	ctx := context.Background()
	wantOut, err := New(src).Output(ctx, "rev-parse", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.TrimSpace(string(wantOut))
	got, ok := New(src).headOIDFromFS()
	if !ok || got != want {
		t.Fatalf("loose: got %q ok=%v want %q", got, ok, want)
	}
	got, ok = dstRepo.headOIDFromFS()
	if !ok || got != want {
		t.Fatalf("detached: got %q ok=%v want %q", got, ok, want)
	}
	runGit(t, src, "pack-refs", "--all")
	branchOut, err := New(src).Output(ctx, "branch", "--show-current")
	if err != nil {
		t.Fatal(err)
	}
	branch := strings.TrimSpace(string(branchOut))
	loose := filepath.Join(src, ".git", "refs", "heads", branch)
	if _, err := os.Stat(loose); !os.IsNotExist(err) {
		t.Fatalf("loose ref still present after pack-refs: %v", err)
	}
	got, ok = New(src).headOIDFromFS()
	if !ok || got != want {
		t.Fatalf("packed: got %q ok=%v want %q", got, ok, want)
	}
}

func TestHeadOIDFromFSEnvOverride(t *testing.T) {
	src, _, _ := makePatchFixture(t)
	repo := New(src)
	for _, key := range []string{"GIT_DIR", "GIT_COMMON_DIR"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, filepath.Join(src, ".git"))
			if _, ok := repo.headOIDFromFS(); ok {
				t.Fatalf("%s must disable the FS resolver", key)
			}
		})
	}
}

func TestFastToplevelBareRepo(t *testing.T) {
	src, _, _ := makePatchFixture(t)
	bare := filepath.Join(src, "bare.git")
	runGit(t, src, "clone", "-q", "--bare", src, bare)
	if _, ok := FastToplevel(bare); ok {
		t.Fatal("FastToplevel must report false inside a bare repository")
	}
	if _, ok := FastToplevel(filepath.Join(bare, "hooks")); ok {
		t.Fatal("FastToplevel must report false below a bare repository")
	}
}
