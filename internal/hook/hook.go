package hook

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"coworktree/internal/gitx"
	"coworktree/internal/lifecycle"
	"coworktree/internal/seed"
)

type Input struct {
	SessionID      string `json:"session_id"`
	TranscriptPath string `json:"transcript_path"`
	Cwd            string `json:"cwd"`
	HookEventName  string `json:"hook_event_name"`
	Name           string `json:"name"`
}

func validName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, ".") || strings.Contains(name, "..") {
		return false
	}
	for i := 0; i != len(name); i++ {
		c := name[i]
		ok := c >= 'a' && 'z' >= c || c >= 'A' && 'Z' >= c || c >= '0' && '9' >= c || c == '-' || c == '_' || c == '.'
		if !ok {
			return false
		}
	}
	c := name[0]
	return c >= 'a' && 'z' >= c || c >= 'A' && 'Z' >= c || c >= '0' && '9' >= c
}

func symlinkGuard(root, dst string) error {
	rel, err := filepath.Rel(root, dst)
	if err != nil {
		return err
	}
	cur := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, part)
		info, serr := os.Lstat(cur)
		if serr != nil {
			return nil
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlinked path component %s", cur)
		}
	}
	return nil
}

func Run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) int {
	var in Input
	dec := json.NewDecoder(stdin)
	if err := dec.Decode(&in); err != nil {
		fmt.Fprintf(stderr, "coworktree: hook: invalid JSON: %v\n", err)
		return 1
	}
	var extra struct{}
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			fmt.Fprintln(stderr, "coworktree: hook: trailing JSON data")
			return 1
		}
		fmt.Fprintf(stderr, "coworktree: hook: invalid JSON: %v\n", err)
		return 1
	}
	if in.HookEventName != "" && in.HookEventName != "WorktreeCreate" {
		fmt.Fprintf(stderr, "coworktree: hook: unexpected hook_event_name %q\n", in.HookEventName)
		return 1
	}
	if !validName(in.Name) {
		fmt.Fprintf(stderr, "coworktree: hook: invalid worktree name %q\n", in.Name)
		return 1
	}
	cwd := in.Cwd
	if cwd == "" {
		cwd = "."
	}
	listOut, err := gitx.New(cwd).Output(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: hook: %v\n", err)
		return 1
	}
	rows := lifecycle.ParsePorcelainZ(listOut)
	if len(rows) == 0 {
		fmt.Fprintln(stderr, "coworktree: hook: no main worktree found")
		return 1
	}
	root := rows[0].Path
	root = filepath.Clean(root)
	if resolved, rerr := filepath.EvalSymlinks(root); rerr == nil {
		root = resolved
	}
	dst := filepath.Join(root, ".claude", "worktrees", in.Name)
	if err := symlinkGuard(root, dst); err != nil {
		fmt.Fprintf(stderr, "coworktree: hook: %v\n", err)
		return 1
	}
	res, err := seed.Add(ctx, root, seed.Request{Path: dst, Branch: "worktree-" + in.Name, Log: stderr})
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: hook: %v\n", err)
		return 1
	}
	var used uint64
	if res.DiskBefore > res.DiskAfter {
		used = res.DiskBefore - res.DiskAfter
	}
	fmt.Fprintf(stderr, "coworktree: (%s) files=%d payload_files=%d apparent=%dB payload_apparent=%dB disk=%dB\n", res.Mode.String(), res.Files, res.PayloadFiles, res.Apparent, res.PayloadApparent, used)
	fmt.Fprintln(stdout, dst)
	return 0
}
