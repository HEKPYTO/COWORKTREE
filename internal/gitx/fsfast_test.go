package gitx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIndexPathFastMatchesSpawn(t *testing.T) {
	src, _, dstRepo := makePatchFixture(t)
	ctx := context.Background()
	for _, repo := range []Repo{New(src), dstRepo} {
		want, err := repo.IndexPath(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := repo.IndexPathFast()
		if !ok || filepath.Clean(got) != filepath.Clean(want) {
			t.Fatalf("IndexPathFast = %q, %v; want %q, true", got, ok, want)
		}
	}
	t.Setenv("GIT_INDEX_FILE", filepath.Join(t.TempDir(), "alt-index"))
	if _, ok := New(src).IndexPathFast(); ok {
		t.Fatal("GIT_INDEX_FILE set must disable IndexPathFast")
	}
}

func TestFastPathsEmptyNoSystem(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "")
	if _, ok := New(src).ObjectFormatFast(); ok {
		t.Fatal("empty GIT_CONFIG_NOSYSTEM must disable ObjectFormatFast")
	}
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("empty GIT_CONFIG_NOSYSTEM must disable AttrsProvablyEmpty")
	}
}

func TestIndexPathFastEmptyEnv(t *testing.T) {
	src, _, _ := makePatchFixture(t)
	t.Setenv("GIT_INDEX_FILE", "")
	if _, ok := New(src).IndexPathFast(); ok {
		t.Fatal("empty GIT_INDEX_FILE must disable IndexPathFast (git spawn returns ./)")
	}
}

func TestObjectFormatFast(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	got, ok := New(src).ObjectFormatFast()
	if !ok || got != "sha1" {
		t.Fatalf("ObjectFormatFast = %q, %v; want sha1, true", got, ok)
	}
	cfg := filepath.Join(src, ".git", "config")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(data, []byte("\n[extensions]\n\tobjectformat = sha256\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := New(src).ObjectFormatFast(); ok {
		t.Fatal("objectformat in config must disable ObjectFormatFast")
	}
}

func TestAttrsProvablyEmpty(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	repo := New(src)
	candidates := []string{"tracked.txt", "sub/inner.txt"}
	if !repo.AttrsProvablyEmpty(src, candidates, nil) {
		t.Fatal("fixture without attributes must be provably empty")
	}
	attrPath := filepath.Join(src, "sub", ".gitattributes")
	if err := os.WriteFile(attrPath, []byte("*.txt filter=custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if repo.AttrsProvablyEmpty(src, candidates, nil) {
		t.Fatal(".gitattributes in candidate dir must disable fast path")
	}
	if err := os.Remove(attrPath); err != nil {
		t.Fatal(err)
	}
	infoAttr := filepath.Join(src, ".git", "info", "attributes")
	if err := os.MkdirAll(filepath.Dir(infoAttr), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(infoAttr, []byte("*.txt ident\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if repo.AttrsProvablyEmpty(src, candidates, nil) {
		t.Fatal("info/attributes must disable fast path")
	}
	if err := os.Remove(infoAttr); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(src, ".git", "config")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(data, []byte("\n[core]\n\tattributesFile = /nonexistent/attrs\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if repo.AttrsProvablyEmpty(src, candidates, nil) {
		t.Fatal("attributesfile config must disable fast path")
	}
}

func TestFastPathsEmptyCommondir(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	if err := os.WriteFile(filepath.Join(src, ".git", "commondir"), []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := New(src).ObjectFormatFast(); ok {
		t.Fatal("empty commondir file must disable ObjectFormatFast")
	}
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("empty commondir file must disable AttrsProvablyEmpty")
	}
}

func TestFastPathsRepoEnvOverrides(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	if _, ok := (Repo{Dir: src, Env: []string{"GIT_INDEX_FILE=/tmp/x"}}).IndexPathFast(); ok {
		t.Fatal("Repo.Env GIT_INDEX_FILE must disable IndexPathFast")
	}
	if _, ok := (Repo{Dir: src, Env: []string{"GIT_INDEX_FILE="}}).IndexPathFast(); ok {
		t.Fatal("Repo.Env empty GIT_INDEX_FILE must disable IndexPathFast")
	}
	repo := Repo{Dir: src, Env: []string{"GIT_CONFIG_COUNT=1"}}
	if _, ok := repo.ObjectFormatFast(); ok {
		t.Fatal("Repo.Env GIT_CONFIG_COUNT must disable ObjectFormatFast")
	}
	if repo.AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("Repo.Env GIT_CONFIG_COUNT must disable AttrsProvablyEmpty")
	}
}

func TestAttrsProvablyEmptyDeletedGitattributes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	repo := New(src)
	candidates := []string{"tracked.txt", "sub/inner.txt"}
	if repo.AttrsProvablyEmpty(src, candidates, []string{".gitattributes"}) {
		t.Fatal("deleted root .gitattributes must disable fast path")
	}
	if repo.AttrsProvablyEmpty(src, candidates, []string{"sub/.gitattributes"}) {
		t.Fatal("deleted sub/.gitattributes under candidate ancestor must disable fast path")
	}
	if !repo.AttrsProvablyEmpty(src, candidates, []string{"other/.gitattributes"}) {
		t.Fatal("deleted .gitattributes outside candidate ancestors must stay provably empty")
	}
	if !repo.AttrsProvablyEmpty(src, candidates, []string{"sub/deleted.txt"}) {
		t.Fatal("deleted non-attributes file must stay provably empty")
	}
}

func TestAttrsProvablyEmptyGitAttrSourceSpawns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	t.Setenv("GIT_ATTR_SOURCE", "HEAD")
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("GIT_ATTR_SOURCE set must disable AttrsProvablyEmpty")
	}
	t.Setenv("GIT_ATTR_SOURCE", "")
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("empty GIT_ATTR_SOURCE (presence) must disable AttrsProvablyEmpty")
	}
	if (Repo{Dir: src, Env: []string{"GIT_ATTR_SOURCE=HEAD"}}).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("Repo.Env GIT_ATTR_SOURCE must disable AttrsProvablyEmpty")
	}
}

