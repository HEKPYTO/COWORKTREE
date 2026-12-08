# git-coworktree

[![Go](https://img.shields.io/badge/go-1.27-blue)](https://go.dev)
[![CI](https://img.shields.io/github/actions/workflow/status/HEKPYTO/GIT-COWORKTREE/ci.yml)](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/workflows/ci.yml)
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

Prerequisites: Git 2.36 or newer and a clean source tree. Go 1.27 is
required only to build from source. Install the binary in a directory
on `PATH` (`~/.local/bin/` in this example), then run it from inside a
repository:

```sh
curl -LO https://github.com/HEKPYTO/GIT-COWORKTREE/releases/download/v0.1.0/git-coworktree_0.1.0_darwin_arm64.tar.gz
curl -LO https://github.com/HEKPYTO/GIT-COWORKTREE/releases/download/v0.1.0/git-coworktree_0.1.0_checksums.txt
grep darwin_arm64 git-coworktree_0.1.0_checksums.txt | shasum -a 256 -c -
tar -xzf git-coworktree_0.1.0_darwin_arm64.tar.gz
mkdir -p ~/.local/bin
install -m 0755 git-coworktree_0.1.0_darwin_arm64/git-coworktree ~/.local/bin/
git coworktree version
git coworktree add ../wt-feature -b feature
git -C ../wt-feature status
```

Linux uses `git-coworktree_0.1.0_linux_amd64.tar.gz`; Windows uses
`git-coworktree_0.1.0_windows_amd64.zip` (add its folder, containing
`git-coworktree.exe`, to `PATH`). Verify any download against
`git-coworktree_0.1.0_checksums.txt` before use. To build from source
instead, run `go build -o git-coworktree ./cmd/git-coworktree` and put
the binary on `PATH`.

## Results

Ratios are git-coworktree over the incumbent tool; lower is better and
the best ratio per row is bold. Add wall and warm list are proven
wins. Peak RSS is parity. Cold list is inconclusive. Disk use has no
durable claim. Full protocol, ranges, and verdicts are in
[`bench/README.md`](bench/README.md).[^bench]

| Metric (lower is better) | Session 1 ratio | Session 2 ratio | Verdict |
| --- | ---: | ---: | --- |
| Add wall | **0.888** | **0.832** | win |
| Warm list | **0.628** | **0.645** | win |
| Peak RSS | **0.951** | **0.995** | parity |
| Cold list | **0.301** | 1.074 | inconclusive |
| Disk (`df` delta) | **0.872** | **0.893** | no durable claim |

[^bench]: Measurements ran on a loaded host across two sessions; see
    the linked protocol before trusting a single number.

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
| [`SKILL.md`](SKILL.md) | Agent workflow for isolated worktree tasks |
| [`bench/README.md`](bench/README.md) | Benchmark protocol and full results |
| [`internal/README.md`](internal/README.md) | Package responsibilities and passthrough rules |
| [`cmd/git-coworktree/README.md`](cmd/git-coworktree/README.md) | Command behavior and smoke tests |

## License

Apache License 2.0. See [`LICENSE`](LICENSE).
