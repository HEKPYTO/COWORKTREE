//go:build !windows

package cli

import (
	"context"
	"io"
	"os/exec"
	"syscall"
)

func Passthrough(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	if gitPath, err := exec.LookPath("git"); err == nil {
		argv := append([]string{"git", "worktree"}, args...)
		_ = syscall.Exec(gitPath, argv, env)
	}
	return runGitWorktree(ctx, args, stdin, stdout, stderr, env)
}
