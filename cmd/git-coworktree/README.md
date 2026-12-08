# cmd/git-coworktree

Binary entrypoint for `git coworktree`. The binary is named
`git-coworktree`; git dispatches `git coworktree ...` to it.

## Behavior

- Supported `add` subset: `-b`, `-B`, `--detach`, `-f`, `--force`,
  `--strict`, `--`, a path, and an optional commit. Seeded `add` prints
  one report line, for example `(reflinked) files=302
  payload_files=4000 apparent=39845888B payload_apparent=131072000B
  disk=307200B`.
- `git coworktree doctor [path]` reports the git version, source and
  destination filesystems, probe result, strict state, and warnings.
  It creates no worktree and exits nonzero outside a repository or on
  an unsupported git version.
- Every other invocation passes through to native `git worktree` with
  stdout, stderr, environment, and exit code preserved. On unix the
  passthrough replaces the process (`syscall.Exec`); on Windows it runs
  a child process and returns the child exit code.

## Build and smoke

```sh
mkdir -p /tmp/git-coworktree-test
go build -o /tmp/git-coworktree-test/git-coworktree ./cmd/git-coworktree
PATH=/tmp/git-coworktree-test:$PATH git coworktree list
```

`git coworktree list` must print exactly the same text as
`git worktree list` and exit 0. Cross-builds:

```sh
GOOS=windows GOARCH=amd64 go build -o /tmp/coworktree-windows.exe ./cmd/git-coworktree
GOOS=linux GOARCH=amd64 go build -o /tmp/coworktree-linux ./cmd/git-coworktree
```

See `internal/README.md` for package responsibilities and the exact
passthrough rules.
