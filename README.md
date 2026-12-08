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

Paired ours-versus-oracle ratios on a loaded Apple M2 host running macOS 27 on APFS. Lower is better. A value below 1.0 favors ours. `Losses` counts metrics with a ratio above 1.0 in that scenario. The default case passes all five metrics, but 13 of 60 scenario-metric cells are losses. The default peak RSS ratio is below 1.0 with four paired-round losses and a confidence interval that spans 1.0. The 200k case has one round, so its intervals are provisional.

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Losses |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default 300/4000 | 10 | 0.7375 | 0.9876 | **0.6509** | 0.6610 | 0.8481 | 0 |
| 20k/40k x 512B | 3 | 0.9372 | 0.8734 | 0.7756 | 0.6650 | 1.0024 | 1 |
| 20k/40k x 4KiB | 3 | 0.9440 | 0.8614 | 0.7473 | 0.6722 | 1.0064 | 1 |
| Deep 2k/4k, depth 8 | 3 | 0.6782 | 0.8904 | 0.6659 | **0.6415** | 1.0138 | 1 |
| Concurrent 1k/2k, 8 adds | 3 | 1.0172 | 0.8350 | 0.6734 | 0.6725 | 1.0273 | 2 |
| Size 0B | 3 | 0.5257 | 1.0312 | 0.6888 | 0.6709 | 0.5333 | 1 |
| Size 1B | 3 | 0.5307 | 1.0311 | 0.6638 | 0.6698 | 0.5455 | 1 |
| Size 4KiB | 3 | 0.5418 | 1.0517 | 0.7016 | 0.6676 | 0.4091 | 1 |
| Size 128KiB | 3 | 0.5509 | 1.0420 | 0.6555 | 0.6657 | 0.4091 | 1 |
| Size 1MiB | 3 | **0.4722** | 1.0237 | 0.6945 | 0.6640 | 0.5263 | 1 |
| Mixed size matrix | 3 | 0.5304 | 1.0367 | 0.6953 | 0.6611 | **0.3043** | 1 |
| 200k paths, 1 B | 1 | 0.9606 | **0.6383** | 3.4071 | 0.6689 | 1.1135 | 2 |

Bold values mark the best result in each metric column. Every row has at least one value below 1.0. Loss counts are explicit in `Losses`. Absolute medians, confidence intervals, paired counts, and reproduce commands are in [`bench/README.md`](bench/README.md).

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
