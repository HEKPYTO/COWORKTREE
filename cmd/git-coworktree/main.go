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
	os.Exit(cli.Dispatch(ctx, args, os.Stdin, os.Stdout, os.Stderr, os.Environ()))
}
