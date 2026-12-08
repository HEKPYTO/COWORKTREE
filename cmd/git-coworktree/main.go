package main

import (
	"context"
	"os"

	"coworktree/internal/cli"
)

func main() {
	ctx := context.Background()
	args := os.Args[1:]
	if cli.NeedsPassthrough(ctx, args) {
		os.Exit(cli.Passthrough(ctx, args, os.Stdin, os.Stdout, os.Stderr, os.Environ()))
	}
	os.Exit(cli.Run(ctx, args, os.Stdin, os.Stdout, os.Stderr))
}
