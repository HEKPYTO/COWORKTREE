package gitx

import (
	"context"
	"strings"
)

func (r Repo) ReadTree(ctx context.Context) error {
	return r.Run(ctx, "read-tree", "HEAD")
}

func (r Repo) UpdateIndexRefresh(ctx context.Context) error {
	return r.Run(ctx, "update-index", "--really-refresh")
}

func (r Repo) ResetHard(ctx context.Context) error {
	return r.Run(ctx, "reset", "--hard", "HEAD")
}

func (r Repo) HeadOID(ctx context.Context) (string, error) {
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
	args = append(args, path, commit)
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
