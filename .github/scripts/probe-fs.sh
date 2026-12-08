#!/usr/bin/env bash
set -u
fs="${1:?usage: probe-fs.sh FS}"
out="${ARTIFACT_DIR:-fs-artifact}"
mkdir -p "$out"
result="$out/result.txt"
work="$(mktemp -d)"
img="$work/image"
mnt="$work/mnt"
mkdir -p "$mnt"
mounted=0
skip() {
  echo "SKIP $fs: $1" | tee -a "$result"
  go version >>"$result" 2>&1 || true
  git --version >>"$result" 2>&1 || true
  exit 0
}
cleanup() {
  if [ "$mounted" = 1 ]; then sudo umount "$mnt" || true; fi
  rm -rf "$work"
}
trap cleanup EXIT
command -v "mkfs.$fs" >/dev/null 2>&1 || skip "mkfs.$fs not available"
command -v sudo >/dev/null 2>&1 || skip "sudo not available"
truncate -s 512M "$img" || skip "cannot create image"
if [ "$fs" = btrfs ]; then
  sudo mkfs.btrfs -f -q "$img" >>"$result" 2>&1 || skip "mkfs.btrfs failed"
else
  sudo mkfs.xfs -q "$img" >>"$result" 2>&1 || skip "mkfs.xfs failed"
fi
sudo mount -o loop "$img" "$mnt" >>"$result" 2>&1 || skip "loop mount not permitted"
mounted=1
sudo chown "$(id -u):$(id -g)" "$mnt" >>"$result" 2>&1 || skip "cannot chown mount"
go version >>"$result" 2>&1 || true
git --version >>"$result" 2>&1 || true
df -T "$mnt" >>"$result" 2>&1 || true
go build -o "$work/git-coworktree" ./cmd/git-coworktree >>"$result" 2>&1 || { echo "FAIL $fs: build failed" >>"$result"; exit 1; }
mkdir -p "$mnt/repo"
cd "$mnt/repo" || { echo "FAIL $fs: cannot enter repo" >>"$result"; exit 1; }
git init -q >>"$result" 2>&1 || { echo "FAIL $fs: git init failed" >>"$result"; exit 1; }
git config user.email probe@example.invalid
git config user.name Probe
printf 'tracked\n' > f.txt
git add f.txt >>"$result" 2>&1 || { echo "FAIL $fs: git add failed" >>"$result"; exit 1; }
git commit -q -m init >>"$result" 2>&1 || { echo "FAIL $fs: git commit failed" >>"$result"; exit 1; }
"$work/git-coworktree" add -b probe ../wt-probe >>"$result" 2>&1 || { echo "FAIL $fs: coworktree add failed" >>"$result"; exit 1; }
status="$(git -C ../wt-probe status --porcelain)"
if [ -n "$status" ]; then echo "FAIL $fs: status not clean: $status" >>"$result"; exit 1; fi
cat ../wt-probe/f.txt >>"$result" 2>&1 || { echo "FAIL $fs: missing tracked file" >>"$result"; exit 1; }
echo "PASS $fs: coworktree add clean on loopback" >>"$result"
cat "$result"