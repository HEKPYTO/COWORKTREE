#!/usr/bin/env bash
set -euo pipefail

fail() {
  printf 'error: %s\n' "$*" >&2
  exit 1
}

usage() {
  printf 'usage: %s TAG DOWNLOAD_DIR [GOOS/GOARCH] [SKIP_REASON]\n' "${0##*/}" >&2
}

if [ "$#" -lt 2 ] || [ "$#" -gt 4 ]; then
  usage
  exit 2
fi

tag=$1
download_dir=$2
target=${3:-}
skip_reason=${4:-}

[ -n "$tag" ] || fail "tag is empty"
[ -n "$download_dir" ] || fail "download dir is empty"
command -v gh >/dev/null 2>&1 || fail "gh not found"
mkdir -p "$download_dir" || fail "cannot create $download_dir"
download_dir=$(cd "$download_dir" && pwd) || fail "cannot enter $download_dir"

version=${tag#v}
checksums="git-coworktree_${version}_checksums.txt"
archives=(
  "git-coworktree_${version}_darwin_amd64.tar.gz"
  "git-coworktree_${version}_darwin_arm64.tar.gz"
  "git-coworktree_${version}_linux_amd64.tar.gz"
  "git-coworktree_${version}_linux_arm64.tar.gz"
  "git-coworktree_${version}_windows_amd64.zip"
  "git-coworktree_${version}_windows_arm64.zip"
)
assets=("$checksums" "${archives[@]}")

printf 'tag %s\n' "$tag" >"$download_dir/assets.txt"
: >"$download_dir/sha256-results.txt"
: >"$download_dir/smoke.txt"

remote_assets=$(gh release view "$tag" --json assets --jq '.assets[].name') || fail "cannot read release $tag"
missing=0
for asset in "${assets[@]}"; do
  if printf '%s\n' "$remote_assets" | grep -Fxq -- "$asset"; then
    printf 'present %s\n' "$asset" >>"$download_dir/assets.txt"
  else
    printf 'missing %s\n' "$asset" >>"$download_dir/assets.txt"
    missing=1
  fi
done
[ "$missing" -eq 0 ] || fail "missing release assets; see $download_dir/assets.txt"

for asset in "${assets[@]}"; do
  gh release download "$tag" --dir "$download_dir" --pattern "$asset" --clobber >/dev/null || fail "download failed: $asset"
  [ -f "$download_dir/$asset" ] || fail "download produced no file: $asset"
done

for archive in "${archives[@]}"; do
  awk -v name="$archive" '$2 == name && length($1) == 64 && $1 ~ /^[0-9a-f]+$/ { found = 1 } END { exit !found }' "$download_dir/$checksums" || fail "checksum missing for $archive"
done

cp "$download_dir/$checksums" "$download_dir/sha256-results.txt"
printf '\nverification\n' >>"$download_dir/sha256-results.txt"
if command -v shasum >/dev/null 2>&1; then
  (cd "$download_dir" && shasum -a 256 -c "$checksums") >>"$download_dir/sha256-results.txt" 2>&1 || fail "checksum verification failed; see $download_dir/sha256-results.txt"
elif command -v sha256sum >/dev/null 2>&1; then
  (cd "$download_dir" && sha256sum -c "$checksums") >>"$download_dir/sha256-results.txt" 2>&1 || fail "checksum verification failed; see $download_dir/sha256-results.txt"
else
  fail "no SHA-256 verifier found"
fi

host_arch=
case "$(uname -s)" in
  Darwin) host_os=darwin ;;
  Linux) host_os=linux ;;
  MINGW*|MSYS*|CYGWIN*)
    host_os=windows
    native_arch="$(powershell.exe -NoProfile -Command '[System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture' 2>/dev/null | tr -d '\r\n')" || true
    case "$native_arch" in
      Arm64) host_arch=arm64 ;;
      X64) host_arch=amd64 ;;
    esac
    if [ -z "$host_arch" ]; then
      case "${PROCESSOR_ARCHITEW6432:-${PROCESSOR_ARCHITECTURE:-}}" in
        ARM64) host_arch=arm64 ;;
        AMD64|EM64T) host_arch=amd64 ;;
      esac
    fi
    ;;
  *) fail "unsupported host os: $(uname -s)" ;;
esac
if [ -z "$host_arch" ]; then
  case "$(uname -m)" in
    arm64|aarch64) host_arch=arm64 ;;
    x86_64|amd64) host_arch=amd64 ;;
    *) fail "unsupported host arch: $(uname -m)" ;;
  esac
fi
host="$host_os/$host_arch"

if [ -z "$target" ]; then
  target="$host"
fi
case "$target" in
  darwin/amd64|darwin/arm64|linux/amd64|linux/arm64|windows/amd64|windows/arm64) ;;
  *) fail "unsupported target: $target" ;;
esac

target_os=${target%/*}
target_arch=${target#*/}
if [ "$target_os" = windows ]; then
  archive="git-coworktree_${version}_${target_os}_${target_arch}.zip"
  binary_name=git-coworktree.exe
else
  archive="git-coworktree_${version}_${target_os}_${target_arch}.tar.gz"
  binary_name=git-coworktree
fi

extract_dir="$download_dir/extracted-$target_os-$target_arch"
mkdir -p "$extract_dir"
case "$archive" in
  *.tar.gz) tar -xzf "$download_dir/$archive" -C "$extract_dir" ;;
  *.zip) unzip -q -o "$download_dir/$archive" -d "$extract_dir" ;;
esac

binary="$extract_dir/git-coworktree_${version}_${target_os}_${target_arch}/$binary_name"
[ -s "$binary" ] || fail "binary missing or empty: $binary"

if [ -n "$skip_reason" ]; then
  {
    printf 'mode skip\n'
    printf 'target %s\n' "$target"
    printf 'host %s\n' "$host"
    printf 'archive %s\n' "$archive"
    printf 'extract ok\n'
    printf 'execution skipped\n'
    printf 'reason %s\n' "$skip_reason"
  } >"$download_dir/smoke.txt"
  printf 'extracted %s; execution skipped\n' "$target"
  exit 0
fi

[ "$target" = "$host" ] || fail "target $target is not native on $host; pass a skip reason"

if [ "$target_os" != windows ]; then
  chmod +x "$binary" || fail "cannot set executable bit: $binary"
fi

output=$("$binary" version 2>&1) || fail "binary failed to start: $output"
first_line=${output%%$'\n'*}
case "$first_line" in
  "git-coworktree "*" ("*")") ;;
  *) fail "unexpected version output: $output" ;;
esac

{
  printf 'mode run\n'
  printf 'target %s\n' "$target"
  printf 'host %s\n' "$host"
  printf 'archive %s\n' "$archive"
  printf 'extract ok\n'
  printf 'command %s version\n' "$binary"
  printf 'output %s\n' "$first_line"
} >"$download_dir/smoke.txt"
printf 'verified %s\n' "$target"
