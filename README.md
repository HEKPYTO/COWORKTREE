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

Paired ours-versus-oracle ratios on a hosted macOS CI runner: Apple M1 (Virtual), 3 cores, 8 GB, macOS 15.8.2, APFS, Git 2.56.1, Go 1.27.4. Raw JSON and logs are in [run 48239672524](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/runs/48239672524). Lower is better; a value above 1.0 is a loss. The runner gate waited for one-minute load below 3.0 before the build and before timing. Recorded one-minute loads range from 3.02 to 5.60, so this is a hosted virtual runner, not a quiet physical host.

Seventeen of 60 metric cells lose. `deep` and `200k` pass all five median gates; the other ten scenarios lose at least one median. The release makes no all-scenario or all-metric claim. The complete loss table, absolute medians, intervals, and protocol are in [`bench/README.md`](bench/README.md).

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Losses |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default 300/4000 | 10 | 0.9660 | 0.9838 | 0.7901 | 0.6486 | 2.0505 | 1 |
| 20k/40k x 512B | 3 | 1.1786 | 0.7524 | 0.9553 | 0.6008 | **0.9953** | 1 |
| 20k/40k x 4KiB | 3 | 1.0942 | 0.7218 | 0.8365 | 0.6537 | 0.9995 | 1 |
| Deep 2k/4k, depth 8 | 3 | 0.8593 | 0.8385 | 0.6221 | 0.6752 | 0.9961 | 0 |
| Concurrent 1k/2k, 8 adds | 3 | 1.0114 | 0.9006 | 0.7020 | 0.7250 | 1.6173 | 2 |
| Size 0B | 3 | 0.9172 | 1.1055 | 0.6360 | 0.6280 | 1.3333 | 2 |
| Size 1B | 3 | 0.8807 | 1.0619 | 0.6649 | 0.6312 | 1.4444 | 2 |
| Size 4KiB | 3 | 0.7858 | 1.1021 | 0.6308 | 0.6355 | 1.5556 | 2 |
| Size 128KiB | 3 | 0.8619 | 1.0762 | 0.5915 | 0.6034 | 1.4444 | 2 |
| Size 1MiB | 3 | **0.7501** | 1.1402 | 0.7442 | 0.6672 | 1.2222 | 2 |
| Mixed size matrix | 3 | 0.8477 | 1.0991 | **0.5415** | 0.6378 | 1.3333 | 2 |
| 200k paths, 1 B | 3 | 0.9624 | **0.5413** | 0.9272 | 0.7112 | 0.9989 | 0 |

Bold values mark the lowest ratio in each metric column. `Losses` counts median ratios above 1.0 in that scenario. The default disk loss is 159744 bytes against 61440 for oracle; the small-repository disk losses are 8 KiB to 20 KiB; the concurrent disk loss is 6615040 against 4120576 bytes.

### Local paired results, 2026-12-09

Local darwin/arm64, 8 cores, APFS, Git 2.56.1, Go 1.27.4, paired ours-versus-oracle on the same generated fixtures as the hosted default and scale scenarios above. Default ran 30 paired rounds after 5 warmups; scale ran 10 paired rounds after 2 warmups. Side order was counterbalanced, each run used a fresh destination and branch, and the harness verified clean status, file counts, and content hashes per add (protocol in [`bench/README.md`](bench/README.md)). One-minute load was 3.94 before the default run and 4.35 after; scale load rose from 4.13 to 7.64 during its run, so scale ran under rising external load. Lower is better; `Pass` means every median ratio is at or below 1.0.

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Pass |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Default 300/4000 | 30 | **0.6540** | 0.9722 | **0.6509** | 0.6298 | **0.8434** | yes |
| Scale 20k/40k x 512B | 10 | 0.6933 | **0.7659** | 0.6837 | **0.6228** | 0.9581 | yes |

Bold values mark the lowest ratio in each column of this local table. Residual near-1 medians remain default peak RSS at 0.9722 and scale disk at 0.9581.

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
