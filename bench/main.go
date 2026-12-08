package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	cfg := DefaultFixtureConfig()
	out := flag.String("out", "", "fixture directory (temp dir if empty)")
	flag.IntVar(&cfg.Tracked, "tracked", cfg.Tracked, "tracked file count")
	flag.IntVar(&cfg.Payload, "payload", cfg.Payload, "payload file count")
	flag.Int64Var(&cfg.TrackedBytes, "tracked-bytes", cfg.TrackedBytes, "bytes per tracked file")
	flag.Int64Var(&cfg.PayloadBytes, "payload-bytes", cfg.PayloadBytes, "bytes per payload file")
	flag.Int64Var(&cfg.SparseBytes, "sparse-bytes", cfg.SparseBytes, "sparse file size")
	flag.Parse()
	root := *out
	var err error
	if root == "" {
		root, err = os.MkdirTemp("", "coworktree-bench-fixture-*")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer os.RemoveAll(root)
	}
	if err := GenerateFixture(root, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(root)
}
