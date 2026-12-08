# git-coworktree

[![Go](https://img.shields.io/badge/go-1.27-blue)](https://go.dev)
[![CI](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/workflows/ci.yml/badge.svg)](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/workflows/ci.yml)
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
runs on macOS, Linux, and Windows. Benchmarks publish per-metric
ours/incumbent ratios and per-metric verdicts; the final v0.1.0 table
is under Benchmark below.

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
- CI proves the ReFS path: the `windows-refs` job creates a ReFS VHD
  and requires a reflinked smoke PASS. It fails if ReFS is unavailable
  and never skips. Probe failure always falls back to a labelled full
  copy and never claims a reflink.
- Shell completions: `git coworktree completion bash`, `zsh`, or `fish`
  prints a completion script (see Quick start).

## Quick start

Prerequisites: Git 2.36 or newer, a clean source tree, and Go 1.27 if
you build from source.

Install a prebuilt v0.1.0 release asset (darwin, linux, windows;
amd64 and arm64). Example, darwin arm64:

```sh
curl -LO https://github.com/HEKPYTO/GIT-COWORKTREE/releases/download/v0.1.0/git-coworktree_0.1.0_darwin_arm64.tar.gz
curl -LO https://github.com/HEKPYTO/GIT-COWORKTREE/releases/download/v0.1.0/git-coworktree_0.1.0_checksums.txt
grep darwin_arm64 git-coworktree_0.1.0_checksums.txt | shasum -a 256 -c -
tar -xzf git-coworktree_0.1.0_darwin_arm64.tar.gz
install -m 0755 git-coworktree_0.1.0_darwin_arm64/git-coworktree ~/.local/bin/
```

Install the binary in a directory on `PATH` (`~/.local/bin/` in the
example). Linux amd64 is `git-coworktree_0.1.0_linux_amd64.tar.gz`.
Windows is `git-coworktree_0.1.0_windows_amd64.zip`: expand it and add
the folder containing `git-coworktree.exe` to `PATH`. Verify any
download against `git-coworktree_0.1.0_checksums.txt` before use.

Or build from source (development):

```sh
go build -o git-coworktree ./cmd/git-coworktree
export PATH="$PWD:$PATH"          # Windows: add the directory to PATH
git coworktree add ../wt-feature -b feature
git -C ../wt-feature status
git coworktree version
```

`git coworktree version` prints `git-coworktree 0.1.0 (COMMIT)` for a
release build and `git-coworktree dev (dev)` for a source build.

A successful add prints one line:

```text
(reflinked) files=300 payload_files=4000 apparent=39321600B payload_apparent=131072000B disk=1769472B
```

`git coworktree list` prints exactly the same text as `git worktree list`.
Plain `list` uses a native fast path only when none of these apply: git
path or config environment overrides, config includes
(`include.path`/`includeIf`) or unreadable config, an unusual
common-directory layout, `core.abbrev`, `core.quotePath`,
`core.worktree`, or true `core.bare` config in any scope, or detached,
locked, bare, or prunable worktrees. Every other case calls native git,
so output stays byte-identical.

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
never removed. A hard kill mid-add can leave a seeding marker plus a
locked admin record; the next add to that destination reclaims them.
The Claude `WorktreeCreate` adapter is the separate
`claude-worktree-create` subcommand.

## Benchmark

Tracked plus payload fixture (300 tracked files x 128 KiB, 4000 payload
files x 32 KiB), APFS volume, Apple MacBook Pro Mac14,7, Apple M2,
8 cores, 10 alternating runs after 2 warmups. Loaded-host figures by
owner choice (see below), not a quiesced result. Release binary 0.1.0
at commit `06d8de2` (darwin/arm64, 3272034 bytes, sha256
`00760dfe20faf8630b677e4afa29b66a12bc76e1fb0f028b33988a666a055b18`)
against incumbent v0.1.1. Errors 0 and status clean on both sides in
both comparison sessions.

All metrics: lower is better. Ratios are ours/incumbent.

| Metric (lower is better) | Session 1 ours | Session 1 oracle | S1 ratio | Session 2 ours | Session 2 oracle | S2 ratio |
| --- | --- | --- | --- | --- | --- | --- |
| Add wall, median | 0.2210 s | 0.2488 s | 0.888 | 0.2116 s | 0.2543 s | 0.832 |
| Peak RSS | 10567680 B | 11108352 B | 0.951 | 10420224 B | 10469376 B | 0.995 |
| Cold list | 0.1116 s | 0.3712 s | 0.301 | 0.1094 s | 0.1018 s | 1.074 |
| Warm list, median | 0.008807 s | 0.014026 s | 0.628 | 0.008860 s | 0.013736 s | 0.645 |
| `df` delta, median | 1187840 B | 1361920 B | 0.872 | 1210368 B | 1355776 B | 0.893 |

Session 1 load 1.91 to 2.19 passed its gate; session 2 load 3.05 to
3.25 failed only on the single cold list sample. Add wall ranges do
not overlap in either session (session 1: ours 0.2062-0.2364 s, oracle
0.2458-0.2528 s; session 2: ours 0.2009-0.2274 s, oracle 0.2489-0.2575 s).

Full harness (load 3.76 to 4.47): native `git worktree add` 0.075 s
(0.075-0.078), `df` 37.7 MB; `cp -c -R` 0.133 s (0.131-0.148), `df`
37.7 MB; coworktree 0.210 s (0.206-0.224), `df` 1.1 MB (1.1-2.5);
incumbent 0.253 s (0.246-0.262), `df` 1.3 MB (1.3-1.3). All errors 0,
status clean yes. Native and copy place tracked files only; coworktree
and the incumbent place tracked plus payload.

Verdicts: add wall is a robust win in both sessions. Warm list is a
robust, repeatable win. Peak RSS is parity at best (median wins, ranges
overlap, session 2 is parity). Cold list is inconclusive (one
first-exec sample per side; ratio flips 0.301 to 1.074). Disk is not a
durable claim (median lower in both sessions, ranges overlap in
session 2 and the full harness). No five-metric domination and no
quiesced result are claimed; the owner chose loaded-host conditions
instead of waiting for a quiesced machine. Full protocol, ranges, and
verdicts: [`bench/README.md`](bench/README.md).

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

CI runs with `permissions: contents: read` and no secrets. Eight
checks are required: `macos`, `linux`, `windows`, `windows-ntfs`,
`windows-refs`, `markdown`, `linux-btrfs`, and `linux-xfs`. Branch
protection requires all eight, is strict, allows no force push or
deletion, and enforces admins. `windows-ntfs` covers ACL deny and
read-only files, symlink privilege, long paths, and case-only renames.
`windows-refs` creates a ReFS VHD and requires a reflinked smoke PASS;
it fails if ReFS is unavailable and never skips. The `linux-btrfs` and
`linux-xfs` jobs loop-mount their filesystems and require a reflinked
PASS; there is no `SKIP` path, so a green job is filesystem proof. A
`markdown` job fails when a tracked markdown file's basename is not
`README.md` or `SKILL.md`. Third-party actions are pinned to full
commit SHAs.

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
