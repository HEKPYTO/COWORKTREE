//go:build windows

package cli

import (
	"context"
	"io"
)

func Passthrough(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, env []string) int {
	return runGitWorktree(ctx, args, stdin, stdout, stderr, env)
}
