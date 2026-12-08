package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"coworktree/internal/gitx"
	"coworktree/internal/hook"
	"coworktree/internal/lifecycle"
	"coworktree/internal/policy"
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
		case t == "--strict":
			req.Strict = true
		case t == "--no-fast-index":
			v := false
			req.FastIndex = &v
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

func isListSizes(args []string) bool {
	return len(args) == 2 && args[0] == "list" && args[1] == "--sizes"
}

func NeedsPassthrough(ctx context.Context, args []string) bool {
	if len(args) != 0 && args[0] == "doctor" {
		return false
	}
	if len(args) != 0 && args[0] == "completion" {
		return false
	}
	if len(args) != 0 && args[0] == "claude-worktree-create" {
		return false
	}
	if isListSizes(args) {
		return false
	}
	if lifecycle.HasPruneExtension(args) {
		return false
	}
	if len(args) == 0 || args[0] != "add" {
		return true
	}
	if _, ok := parseAdd(args[1:]); !ok {
		return true
	}
	indexSet := os.Getenv("GIT_INDEX_FILE") != ""
	repo := gitx.New(".")
	var v gitx.Version
	var verr error
	var active bool
	var serr error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		v, verr = repo.Version(ctx)
	}()
	go func() {
		defer wg.Done()
		active, serr = repo.SparseCheckoutActive(ctx)
	}()
	wg.Wait()
	gitOK := verr == nil && gitx.SupportsSeed(v)
	sparse := true
	if gitOK {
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
	return dispatch(ctx, args, stdin, stdout, stderr, func() int {
		return runGitWorktree(ctx, args, stdin, stdout, stderr, os.Environ())
	})
}

// Dispatch is the cmd entry point: it probes git at most once, unlike
// calling NeedsPassthrough and then Run separately.
func Dispatch(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	return dispatch(ctx, args, stdin, stdout, stderr, func() int {
		return Passthrough(ctx, args, stdin, stdout, stderr, env)
	})
}

func dispatch(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, passthrough func() int) int {
	if len(args) != 0 && args[0] == "doctor" {
		return runDoctor(ctx, args, stdout, stderr)
	}
	if len(args) != 0 && args[0] == "completion" {
		return runCompletion(args, stdout, stderr)
	}
	if len(args) != 0 && args[0] == "claude-worktree-create" {
		if len(args) != 1 {
			fmt.Fprintln(stderr, "usage: git coworktree claude-worktree-create")
			return 2
		}
		return hook.Run(ctx, stdin, stdout, stderr)
	}
	if isListSizes(args) {
		return runListSizes(ctx, stdout, stderr)
	}
	if lifecycle.HasPruneExtension(args) {
		return runPruneDryRun(ctx, args[1:], stdout, stderr)
	}
	if NeedsPassthrough(ctx, args) {
		return passthrough()
	}
	return runSeedAdd(ctx, args, stdin, stdout, stderr)
}

func runSeedAdd(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	debug.SetGCPercent(20)
	req, _ := parseAdd(args[1:])
	req.Log = stderr
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: %v\n", err)
		fmt.Fprintln(stdout, "(refused) files=0 payload_files=0 apparent=0B payload_apparent=0B disk=0B")
		return 1
	}
	res, err := seed.Add(ctx, cwd, req)
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: %v\n", err)
		fmt.Fprintln(stdout, "(refused) files=0 payload_files=0 apparent=0B payload_apparent=0B disk=0B")
		return 1
	}
	var used uint64
	if res.DiskBefore > res.DiskAfter {
		used = res.DiskBefore - res.DiskAfter
	}
	fmt.Fprintf(stdout, "(%s) files=%d payload_files=%d apparent=%dB payload_apparent=%dB disk=%dB\n", res.Mode.String(), res.Files, res.PayloadFiles, res.Apparent, res.PayloadApparent, used)
	return 0
}

func runPruneDryRun(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	opts, _, err := lifecycle.ParsePruneArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: prune: %v\n", err)
		return 2
	}
	if !opts.DryRun {
		fmt.Fprintln(stderr, "coworktree: prune extensions require --dry-run; nothing removed")
		return 2
	}
	verdicts, err := lifecycle.EvaluatePrune(ctx, ".", opts, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: prune: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, lifecycle.FormatPrune(verdicts))
	return 0
}

func runListSizes(ctx context.Context, stdout io.Writer, stderr io.Writer) int {
	rows, err := lifecycle.List(ctx, ".")
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: list --sizes: %v\n", err)
		return 1
	}
	fmt.Fprint(stdout, lifecycle.Format(rows))
	return 0
}

func runDoctor(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) > 2 {
		fmt.Fprintln(stderr, "usage: git coworktree doctor [path]")
		return 2
	}
	pathArg := "."
	if len(args) == 2 {
		pathArg = args[1]
	}
	absPath, err := filepath.Abs(pathArg)
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: doctor: %v\n", err)
		return 1
	}
	srcRoot, err := gitx.New(absPath).Toplevel(ctx)
	if err != nil {
		srcRoot, err = gitx.New(".").Toplevel(ctx)
		if err != nil {
			fmt.Fprintln(stderr, "coworktree: doctor: not in a git repository")
			return 1
		}
	}
	srcRoot = filepath.Clean(srcRoot)
	if resolved, err := filepath.EvalSymlinks(srcRoot); err == nil {
		srcRoot = resolved
	}
	strict, cerr := gitx.New(srcRoot).ConfigBool(ctx, "coworktree.strict")
	if cerr != nil {
		fmt.Fprintf(stderr, "coworktree: doctor: coworktree.strict: %v\n", cerr)
		return 1
	}
	rep, err := policy.Inspect(ctx, policy.Request{RepoRoot: srcRoot, Dest: absPath, Strict: strict})
	if err != nil {
		fmt.Fprintf(stderr, "coworktree: doctor: %v\n", err)
		return 1
	}
	sourceMode := "full copy"
	if rep.SourceCoW {
		sourceMode = "reflinked"
	}
	destMode := "full copy"
	if rep.DestCoW {
		destMode = "reflinked"
	}
	fmt.Fprintf(stdout, "source: %s\n", srcRoot)
	fmt.Fprintf(stdout, "git version: %s\n", rep.GitVersion)
	fmt.Fprintf(stdout, "source filesystem: %s (%s)\n", rep.SourceFS, sourceMode)
	fmt.Fprintf(stdout, "destination filesystem: %s (%s)\n", rep.DestFS, destMode)
	fmt.Fprintf(stdout, "destination: %s\n", absPath)
	fmt.Fprintf(stdout, "strict: %v\n", rep.Strict)
	for _, warning := range rep.Warnings {
		fmt.Fprintf(stdout, "warning: %s\n", warning)
	}
	if !rep.GitOK {
		fmt.Fprintf(stderr, "coworktree: doctor: git version %s is too old, need 2.36+\n", rep.GitVersion)
		return 1
	}
	return 0
}
