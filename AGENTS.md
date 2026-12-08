# Agent instructions — git-coworktree

Build Phase 1 now. The owner approved the full plan on 2026-12-08.
No design decision remains open. Stop only on a failing gate. Report
the failing command and its output word for word. Do not invent a replacement decision.

## Read first, in this order

1. This file.
2. `~/Documents/research-plans/coworktree/docs/architecture.md`
3. `~/Documents/research-plans/coworktree/docs/testing.md`
4. `~/Documents/research-plans/coworktree/docs/roadmap.md`
5. `bench/README.md` in this repo.

## Locked decisions

- Clean room. Write every line from the spec. Never fetch, read, or copy
  incumbent source. Run incumbent binaries as black-box oracles only.
- Language Go. Module path `coworktree`. Binary name `git-coworktree`.
- License Apache-2.0. See `LICENSE` in the repo root.
- Seeding sequence: architecture.md §3. Implement the steps in order.
- Every `add` prints `(reflinked | full copy | refused)` with byte counts.
- Never fall back to hardlinks on a writable tree.
- Precedence on conflict: current owner instruction, then this file, then
  architecture.md, then testing.md, then roadmap.md, then README.md.

## Start Phase 1 at once

1. Build the `bench/` harness from `bench/README.md`.
2. Implement `internal/cli`, `internal/gitx`, `internal/seed`, and the
   darwin, linux, and generic engines from architecture.md §2 and §3.
3. Publish bench table v1 in `bench/` under architecture.md §4 rules.

## Build, test, smoke

Run these commands from the repo root. Every command must exit 0.

```sh
go vet ./...
go build ./...
go test ./...
mkdir -p /tmp/git-coworktree-test
go build -o /tmp/git-coworktree-test/git-coworktree ./cmd/git-coworktree
```

Smoke test, inside any git repository with `/tmp/git-coworktree-test` at
the front of `PATH`: `git coworktree list` must print exactly the same
text as `git worktree list` and must exit 0.

## Done means

A phase is done only when every gate in testing.md for that phase passes.
Record measured numbers in `bench/results-<date>-<os>.md`. Update the
Status line in `~/Documents/research-plans/coworktree/docs/README.md`.
Commit each verified unit separately.
