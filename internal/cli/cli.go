package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"coworktree/internal/gitx"
	"coworktree/internal/seed"
)

func parseAdd(args []string) (seed.Request, bool) {
	var req seed.Request
	var positional []string
	endFlags := false
	toks := args
	for len(toks) > 0 {
		t := toks[0]
		toks = toks[1:]
		if endFlags {
			positional = append(positional, t)
			continue
		}
		switch {
		case t == "--":
			endFlags = true
		case t == "-b":
			if len(toks) == 0 || strings.HasPrefix(toks[0], "-") {
				return seed.Request{}, false
			}
			req.Branch = toks[0]
			toks = toks[1:]
		case t == "-B":
			if len(toks) == 0 || strings.HasPrefix(toks[0], "-") {
				return seed.Request{}, false
			}
			req.Branch = toks[0]
			req.BranchForce = true
			toks = toks[1:]
		case t == "--detach":
			req.Detach = true
		case t == "-f" || t == "--force":
			req.Force = true
		case strings.HasPrefix(t, "-") && t != "-":
			return seed.Request{}, false
		default:
			positional = append(positional, t)
		}
	}
	if len(positional) == 0 || len(positional) > 2 {
		return seed.Request{}, false
	}
	req.Path = positional[0]
	if len(positional) == 2 {
		req.Commit = positional[1]
	}
	return req, true
}

func passthroughDecision(args []string, indexSet, gitOK, sparse bool) bool {
	if len(args) == 0 || args[0] != "add" {
		return true
	}
	if _, ok := parseAdd(args[1:]); !ok {
		return true
	}
	if indexSet || !gitOK || sparse {
		return true
	}
	return false
}

func NeedsPassthrough(ctx context.Context, args []string) bool {
	if len(args) == 0 || args[0] != "add" {
		return true
	}
	if _, ok := parseAdd(args[1:]); !ok {
		return true
	}
	indexSet := os.Getenv("GIT_INDEX_FILE") != ""
	repo := gitx.New(".")
	v, err := repo.Version(ctx)
	gitOK := err == nil && gitx.SupportsSeed(v)
	sparse := true
	if gitOK {
		active, serr := repo.SparseCheckoutActive(ctx)
		sparse = serr != nil || active
	}
	return passthroughDecision(args, indexSet, gitOK, sparse)
}

func runGitWorktree(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	c := exec.CommandContext(ctx, "git", append([]string{"worktree"}, args...)...)
	c.Stdin = stdin
	c.Stdout = stdout
	c.Stderr = stderr
	c.Env = env
	if err := c.Run(); err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if code == -1 {
				return 1
			}
			return code
		}
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if NeedsPassthrough(ctx, args) {
		return runGitWorktree(ctx, args, stdin, stdout, stderr, os.Environ())
	}
	req, _ := parseAdd(args[1:])
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: %v\n", err)
		fmt.Fprintln(stdout, "(refused) files=0 apparent=0B disk=0B")
		return 1
	}
	res, err := seed.Add(ctx, cwd, req)
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: %v\n", err)
		fmt.Fprintln(stdout, "(refused) files=0 apparent=0B disk=0B")
		return 1
	}
	var used uint64
	if res.DiskBefore > res.DiskAfter {
		used = res.DiskBefore - res.DiskAfter
	}
	fmt.Fprintf(stdout, "(%s) files=%d apparent=%dB disk=%dB\n", res.Mode.String(), res.Files, res.Apparent, used)
	return 0
}
