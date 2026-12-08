#!/usr/bin/env bash
set -u
bin="${SMOKE_BIN:?SMOKE_BIN required}"
work_parent="${SMOKE_WORK:?SMOKE_WORK required}"
require="${SMOKE_REQUIRE:-any}"
fail() {
  echo "FAIL smoke: $*"
  exit 1
}
normalize() {
  p="$1"
  if command -v cygpath >/dev/null 2>&1; then
    case "$p" in
      [A-Za-z]:*|*\\*) p="$(cygpath -u "$p")" ;;
    esac
  fi
  printf '%s' "$p"
}
bin="$(normalize "$bin")"
work_parent="$(normalize "$work_parent")"
[ -x "$bin" ] || fail "binary not executable: $bin"
bin_dir="$(cd "$(dirname "$bin")" && pwd)"
export PATH="$bin_dir:$PATH"
if command -v cygpath >/dev/null 2>&1; then
  bin_dir_win="$(cygpath -m "$bin_dir")"
  export PATH="$bin_dir_win:$PATH"
fi
command -v git >/dev/null 2>&1 || fail "git not found"
mkdir -p "$work_parent" || fail "cannot create work parent $work_parent"
repo="$work_parent/repo"
wt="$work_parent/wt-smoke"
rm -rf "$repo" "$wt"
mkdir -p "$repo" || fail "cannot create repo dir"
cd "$repo" || fail "cannot enter repo dir"
echo "repo: $repo"
echo "worktree target: $wt"
git init -q -b main . || fail "git init failed"
git config user.email smoke@example.invalid
git config user.name Smoke
git config core.autocrlf false
printf 'alpha\n' >a.txt
mkdir -p sub || fail "cannot create subdir"
printf 'beta\n' >sub/b.txt
min_bytes="${SMOKE_MIN_FILE_BYTES:-0}"
case "$min_bytes" in
  ''|*[!0-9]*) min_bytes=0 ;;
esac
pad_to_aligned() {
  f="$1"
  target=$(( ((min_bytes + 4095) / 4096) * 4096 ))
  cur=$(wc -c <"$f")
  zeros=$((target - cur))
  if [ "$zeros" -gt 0 ]; then
    dd if=/dev/zero bs=4096 count=$((zeros / 4096)) >>"$f" 2>/dev/null || fail "cannot pad fixture file $f"
    rem=$((zeros % 4096))
    if [ "$rem" -gt 0 ]; then
      dd if=/dev/zero bs=1 count="$rem" >>"$f" 2>/dev/null || fail "cannot pad fixture file $f"
    fi
  fi
  size_now=$(wc -c <"$f")
  echo "fixture $f size=$size_now target=$target"
}
if [ "$min_bytes" -gt 0 ]; then
  pad_to_aligned a.txt
  pad_to_aligned sub/b.txt
fi
git add . || fail "git add failed"
git commit -q -m init || fail "git commit failed"
echo "go: $(go version 2>&1)"
echo "git: $(git --version 2>&1)"
echo "binary: $bin"
out_file="$work_parent/add-stdout.txt"
err_file="$work_parent/add-stderr.txt"
if ! git coworktree add -b smoke "$wt" >"$out_file" 2>"$err_file"; then
  cat "$err_file"
  cat "$out_file"
  fail "git coworktree add exited non-zero"
fi
out="$(cat "$out_file")"
cat "$err_file"
echo "add stdout: $out"
case "$out" in
  "(reflinked)"*) mode=reflinked ;;
  "(full copy)"*) mode="full copy" ;;
  *) fail "unexpected add stdout: $out" ;;
esac
if [ "$require" = reflink ] && [ "$mode" != reflinked ]; then
  fail "expected (reflinked), got ($mode)"
fi
files="$(printf '%s' "$out" | sed -n 's/.* files=\([0-9][0-9]*\) .*/\1/p')"
payload_files="$(printf '%s' "$out" | sed -n 's/.* payload_files=\([0-9][0-9]*\) .*/\1/p')"
[ -n "$files" ] || fail "add stdout missing files count: $out"
[ -n "$payload_files" ] || fail "add stdout missing payload_files count: $out"
[ "$files" = 2 ] || fail "expected files=2 for fixture, got files=$files"
echo "mode=$mode files=$files payload_files=$payload_files"
[ -f "$wt/a.txt" ] || fail "missing dest file a.txt"
[ "$(head -n 1 "$wt/a.txt")" = alpha ] || fail "dest a.txt content mismatch"
[ "$(head -n 1 "$wt/sub/b.txt")" = beta ] || fail "dest sub/b.txt content mismatch"
status="$(git -C "$wt" status --porcelain)"
[ -z "$status" ] || fail "dest status not clean: $status"
echo "dest status clean"
git coworktree list >"$work_parent/list-cowork.txt" 2>"$work_parent/list-cowork.err" || fail "git coworktree list exited non-zero"
git worktree list >"$work_parent/list-worktree.txt" 2>"$work_parent/list-worktree.err" || fail "git worktree list exited non-zero"
cmp -s "$work_parent/list-cowork.txt" "$work_parent/list-worktree.txt" || {
  diff "$work_parent/list-worktree.txt" "$work_parent/list-cowork.txt" || true
  fail "git coworktree list differs from git worktree list"
}
echo "list byte-identical to git worktree list"
git coworktree remove "$wt" >"$work_parent/remove-stdout.txt" 2>"$work_parent/remove-stderr.txt" || {
  cat "$work_parent/remove-stderr.txt"
  fail "git coworktree remove exited non-zero"
}
[ ! -e "$wt" ] || fail "worktree dir still exists after remove: $wt"
echo "remove passthrough ok"
echo "PASS smoke mode=$mode files=$files payload_files=$payload_files"
