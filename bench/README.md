# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This page holds the paired results, the measurement protocol, and the commands that reproduce the runs.

All metrics are lower is better. Bold medians mark the better side for that metric. Bold ratios have a 95 percent confidence interval wholly below 1.0. `Loss` marks a ratio above 1.0. `W/T/L` counts paired-round wins, ties, and losses for ours against oracle.

Host: Apple M2, 8 cores, 24 GB, macOS 27, APFS. Git 2.56.1, Go 1.27.4. Default run load average was 3.10 4.24 4.91 before and 4.09 4.38 4.92 after. Loaded host, not quiesced. Ratios and intervals are conditional on this host and these runs.

## Results

Thirteen of the 60 scenario-metric cells have a ratio above 1.0. The default case passes all five metrics, and its peak RSS ratio is below 1.0 but has four paired-round losses and an interval that spans 1.0. The 200k case has one round, so its intervals carry no uncertainty information.

| Scenario | Metric | Ours median | Oracle median | Ratio | 95% CI | W/T/L | Result |
| --- | --- | --- | --- | --- | --- | --- | --- |
| default | Wall (s) | **0.205551** | 0.277649 | **0.7375** | 0.7135-0.7479 | 10/0/0 | Win |
| default | Peak RSS (B) | **10551296** | 10739712 | 0.9876 | 0.9582-1.0118 | 6/0/4 | Win (CI spans 1) |
| default | Cold list (s) | **0.009637** | 0.014787 | **0.6509** | 0.6131-0.6637 | 10/0/0 | Win |
| default | Warm list (s) | **0.009756** | 0.014686 | **0.6610** | 0.6566-0.6719 | 10/0/0 | Win |
| default | Disk df (B) | **1169408** | 1359872 | **0.8481** | 0.8296-0.8946 | 10/0/0 | Win |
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
| size0 | Wall (s) | **0.097967** | 0.185867 | **0.5257** | 0.5072-0.5337 | 3/0/0 | Win |
| size0 | Peak RSS (B) | 9207808 | **8929280** | 1.0312 | 1.0182-1.0535 | 0/0/3 | Loss |
| size0 | Cold list (s) | **0.009864** | 0.014744 | **0.6888** | 0.6690-0.9929 | 3/0/0 | Win |
| size0 | Warm list (s) | **0.009853** | 0.014664 | **0.6709** | 0.6593-0.6811 | 3/0/0 | Win |
| size0 | Disk df (B) | **36864** | 94208 | **0.5333** | 0.3462-0.8696 | 3/0/0 | Win |
| size1 | Wall (s) | **0.098420** | 0.186462 | **0.5307** | 0.5149-0.5558 | 3/0/0 | Win |
| size1 | Peak RSS (B) | 9224192 | **8929280** | 1.0311 | 1.0257-1.0367 | 0/0/3 | Loss |
| size1 | Cold list (s) | **0.009680** | 0.014581 | 0.6638 | 0.6623-1.0854 | 2/0/1 | Win (CI spans 1) |
| size1 | Warm list (s) | **0.009777** | 0.014720 | **0.6698** | 0.6570-0.6757 | 3/0/0 | Win |
| size1 | Disk df (B) | **49152** | 90112 | **0.5455** | 0.3043-0.7000 | 3/0/0 | Win |
| size4k | Wall (s) | **0.101811** | 0.187917 | **0.5418** | 0.5254-0.5463 | 3/0/0 | Win |
| size4k | Peak RSS (B) | 9338880 | **8880128** | 1.0517 | 1.0406-1.0602 | 0/0/3 | Loss |
| size4k | Cold list (s) | **0.010107** | 0.015085 | **0.7016** | 0.6527-0.9974 | 3/0/0 | Win |
| size4k | Warm list (s) | **0.009872** | 0.014787 | **0.6676** | 0.6668-0.6685 | 3/0/0 | Win |
| size4k | Disk df (B) | **40960** | 90112 | **0.4091** | 0.3704-0.8636 | 3/0/0 | Win |
| size128k | Wall (s) | **0.109869** | 0.197496 | **0.5509** | 0.5170-0.5688 | 3/0/0 | Win |
| size128k | Peak RSS (B) | 9355264 | **8978432** | 1.0420 | 1.0109-1.0790 | 0/0/3 | Loss |
| size128k | Cold list (s) | **0.009493** | 0.015407 | **0.6555** | 0.6115-0.9705 | 3/0/0 | Win |
| size128k | Warm list (s) | **0.009754** | 0.014625 | **0.6657** | 0.6613-0.6773 | 3/0/0 | Win |
| size128k | Disk df (B) | **36864** | 102400 | **0.4091** | 0.3600-0.6905 | 3/0/0 | Win |
| size1m | Wall (s) | **0.114545** | 0.242556 | **0.4722** | 0.4557-0.6843 | 3/0/0 | Win |
| size1m | Peak RSS (B) | 9191424 | **8978432** | 1.0237 | 1.0110-1.0493 | 0/0/3 | Loss |
| size1m | Cold list (s) | **0.010253** | 0.015046 | **0.6945** | 0.6715-0.8767 | 3/0/0 | Win |
| size1m | Warm list (s) | **0.009747** | 0.014679 | **0.6640** | 0.6478-0.6703 | 3/0/0 | Win |
| size1m | Disk df (B) | **57344** | 77824 | **0.5263** | 0.4528-0.7368 | 3/0/0 | Win |
| mixed | Wall (s) | **0.107617** | 0.203656 | **0.5304** | 0.5030-0.5314 | 3/0/0 | Win |
| mixed | Peak RSS (B) | 9256960 | **8929280** | 1.0367 | 1.0201-1.0477 | 0/0/3 | Loss |
| mixed | Cold list (s) | **0.010129** | 0.015168 | **0.6953** | 0.6615-0.9856 | 3/0/0 | Win |
| mixed | Warm list (s) | **0.009686** | 0.014738 | **0.6611** | 0.6541-0.6625 | 3/0/0 | Win |
| mixed | Disk df (B) | **28672** | 98304 | **0.3043** | 0.0000-0.7083 | 3/0/0 | Win |
| 200k | Wall (s) | **7.503444** | 7.811029 | **0.9606** | 0.9606-0.9606 | 1/0/0 | Win |
| 200k | Peak RSS (B) | **151912448** | 237993984 | **0.6383** | 0.6383-0.6383 | 1/0/0 | Win |
| 200k | Cold list (s) | 0.352015 | **0.103318** | 3.4071 | 3.4071-3.4071 | 0/0/1 | Loss |
| 200k | Warm list (s) | **0.010677** | 0.015962 | **0.6689** | 0.6689-0.6689 | 1/0/0 | Win |
| 200k | Disk df (B) | 73756672 | **66236416** | 1.1135 | 1.1135-1.1135 | 0/0/1 | Loss |

