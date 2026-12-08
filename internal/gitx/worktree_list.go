package gitx

import (
	"os"
	"path/filepath"
	"strings"
)

type plainEntry struct {
	path   string
	suffix string
}

func (r Repo) PlainWorktreeList() (string, bool) {
	if r.hasEnvOverride() {
		return "", false
	}
	root, ok := FastToplevel(r.dir())
	if !ok {
		return "", false
	}
	gitDir, ok := gitDirOfRoot(root)
	if !ok {
		return "", false
	}
	commonDir := commonDirOf(gitDir)
	if filepath.Base(commonDir) != ".git" || hasCoreWorktree(commonDir) {
		return "", false
	}
	mainRoot := filepath.Dir(commonDir)
	if _, err := os.Lstat(mainRoot); err != nil {
		return "", false
	}
	mainPath := canonicalPath(mainRoot)
	mainSuffix, ok := plainHeadSuffix(commonDir, []string{commonDir})
	if !ok {
		return "", false
	}
	entries := []plainEntry{{path: mainPath, suffix: mainSuffix}}
	wtRoot := filepath.Join(commonDir, "worktrees")
	wtEntries, err := os.ReadDir(wtRoot)
	if err != nil && !os.IsNotExist(err) {
		return "", false
	}
	for _, wt := range wtEntries {
		if !wt.IsDir() {
			return "", false
		}
		idGitDir := filepath.Join(wtRoot, wt.Name())
		if _, err := os.Lstat(filepath.Join(idGitDir, "locked")); err == nil {
			return "", false
		}
		if _, err := os.Lstat(filepath.Join(idGitDir, "bare")); err == nil {
			return "", false
		}
		dest, ok := linkedDest(idGitDir)
		if !ok {
			return "", false
		}
		suffix, ok := plainHeadSuffix(idGitDir, []string{idGitDir, commonDir})
		if !ok {
			return "", false
		}
		entries = append(entries, plainEntry{path: canonicalPath(dest), suffix: suffix})
	}
	maxPath := 0
	for _, e := range entries {
		if len(e.path) > maxPath {
			maxPath = len(e.path)
		}
	}
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(e.path)
		b.WriteString(strings.Repeat(" ", maxPath-len(e.path)+1))
		b.WriteString(e.suffix)
		b.WriteByte('\n')
	}
	return b.String(), true
}

func gitDirOfRoot(root string) (string, bool) {
	gitPath := filepath.Join(root, ".git")
	info, err := os.Lstat(gitPath)
	if err != nil {
		return "", false
	}
	if info.IsDir() {
		return gitPath, true
	}
	if info.Mode().IsRegular() {
		return parseGitdirFile(gitPath)
	}
	return "", false
}

func canonicalPath(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return filepath.ToSlash(resolved)
	}
	return filepath.ToSlash(p)
}

func linkedDest(idGitDir string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(idGitDir, "gitdir"))
	if err != nil {
		return "", false
	}
	target := strings.TrimSpace(string(data))
	if target == "" || filepath.Base(target) != ".git" {
		return "", false
	}
	dest := filepath.Dir(target)
	if _, err := os.Lstat(filepath.Join(dest, ".git")); err != nil {
		return "", false
	}
	return dest, true
}

func plainHeadSuffix(headGitDir string, refDirs []string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(headGitDir, "HEAD"))
	if err != nil {
		return "", false
	}
	content := strings.TrimSpace(string(data))
	if isHexOID(content) || !strings.HasPrefix(content, "ref:") {
		return "", false
	}
	ref := strings.TrimSpace(content[len("ref:"):])
	if !strings.HasPrefix(ref, "refs/heads/") || strings.Contains(ref, "..") {
		return "", false
	}
	oid, ok := looseRefOID(refDirs, ref)
	if !ok {
		oid, ok = packedRefOID(refDirs, ref)
	}
	if !ok {
		return "", false
	}
	branch := ref[len("refs/heads/"):]
	return oid[:7] + " [" + branch + "]", true
}

func hasCoreWorktree(commonDir string) bool {
	if _, err := os.Lstat(filepath.Join(commonDir, "config.worktree")); err == nil {
		return true
	}
	data, err := os.ReadFile(filepath.Join(commonDir, "config"))
	if err != nil {
		return false
	}
	inCore := false
	for _, line := range strings.Split(string(data), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			inCore = trimmed == "[core]"
			continue
		}
		if inCore && strings.HasPrefix(trimmed, "worktree") {
			rest := strings.TrimSpace(trimmed[len("worktree"):])
			if strings.HasPrefix(rest, "=") {
				return true
			}
		}
	}
	return false
}
