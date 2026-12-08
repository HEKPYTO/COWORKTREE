#!/usr/bin/env bash
set -u
fs="${1:?usage: soak.sh FS (native|btrfs|xfs|ntfs|refs)}"
script_dir="$(cd "$(dirname "$0")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
out="${ARTIFACT_DIR:-$repo_root/fs-artifact}"
mkdir -p "$out"
result="$out/soak.txt"
fail() {
  echo "FAIL soak $fs: $*" | tee -a "$result"
  exit 1
}
case "$fs" in
  native) pattern='PASS smoke' ;;
  btrfs|xfs) pattern="PASS $fs:" ;;
  ntfs) pattern='PASS windows-ntfs:' ;;
  refs) pattern='PASS refs:' ;;
  *) fail "unsupported filesystem $fs" ;;
esac
for tool in go git; do
  command -v "$tool" >/dev/null 2>&1 || fail "required tool missing: $tool"
done
if [ "$fs" = native ]; then
  if [ "$(uname -s)" = Darwin ]; then
    diskutil info / | grep -q APFS || fail "native filesystem is not APFS"
  else
    native="$(stat -f -c %T "$repo_root")"
    case "$native" in
      ext4|ext3|ext2) ;;
      *) fail "native filesystem is not ext4: $native" ;;
    esac
  fi
fi
proof="${SOAK_PROOF:-}"
if [ -n "$proof" ]; then
  case "$proof" in
    ?:\\*) proof="$(cygpath -u "$proof" 2>/dev/null || printf '%s' "$proof")" ;;
  esac
  [ -f "$proof" ] || fail "required proof missing: $proof"
  grep -q "$pattern" "$proof" || fail "no '$pattern' in $proof"
fi
{
  echo "filesystem: $fs"
  echo "proof: ${proof:-none}"
  uname -a
  go version
  git --version
} >>"$result" 2>&1
work="${SOAK_WORK:-$out/soak-work}"
mkdir -p "$work" || fail "cannot create work dir: $work"
soak_work="$work"
if command -v cygpath >/dev/null 2>&1; then
  soak_work="$(cygpath -w "$work")"
fi
echo "running gated seed soak on $fs" >>"$result"
set -o pipefail
TMPDIR="$work" TMP="$soak_work" TEMP="$soak_work" COWORKTREE_SOAK=1 go test ./internal/seed -run TestSoak -count=1 -v 2>&1 | tee -a "$result" || fail "seed soak failed on $fs"
grep -q '^PASS' "$result" || fail "no PASS line from seed soak on $fs"
echo "PASS soak $fs: gated seed soak clean" | tee -a "$result"
