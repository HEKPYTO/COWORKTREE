# GitHub automation

`scripts/release-verify.sh` downloads the six release archives and the checksum file for a tag. It checks every SHA-256, extracts one native archive, and runs `git-coworktree version`.

Run the check from the repository root:

```sh
./.github/scripts/release-verify.sh v0.1.0 .release-verify
```

Pass a target as `darwin/amd64`, `darwin/arm64`, `linux/amd64`, `linux/arm64`, `windows/amd64`, or `windows/arm64` when you verify another platform. The script skips execution only when you pass a reason as the fourth argument.

`workflows/release-verify.yml` runs the script through `workflow_dispatch`. It records the asset list, checksum results, and either a smoke result or a skip reason in the uploaded artifact.
