# internal

Part of [git-coworktree](../README.md), the root README.

Seeding engine (index stat patch, payload placement and directory
clone), lifecycle commands, Claude hook adapter, Windows hardening,
failure cleanup and concurrency control, and shell completions for
`git-coworktree`. A per-destination lock and a seeding marker guard
each add, so concurrent adds to one destination have a single winner
while distinct destinations proceed in parallel (covered by a
distinct-path soak test). A hard kill mid-add can leave the seeding
marker plus a locked admin record; the next add to that destination
reclaims them when the marker is well-formed (mode `N`/`F`/`C`,
existed flag `0` or `1`, three newline-terminated lines). A torn or
invalid marker fails closed: reclaim touches nothing and leaves the
marker in place. Markers are written atomically via a temporary file
and rename in the destination directory. All packages are internal
to this module. See the
root README for user-facing behavior.

Plain `list` is rendered internally only in ordinary repositories;
every other case falls back to native `git worktree list` (see the
root README for the fallback conditions). A patched index is synced
in the background and waited for before a successful `add` returns;
a sync error fails the add. Fan-out caps differ by path: per-file clone and
index-verification workers are capped at 4, and seeded `add` sets
`GOMAXPROCS` to 4 when more than 3 CPUs are available and `GOMAXPROCS` is
unset. Qualification, size, and prune evaluation instead fan out at
`GOMAXPROCS*2` or `NumCPU` workers, bounded by job count.

| Package | Responsibility |
|---|---|
| `disk` | Free-space probe (`Free`) via `statfs` on unix and `GetDiskFreeSpaceEx` on Windows. |
| `engine` | File cloning. `Probe`, `CloneDirQualified`, `CloneDirMode`. Directory clone is macOS-only (one `clonefile` call for a whole subtree, preserving modes, times, xattrs, symlinks, sparse files, and executable bits); other engines report it unsupported so callers keep the per-file path. Backends: macOS clonefile, Linux FICLONE, Windows duplicate-extents probe with a real full-copy fallback, and a generic full-copy backend. Modes report `reflinked`, `full copy`, or `refused`. Probe failure never claims a reflink. Existing source hardlink groups are preserved: the first file is cloned and the rest are linked. Independent files are never hardlinked. |
| `gitx` | Git plumbing runner (`-C` repo, captured stderr) and feature probes: version parsing with the git 2.36 seed gate, sparse-checkout detection, batch `-z` status/ls-files/check-attr queries, worktree/read-tree/refresh/reset/hook operations, index path and object-format probes, bool config with a default, and the v2 SHA-1 index stat patch with parallel content-hash verification (`PatchAndVerifyIndex`: header, entries, extensions, and trailer validated, qualified clone stat fields written, checksum recomputed, atomic rename, destination contents hashed against index object ids). |
| `payload` | Ignored payload placement. Selects files that are both ignored by `.gitignore` and matched by `.worktreeinclude` (intersection of two `ls-files -o -i` sets; tracked files are never payload). Groups files by the deepest existing destination ancestor so entries under existing tracked directories still place, stages each entry under a staging directory in the destination, and renames it into place. Existing destination entries are skipped with a notice. Preserves hardlink groups (clone first, link rest; never links independent files), symlinks, modes, times, xattrs via the engine, executables, and sparse files. On macOS a qualified directory subtree (exact selected-set match, no special files, no empty directories, no cross-entry hardlink groups) is cloned in one operation, the staged tree is re-walked and must match the selected set exactly (any mismatch discards staging and keeps the per-file path), and in-subtree hardlink twins are relinked onto the first clone; anything else keeps the per-file path. Venv entries are refused, never transplanted: with `uv` on `PATH` they are rebuilt with `uv sync` in the destination and verified by `sys.prefix`; without `uv` they are warned about and skipped. |
| `policy` | Doctor probe, strict mode, and preflight. `Inspect` reports git version, source/destination filesystem names, reflink probe results, strict state, and warnings. `Blocked` checks only qualified tracked paths and their ancestors for darwin immutable flags (`UF_IMMUTABLE`/`SF_IMMUTABLE`) and owner-unwritable directories; strict mode refuses on the resulting warnings. |
| `seed` | Qualification and the seeding sequence: strict probe and preflight before creation, locked `--no-checkout` add, `read-tree HEAD` (forced index v2), clone qualified files (skipping preflight-blocked files in non-strict mode), index stat patch with parallel content-hash verification against index object ids or `--really-refresh` fallback (`coworktree.fastIndex`, default on and forced off after any clone error or when `core.autocrlf`/`core.eol` conversion config is set; `--no-fast-index` per add; SHA-256, v4, and Windows always refresh; mismatched files are removed so reset restores HEAD), `reset --hard HEAD`, payload placement, post-checkout hook, unlock. Only clean regular files with mode `100644`/`100755` are seeded. Dirty, symlink, gitlink, skip-worktree, assume-unchanged, and files with a non-`unspecified` `filter`, `ident`, `working-tree-encoding`, or `eol` attribute are left for `reset --hard`. Fatal reset/payload/hook failure removes the worktree and any branch created by the run. The combined report mode is `full copy` when tracked seeding or payload used a full copy. |
| `cli` | Argument handling for `git coworktree`. Supports an exact `add` subset (`-b`, `-B`, `--detach`, `-f`, `--force`, `--strict`, `--no-fast-index`, `--`, path, optional commit), `doctor [path]`, exact `list --sizes`, `prune` dry-run extensions, `claude-worktree-create`, and `completion bash\|zsh\|fish`. Everything else passes through to native `git worktree`: abbreviated or unknown flags, `--lock`, `--no-checkout`, `--orphan`, `GIT_INDEX_FILE`, active sparse-checkout, and git below 2.36. Unix passthrough replaces the process with `syscall.Exec`; Windows runs a child process and returns its exit code. |
| `lifecycle` | `list --sizes` rows from `worktree list --porcelain -z` with per-tree apparent bytes (`st_size`) and disk bytes (`st_blocks*512` on unix, apparent size on Windows), excluding each worktree's root `.git` entry. `prune` dry-run extensions (`--older-than`, `--merged`, `--max-size`) print candidates, refusals (missing, locked, or dirty worktrees), and exclusions with apparent and disk byte columns, and remove nothing; without an extension flag, prune passes through to native git. |
| `hook` | Claude `WorktreeCreate` adapter (`claude-worktree-create`). Reads stdin JSON (common fields plus `name` slug), creates `REPO/.claude/worktrees/NAME` on branch `worktree-NAME` at `HEAD` through `seed.Add` (payload policy included), logs to stderr, and prints the destination path as the last non-empty stdout line. Invalid JSON, invalid slug, or a symlinked path component exits nonzero with no path printed. |

## Report format

A successful `add` prints exactly one line to stdout:

```text
(reflinked) files=302 payload_files=4000 apparent=39845888B payload_apparent=131072000B disk=307200B
(full copy) files=302 payload_files=4000 apparent=39845888B payload_apparent=131072000B disk=40144896B
```

`disk` is the decrease in free bytes on the destination volume between
before and after the seed. Failures print `(refused) files=0
payload_files=0 apparent=0B payload_apparent=0B disk=0B` to stdout and
the error to stderr. Payload and preflight notices go to stderr.

## Verification

```sh
go vet ./...
go build ./...
go test ./internal/... ./cmd/...
GOOS=windows GOARCH=amd64 go build ./cmd/git-coworktree
GOOS=linux GOARCH=amd64 go build ./cmd/git-coworktree
```
