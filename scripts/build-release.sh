#!/usr/bin/env bash
set -euo pipefail
version="${1:-dev}"
commit="${2:-dev}"
out="${3:-dist}"
root="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$root"
mkdir -p "$out"
out_abs="$(CDPATH= cd -- "$out" && pwd)"
staging="$(mktemp -d)"
trap 'rm -rf "$staging"' EXIT
archives=""
for target in darwin/amd64 darwin/arm64 linux/amd64 linux/arm64 windows/amd64 windows/arm64; do
  os="${target%%/*}"
  arch="${target##*/}"
  top="git-coworktree_${version}_${os}_${arch}"
  bin="git-coworktree"
  if [ "$os" = "windows" ]; then
    bin="git-coworktree.exe"
  fi
  mkdir -p "$staging/$top"
  CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "-s -w -X main.version=$version -X main.commit=$commit" -o "$staging/$top/$bin" ./cmd/git-coworktree
  if [ "$os" = "windows" ]; then
    archive="${top}.zip"
    (cd "$staging" && zip -qr "$out_abs/$archive" "$top")
  else
    archive="${top}.tar.gz"
    COPYFILE_DISABLE=1 tar -czf "$out_abs/$archive" -C "$staging" "$top"
  fi
  archives="$archives $archive"
done
checksums="git-coworktree_${version}_checksums.txt"
rm -f "$out_abs/$checksums"
if command -v sha256sum >/dev/null 2>&1; then
  (cd "$out_abs" && sha256sum $archives > "$checksums")
else
  (cd "$out_abs" && shasum -a 256 $archives > "$checksums")
fi
