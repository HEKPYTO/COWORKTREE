---
name: git-coworktree
description: Use when an AI agent needs an isolated git worktree for a coding task, when parallel agents share one repository, or when a checkout needs isolated worktrees on macOS, Linux, or Windows.
---

# git-coworktree

## Overview

Create one writable worktree per agent task. `git coworktree` is a
command-for-command replacement for `git worktree`. On filesystems with
reflink support it seeds tracked files with copy-on-write clones instead
of full copies, so parallel agent worktrees stay cheap.

`add` seeds tracked files with reflinks, places ignored payload listed
in `.worktreeinclude`, rebuilds venvs with `uv sync` instead of
transplanting them, supports `--strict`, and honest full-copy fallback.
`list --sizes` and dry-run `prune` extensions are opt-in. The Claude
`WorktreeCreate` hook adapter ships as `claude-worktree-create`. The
commands and safety rules below are stable.

## When to use

- An agent task writes code and must not touch the user's working tree.
- Several agents run in parallel and each needs its own checkout.
- A test or reproduction needs a clean tree at a known commit.
- A task needs a worktree on macOS, Linux, or Windows with one command.

Use plain `git worktree list` for read-only inspection.

## Workflow

1. Require a clean source tree:

   ```sh
   git status --porcelain
   ```

   Stop and ask when it prints anything. Do not stash or reset user work.

2. Create the worktree outside the source tree:

   ```sh
   git coworktree add ../wt-<task> -b agent/<task> HEAD
   ```

   Use `--detach` when the task needs no branch.

3. Work only inside `../wt-<task>`. Never edit the source tree.

4. Verify before handoff:

   ```sh
   git -C ../wt-<task> status --porcelain
   ```

   Run the project tests. A clean tree means the changes are committed.

5. Remove when done:

   ```sh
   git coworktree remove ../wt-<task>
   git branch -d agent/<task>
   ```

6. If removal refuses, inspect the worktree. Use `--force` only after the
   owner confirms that no uncommitted work will be lost.

## Commands

| Command | Use |
| --- | --- |
| `git coworktree add ...` | Create a worktree; the supported flag subset is seeded, other flags pass through to native git |
| `git coworktree list` | List worktrees, same output as native |
| `git coworktree list --sizes` | List worktrees with branch/head and apparent/disk bytes; `.git` excluded |
| `git coworktree prune --dry-run --merged` | Report prune candidates and refusals; removes nothing. Also `--older-than DURATION` and `--max-size BYTES` |
| `git coworktree claude-worktree-create` | Claude WorktreeCreate hook adapter; reads stdin JSON, prints the worktree path last on stdout |
| `git coworktree remove <path>` | Remove a worktree |
| `git coworktree prune` | Remove stale admin entries |
| `git coworktree lock` / `unlock` | Manage worktree locks |
| `git coworktree move` / `repair` | Move or repair a worktree |
| `git coworktree doctor [path]` | Report git version, source/destination filesystems, probe result, and strict state |
| `git coworktree version` | Print `git-coworktree VERSION (COMMIT)`; a release build prints the tag version and short commit, a source build prints `dev (dev)` |
| `git coworktree completion bash\|zsh\|fish` | Print a shell completion script; see root README for install |
| `git coworktree add --strict ...` | Refuse when the destination cannot reflink or the source has immutable entries or owner-unwritable directories |

Unsupported `add` flags and every other subcommand pass through to
native `git worktree` unchanged. Use `git worktree add --help` for
the native option list.

## Claude WorktreeCreate hook

Register the adapter in Claude Code settings so `claude --worktree`,
`isolation: "worktree"` subagents, and background sessions create
seeded worktrees instead of native ones. The binary must be on `PATH`
as `git-coworktree`.

```json
{
  "hooks": {
    "WorktreeCreate": [
      {
        "hooks": [
          {
            "type": "command",
            "command": "git coworktree claude-worktree-create"
          }
        ]
      }
    ]
  }
}
```

Contract, per the official Claude Code hooks reference: stdin JSON
carries the common fields (`session_id`, `transcript_path`, `cwd`,
`hook_event_name`) plus `name`, a slug such as `feature-auth`.
Success prints the created worktree path as the last non-empty
stdout line; all other output goes to stderr. Any nonzero exit fails
creation. Our adapter creates `REPO/.claude/worktrees/NAME` on branch
`worktree-NAME` at `HEAD` through the normal seeded `add` path, so
`.worktreeinclude` payload placement applies. Add
`.claude/worktrees/` to `.gitignore`. Invalid JSON, an invalid slug,
or a symlinked path component exits nonzero and prints no path.
Claude never deletes a `worktree-NAME` branch created by this hook.
Delete the branch yourself after removing the worktree.

## Safety

- One writable worktree per agent. Never share a writable tree.
- coworktree preserves source hardlink groups when seeding. Never hardlink independent files into a writable tree: in-place writes corrupt siblings.
- Never push, tag, or publish from an agent task unless the owner asks.
- Create worktrees outside the source tree and remove the ones you create.
- On a dirty source tree, stop. Do not hide user changes.
- Payload is placed only when a path is both ignored and listed in
  `.worktreeinclude`. Tracked files are never payload.
- Never transplant a venv. `add` rebuilds it with `uv sync` when `uv`
  is on `PATH` and verifies `sys.prefix`; without `uv` it warns and
  skips the venv entry.
- `prune` extensions are dry-run only. They print candidates and
  refusals and remove nothing; dirty worktrees are always refused.

## Verify

- `git coworktree list` succeeds and matches `git worktree list`.
- The new worktree has a clean `git status --porcelain` after creation.
- `git -C <path> rev-parse --show-toplevel` prints the new worktree path.
- Every `add` prints `(reflinked | full copy | refused)` with byte counts.
- `git coworktree doctor` reports the git version, source and
  destination filesystems, probe result, strict state, and warnings.
- `--strict` and `coworktree.strict` refuse before creation on a
  non-reflink destination or immutable source entries or owner-unwritable directories.
- `git coworktree list --sizes` prints one row per worktree with
  apparent and disk bytes and excludes `.git`.
- `git coworktree prune --dry-run --merged` prints candidates and
  refusals and removes nothing.
- The WorktreeCreate hook prints the new path as the last stdout
  line and leaves a clean tree on branch `worktree-NAME`.

## Common mistakes

| Mistake | Fix |
| --- | --- |
| Creating a worktree inside the source tree | Put it beside the repository |
| Editing files in the source tree | Edit only inside the task worktree |
| Forcing removal of a dirty worktree | Commit or confirm the loss first |
| Sharing one worktree between agents | Create one per agent |
| Calling `git worktree` directly | Use `git coworktree` |

## Install

Build from the repository and put the binary on `PATH`:

```sh
go build -o git-coworktree ./cmd/git-coworktree
export PATH="$PWD:$PATH"
git coworktree list
```

On Windows the binary is `git-coworktree.exe`; add its directory to
`PATH`. Requirements: Git 2.36 or newer, a clean source tree, and
macOS, Linux, or Windows. Go 1.27 is required only to build from
source. Or install the prebuilt v0.1.0 asset for your platform
(`git-coworktree_0.1.0_darwin_arm64.tar.gz`,
`git-coworktree_0.1.0_linux_amd64.tar.gz`, or
`git-coworktree_0.1.0_windows_amd64.zip`), verify it against
`git-coworktree_0.1.0_checksums.txt`, and put the binary on `PATH`.
Unsupported destinations refuse in strict mode and fall back to a
labelled full copy otherwise; run `git coworktree doctor` to check.
