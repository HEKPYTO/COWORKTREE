package gitx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func envConfigOverrides() bool {
	for _, key := range []string{"GIT_CONFIG", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_SYSTEM", "GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_NOSYSTEM"} {
		if _, ok := os.LookupEnv(key); ok {
			return true
		}
	}
	return false
}

func configTextHasAny(commonDir string, needles ...string) (bool, bool) {
	for _, f := range plainListConfigFiles(commonDir) {
		data, err := os.ReadFile(f)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return false, false
		}
		lower := bytes.ToLower(data)
		for _, n := range needles {
			if bytes.Contains(lower, []byte(n)) {
				return true, true
			}
		}
	}
	return false, true
}

func (r Repo) IndexPathFast() (string, bool) {
	if _, present := os.LookupEnv("GIT_INDEX_FILE"); present || r.hasEnvOverride() {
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
	return filepath.Join(gitDir, "index"), true
}

func (r Repo) ObjectFormatFast() (string, bool) {
	if envConfigOverrides() || r.hasEnvOverride() {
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
	commonDir, ok := commonDirFast(gitDir)
	if !ok {
		return "", false
	}
	hit, proven := configTextHasAny(commonDir, "objectformat", "include")
	if !proven || hit {
		return "", false
	}
	return "sha1", true
}

func nonEmptyFile(path string) (bool, bool) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, true
		}
		return false, false
	}
	if !info.Mode().IsRegular() {
		return false, false
	}
	return info.Size() > 0, true
}

func systemAttrsFiles() []string {
	files := []string{"/etc/gitattributes"}
	if gp, err := exec.LookPath("git"); err == nil {
		prefix := filepath.Dir(filepath.Dir(gp))
		if prefix != "" && prefix != "/" {
			files = append(files, filepath.Join(prefix, "etc", "gitattributes"))
		}
	}
	return files
}

func (r Repo) AttrsProvablyEmpty(srcRoot string, candidates []string, deleted []string) bool {
	if envConfigOverrides() || r.hasEnvOverride() {
		return false
	}
	if _, present := os.LookupEnv("GIT_ATTR_SOURCE"); present {
		return false
	}
	for _, e := range r.Env {
		if strings.HasPrefix(e, "GIT_ATTR_SOURCE=") {
			return false
		}
	}
	root, ok := FastToplevel(srcRoot)
	if !ok || filepath.Clean(root) != filepath.Clean(srcRoot) {
		if !ok {
			return false
		}
		srcRoot = root
	}
	gitDir, ok := gitDirOfRoot(srcRoot)
	if !ok {
		return false
	}
	commonDir, ok := commonDirFast(gitDir)
	if !ok {
		return false
	}
	hit, proven := configTextHasAny(commonDir, "attributesfile", "include")
	if !proven || hit {
		return false
	}
	attrPaths := []string{
		filepath.Join(commonDir, "info", "attributes"),
		filepath.Join(gitDir, "info", "attributes"),
	}
	attrPaths = append(attrPaths, systemAttrsFiles()...)
	for _, p := range attrPaths {
		nonEmpty, proven := nonEmptyFile(p)
		if !proven || nonEmpty {
			return false
		}
	}
	attrFile := ""
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		attrFile = filepath.Join(xdg, "git", "attributes")
	} else if home, err := os.UserHomeDir(); err == nil && home != "" {
		attrFile = filepath.Join(home, ".config", "git", "attributes")
	}
	if attrFile != "" {
		nonEmpty, proven := nonEmptyFile(attrFile)
		if !proven || nonEmpty {
			return false
		}
	}
	dirs := map[string]bool{".": true}
	for _, cand := range candidates {
		slash := filepath.ToSlash(cand)
		for {
			i := strings.LastIndex(slash, "/")
			if i < 0 {
				break
			}
			slash = slash[:i]
			dirs[slash] = true
			if len(dirs) > 4096 {
				return false
			}
		}
	}
	for _, del := range deleted {
		slash := filepath.ToSlash(del)
		dir := "."
		base := slash
		if i := strings.LastIndex(slash, "/"); i >= 0 {
			dir = slash[:i]
			base = slash[i+1:]
		}
		if base == ".gitattributes" && dirs[dir] {
			return false
		}
	}
	for d := range dirs {
		p := filepath.Join(srcRoot, filepath.FromSlash(d), ".gitattributes")
		if _, err := os.Lstat(p); err == nil {
			return false
		} else if !os.IsNotExist(err) {
			return false
		}
	}
	return true
}
