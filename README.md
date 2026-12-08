# git-coworktree

[![Go](https://img.shields.io/badge/go-1.27-blue)](https://go.dev)
[![CI](https://img.shields.io/github/actions/workflow/status/HEKPYTO/GIT-COWORKTREE/ci.yml)](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/workflows/ci.yml)
[![Version](https://img.shields.io/github/v/tag/HEKPYTO/GIT-COWORKTREE?label=version)](https://github.com/HEKPYTO/GIT-COWORKTREE/tags)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

`git-coworktree` creates `git worktree` checkouts by copy-on-write
seeding instead of a fresh checkout. It clones clean tracked files with
filesystem reflinks where supported, falls back to a labelled full
copy, places ignored payload files, and passes everything outside its
supported `add` subset through to native `git worktree`.

## Features

- Reflink seeding on APFS, btrfs, XFS, and ReFS; other filesystems and
  unqualified files get a full copy. `--strict` refuses instead.
- Supported `add` flags: `-b`, `-B`, `--detach`, `-f`, `--force`,
  `--strict`, `--no-fast-index`, an optional commit, and a path.
  Unknown flags and all other subcommands pass through to native git.
- Payload: files ignored by `.gitignore` and listed in
  `.worktreeinclude` are copied in. Python venvs are rebuilt with
  `uv sync` when `uv` is on `PATH`, never transplanted.
- Fast list path returns native-identical output, with native fallback
  for unusual config or worktree states. `list --sizes` adds per-tree
  disk use; `prune --dry-run` reports candidates and removes nothing.
- `doctor [path]` reports git version, filesystems, and strict state.
  A hard kill mid-add is reclaimed by the next add to that destination.
- Shell completions for bash, zsh, and fish, plus a Claude
  `WorktreeCreate` hook adapter (`claude-worktree-create`).
- CI proves the Windows ReFS path with a reflinked smoke test that
  fails, never skips, when ReFS is unavailable.

## Quick start

Prerequisites: Git 2.36 or newer and Go 1.27. Build the binary in a
directory on `PATH` (`~/.local/bin/` here), then run it from inside a
repository:

```sh
go build -o git-coworktree ./cmd/git-coworktree
mkdir -p ~/.local/bin
install -m 0755 git-coworktree ~/.local/bin/
git coworktree version
git coworktree add ../wt-feature -b feature
git -C ../wt-feature status
```

## Results

Paired campaign, 10 rounds per side, lower is better. Bold marks a
paired ratio whose 95% CI upper bound is below 1.0. All five metrics
are robust wins, including Peak RSS. Loaded host, not a quiesced
machine. Full protocol, absolute medians with IQR, and exact CIs:
[`bench/README.md`](bench/README.md).

| Metric | Ours median | Oracle median | Paired ratio [95% CI] | W/T/L |
| --- | --- | --- | --- | --- |
| Add wall (s) | 0.2112 | 0.2506 | **0.839 [0.834, 0.866]** | 10/0/0 |
| Peak RSS (bytes) | 10371072 | 10616832 | **0.980 [0.954, 0.988]** | 9/0/1 |
| Cold list (s) | 0.009039 | 0.013692 | **0.669 [0.632, 0.730]** | 9/0/1 |
| Warm list (s) | 0.008559 | 0.013516 | **0.636 [0.630, 0.641]** | 10/0/0 |
| Disk df delta (bytes) | 1216512 | 1359872 | **0.884 [0.831, 0.936]** | 10/0/0 |

A separate four-side harness run (native, copy, ours, oracle) is reported in [`bench/README.md`](bench/README.md#four-side-harness).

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
