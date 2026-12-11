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
- Filesystem fast paths. `check-attr` and the `rev-parse` pair are skipped when the filesystem and config prove they cannot change the result; any doubt falls back to spawning them.
- Escaping symlink policy. Payload symlinks that resolve outside the worktree are skipped. A directory clone is disqualified when a selected path escapes.
- Case-collision refusal. An add stops before creating a worktree when tracked paths collide on a case-insensitive filesystem.
- Supported `add` flags: `-b`, `-B`, `--detach`, `-f`, `--force`, `--strict`, `--no-fast-index`, an optional commit, and a path. Other flags and subcommands pass through to native git.
- Payload handling. Files ignored by `.gitignore` and listed in `.worktreeinclude` are copied in. Python venvs are rebuilt with `uv sync` when `uv` is on `PATH`, never transplanted.
- Inspection and recovery. `list --sizes` adds per-tree disk use. `prune --dry-run` reports candidates without removing them. `doctor [path]` reports git version, filesystems, and strict state. The next add reclaims a destination left locked by a hard kill, unless its seeding marker is torn or invalid, in which case reclaim leaves it untouched.
- Verification workflows. CI runs runtime tests on macOS, Linux ext4, btrfs, XFS, Windows NTFS, and Windows ReFS, plus release asset verification on six platform runners. The jobs fail instead of skipping when a filesystem is unavailable.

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

Paired ours-versus-oracle ratios on a local darwin/arm64 host: 8 cores, APFS, Git 2.56.1, Go 1.27.4. Default ran 30 paired rounds after 5 warmups; scale ran 10 paired rounds after 2 warmups. Side order was counterbalanced, each run used a fresh destination and branch, and the harness verified clean status, file counts, and content hashes per add. One-minute load was 3.94 before the default run and 4.35 after; scale load rose from 4.13 to 7.64 during its run, so scale ran under rising external load. Lower is better; `Pass` means every median ratio is at or below 1.0. Fixtures, protocol, reproduce commands, and the complete campaign loss table are in [`bench/README.md`](bench/README.md).

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Pass |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default 300/4000 | 30 | **0.6540** | 0.9722 | **0.6509** | 0.6298 | **0.8434** | yes |
| Scale 20k/40k x 512B | 10 | 0.6933 | **0.7659** | 0.6837 | **0.6228** | 0.9581 | yes |

Bold values mark the lowest ratio in each metric column. Residual near-1 medians remain default peak RSS at 0.9722 and scale disk at 0.9581.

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
| [`bench/README.md`](bench/README.md) | Benchmark protocol and full loss table |
| [`internal/README.md`](internal/README.md) | Package responsibilities and passthrough rules |
| [`cmd/git-coworktree/README.md`](cmd/git-coworktree/README.md) | Command behavior and smoke tests |

## License

Apache License 2.0. See [`LICENSE`](LICENSE).
