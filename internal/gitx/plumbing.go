package gitx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

type LsFlags struct {
	SkipWorktree    bool
	AssumeUnchanged bool
}

func (r Repo) SparseCheckoutActive(ctx context.Context) (bool, error) {
	out, err := r.Output(ctx, "config", "--get", "core.sparseCheckout")
	if err == nil && strings.TrimSpace(string(out)) == "true" {
		return true, nil
	}
	gp, err := r.Output(ctx, "rev-parse", "--git-path", "info/sparse-checkout")
	if err != nil {
		return false, nil
	}
	p := strings.TrimSpace(string(gp))
	if !filepath.IsAbs(p) {
		p = filepath.Join(r.dir(), p)
	}
	info, err := os.Stat(p)
	if err != nil {
		return false, nil
	}
	return info.Size() > 0, nil
}

func parseStatusPorcelainZ(data []byte) map[string]string {
	m := make(map[string]string)
	toks := strings.Split(string(data), "\x00")
	for len(toks) > 0 {
		rec := toks[0]
		toks = toks[1:]
		if 3 > len(rec) {
			continue
		}
		xy := rec[:2]
		path := rec[3:]
		if strings.ContainsAny(xy, "RC") && len(toks) > 0 {
			toks = toks[1:]
		}
		if xy == "??" {
			continue
		}
		m[path] = xy
	}
	return m
}

func (r Repo) StatusPorcelainZ(ctx context.Context) (map[string]string, error) {
	out, err := r.Output(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=no")
	if err != nil {
		return nil, err
	}
	return parseStatusPorcelainZ(out), nil
}

func parseLsFilesModes(data []byte) map[string]string {
	m := make(map[string]string)
	for _, rec := range strings.Split(string(data), "\x00") {
		if rec == "" {
			continue
		}
		tab := strings.Index(rec, "\t")
		if tab == -1 {
			continue
		}
		fields := strings.Fields(rec[:tab])
		if len(fields) == 0 {
			continue
		}
		m[rec[tab+1:]] = fields[0]
	}
	return m
}

func (r Repo) LsFilesModes(ctx context.Context) (map[string]string, error) {
	out, err := r.Output(ctx, "ls-files", "-s", "-z")
	if err != nil {
		return nil, err
	}
	return parseLsFilesModes(out), nil
}

func parseLsFilesFlags(data []byte) map[string]LsFlags {
	m := make(map[string]LsFlags)
	for _, rec := range strings.Split(string(data), "\x00") {
		if 2 > len(rec) {
			continue
		}
		letter := rune(rec[0])
		m[rec[2:]] = LsFlags{
			SkipWorktree:    unicode.ToUpper(letter) == 'S',
			AssumeUnchanged: unicode.IsLower(letter),
		}
	}
	return m
}

func (r Repo) LsFilesFlags(ctx context.Context) (map[string]LsFlags, error) {
	out, err := r.Output(ctx, "ls-files", "-v", "-z")
	if err != nil {
		return nil, err
	}
	return parseLsFilesFlags(out), nil
}

var attrNames = []string{"filter", "ident", "working-tree-encoding", "eol"}

func parseCheckAttrZ(data []byte) map[string]map[string]string {
	m := make(map[string]map[string]string)
	toks := strings.Split(string(data), "\x00")
	for len(toks) > 2 {
		path, attr, val := toks[0], toks[1], toks[2]
		toks = toks[3:]
		if m[path] == nil {
			m[path] = make(map[string]string)
		}
		m[path][attr] = val
	}
	return m
}

func (r Repo) CheckAttrs(ctx context.Context, paths []string) (map[string]map[string]string, error) {
	if len(paths) == 0 {
		return make(map[string]map[string]string), nil
	}
	input := []byte(strings.Join(paths, "\x00") + "\x00")
	args := append([]string{"check-attr", "-z", "--stdin"}, attrNames...)
	out, err := r.OutputWithInput(ctx, input, args...)
	if err != nil {
		return nil, err
	}
	return parseCheckAttrZ(out), nil
}
