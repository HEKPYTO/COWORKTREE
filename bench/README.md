# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This page holds the paired results, the measurement protocol, and the commands that reproduce the runs.

All metrics are lower is better. Bold medians mark the better side for that metric. Bold ratios have a 95 percent confidence interval wholly below 1.0. `Loss` marks a median ratio above 1.0 and `Tie at 1.00` marks an exact tie. `n/a` marks a cell with no usable disk measurement. `W/T/L` counts paired-round wins, ties, and losses for ours against oracle.

Host: Apple M2, 8 cores, 24 GB, macOS 27, APFS. Git 2.56.1, Go 1.27.4. Default run load average was 7.53 5.70 4.15 before and 5.96 5.55 4.18 after. Loaded host, not quiesced. Ratios and intervals are conditional on this host and these runs.

## Results

Seven of the 54 measured scenario-metric cells have a median ratio above 1.0. The six size scenarios have no disk cell: free-space deltas were non-positive, so disk is `n/a` and neither a win nor a loss. Their peak RSS ratios form a measured floor around 1.00, from 0.9982 to 1.0018 with four exact ties, not a uniform win. The default case passes all five metrics, but its peak RSS ratio is below 1.0 with four paired-round losses and an interval that spans 1.0. The 200k case uses 3 rounds, so its intervals are provisional.

