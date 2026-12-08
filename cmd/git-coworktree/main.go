package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"coworktree/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[1:]
	if cli.NeedsPassthrough(ctx, args) {
		os.Exit(cli.Passthrough(ctx, args, os.Stdin, os.Stdout, os.Stderr, os.Environ()))
	}
	os.Exit(cli.Run(ctx, args, os.Stdin, os.Stdout, os.Stderr))
}
