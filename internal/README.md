# internal

Phase 1 seeding core for `git-coworktree`. All packages are internal to
this module.

| Package | Responsibility |
|---|---|
| `disk` | Free-space probe (`Free`) via `statfs` on unix and `GetDiskFreeSpaceEx` on Windows. |
| `engine` | File cloning. `Probe`, `CloneFile`, `CloneDirQualified`. Backends: macOS clonefile, Linux FICLONE, Windows duplicate-extents probe with a real full-copy fallback, and a generic full-copy backend. Modes report `reflinked`, `full copy`, or `refused`. Probe failure never claims a reflink. Existing source hardlink groups are preserved: the first file is cloned and the rest are linked. Independent files are never hardlinked. |
| `gitx` | Git plumbing runner (`-C` repo, captured stderr) and feature probes: version parsing with the git 2.36 seed gate, sparse-checkout detection, batch `-z` status/ls-files/check-attr queries, and worktree/read-tree/refresh/reset/hook operations. |
| `seed` | Qualification and the seeding sequence: probe destination, locked `--no-checkout` add, `read-tree HEAD`, clone qualified files, `--really-refresh`, `reset --hard HEAD`, post-checkout hook, unlock. Only clean regular files with mode `100644`/`100755` are seeded. Dirty, symlink, gitlink, skip-worktree, assume-unchanged, and files with a non-`unspecified` `filter`, `ident`, `working-tree-encoding`, or `eol` attribute are left for `reset --hard`. Fatal reset/hook failure removes the worktree and any branch created by the run. |
| `cli` | Argument handling for `git coworktree`. Supports an exact `add` subset (`-b`, `-B`, `--detach`, `-f`, `--force`, `--`, path, optional commit). Everything else passes through to native `git worktree`: abbreviated or unknown flags, `--lock`, `--no-checkout`, `--orphan`, `GIT_INDEX_FILE`, active sparse-checkout, and git below 2.36. Unix passthrough replaces the process with `syscall.Exec`; Windows runs a child process and returns its exit code. |

## Report format

A successful `add` prints exactly one line to stdout:

```text
(reflinked) files=302 apparent=39845888B disk=307200B
(full copy) files=302 apparent=39845888B disk=40144896B
```

`disk` is the decrease in free bytes on the destination volume between
before and after the seed. Failures print `(refused) files=0
apparent=0B disk=0B` to stdout and the error to stderr.

## Verification

```sh
go vet ./...
go build ./...
go test ./internal/... ./cmd/...
GOOS=windows GOARCH=amd64 go build ./cmd/git-coworktree
GOOS=linux GOARCH=amd64 go build ./cmd/git-coworktree
```