| Scenario | Metric | Ours median | Oracle median | Ratio | 95% CI | W/T/L | Result |
| --- | --- | --- | --- | --- | --- | --- | --- |
| default | Wall (s) | **0.230993** | 0.297515 | **0.7594** | 0.7201-0.8186 | 10/0/0 | Win |
| default | Peak RSS (B) | **10403840** | 10575872 | 0.9817 | 0.9692-1.0063 | 6/0/4 | Win (CI spans 1) |
| default | Cold list (s) | **0.010444** | 0.015121 | **0.6867** | 0.6667-0.7956 | 9/0/1 | Win |
| default | Warm list (s) | **0.010277** | 0.015931 | **0.6658** | 0.6354-0.6803 | 10/0/0 | Win |
| default | Disk df (B) | **1103872** | 1366016 | **0.7815** | 0.6045-0.9233 | 9/0/1 | Win |
| scale20 | Wall (s) | **1.816520** | 1.931831 | **0.9372** | 0.9154-0.9751 | 3/0/0 | Win |
| scale20 | Peak RSS (B) | **56311808** | 64438272 | **0.8734** | 0.8274-0.8828 | 3/0/0 | Win |
| scale20 | Cold list (s) | **0.011377** | 0.016270 | 0.7756 | 0.6962-1.6339 | 2/0/1 | Win (CI spans 1) |
| scale20 | Warm list (s) | **0.009868** | 0.014839 | **0.6650** | 0.6530-0.6735 | 3/0/0 | Win |
| scale20 | Disk df (B) | 17309696 | **17268736** | 1.0024 | 1.0010-1.0033 | 0/0/3 | Loss |
| scale40 | Wall (s) | **1.837354** | 1.935767 | **0.9440** | 0.9396-0.9611 | 3/0/0 | Win |
| scale40 | Peak RSS (B) | **56000512** | 64733184 | **0.8614** | 0.7520-0.8807 | 3/0/0 | Win |
| scale40 | Cold list (s) | **0.010819** | 0.015287 | 0.7473 | 0.6927-3.6927 | 2/0/1 | Win (CI spans 1) |
| scale40 | Warm list (s) | **0.009664** | 0.014631 | **0.6722** | 0.6593-0.6849 | 3/0/0 | Win |
| scale40 | Disk df (B) | 17477632 | **17358848** | 1.0064 | 1.0059-1.0078 | 0/0/3 | Loss |
| deep | Wall (s) | **1.408094** | 2.088769 | **0.6782** | 0.6441-0.6839 | 3/0/0 | Win |
| deep | Peak RSS (B) | **16515072** | 18530304 | **0.8904** | 0.8742-0.9342 | 3/0/0 | Win |
| deep | Cold list (s) | **0.010248** | 0.015345 | **0.6659** | 0.5227-0.6678 | 3/0/0 | Win |
| deep | Warm list (s) | **0.009921** | 0.015303 | **0.6415** | 0.6338-0.6650 | 3/0/0 | Win |
| deep | Disk df (B) | 5115904 | **5050368** | 1.0138 | 0.9613-1.0154 | 1/0/2 | Loss |
| concurrent | Wall (s) | 1.513660 | **1.488061** | 1.0172 | 0.8835-1.2143 | 1/0/2 | Loss |
| concurrent | Peak RSS (B) | **84246528** | 100892672 | **0.8350** | 0.8211-0.9085 | 3/0/0 | Win |
| concurrent | Cold list (s) | **0.009969** | 0.014805 | 0.6734 | 0.6532-1.0668 | 2/0/1 | Win (CI spans 1) |
| concurrent | Warm list (s) | **0.009760** | 0.014731 | **0.6725** | 0.6482-0.6800 | 3/0/0 | Win |
| concurrent | Disk df (B) | 8257536 | **8093696** | 1.0273 | 1.0091-1.3808 | 0/0/3 | Loss |
| size0 | Wall (s) | **0.163603** | 0.225960 | **0.6871** | 0.6113-0.8571 | 5/0/0 | Win |
| size0 | Peak RSS (B) | 8962048 | **8945664** | 1.0018 | 0.9963-1.0128 | 1/1/3 | Loss |
| size0 | Cold list (s) | **0.013054** | 0.021153 | 0.6502 | 0.6171-1.0702 | 4/0/1 | Win (CI spans 1) |
| size0 | Warm list (s) | **0.010780** | 0.018492 | **0.6668** | 0.4908-0.7560 | 5/0/0 | Win |
| size0 | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| size1 | Wall (s) | **0.151569** | 0.214024 | **0.7397** | 0.6404-0.7906 | 5/0/0 | Win |
| size1 | Peak RSS (B) | 8929280 | 8929280 | 1.0000 | 0.9927-1.0297 | 2/1/2 | Tie at 1.00 |
| size1 | Cold list (s) | **0.012640** | 0.021091 | 0.6965 | 0.4641-1.1190 | 4/0/1 | Win (CI spans 1) |
| size1 | Warm list (s) | **0.011947** | 0.017158 | 0.6502 | 0.5643-1.1180 | 4/0/1 | Win (CI spans 1) |
| size1 | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| size4k | Wall (s) | **0.181720** | 0.219179 | 0.8716 | 0.6465-1.0021 | 4/0/1 | Win (CI spans 1) |
| size4k | Peak RSS (B) | 8945664 | **8929280** | 1.0000 | 0.9982-1.0186 | 1/2/2 | Tie at 1.00 |
| size4k | Cold list (s) | **0.012560** | 0.015985 | **0.6975** | 0.6266-0.9454 | 5/0/0 | Win |
| size4k | Warm list (s) | **0.010496** | 0.015819 | **0.6908** | 0.6425-0.7440 | 5/0/0 | Win |
| size4k | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| size128k | Wall (s) | **0.161942** | 0.218366 | **0.6955** | 0.6664-0.8099 | 5/0/0 | Win |
| size128k | Peak RSS (B) | **8929280** | 8978432 | 0.9982 | 0.9854-1.0018 | 3/1/1 | Win (CI spans 1) |
| size128k | Cold list (s) | **0.009868** | 0.015168 | 0.6506 | 0.6317-1.4033 | 4/0/1 | Win (CI spans 1) |
| size128k | Warm list (s) | **0.010089** | 0.015766 | **0.6407** | 0.6225-0.6523 | 5/0/0 | Win |
| size128k | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| size1m | Wall (s) | **0.164456** | 0.282016 | **0.5927** | 0.5525-0.6044 | 5/0/0 | Win |
| size1m | Peak RSS (B) | 8945664 | **8929280** | 1.0000 | 0.9908-1.0129 | 2/1/2 | Tie at 1.00 |
| size1m | Cold list (s) | **0.009844** | 0.015091 | **0.6596** | 0.6428-0.9798 | 5/0/0 | Win |
| size1m | Warm list (s) | **0.009858** | 0.014963 | **0.6542** | 0.6502-0.6687 | 5/0/0 | Win |
| size1m | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| mixed | Wall (s) | **0.189958** | 0.275402 | **0.6904** | 0.6372-0.8743 | 5/0/0 | Win |
| mixed | Peak RSS (B) | 8945664 | **8912896** | 1.0000 | 0.9945-1.0166 | 1/2/2 | Tie at 1.00 |
| mixed | Cold list (s) | **0.010601** | 0.015791 | **0.7046** | 0.6044-0.9610 | 5/0/0 | Win |
| mixed | Warm list (s) | **0.009979** | 0.015272 | **0.6479** | 0.6464-0.6680 | 5/0/0 | Win |
| mixed | Disk df (B) | n/a | n/a | n/a | n/a | n/a | n/a (df delta non-positive) |
| 200k | Wall (s) | **8.190219** | 8.288695 | 0.9881 | 0.9512-1.1002 | 2/0/1 | Win (CI spans 1) |
| 200k | Peak RSS (B) | **149979136** | 233013248 | **0.6437** | 0.6343-0.6738 | 3/0/0 | Win |
| 200k | Cold list (s) | **0.011223** | 0.016153 | 0.7392 | 0.6948-1.1648 | 2/0/1 | Win (CI spans 1) |
| 200k | Warm list (s) | **0.009574** | 0.014827 | **0.6579** | 0.6347-0.6644 | 3/0/0 | Win |
| 200k | Disk df (B) | **66641920** | 67215360 | 1.0328 | 0.9208-1.0541 | 1/0/2 | Loss |

