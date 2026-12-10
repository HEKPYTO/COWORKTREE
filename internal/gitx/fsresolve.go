package gitx

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (r Repo) CommonDir(ctx context.Context) (string, error) {
	if r.hasEnvOverride() {
		out, err := r.Output(ctx, "rev-parse", "--git-common-dir")
		if err != nil {
			return "", err
		}
		p := strings.TrimSpace(string(out))
		if !filepath.IsAbs(p) {
			p = filepath.Join(r.dir(), p)
		}
		return filepath.Clean(p), nil
	}
	root := r.dir()
	if resolved, ok := FastToplevel(root); ok {
		root = resolved
	}
	if isGitDir(root) {
		return commonDirOf(root), nil
	}
	dotGit := filepath.Join(root, ".git")
	info, err := os.Lstat(dotGit)
	if err != nil {
		return "", fmt.Errorf("git dir: %w", err)
	}
	if info.IsDir() {
		return dotGit, nil
	}
	admin, ok := parseGitdirFile(dotGit)
	if !ok {
		return "", fmt.Errorf("git dir: parse %s", dotGit)
	}
	return commonDirOf(admin), nil
}

func FastToplevel(dir string) (string, bool) {
	if hasGitDiscoveryEnv() {
		return "", false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	cur := filepath.Clean(abs)
	for {
		gitPath := filepath.Join(cur, ".git")
		info, err := os.Lstat(gitPath)
		if err == nil {
			if info.IsDir() {
				if _, herr := os.Stat(filepath.Join(gitPath, "HEAD")); herr == nil {
					return cur, true
				}
				return "", false
			}
			if info.Mode().IsRegular() {
				if _, ok := parseGitdirFile(gitPath); ok {
					return cur, true
				}
				return "", false
			}
			return "", false
		}
		if !os.IsNotExist(err) {
			return "", false
		}
		if isGitDir(cur) {
			return "", false
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		cur = parent
	}
}

func isGitDir(dir string) bool {
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err != nil {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, "objects"))
	return err == nil && info.IsDir()
}

func hasGitDiscoveryEnv() bool {
	for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_NAMESPACE", "GIT_COMMON_DIR", "GIT_CEILING_DIRECTORIES", "GIT_DISCOVERY_ACROSS_FILESYSTEM"} {
		if os.Getenv(key) != "" {
			return true
		}
	}
	return false
}

func parseGitdirFile(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, "gitdir:") {
		return "", false
	}
	target := strings.TrimSpace(line[len("gitdir:"):])
	if target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return filepath.Clean(target), true
}

func isHexOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := range s {
		c := s[i]
		if !strings.ContainsRune("0123456789abcdef", rune(c)) {
			return false
		}
	}
	return true
}

func (r Repo) hasEnvOverride() bool {
	if hasGitDiscoveryEnv() {
		return true
	}
	for _, key := range []string{"GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES"} {
		if os.Getenv(key) != "" {
			return true
		}
	}
	for _, e := range r.Env {
		if strings.HasPrefix(e, "GIT_CONFIG") {
			return true
		}
		for _, key := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_INDEX_FILE"} {
			if strings.HasPrefix(e, key+"=") {
				return true
			}
		}
	}
	return false
}

func commonDirFast(gitDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		if os.IsNotExist(err) {
			return gitDir, true
		}
		return "", false
	}
	target := strings.TrimSpace(string(data))
	if target == "" {
		return "", false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(gitDir, target)
	}
	return filepath.Clean(target), true
}

func commonDirOf(gitDir string) string {
	data, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return gitDir
	}
	target := strings.TrimSpace(string(data))
	if target == "" {
		return gitDir
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(gitDir, target)
	}
	return filepath.Clean(target)
}

func looseRefOID(dirs []string, ref string) (string, bool) {
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			continue
		}
		seen[d] = true
		data, err := os.ReadFile(filepath.Join(d, filepath.FromSlash(ref)))
		if err == nil {
			oid := strings.TrimSpace(string(data))
			if isHexOID(oid) {
				return oid, true
			}
			return "", false
		}
		if !os.IsNotExist(err) {
			return "", false
		}
	}
	return "", false
}

func packedRefOID(dirs []string, ref string) (string, bool) {
	seen := map[string]bool{}
	for _, d := range dirs {
		if seen[d] {
			continue
		}
		seen[d] = true
		data, err := os.ReadFile(filepath.Join(d, "packed-refs"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "^") {
				continue
			}
			sp := strings.Index(line, " ")
			if sp == -1 {
				continue
			}
			if strings.TrimSpace(line[sp+1:]) == ref {
				oid := strings.TrimSpace(line[:sp])
				if isHexOID(oid) {
					return oid, true
				}
				return "", false
			}
		}
	}
	return "", false
}

func (r Repo) headOIDFromFS() (string, bool) {
	if r.hasEnvOverride() {
		return "", false
	}
	dir := r.dir()
	gitPath := filepath.Join(dir, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil {
		return "", false
	}
	var gitDir string
	if info.IsDir() {
		gitDir = gitPath
	} else if info.Mode().IsRegular() {
		target, ok := parseGitdirFile(gitPath)
		if !ok {
			return "", false
		}
		gitDir = target
	} else {
		return "", false
	}
	data, err := os.ReadFile(filepath.Join(gitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	content := strings.TrimSpace(string(data))
	if isHexOID(content) {
		return content, true
	}
	if !strings.HasPrefix(content, "ref:") {
		return "", false
	}
	ref := strings.TrimSpace(content[len("ref:"):])
	if !strings.HasPrefix(ref, "refs/") || strings.Contains(ref, "..") {
		return "", false
	}
	dirs := []string{gitDir, commonDirOf(gitDir)}
	if oid, ok := looseRefOID(dirs, ref); ok {
		return oid, true
	}
	return packedRefOID(dirs, ref)
}
