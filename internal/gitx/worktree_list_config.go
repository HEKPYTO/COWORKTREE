package gitx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func plainListConfigFallback(commonDir string) bool {
	if _, ok := os.LookupEnv("GIT_CONFIG"); ok {
		return true
	}
	if envConfigFallback() {
		return true
	}
	queue := plainListConfigFiles(commonDir)
	seen := map[string]bool{}
	for len(queue) > 0 {
		if len(seen) > 32 {
			return true
		}
		f := queue[0]
		queue = queue[1:]
		abs, err := filepath.Abs(f)
		if err != nil {
			abs = filepath.Clean(f)
		}
		if seen[abs] {
			continue
		}
		seen[abs] = true
		hit, includes, missed := scanGitConfigFile(abs)
		if missed {
			if _, statErr := os.Stat(abs); statErr != nil {
				continue
			}
			return true
		}
		if hit {
			return true
		}
		for _, inc := range includes {
			queue = append(queue, resolveIncludePath(inc, abs))
		}
	}
	return false
}

func envConfigFallback() bool {
	params := strings.ToLower(os.Getenv("GIT_CONFIG_PARAMETERS"))
	if strings.Contains(params, "core.abbrev=") || strings.Contains(params, "core.worktree=") || strings.Contains(params, "core.bare=") || strings.Contains(params, "core.quotepath=") {
		return true
	}
	countStr, ok := os.LookupEnv("GIT_CONFIG_COUNT")
	if !ok {
		return false
	}
	count, err := strconv.Atoi(countStr)
	if err != nil {
		return true
	}
	for i := 0; count > i; i++ {
		key := strings.ToLower(os.Getenv("GIT_CONFIG_KEY_" + strconv.Itoa(i)))
		if key == "core.abbrev" || key == "core.worktree" || key == "core.bare" || key == "core.quotepath" {
			return true
		}
	}
	return false
}

func plainListConfigFiles(commonDir string) []string {
	var files []string
	if v, ok := os.LookupEnv("GIT_CONFIG_SYSTEM"); ok {
		if v != "" && v != "/dev/null" {
			files = append(files, v)
		}
	} else if _, nosys := os.LookupEnv("GIT_CONFIG_NOSYSTEM"); !nosys {
		files = append(files, "/etc/gitconfig")
		if gp, err := exec.LookPath("git"); err == nil {
			prefix := filepath.Dir(filepath.Dir(gp))
			if prefix != "" && prefix != "/" {
				files = append(files, filepath.Join(prefix, "etc", "gitconfig"))
			}
		}
	}
	if v, ok := os.LookupEnv("GIT_CONFIG_GLOBAL"); ok {
		if v != "" && v != "/dev/null" {
			files = append(files, v)
		}
	} else {
		home, _ := os.UserHomeDir()
		if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
			files = append(files, filepath.Join(x, "git", "config"))
		} else if home != "" {
			files = append(files, filepath.Join(home, ".config", "git", "config"))
		}
		if home != "" {
			files = append(files, filepath.Join(home, ".gitconfig"))
		}
	}
	files = append(files, filepath.Join(commonDir, "config"))
	files = append(files, filepath.Join(commonDir, "config.worktree"))
	return files
}

func scanGitConfigFile(path string) (bool, []string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, nil, true
	}
	section := ""
	var includes []string
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			section = configSectionName(line)
			continue
		}
		key, value, hasEq := splitConfigLine(line)
		if key == "" {
			continue
		}
		if section == "core" {
			if key == "abbrev" || key == "worktree" || key == "quotepath" {
				return true, includes, false
			}
			if key == "bare" && configBoolTrue(value, hasEq) {
				return true, includes, false
			}
		}
		if (section == "include" || section == "includeif") && key == "path" && value != "" {
			includes = append(includes, value)
		}
	}
	return false, includes, false
}

func configSectionName(line string) string {
	end := strings.Index(line, "]")
	if end == -1 {
		return ""
	}
	inner := strings.TrimSpace(line[1:end])
	fields := strings.FieldsFunc(inner, func(r rune) bool { return r == ' ' || r == '\t' || r == '"' })
	if len(fields) == 0 {
		return ""
	}
	return strings.ToLower(fields[0])
}

func splitConfigLine(line string) (string, string, bool) {
	eq := strings.Index(line, "=")
	var keyPart, valPart string
	hasEq := eq != -1
	if hasEq {
		keyPart = line[:eq]
		valPart = line[eq+1:]
	} else {
		keyPart = line
	}
	keyPart = strings.TrimSpace(keyPart)
	if idx := strings.IndexAny(keyPart, "#;"); idx != -1 && !hasEq {
		keyPart = strings.TrimSpace(keyPart[:idx])
	}
	fields := strings.Fields(strings.ToLower(keyPart))
	if len(fields) == 0 {
		return "", "", hasEq
	}
	valPart = strings.TrimSpace(valPart)
	if idx := strings.IndexAny(valPart, "#;"); idx != -1 {
		valPart = strings.TrimSpace(valPart[:idx])
	}
	if unq, err := strconv.Unquote(valPart); err == nil {
		valPart = unq
	}
	return fields[0], valPart, hasEq
}

func configBoolTrue(value string, hasEq bool) bool {
	if !hasEq {
		return true
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "yes", "on":
		return true
	case "false", "no", "off", "":
		return false
	}
	if n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64); err == nil {
		return n != 0
	}
	return false
}

func resolveIncludePath(inc, fromFile string) string {
	if strings.HasPrefix(inc, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return filepath.Join(home, inc[2:])
	}
	if !filepath.IsAbs(inc) {
		inc = filepath.Join(filepath.Dir(fromFile), inc)
	}
	return inc
}