func TestAttrsProvablyEmptySystemAttributesSpawns(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	src, _, _ := makePatchFixture(t)
	if !New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("clean fixture must be provably empty before system attributes are added")
	}
	prefix := t.TempDir()
	binDir := filepath.Join(prefix, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitName := "git"
	if runtime.GOOS == "windows" {
		gitName += ".exe"
	}
	if err := os.WriteFile(filepath.Join(binDir, gitName), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	sysAttrs := filepath.Join(prefix, "etc", "gitattributes")
	if err := os.MkdirAll(filepath.Dir(sysAttrs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sysAttrs, []byte("*.txt filter=custom\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir)
	if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
		t.Fatal("non-empty system gitattributes must disable AttrsProvablyEmpty")
	}
}

func clearFastEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"GIT_CONFIG", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_COUNT", "GIT_CONFIG_KEY_0", "GIT_CONFIG_VALUE_0", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_NOSYSTEM", "GIT_INDEX_FILE", "GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR"} {
		v, ok := os.LookupEnv(key)
		if !ok {
			continue
		}
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
		k, val := key, v
		t.Cleanup(func() { _ = os.Setenv(k, val) })
	}
}

func appendGitConfig(t *testing.T, src, text string) {
	t.Helper()
	cfg := filepath.Join(src, ".git", "config")
	data, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(data, []byte(text)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestFastPathsReturnPaths(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, src string)
	}{
		{
			name: "clean stays fast",
			run: func(t *testing.T, src string) {
				if _, ok := New(src).ObjectFormatFast(); !ok {
					t.Fatal("clean repo: ObjectFormatFast must stay fast")
				}
				if !New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("clean repo: AttrsProvablyEmpty must stay fast")
				}
				if _, ok := New(src).IndexPathFast(); !ok {
					t.Fatal("clean repo: IndexPathFast must stay fast")
				}
			},
		},
		{
			name: "include local config spawns",
			run: func(t *testing.T, src string) {
				appendGitConfig(t, src, "\n[include]\n\tpath = /tmp/other\n")
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("include in local config must disable ObjectFormatFast")
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("include in local config must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "includeIf local config spawns",
			run: func(t *testing.T, src string) {
				appendGitConfig(t, src, "\n[includeIf \"gitdir:/tmp/\"]\n\tpath = /tmp/other\n")
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("includeIf in local config must disable ObjectFormatFast")
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("includeIf in local config must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "objectformat sha256 spawns",
			run: func(t *testing.T, src string) {
				appendGitConfig(t, src, "\n[extensions]\n\tobjectformat = sha256\n")
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("objectformat in local config must disable ObjectFormatFast")
				}
			},
		},
		{
			name: "config count env spawns",
			run: func(t *testing.T, src string) {
				t.Setenv("GIT_CONFIG_COUNT", "1")
				t.Setenv("GIT_CONFIG_KEY_0", "core.attributesFile")
				t.Setenv("GIT_CONFIG_VALUE_0", "/tmp/attrs")
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("GIT_CONFIG_COUNT must disable ObjectFormatFast")
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("GIT_CONFIG_COUNT must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "config parameters env spawns",
			run: func(t *testing.T, src string) {
				t.Setenv("GIT_CONFIG_PARAMETERS", "'core.attributesfile=/tmp/attrs'")
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("GIT_CONFIG_PARAMETERS must disable ObjectFormatFast")
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("GIT_CONFIG_PARAMETERS must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "config global custom file with needle spawns",
			run: func(t *testing.T, src string) {
				custom := filepath.Join(t.TempDir(), "globalconfig")
				if err := os.WriteFile(custom, []byte("[core]\n\tattributesFile = /tmp/attrs\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_CONFIG_GLOBAL", custom)
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("GIT_CONFIG_GLOBAL override must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "config system custom file with needle spawns",
			run: func(t *testing.T, src string) {
				custom := filepath.Join(t.TempDir(), "systemconfig")
				if err := os.WriteFile(custom, []byte("[core]\n\tattributesFile = /tmp/attrs\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_CONFIG_SYSTEM", custom)
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("GIT_CONFIG_SYSTEM override must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "config global custom file without needle still spawns on override presence",
			run: func(t *testing.T, src string) {
				home := os.Getenv("HOME")
				if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[core]\n\tattributesFile = /tmp/default-attrs\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				custom := filepath.Join(t.TempDir(), "globalconfig")
				if err := os.WriteFile(custom, []byte("[user]\n\tname = Test\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				t.Setenv("GIT_CONFIG_GLOBAL", custom)
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("GIT_CONFIG_GLOBAL presence must spawn even when custom file lacks needle (plainList reads override file only)")
				}
			},
		},
		{
			name: "xdg attributes file spawns",
			run: func(t *testing.T, src string) {
				xdg := os.Getenv("XDG_CONFIG_HOME")
				p := filepath.Join(xdg, "git", "attributes")
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte("*.txt ident\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("non-empty XDG git/attributes must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "root gitattributes spawns",
			run: func(t *testing.T, src string) {
				if err := os.WriteFile(filepath.Join(src, ".gitattributes"), []byte("*.txt filter=custom\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("root .gitattributes must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "empty info attributes stays fast",
			run: func(t *testing.T, src string) {
				p := filepath.Join(src, ".git", "info", "attributes")
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, nil, 0o644); err != nil {
					t.Fatal(err)
				}
				if !New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("empty regular info/attributes must stay provably empty")
				}
			},
		},
		{
			name: "unreadable config spawns",
			run: func(t *testing.T, src string) {
				cfg := filepath.Join(src, ".git", "config")
				if err := os.Remove(cfg); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(cfg, 0o755); err != nil {
					t.Fatal(err)
				}
				if _, ok := New(src).ObjectFormatFast(); ok {
					t.Fatal("unreadable local config must disable ObjectFormatFast")
				}
				if New(src).AttrsProvablyEmpty(src, []string{"tracked.txt"}, nil) {
					t.Fatal("unreadable local config must disable AttrsProvablyEmpty")
				}
			},
		},
		{
			name: "dir cap spawns",
			run: func(t *testing.T, src string) {
				var candidates []string
				for i := 0; i < 4100; i++ {
					candidates = append(candidates, fmt.Sprintf("d%04d/file.txt", i))
				}
				if New(src).AttrsProvablyEmpty(src, candidates, nil) {
					t.Fatal(">4096 ancestor dirs must disable AttrsProvablyEmpty")
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearFastEnv(t)
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			src, _, _ := makePatchFixture(t)
			tc.run(t, src)
		})
	}
}
