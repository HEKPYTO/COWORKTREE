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
work="${SOAK_WORK:-$out/soak-work}"
mkdir -p "$work" || fail "cannot create work dir: $work"
detected=""
case "$fs" in
  native)
    if [ "$(uname -s)" = Darwin ]; then
      dev="$(df -P "$work" | awk 'NR==2 {print $1}')"
      detected="$(diskutil info "$dev" 2>/dev/null | sed -n 's/.*File System Personality: *//p' | head -1)"
      case "$detected" in
        APFS|'APFS (Case-sensitive)') ;;
        *) fail "fstype mismatch: native wants APFS got ${detected:-unknown}" ;;
      esac
    else
      detected="$(stat -f -c %T "$work")"
      case "$detected" in
        ext4|'ext2/ext3') ;;
        *) fail "fstype mismatch: native wants ext4 got $detected" ;;
      esac
    fi
    ;;
  btrfs|xfs)
    detected="$(stat -f -c %T "$work")"
    [ "$detected" = "$fs" ] || fail "fstype mismatch: wants $fs got $detected"
    ;;
  ntfs|refs)
    for tool in cygpath powershell.exe; do
      command -v "$tool" >/dev/null 2>&1 || fail "required tool missing: $tool"
    done
    letter="$(cygpath -w "$work" | cut -c1)"
    want=NTFS
    if [ "$fs" = refs ]; then
      want=ReFS
    fi
    detected="$(powershell.exe -NoProfile -Command "(Get-Volume -DriveLetter '$letter' -ErrorAction SilentlyContinue).FileSystemType" 2>/dev/null | tr -d '\r' | tail -1)"
    [ "$detected" = "$want" ] || fail "fstype mismatch: wants $want got ${detected:-unknown}"
    ;;
esac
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
  echo "detected fstype: $detected"
  echo "proof: ${proof:-none}"
  uname -a
  go version
  git --version
} >>"$result" 2>&1
soak_work="$work"
if command -v cygpath >/dev/null 2>&1; then
  soak_work="$(cygpath -w "$work")"
fi
echo "running gated seed soak on $fs at $work" >>"$result"
set -o pipefail
TMPDIR="$work" TMP="$soak_work" TEMP="$soak_work" COWORKTREE_SOAK=1 go test ./internal/seed -run TestSoak -count=1 -v 2>&1 | tee -a "$result" || fail "seed soak failed on $fs"
grep -q 'ok.*coworktree/internal/seed' "$result" || fail "no PASS line from seed soak on $fs"
echo "PASS soak $fs: gated seed soak clean on $detected" | tee -a "$result"
