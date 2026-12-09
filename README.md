# git-coworktree

[![Go](https://img.shields.io/badge/go-1.27-blue)](https://go.dev)
[![CI](https://img.shields.io/github/actions/workflow/status/HEKPYTO/GIT-COWORKTREE/ci.yml)](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/workflows/ci.yml)
[![Version](https://img.shields.io/github/v/tag/HEKPYTO/GIT-COWORKTREE?label=version)](https://github.com/HEKPYTO/GIT-COWORKTREE/tags)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

`git-coworktree` seeds a `git worktree` from a clean tracked tree with copy-on-write reflinks where the filesystem supports them, then places ignored payload files listed in `.worktreeinclude`. It falls back to a labelled full copy when reflinks are unavailable, and passes every flag or subcommand it does not implement through to native `git worktree`.

## Features

- Adaptive qualification. Seeding uses sequential or parallel path qualification based on repository size and selected path count.
- Exact tracked directory clone. Complete tracked directories are cloned as one unit and the staged tree is verified before use.
- Coalesced index verification. The fast path batches index stat and verification, then refreshes the index when entries differ.
- Escaping symlink policy. Payload symlinks that resolve outside the worktree are skipped. A directory clone is disqualified when a selected path escapes.
- Case-collision refusal. An add stops before creating a worktree when tracked paths collide on a case-insensitive filesystem.
- Supported `add` flags: `-b`, `-B`, `--detach`, `-f`, `--force`, `--strict`, `--no-fast-index`, an optional commit, and a path. Other flags and subcommands pass through to native git.
- Payload handling. Files ignored by `.gitignore` and listed in `.worktreeinclude` are copied in. Python venvs are rebuilt with `uv sync` when `uv` is on `PATH`, never transplanted.
- Inspection and recovery. `list --sizes` adds per-tree disk use. `prune --dry-run` reports candidates without removing them. `doctor [path]` reports git version, filesystems, and strict state. The next add reclaims a destination left locked by a hard kill.
- Verification workflows. CI gates run sustained soak on macOS, Linux ext4, and Windows NTFS, and verify published release assets on six runners. Those gates are not a Windows runtime result measured here.

Shell completions for bash, zsh, and fish are included, along with a Claude `WorktreeCreate` hook adapter (`claude-worktree-create`).

## Quick start

Prerequisites: Git 2.36 or newer and Go 1.27. Build the binary in a directory on `PATH` (`~/.local/bin/` here), then run it from inside a repository:

```sh
go build -o git-coworktree ./cmd/git-coworktree
mkdir -p ~/.local/bin
install -m 0755 git-coworktree ~/.local/bin/
git coworktree version
git coworktree add ../wt-feature -b feature
git -C ../wt-feature status
```

## Results

Paired ours-versus-oracle ratios on a loaded 8-core Apple M2 host (macOS 27, APFS). Lower is better; a value below 1.0 favors ours. `Losses` counts scenario-metric cells with a median ratio above 1.0: 7 of 54 measured cells. The six size scenarios have no disk measurement because free-space deltas were non-positive, so disk is `n/a`. Tiny-repository peak RSS is a measured floor around 1.00, not a uniform win. The 200k case uses 3 rounds, so its intervals are provisional. Results are conditional on this loaded host; per-campaign load averages are in [`bench/README.md`](bench/README.md).

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Losses |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default 300/4000 | 10 | 0.7594 | 0.9817 | 0.6867 | 0.6658 | **0.7815** | 0 |
| 20k/40k x 512B | 3 | 0.9372 | 0.8734 | 0.7756 | 0.6650 | 1.0024 | 1 |
| 20k/40k x 4KiB | 3 | 0.9440 | 0.8614 | 0.7473 | 0.6722 | 1.0064 | 1 |
| Deep 2k/4k, depth 8 | 3 | 0.6782 | 0.8904 | 0.6659 | 0.6415 | 1.0138 | 1 |
| Concurrent 1k/2k, 8 adds | 3 | 1.0172 | 0.8350 | 0.6734 | 0.6725 | 1.0273 | 2 |
| Size 0B | 5 | 0.6871 | 1.0018 | **0.6502** | 0.6668 | n/a | 1 |
| Size 1B | 5 | 0.7397 | 1.0000 | 0.6965 | 0.6502 | n/a | 0 |
| Size 4KiB | 5 | 0.8716 | 1.0000 | 0.6975 | 0.6908 | n/a | 0 |
| Size 128KiB | 5 | 0.6955 | 0.9982 | 0.6506 | **0.6407** | n/a | 0 |
| Size 1MiB | 5 | **0.5927** | 1.0000 | 0.6596 | 0.6542 | n/a | 0 |
| Mixed size matrix | 5 | 0.6904 | 1.0000 | 0.7046 | 0.6479 | n/a | 0 |
| 200k paths, 1 B | 3 | 0.9881 | **0.6437** | 0.7392 | 0.6579 | 1.0328 | 1 |

Bold values mark the best measured ratio in each metric column; `n/a` cells and losses are excluded. Every row has at least one value below 1.0. Losses are listed in `Losses`. Absolute medians, intervals, and paired counts are in [`bench/README.md`](bench/README.md).

## Development

```sh
test -z "$(gofmt -l .)"
go vet ./...
go build ./...
go test ./...
GOOS=windows GOARCH=amd64 go build ./...
GOOS=linux GOARCH=amd64 go build ./...
```

## Documentation

| File | What |
| --- | --- |
| [`README.md`](README.md) | This overview: install, use, and results |
| [`SKILL.md`](SKILL.md) | Agent adoption skill |
| [`bench/README.md`](bench/README.md) | Benchmark protocol and full results |
| [`internal/README.md`](internal/README.md) | Package responsibilities and passthrough rules |
| [`cmd/git-coworktree/README.md`](cmd/git-coworktree/README.md) | Command behavior and smoke tests |

## License

Apache License 2.0. See [`LICENSE`](LICENSE).
