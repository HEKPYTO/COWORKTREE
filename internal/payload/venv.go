package payload

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

func findVenvRoots(selected []string) []string {
	found := map[string]bool{}
	for _, p := range selected {
		dir := path.Dir(p)
		if path.Base(p) == "pyvenv.cfg" && dir != "." {
			found[dir] = true
		}
		if strings.HasSuffix(p, "/bin/activate") || strings.HasSuffix(p, "/Scripts/activate") {
			root := path.Dir(dir)
			if root != "." {
				found[root] = true
			}
		}
	}
	var roots []string
	for root := range found {
		roots = append(roots, root)
	}
	sort.Slice(roots, func(i int, j int) bool {
		di := strings.Count(roots[i], "/")
		dj := strings.Count(roots[j], "/")
		if di != dj {
			return di != dj && dj > di
		}
		return roots[i] != roots[j] && roots[j] > roots[i]
	})
	var kept []string
	for _, root := range roots {
		covered := false
		for _, k := range kept {
			if underRoot(root, k) {
				covered = true
				break
			}
		}
		if !covered {
			kept = append(kept, root)
		}
	}
	sort.Strings(kept)
	return kept
}

func venvPython(venvDir string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(venvDir, "Scripts", "python.exe")
	}
	return filepath.Join(venvDir, "bin", "python")
}

func sameResolvedDir(a string, b string) bool {
	ra, ea := filepath.EvalSymlinks(a)
	rb, eb := filepath.EvalSymlinks(b)
	if ea == nil && eb == nil {
		return ra == rb
	}
	aa, erra := filepath.Abs(a)
	bb, errb := filepath.Abs(b)
	if erra != nil || errb != nil {
		return false
	}
	return aa == bb
}

func venvProjectRoot(destRoot string, venvDest string) string {
	destRoot = filepath.Clean(destRoot)
	dir := filepath.Dir(filepath.Clean(venvDest))
	for {
		if _, err := os.Lstat(filepath.Join(dir, "pyproject.toml")); err == nil {
			return dir
		}
		if _, err := os.Lstat(filepath.Join(dir, "uv.lock")); err == nil {
			return dir
		}
		if dir == destRoot {
			return destRoot
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return destRoot
		}
		dir = parent
	}
}

func rebuildVenv(ctx context.Context, opts Options, log io.Writer, venvRoot string) (bool, error) {
	uvPath, err := exec.LookPath("uv")
	if err != nil {
		fmt.Fprintf(log, "coworktree: payload: venv %s skipped: uv not on PATH\n", venvRoot)
		return false, nil
	}
	venvDest := filepath.Join(opts.DestRoot, filepath.FromSlash(venvRoot))
	projectRoot := venvProjectRoot(opts.DestRoot, venvDest)
	defaultEnv := filepath.Join(projectRoot, ".venv")
	_, defaultErr := os.Lstat(defaultEnv)
	defaultExisted := defaultErr == nil
	removeCreated := func() {
		_ = os.RemoveAll(venvDest)
		if !defaultExisted && defaultEnv != venvDest {
			_ = os.RemoveAll(defaultEnv)
		}
	}
	var out bytes.Buffer
	cmd := exec.CommandContext(ctx, uvPath, "sync")
	cmd.Dir = projectRoot
	cmd.Env = append(os.Environ(), "UV_PROJECT_ENVIRONMENT="+venvDest)
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		removeCreated()
		fmt.Fprintf(log, "coworktree: payload: venv %s rebuild failed: %v: %s\n", venvRoot, err, strings.TrimSpace(out.String()))
		if opts.Strict {
			return false, fmt.Errorf("venv rebuild: %w", err)
		}
		return false, nil
	}
	prefixBytes, err := exec.CommandContext(ctx, venvPython(venvDest), "-c", "import sys; print(sys.prefix)").Output()
	if err == nil {
		prefix := strings.TrimSpace(string(prefixBytes))
		if sameResolvedDir(prefix, venvDest) {
			if !defaultExisted && defaultEnv != venvDest {
				_ = os.RemoveAll(defaultEnv)
			}
			fmt.Fprintf(log, "coworktree: payload: venv %s rebuilt with uv\n", venvRoot)
			return true, nil
		}
	}
	removeCreated()
	fmt.Fprintf(log, "coworktree: payload: venv %s verification failed, removed rebuilt venv\n", venvRoot)
	if opts.Strict {
		return false, fmt.Errorf("venv verification failed for %s", venvRoot)
	}
	return false, nil
}
