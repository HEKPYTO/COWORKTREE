package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"coworktree/internal/cli"
)

var (
	version = "dev"
	commit  = "dev"
)

func formatVersion() string {
	return fmt.Sprintf("git-coworktree %s (%s)\n", version, commit)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[1:]
	if len(args) == 1 && args[0] == "version" {
		fmt.Fprint(os.Stdout, formatVersion())
		return
	}
	os.Exit(cli.Dispatch(ctx, args, os.Stdin, os.Stdout, os.Stderr, os.Environ()))
}
