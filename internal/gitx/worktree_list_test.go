package gitx

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlainPathNeedsQuoting(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/tmp/wt-plain", false},
		{"/tmp/wt plain", false},
		{"/tmp/wt.é", true},
		{"/tmp/wt\"q", true},
		{"/tmp/wt\\back", true},
		{"/tmp/wt\ttab", true},
		{"/tmp/wt\nline", true},
		{"/tmp/wt\x7fdel", true},
		{"/tmp/wt\x01ctl", true},
		{"/tmp/wt\xffraw", true},
	}
	for _, tc := range cases {
		if got := plainPathNeedsQuoting(tc.path); got != tc.want {
			t.Fatalf("plainPathNeedsQuoting(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestScanGitConfigFileQuotePath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("[core]\n\tquotepath = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hit, _, missed := scanGitConfigFile(path)
	if missed || !hit {
		t.Fatalf("quotepath scan hit=%v missed=%v, want hit", hit, missed)
	}
	if err := os.WriteFile(path, []byte("[core]\n\tbare = false\n[user]\n\tname = x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hit, _, missed = scanGitConfigFile(path)
	if missed || hit {
		t.Fatalf("plain scan hit=%v missed=%v, want miss", hit, missed)
	}
}

func TestEnvConfigFallbackQuotePath(t *testing.T) {
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.quotepath=false'")
	if !envConfigFallback() {
		t.Fatal("GIT_CONFIG_PARAMETERS core.quotepath must fall back")
	}
	t.Setenv("GIT_CONFIG_PARAMETERS", "")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "core.quotePath")
	t.Setenv("GIT_CONFIG_VALUE_0", "false")
	if !envConfigFallback() {
		t.Fatal("GIT_CONFIG_COUNT core.quotePath must fall back")
	}
}
