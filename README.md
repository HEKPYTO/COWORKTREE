# git-coworktree

[![Go](https://img.shields.io/badge/go-1.27-blue)](https://go.dev)
[![CI](https://github.com/HEKPYTO/COWORKTREE/actions/workflows/ci.yml/badge.svg)](https://github.com/HEKPYTO/COWORKTREE/actions/workflows/ci.yml)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE)

`git worktree` with copy-on-write checkouts. Cross-platform, clean-room,
and measured against incumbent tools under a published benchmark protocol.

`git coworktree add` seeds qualified tracked files with filesystem
reflinks, places ignored payload listed in `.worktreeinclude`, rebuilds
Python venvs with `uv sync` instead of transplanting them, and falls back
to an honest full copy. Opt-in `list --sizes` and dry-run `prune`
extensions report sizes and candidates without removing anything. The
Claude `WorktreeCreate` hook adapter replaces native worktree creation
for Claude sessions. Shell completions cover bash, zsh, and fish, and CI
runs on macOS, Linux, and Windows. Benchmarks make no disk or speed
claim: disk sample ranges overlap and time is parity at best.

## Features

- Copy-on-write seeding for clean tracked files on APFS, btrfs, XFS, and
  ReFS. Other filesystems get a full copy.
- Locked `--no-checkout` worktree, `read-tree`, qualified clones,
  a verified index stat patch (or refresh fallback), `reset --hard`, and a
  matching `post-checkout` hook.
- Existing hardlink groups are preserved. Independent files are never
  hardlinked.
- Payload placement: files that are both ignored by `.gitignore` and
  listed in `.worktreeinclude` are staged per entry and renamed into
  place. Existing destination entries are skipped with a notice.
  Payload symlinks are preserved on macOS and Linux; on Windows they
  need symlink privilege, and without it the containing top-level
  entry is skipped with a notice.
- Payload directory clone (macOS): a qualified payload subtree is cloned
  in one operation and its hardlink twins are relinked. Any subtree that
  does not qualify keeps the per-file path, as do Linux and Windows.
- Venv entries are never transplanted. With `uv` on `PATH`, the venv is
  rebuilt with `uv sync` and its Python `sys.prefix` is verified.
- `--strict` (or `coworktree.strict`) refuses before creation when the
  destination cannot reflink or the source has immutable entries or
  owner-unwritable directories. `git coworktree doctor [path]` reports the
  git version, source and destination filesystems, probe result, and
  strict state without creating a worktree.
- Fast index patch is on by default (`coworktree.fastIndex`), verified
  by hashing destination contents against index object ids before use,
  and falls back to `update-index --really-refresh` on any mismatch.
  `--no-fast-index` disables it for one add. SHA-256 and v4 indexes and
  Windows always take the refresh path.
- Every `add` prints `(reflinked | full copy | refused)` with file,
  apparent-byte, and disk-byte counts.
- Everything outside the supported `add` subset passes through to native
  `git worktree` with exit codes intact.
- macOS, Linux, and Windows engines. macOS and Linux use native reflink
  calls; Windows probes duplicate extents and falls back to full copy.
- Opt-in `list --sizes` prints path, branch or detached head,
  apparent bytes, and disk bytes per worktree, excluding `.git`.
- Opt-in `prune --dry-run` with `--older-than`, `--merged`, or
  `--max-size` prints candidates and refusals and removes nothing.
  Dirty worktrees are always refused.
- Claude `WorktreeCreate` hook adapter (`claude-worktree-create`):
  stdin JSON in, seeded worktree path as the last stdout line.
- Live ReFS duplicate-extents runtime is unverified on a real ReFS
  host. Probe failure always falls back to a labelled full copy and
  never claims a reflink.
- Shell completions: `git coworktree completion bash`, `zsh`, or `fish`
  prints a completion script (see Quick start).

## Quick start

```sh
go build -o git-coworktree ./cmd/git-coworktree
export PATH="$PWD:$PATH"          # Windows: add the directory to PATH
git coworktree add ../wt-feature -b feature
git -C ../wt-feature status
```

A successful add prints one line:

```text
(reflinked) files=300 payload_files=4000 apparent=39321600B payload_apparent=131072000B disk=1769472B
```

`git coworktree list` prints exactly the same text as `git worktree list`.
Plain `list` uses a native fast path only for ordinary repositories with
no `core.abbrev`, `core.worktree`, or true `core.bare` config in any scope
and no detached, locked, bare, or prunable worktrees; every other case
goes through native git.

Opt-in lifecycle commands report without changing native behavior:

```sh
git coworktree list --sizes
git coworktree prune --dry-run --merged
```
Unsupported `add` flags and every other subcommand pass through to native
git worktree.

### Shell completions

```sh
git coworktree completion bash > git-coworktree.bash
git coworktree completion zsh > _git-coworktree
git coworktree completion fish > git-coworktree.fish
```

Bash: install `git-coworktree.bash` as `git-coworktree` in your
bash-completion completions directory. Zsh: install `_git-coworktree`
(hyphen) in a directory on `fpath`, so git dispatch finds
`_git-coworktree`. Fish: install `git-coworktree.fish` in
`~/.config/fish/completions/` for direct `git-coworktree` completion.
Fish loads that file only for the `git-coworktree` command, so the
`git coworktree` dispatch rules in the same file also need startup
sourcing: copy or symlink it to
`~/.config/fish/conf.d/git-coworktree.fish`, or source it from
`config.fish`. All three scripts complete both direct
`git-coworktree ...` and dispatched `git coworktree ...` invocations
once installed as described.

## Migrating from `git worktree add`

Plain `git worktree add` checks out the commit immediately and honors
every native flag, sparse checkout, and `GIT_INDEX_FILE`.
`git coworktree add` supports only `-b`, `-B`, `--detach`, `-f`,
`--force`, `--strict`, `--no-fast-index`, an optional commit, and a
path. Everything else passes through to native `git worktree`
unchanged with its exit code: other subcommands, `--lock`, `--orphan`,
`--no-checkout`, unknown or abbreviated flags, a set `GIT_INDEX_FILE`,
active sparse checkout, and git below 2.36.

On a supported add, coworktree seeds clean qualified tracked files by
reflink or full copy, places payload, runs `reset --hard`, then runs
the `post-checkout` hook once with the zero OID, HEAD, and `1`, so the
hook sees the complete seeded tree including payload. A successful add
prints one report line to stdout; notices go to stderr. On failure the
destination, the branch created by that run, staging, and stale
worktree admin entries are removed; a pre-existing destination is
never removed. The Claude `WorktreeCreate` adapter is the separate
`claude-worktree-create` subcommand.

## Benchmark

Tracked plus payload fixture (300 tracked files x 128 KiB, 4000 payload
files x 32 KiB), APFS volume, Apple M2, 8 cores, 10 alternating runs
after 2 warmups, host load 4.05 falling to 3.21 during the run.

All metrics: lower is better. Bold marks the best value per metric.

| Metric (lower is better) | coworktree | incumbent v0.1.1 | Ratio ours/incumbent |
| --- | --- | --- | --- |
| Add wall, median | **0.252 s** | 0.253 s | 0.996 |
| Peak RSS | **10.21 MB** | 10.24 MB | 0.997 |
| Cold list | **0.088 s** | 0.098 s | 0.901 |
| Warm list, median | **8.7 ms** | 13.8 ms | 0.628 |
| `df` delta, median | **1.21 MB** | 1.36 MB | 0.888 |

Add wall, peak RSS, and cold list pass the 1.0 gate in this run by less
than 1, 1, and 10 percent, so treat them as parity, not proven gains.
Cold list and peak RSS are single samples per side; cold list also pays
the first-exec scan of a freshly staged binary on both sides (about
100 ms in isolation, with wide spread). The warm list gain repeats
across runs (ratios 0.56 to 0.65). The pre-change baseline on this host
failed the gate (add wall 0.897, peak RSS 1.058, cold list 0.302, warm
list 1.021, `df` 0.860). Native `git worktree add` places tracked files
only, so its disk number is not comparable. Full protocol, harness, and
raw data: [`bench/README.md`](bench/README.md).

## Build and test

```sh
go vet ./...
go build ./...
go test ./...
```

Cross-build checks:

```sh
GOOS=windows GOARCH=amd64 go build ./...
GOOS=linux GOARCH=amd64 go build ./...
```

## CI

CI runs with `permissions: contents: read` and no secrets on macOS,
Linux, and Windows. The `linux-btrfs` and `linux-xfs` jobs run the
loopback probe in `.github/scripts/probe-fs.sh`: when the runner lacks
the format tool, sudo, or loop-mount permission it records `SKIP` and
exits 0, so a green job alone is not filesystem proof. A `markdown`
job fails when a tracked markdown file's basename is not `README.md`,
`SKILL.md`.
Third-party actions are pinned to major-version tags, not full commit
SHAs; pinning needs network verification.

## Agent skill

[`SKILL.md`](SKILL.md) is the agent-facing skill. Load it in your agent
harness or point the agent at the file. It defines the worktree workflow,
commands, and safety rules for isolated agent tasks.

## Documentation

| File | What |
| --- | --- |
| `README.md` | project overview, build, benchmark summary |
| `SKILL.md` | agent adoption skill |
| `bench/README.md` | benchmark protocol and full table |
| `internal/README.md` | package responsibilities and passthrough rules |
| `cmd/git-coworktree/README.md` | command behavior and smoke tests |

## License

Apache License 2.0. See [`LICENSE`](LICENSE).
