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

Prebuilt release assets are published for macOS, Linux, and Windows
on amd64 and arm64. Fetch the latest published release with the GitHub
CLI, verify its checksum, and install the binary on `PATH`.

macOS and Linux:

```sh
repo=HEKPYTO/GIT-COWORKTREE
tag=$(gh release view --repo "$repo" --json tagName --jq .tagName) || {
  echo "no published release; use the source build below" >&2
  exit 1
}
ver=${tag#v}
case "$(uname -s)" in
  Darwin) os=darwin ;;
  Linux) os=linux ;;
  *) echo "unsupported OS" >&2; exit 1 ;;
esac
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "unsupported architecture" >&2; exit 1 ;;
esac
asset="git-coworktree_${ver}_${os}_${arch}.tar.gz"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
gh release download "$tag" --repo "$repo" --dir "$tmp" \
  --pattern "$asset" --pattern "*_checksums.txt"
line=$(sed -n "\|  ${asset}$|p" "$tmp"/*_checksums.txt)
[ -n "$line" ] || { echo "checksum entry missing" >&2; exit 1; }
if command -v sha256sum >/dev/null 2>&1; then
  printf '%s\n' "$line" | (cd "$tmp" && sha256sum -c -)
else
  printf '%s\n' "$line" | (cd "$tmp" && shasum -a 256 -c -)
fi
tar -xzf "$tmp/$asset" -C "$tmp"
install -m 0755 "$tmp/git-coworktree_${ver}_${os}_${arch}/git-coworktree" \
  "$HOME/.local/bin/git-coworktree"
git coworktree version
```

Windows PowerShell:

```powershell
$repo = "HEKPYTO/GIT-COWORKTREE"
$tag = gh release view --repo $repo --json tagName --jq .tagName
$ver = $tag.TrimStart("v")
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "ARM64") { "arm64" } else { "amd64" }
$asset = "git-coworktree_${ver}_windows_${arch}.zip"
$tmp = Join-Path $env:TEMP "git-coworktree-$ver"
New-Item -ItemType Directory -Force $tmp | Out-Null
gh release download $tag --repo $repo --dir $tmp --pattern $asset --pattern "*_checksums.txt"
$line = Get-Content (Join-Path $tmp "git-coworktree_${ver}_checksums.txt") |
  Where-Object { $_ -match "  $asset$" }
$expected = ($line -split "\s+")[0]
(Get-FileHash (Join-Path $tmp $asset) -Algorithm SHA256).Hash.ToLower() -eq $expected.ToLower() |
  ForEach-Object { if (-not $_) { throw "checksum mismatch" } }
Expand-Archive (Join-Path $tmp $asset) -DestinationPath $tmp -Force
New-Item -ItemType Directory -Force (Join-Path $env:USERPROFILE ".local\bin") | Out-Null
Copy-Item (Join-Path $tmp "git-coworktree_${ver}_windows_${arch}\git-coworktree.exe") `
  (Join-Path $env:USERPROFILE ".local\bin\git-coworktree.exe") -Force
git coworktree version
```

If no release is published, build from source and put the binary on
`PATH`:

```sh
go build -o git-coworktree ./cmd/git-coworktree
mkdir -p ~/.local/bin
install -m 0755 git-coworktree ~/.local/bin/git-coworktree
git coworktree version
```

Prebuilt installation uses the GitHub CLI (`gh`). Requirements:
Git 2.36 or newer, a clean source tree, and macOS, Linux, or Windows.
Go 1.27 is required only for the source build.
Unsupported destinations refuse in strict mode and fall back to a
labelled full copy otherwise; run `git coworktree doctor` to check.
