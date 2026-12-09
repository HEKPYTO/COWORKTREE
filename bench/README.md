# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This page holds the paired results, the measurement protocol, and the commands that reproduce the runs.

All metrics are lower is better. Ratios are ours divided by oracle. A ratio above 1.0 is a loss. `Losses` counts the median ratios above 1.0 in that scenario. `Pass` means all five median ratios are at or below 1.0. Raw JSON, logs, and the built binary are in the [CI artifact](https://github.com/HEKPYTO/GIT-COWORKTREE/actions/runs/48239672524).

Host: Apple M1 (Virtual), 3 cores, 8 GB, macOS 15.8.2, APFS. Git 2.56.1, Go 1.27.4. Raw campaign commit `9e1433e`. The runner gate waited for one-minute load below 3.0 before the build and again before timing. Recorded one-minute loads range from 3.02 to 5.60 during the campaign, so this is a hosted virtual runner, not a quiet physical host. Each JSON file records its own load average.

## Results

Two of the twelve scenarios pass every median gate: `deep` and `200k`. Seventeen of the 60 scenario-metric cells have a median ratio above 1.0. The default scenario wins wall, peak RSS, cold list, and warm list by median, but its wall and peak RSS intervals cross 1.0, and its disk ratio is 2.05 because ours uses 159744 bytes against oracle 61440. The `deep` and `200k` passes are median results, not interval proofs: several of their confidence intervals cross 1.0.

| Scenario | Rounds | Wall | Peak RSS | Cold list | Warm list | Disk df | Losses | Pass |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| default | 10 | 0.9660 | 0.9838 | 0.7901 | 0.6486 | 2.0505 | 1 | no |
| scale20 | 3 | 1.1786 | 0.7524 | 0.9553 | 0.6008 | **0.9953** | 1 | no |
| scale40 | 3 | 1.0942 | 0.7218 | 0.8365 | 0.6537 | 0.9995 | 1 | no |
| deep | 3 | 0.8593 | 0.8385 | 0.6221 | 0.6752 | 0.9961 | 0 | yes |
| concurrent | 3 | 1.0114 | 0.9006 | 0.7020 | 0.7250 | 1.6173 | 2 | no |
| size0 | 3 | 0.9172 | 1.1055 | 0.6360 | 0.6280 | 1.3333 | 2 | no |
| size1 | 3 | 0.8807 | 1.0619 | 0.6649 | 0.6312 | 1.4444 | 2 | no |
| size4k | 3 | 0.7858 | 1.1021 | 0.6308 | 0.6355 | 1.5556 | 2 | no |
| size128k | 3 | 0.8619 | 1.0762 | 0.5915 | 0.6034 | 1.4444 | 2 | no |
| size1m | 3 | **0.7501** | 1.1402 | 0.7442 | 0.6672 | 1.2222 | 2 | no |
| mixed | 3 | 0.8477 | 1.0991 | **0.5415** | 0.6378 | 1.3333 | 2 | no |
| 200k | 3 | 0.9624 | **0.5413** | 0.9272 | 0.7112 | 0.9989 | 0 | yes |

Bold values mark the lowest ratio in each metric column. Ties are not bolded. The table is the complete loss table for this run: every median above 1.0 is visible.

Loss detail:

| Scenario | Metric | Ours median | Oracle median | Ratio | Paired W/T/L |
| --- | --- | --- | --- | --- | --- |
| default | Disk df (B) | 159744 | 61440 | 2.0505 | 4/0/6 |
| scale20 | Wall (s) | 3.820429 | 3.425359 | 1.1786 | 1/0/2 |
| scale40 | Wall (s) | 3.800233 | 3.234306 | 1.0942 | 0/0/3 |
| concurrent | Wall (s) | 3.714722 | 3.803772 | 1.0114 | 1/0/2 |
| concurrent | Disk df (B) | 6615040 | 4120576 | 1.6173 | 0/0/3 |
| size0 | Peak RSS (B) | 7929856 | 7143424 | 1.1055 | 0/0/3 |
| size0 | Disk df (B) | 49152 | 36864 | 1.3333 | 0/0/3 |
| size1 | Peak RSS (B) | 7569408 | 7143424 | 1.0619 | 0/0/3 |
| size1 | Disk df (B) | 53248 | 36864 | 1.4444 | 0/0/3 |
| size4k | Peak RSS (B) | 7782400 | 7110656 | 1.1021 | 0/0/3 |
| size4k | Disk df (B) | 57344 | 36864 | 1.5556 | 0/0/3 |
| size128k | Peak RSS (B) | 7634944 | 7176192 | 1.0762 | 0/0/3 |
| size128k | Disk df (B) | 53248 | 36864 | 1.4444 | 1/0/2 |
| size1m | Peak RSS (B) | 8126464 | 7127040 | 1.1402 | 0/0/3 |
| size1m | Disk df (B) | 45056 | 36864 | 1.2222 | 0/0/3 |
| mixed | Peak RSS (B) | 7815168 | 7061504 | 1.0991 | 0/0/3 |
| mixed | Disk df (B) | 49152 | 36864 | 1.3333 | 0/0/3 |

No loss was removed after this run. The release does not claim an all-scenario or all-metric win. Small-repository disk losses are absolute differences of 8 KiB to 20 KiB; the default disk difference is 96 KiB. Large-repository wall losses are 1.1x to 1.2x on the hosted 3-core VM. These are recorded limits, not hidden results.

## Scenarios

`default` uses 300 tracked files at 131072 bytes, 4000 payload files at 32768 bytes, and a 52428800 byte sparse file. It runs 10 paired rounds after 2 warmups.

`scale20` and `scale40` use 20000 tracked and 40000 payload files at 512 or 4096 bytes, with the 52428800 byte sparse file, 3 rounds. `deep` uses 2000 tracked and 4000 payload files at 512 bytes, the same sparse file, and 8 nested tracked directory levels, 3 rounds. `concurrent` uses 1000 tracked and 2000 payload files at 512 bytes, the same sparse file, and 8 adds through one gate per round, 3 rounds.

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
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=0.1.1 -X main.commit=9e1433e" -o /path/to/git-coworktree ./cmd/git-coworktree
```

Run the default campaign:

```sh
go run ./bench -compare -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -json=-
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
