package seed

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"coworktree/internal/gitx"
)

func TestFetchAddConfigTracksHooksPathPresence(t *testing.T) {
	repo := makeRepo(t)
	cfg, err := fetchAddConfig(context.Background(), gitx.New(repo))
	if err != nil {
		t.Fatal(err)
	}
	if cfg["core.hookspath"].present {
		t.Fatal("hooksPath must be absent before config sets it")
	}
	runGit(t, repo, "config", "core.hooksPath", "")
	cfg, err = fetchAddConfig(context.Background(), gitx.New(repo))
	if err != nil {
		t.Fatal(err)
	}
	e := cfg["core.hookspath"]
	if !e.present {
		t.Fatal("present-but-empty hooksPath must be tracked as present")
	}
	if e.raw != "" || e.valueless {
		t.Fatalf("empty hooksPath entry = %+v, want raw empty and not valueless", e)
	}
	runGit(t, repo, "config", "core.hooksPath", "rel/hooks")
	cfg, err = fetchAddConfig(context.Background(), gitx.New(repo))
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg["core.hookspath"]; !got.present || got.raw != "rel/hooks" {
		t.Fatalf("relative hooksPath entry = %+v, want present rel/hooks", got)
	}
	absent := filepath.Join(t.TempDir(), "no-hooks-here")
	if _, err := os.Lstat(filepath.Join(absent, "post-checkout")); !os.IsNotExist(err) {
		t.Fatalf("fixture hook file must be missing, err = %v", err)
	}
}

func TestShouldSkipPostCheckout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hooksPath decision test assumes unix paths")
	}
	commonMissing := t.TempDir()
	commonWithHook := t.TempDir()
	writeFile(t, filepath.Join(commonWithHook, "hooks", "post-checkout"), "#!/bin/sh\nexit 0\n")
	absHooks := filepath.Join(t.TempDir(), "abs-hooks")
	absHooksWithHook := filepath.Join(t.TempDir(), "abs-hooks-with-hook")
	writeFile(t, filepath.Join(absHooksWithHook, "post-checkout"), "#!/bin/sh\nexit 0\n")
	okCommon := func(dir string) func() (string, error) {
		return func() (string, error) { return dir, nil }
	}
	errCommon := func() (string, error) { return "", errors.New("no common dir") }
	cases := []struct {
		name      string
		entry     cfgEntry
		commonDir func() (string, error)
		want      bool
	}{
		{"absent default missing", cfgEntry{}, okCommon(commonMissing), true},
		{"absent default present", cfgEntry{}, okCommon(commonWithHook), false},
		{"absent common error", cfgEntry{}, errCommon, false},
		{"present empty", cfgEntry{raw: "", present: true}, okCommon(commonMissing), false},
		{"present valueless", cfgEntry{valueless: true, present: true}, okCommon(commonMissing), false},
		{"present relative", cfgEntry{raw: "rel/hooks", present: true}, okCommon(commonMissing), false},
		{"abs missing", cfgEntry{raw: absHooks, present: true}, errCommon, true},
		{"abs present", cfgEntry{raw: absHooksWithHook, present: true}, errCommon, false},
		{"abs padded missing", cfgEntry{raw: " " + absHooks + " ", present: true}, errCommon, true},
	}
	for _, tc := range cases {
		if got := shouldSkipPostCheckout(tc.entry, tc.commonDir); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
