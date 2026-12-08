# cmd/git-coworktree

Part of [git-coworktree](../../README.md), the root README.

Binary entrypoint for `git coworktree`. The binary is named
`git-coworktree`; git dispatches `git coworktree ...` to it.

## Behavior

- Supported `add` subset: `-b`, `-B`, `--detach`, `-f`, `--force`,
  `--strict`, `--no-fast-index`, `--`, a path, and an optional commit.
  Seeded `add` prints
  one report line, for example `(reflinked) files=302
  payload_files=4000 apparent=39845888B payload_apparent=131072000B
  disk=307200B`.
- `git coworktree doctor [path]` reports the git version, source and
  destination filesystems, probe result, strict state, and warnings.
  It creates no worktree and exits nonzero outside a repository or on
  an unsupported git version.
- `completion bash|zsh|fish` prints a shell completion script for
  both direct `git-coworktree` and dispatched `git coworktree`
  invocations. See the root README for install steps, including
  fish startup sourcing for dispatch.
- `version` prints `git-coworktree VERSION (COMMIT)`. Source builds
  report `dev` for both. Release builds inject the tag version without
  the leading `v` and the short commit through `-ldflags`.
- `list --sizes` prints path, branch or detached head, apparent
  bytes, and disk bytes per worktree, excluding each worktree's
  `.git` entry. Plain `list` stays byte-identical to native git: it
  uses the native fast path only in ordinary repositories (see the
  root README for the fallback conditions) and calls native git in
  every other case.
- `prune` extensions `--older-than DURATION`, `--merged`, and
  `--max-size BYTES` require `--dry-run`. They print candidates and
  refusals (dirty worktrees always refused) and remove nothing.
  Without an extension flag, `prune` passes through to native git.
- `claude-worktree-create` is the Claude WorktreeCreate hook
  adapter. It reads stdin JSON with common fields plus `name`, creates
  `REPO/.claude/worktrees/NAME` on branch `worktree-NAME` at `HEAD`
  through the seeded add path (payload policy included), logs to
  stderr, and prints the destination path as the last non-empty
  stdout line. Register it in Claude settings as a command hook with
  command `git coworktree claude-worktree-create`, and add
  `.claude/worktrees/` to `.gitignore`.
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
`git worktree list` in an ordinary repository and exit 0. Cross-builds:

```sh
GOOS=windows GOARCH=amd64 go build -o /tmp/coworktree-windows.exe ./cmd/git-coworktree
GOOS=linux GOARCH=amd64 go build -o /tmp/coworktree-linux ./cmd/git-coworktree
```

## Release assets

Pushing a `v*` tag runs `.github/workflows/release.yml`, which calls
`scripts/build-release.sh VERSION COMMIT dist`. For version `0.1.0` it
uploads these assets to an existing GitHub release for the tag; the
workflow does not create the release:

- `git-coworktree_0.1.0_darwin_amd64.tar.gz`
- `git-coworktree_0.1.0_darwin_arm64.tar.gz`
- `git-coworktree_0.1.0_linux_amd64.tar.gz`
- `git-coworktree_0.1.0_linux_arm64.tar.gz`
- `git-coworktree_0.1.0_windows_amd64.zip`
- `git-coworktree_0.1.0_windows_arm64.zip`
- `git-coworktree_0.1.0_checksums.txt`

Each archive has a top-level directory named after the archive without
its extension, containing `git-coworktree` (or `git-coworktree.exe` on
Windows). The checksums file lists the SHA-256 of every archive.

See `internal/README.md` for package responsibilities and the exact
passthrough rules.