The seven losses are peak RSS in size0 (1.0018); disk df in scale20 (1.0024), scale40 (1.0064), deep (1.0138), concurrent (1.0273), and 200k (1.0328); and wall in concurrent (1.0172). Disk df is `n/a` in the six size scenarios and is not counted as a win or loss.

## Scenarios

`default` uses 300 tracked files at 131072 bytes, 4000 payload files at 32768 bytes, and a 52428800 byte sparse file. It runs 10 paired rounds after 2 warmups and passes every gate.

`scale20` and `scale40` use 20000 tracked and 40000 payload files at 512 or 4096 bytes, with the 52428800 byte sparse file, 3 rounds. `deep` uses 2000 tracked and 4000 payload files at 512 bytes, the same sparse file, and 8 nested tracked directory levels, 3 rounds. `concurrent` uses 1000 tracked and 2000 payload files at 512 bytes, the same sparse file, and 8 adds through one gate per round, 3 rounds.

`size0`, `size1`, `size4k`, and `size128k` use 30 tracked and 60 payload files with both file sizes set to 0, 1, 4096, or 131072 bytes and no sparse file, 5 rounds. `size1m` uses 20 tracked and 40 payload files at 1048576 bytes and no sparse file, 5 rounds. `mixed` uses 25 tracked and 50 payload files with `-size-matrix` and the 52428800 byte sparse file, 5 rounds. `200k` uses 100000 tracked and 100000 payload files at 1 byte and no sparse file, 3 rounds.

## Protocol

- Add wall: timed add runs after discarded warmups, paired by round, side order counterbalanced, fresh destination and branch per run, same generated fixture repository.
- Cold list: one first `git coworktree list` in each fresh generated fixture repository per side, interleaved and counterbalanced by round, with that side staged on `PATH`. Wall includes git spawning `coworktree`.
- Warm list: per-round median of calls 2 through 10 in that round's fresh repository, paired by round.
- Peak RSS: child maximum RSS captured on every timed add sample. The harness reads child `ru_maxrss` after each run, converts it to bytes, and reports per-side medians and paired ratios.
- Disk: free-space delta per timed add sample, measured before and after each run on the destination volume. Negative samples from volume noise are clamped to 0 for paired ratios only, and raw samples are recorded. The equal-work comparison is ours against oracle.
- Statistics: per-round paired ratios, median ratio, deterministic percentile-bootstrap 95 percent interval with fixed seed and 10000 resamples, wins, ties, losses, and per-side medians. A win claim requires the interval upper bound at or below 1.0. Unpaired means are never compared.
- Correctness per add: empty `git status --porcelain`, tracked regular file count, payload regular file count, and sha256 tree equality of tracked and payload files against the source fixture.
- Load: the harness reads `uptime` load averages before the first timed run and after the last.

## Four-side harness

Separate run from the paired campaign. It uses the non-compare harness with four sides: native `git worktree add`, `cp -c -R`, ours, and oracle. Host: darwin/arm64, Apple M2, 8 cores, 24 GB, macOS 27, APFS. Git 2.56.1, Go 1.27.4. 10 runs per side after 2 warmups. Load average before: 7.54 4.70 4.13. After: 6.81 4.89 4.22. Loaded host, not quiesced.

| Side | Work placed | Median wall (s) | Wall range (s) | df delta MB, median (range) | Errors | Status clean |
| --- | --- | --- | --- | --- | --- | --- |
| native `git worktree add` | tracked only | 0.075 | 0.073-0.079 | 37.7 (37.7-37.8) | 0 | yes |
| copy `cp -c -R` | tracked only | 0.135 | 0.129-0.143 | 37.7 | 0 | yes |
| ours | tracked plus payload | 0.250 | 0.217-0.275 | 1.1 (1.1-1.2) | 0 | yes |
| oracle | tracked plus payload | 0.288 | 0.256-0.300 | 1.3 (1.3-2.3) | 0 | yes |

Native and copy place tracked files only, so their wall and disk numbers are not equal work. Against oracle, ours has 13.6 percent lower df delta and lower median wall. Against native, ours places more work and takes longer, so that wall comparison is not equal-work evidence.

## Reproduce

Run from the repo root. Replace each `/path/to/...` placeholder. Build ours once:

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=0.1.0 -X main.commit=v0.1.0" -o /path/to/git-coworktree ./cmd/git-coworktree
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
