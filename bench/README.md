# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This page holds the paired results, the measurement protocol, and the commands that reproduce the runs.

All metrics are lower is better. Ratios are ours divided by the reference binary. A ratio above 1.0 is a loss. `Pass` means all five median ratios are at or below 1.0.

Host: local darwin/arm64, 8 cores, APFS. Git 2.56.1, Go 1.27.4. One-minute load was 3.94 before the default run and 4.35 after; scale load rose from 4.13 to 7.64 during its run, so scale ran under rising external load. Each JSON output records its own load average.

## Results

Both latest scenarios pass every median gate. Residual near-1 medians: default peak RSS 0.9722, scale disk 0.9581. No claim is made beyond these two scenarios.

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Pass |
| --- | --- | --- | --- | --- | --- | --- | --- |
| default | 30 | **0.6540** | 0.9722 | **0.6509** | 0.6298 | **0.8434** | yes |
| scale20 | 10 | 0.6933 | **0.7659** | 0.6837 | **0.6228** | 0.9581 | yes |

Bold values mark the lowest ratio in each metric column.

## Scenarios

`default` uses 300 tracked files at 131072 bytes, 4000 payload files at 32768 bytes, and a 52428800 byte sparse file. The latest run uses 30 paired rounds after 5 warmups.

`scale20` and `scale40` use 20000 tracked and 40000 payload files at 512 or 4096 bytes, with the 52428800 byte sparse file. The latest scale run uses `scale20` at 10 paired rounds after 2 warmups. `deep` uses 2000 tracked and 4000 payload files at 512 bytes, the same sparse file, and 8 nested tracked directory levels, 3 rounds. `concurrent` uses 1000 tracked and 2000 payload files at 512 bytes, the same sparse file, and 8 adds through one gate per round, 3 rounds.

`size0`, `size1`, `size4k`, and `size128k` use 30 tracked and 60 payload files with both file sizes set to 0, 1, 4096, or 131072 bytes and no sparse file, 3 rounds. `size1m` uses 20 tracked and 40 payload files at 1048576 bytes and no sparse file, 3 rounds. `mixed` uses 25 tracked and 50 payload files with `-size-matrix` and the 52428800 byte sparse file, 3 rounds. `200k` uses 100000 tracked and 100000 payload files at 1 byte and no sparse file, 3 rounds.

## Protocol

- Add wall: timed add runs after discarded warmups, paired by round, side order counterbalanced, fresh destination and branch per run, same generated fixture repository.
- Cold list: one first `git coworktree list` in each fresh generated fixture repository per side, interleaved and counterbalanced by round, with that side staged on `PATH`. Wall includes git spawning `coworktree`.
- Warm list: per-round median of calls 2 through 10 in that round's fresh repository, paired by round.
- Peak RSS: child maximum RSS captured on every timed add sample. The harness reads child `ru_maxrss` after each run, converts it to bytes, and reports per-side medians and paired ratios.
- Disk: free-space delta per timed add sample, measured before and after each run on the destination volume. Negative samples are clamped to 0 for paired ratios only, and raw samples are recorded. The comparison is ours against oracle.
- Statistics: per-round paired ratios, median ratio, deterministic percentile-bootstrap 95 percent interval with fixed seed and 10000 resamples, wins, ties, losses, and per-side medians. A robust win claim requires the interval upper bound at or below 1.0. Unpaired means are never compared.
- Correctness per add: empty `git status --porcelain`, tracked regular file count, payload regular file count, and sha256 tree equality of tracked and payload files against the source fixture.
- Load: the harness reads `uptime` load averages before the first timed run and after the last.

## Reproduce

Run from the repo root. Replace each `/path/to/...` placeholder. Build ours once:

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o /path/to/git-coworktree ./cmd/git-coworktree
```

Run the latest default and scale runs:

```sh
go run ./bench -compare -runs=30 -warmup=5 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -json=-
go run ./bench -compare -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=20000 -payload=40000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -json=-
```

Run the scenario campaigns:

```sh
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=20000 -payload=40000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=20000 -payload=40000 -tracked-bytes=4096 -payload-bytes=4096 -sparse-bytes=52428800 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=2000 -payload=4000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -deep-depth=8 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=1000 -payload=2000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -adds=8 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=0 -payload-bytes=0 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=1 -payload-bytes=1 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=4096 -payload-bytes=4096 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=131072 -payload-bytes=131072 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=20 -payload=40 -tracked-bytes=1048576 -payload-bytes=1048576 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=25 -payload=50 -sparse-bytes=52428800 -size-matrix -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=100000 -payload=100000 -tracked-bytes=1 -payload-bytes=1 -sparse-bytes=0 -json=-
```

Run the CI-safe smoke from the repo root:

```sh
go test ./bench -run 'TestScaleSmoke|TestFileSizeSmoke|TestSizeMatrixCLI' -v
```

Set `COWORKTREE_ORACLE` to a binary path to add wall, `df`, and RSS loss counts to the smoke JSON. Without it, the smoke still gates correctness and reports medians with empty loss metrics. The smoke uses small counts and a 1 MiB sparse file.

The non-compare harness writes a markdown results file with `-out`:

```sh
go run ./bench -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -out=/path/to/results.md
```
