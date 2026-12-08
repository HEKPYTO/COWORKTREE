package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

func (r Repo) ReadTree(ctx context.Context) error {
	return r.Run(ctx, "-c", "index.version=2", "read-tree", "HEAD")
}

func (r Repo) UpdateIndexRefresh(ctx context.Context) error {
	c := r.cmd(ctx, "update-index", "--really-refresh")
	var stderr bytes.Buffer
	c.Stderr = &stderr
	err := c.Run()
	if err == nil {
		return nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && strings.TrimSpace(stderr.String()) == "" {
		return nil
	}
	return fmt.Errorf("git update-index --really-refresh: %w: %s", err, strings.TrimSpace(stderr.String()))
}

func (r Repo) ConfigBool(ctx context.Context, key string) (bool, error) {
	out, err := r.Output(ctx, "config", "--get", "--bool", key)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && strings.TrimSpace(string(out)) == "" {
			return false, nil
		}
		return false, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}
func (r Repo) ConfigString(ctx context.Context, key string) (string, error) {
	out, err := r.Output(ctx, "config", "--get", key)
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 && strings.TrimSpace(string(out)) == "" {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r Repo) ResetHard(ctx context.Context) error {
	return r.Run(ctx, "reset", "--hard", "HEAD")
}

func (r Repo) HeadOID(ctx context.Context) (string, error) {
	if oid, ok := r.headOIDFromFS(); ok {
		return oid, nil
	}
	out, err := r.Output(ctx, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r Repo) WorktreeAddNoCheckoutLocked(
	ctx context.Context,
	path, commit, branch string,
	branchForce, detach, force bool,
) error {
	args := []string{"worktree", "add", "--no-checkout", "--lock"}
	if branch != "" {
		if branchForce {
			args = append(args, "-B", branch)
		} else {
			args = append(args, "-b", branch)
		}
	}
	if detach {
		args = append(args, "--detach")
	}
	if force {
		args = append(args, "-f")
	}
	if commit == "" {
		commit = "HEAD"
	}
	args = append(args, "--", path, commit)
	return r.Run(ctx, args...)
}

func (r Repo) WorktreeUnlock(ctx context.Context, path string) error {
	return r.Run(ctx, "worktree", "unlock", path)
}

func (r Repo) WorktreeRemove(ctx context.Context, path string) error {
	return r.Run(ctx, "worktree", "remove", "--force", path)
}

func (r Repo) BranchDelete(ctx context.Context, branch string) error {
	return r.Run(ctx, "branch", "-D", branch)
}

func (r Repo) BranchExists(ctx context.Context, branch string) bool {
	_, err := r.Output(ctx, "rev-parse", "--verify", "-q", "refs/heads/"+branch)
	return err == nil
}

func (r Repo) HookPostCheckout(ctx context.Context, zeroOID, headOID string) error {
	return r.Run(ctx, "hook", "run", "--ignore-missing", "post-checkout", "--", zeroOID, headOID, "1")
}

func (r Repo) Toplevel(ctx context.Context) (string, error) {
	out, err := r.Output(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r Repo) Branches(ctx context.Context) ([]string, error) {
	out, err := r.Output(ctx, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			names = append(names, line)
		}
	}
	return names, nil
}

func (r Repo) WorktreePrune(ctx context.Context) error {
	return r.Run(ctx, "worktree", "prune")
}
func (r Repo) IsAncestor(ctx context.Context, ancestor string) (bool, error) {
	c := r.cmd(ctx, "merge-base", "--is-ancestor", ancestor, "HEAD")
	var stderr bytes.Buffer
	c.Stderr = &stderr
	err := c.Run()
	if err == nil {
		return true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("git merge-base --is-ancestor: %w: %s", err, strings.TrimSpace(stderr.String()))
}
