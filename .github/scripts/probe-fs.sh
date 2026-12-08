#!/usr/bin/env bash
set -u
fs="${1:?usage: probe-fs.sh FS}"
case "$fs" in
  btrfs|xfs) ;;
  *) echo "FAIL probe-fs: unsupported filesystem $fs"; exit 1 ;;
esac
script_dir="$(cd "$(dirname "$0")" && pwd)"
repo_root="$(cd "$script_dir/../.." && pwd)"
out="${ARTIFACT_DIR:-$repo_root/fs-artifact}"
mkdir -p "$out"
result="$out/result.txt"
work="$(mktemp -d)"
img="$work/image"
mnt="$work/mnt"
mkdir -p "$mnt"
mounted=0
cleanup() {
  if [ "$mounted" = 1 ]; then
    sudo umount "$mnt" >/dev/null 2>&1 || true
  fi
  rm -rf "$work"
}
trap cleanup EXIT
fail() {
  echo "FAIL $fs: $*" | tee -a "$result"
  exit 1
}
for tool in "mkfs.$fs" mount umount sudo truncate go git; do
  command -v "$tool" >/dev/null 2>&1 || fail "required tool missing: $tool"
done
sudo -n true >/dev/null 2>&1 || fail "passwordless sudo unavailable: sudo -n true failed"
{
  echo "filesystem: $fs"
  uname -a
  go version
  git --version
} >>"$result" 2>&1
if [ "$fs" = btrfs ]; then
  mkfs.btrfs -V >>"$result" 2>&1 || fail "mkfs.btrfs -V failed"
else
  mkfs.xfs -V >>"$result" 2>&1 || fail "mkfs.xfs -V failed"
fi
truncate -s 1G "$img" || fail "cannot create 1G image file"
if [ "$fs" = btrfs ]; then
  sudo mkfs.btrfs -f "$img" >>"$result" 2>&1 || fail "mkfs.btrfs failed on image"
else
  sudo mkfs.xfs -f "$img" >>"$result" 2>&1 || fail "mkfs.xfs failed on image"
fi
sudo mount -o loop "$img" "$mnt" >>"$result" 2>&1 || fail "loop mount failed for $fs image"
mounted=1
sudo chown "$(id -u):$(id -g)" "$mnt" >>"$result" 2>&1 || fail "cannot chown mount point"
df -T "$mnt" >>"$result" 2>&1 || fail "df -T failed on mount"
stat -f -c 'mount fstype: %T' "$mnt" >>"$result" 2>&1 || fail "stat fstype failed on mount"
mkdir -p "$work/bin" || fail "cannot create bin dir"
(cd "$repo_root" && go build -o "$work/bin/git-coworktree" ./cmd/git-coworktree) >>"$result" 2>&1 || fail "go build failed"
echo "running smoke on $fs mount require=reflink" >>"$result"
SMOKE_REQUIRE=reflink SMOKE_BIN="$work/bin/git-coworktree" SMOKE_WORK="$mnt/smoke-work" bash "$repo_root/.github/scripts/smoke.sh" >>"$result" 2>&1 || fail "runtime smoke failed on $fs"
grep -q 'PASS smoke mode=reflinked' "$result" || fail "no reflink PASS line in smoke output on $fs"
soak_note="no soak requested"
if [ "${PROBE_SOAK:-0}" = 1 ]; then
  detected="$(stat -f -c %T "$mnt")"
  [ "$detected" = "$fs" ] || fail "fstype mismatch: wanted $fs got $detected on soak mount"
  mkdir -p "$mnt/soak-work" "$mnt/soak-tmp" || fail "cannot create soak dirs on $fs mount"
  df -T "$mnt/soak-tmp" >>"$result" 2>&1 || fail "df -T failed on soak temp on $fs"
  echo "running gated seed soak on $fs mount with TMPDIR=$mnt/soak-tmp" >>"$result"
  (cd "$repo_root" && TMPDIR="$mnt/soak-tmp" COWORKTREE_SOAK=1 go test ./internal/seed -run TestSoak -count=1 -v) >>"$result" 2>&1 || fail "seed soak failed on $fs mount"
  grep -q 'ok.*coworktree/internal/seed' "$result" || fail "no PASS line from seed soak on $fs mount"
  soak_note="gated seed soak passed on $fs mount"
fi
echo "PASS $fs: real reflink seed on loop mount, clean status, list identical, remove ok, $soak_note" | tee -a "$result"
cat "$result"