The losses are disk df in scale20, scale40, deep, concurrent, and 200k; wall in concurrent; peak RSS in size0, size1, size4k, size128k, size1m, and mixed; and cold list in 200k.

## Scenarios

`default` uses 300 tracked files at 131072 bytes, 4000 payload files at 32768 bytes, and a 52428800 byte sparse file. It runs 10 paired rounds after 2 warmups and passes every gate.

`scale20` and `scale40` use 20000 tracked and 40000 payload files at 512 or 4096 bytes, with the 52428800 byte sparse file, 3 rounds. `deep` uses 2000 tracked and 4000 payload files at 512 bytes, the same sparse file, and 8 nested tracked directory levels, 3 rounds. `concurrent` uses 1000 tracked and 2000 payload files at 512 bytes, the same sparse file, and 8 adds through one gate per round, 3 rounds.

`size0`, `size1`, `size4k`, and `size128k` use 30 tracked and 60 payload files with both file sizes set to 0, 1, 4096, or 131072 bytes and no sparse file, 3 rounds. `size1m` uses 20 tracked and 40 payload files at 1048576 bytes and no sparse file, 3 rounds. `mixed` uses 25 tracked and 50 payload files with `-size-matrix` and the 52428800 byte sparse file, 3 rounds. `200k` uses 100000 tracked and 100000 payload files at 1 byte and no sparse file, 1 round.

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
go run ./bench -compare -runs=1 -warmup=0 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=100000 -payload=100000 -tracked-bytes=1 -payload-bytes=1 -sparse-bytes=0 -json=-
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
