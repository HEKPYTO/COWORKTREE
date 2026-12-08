# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This file holds
the controlled paired campaign protocol and results. All metrics are
lower is better. A bold paired ratio marks a 95 percent CI whose upper
bound is below 1.0.

## Campaign

- Harness: `coworktree-compare/v2`, 10 paired rounds per side, 2 warmups
  discarded.
- Generated: 2026-12-08T16:03:34Z. Pass: true. Maximum median ratio:
  0.9798761609907121.
- Host: Apple M2, 8 cores, 24 GB, macOS 27.0.1, APFS. Git 2.56.1,
  Go 1.27.4.
- Load average before: 3.40 3.07 3.07. After: 3.63 3.19 3.12.
- Loaded-host caveat: this run used a loaded host, not a quiesced
  machine. CIs are conditional on this host and run.
- Fixture: 300 tracked files x 128 KiB, 4000 payload files x 32 KiB,
  sparse file 52428800 bytes.
- Correctness: errors 0, `work_ok` true, `status_clean` true on both
  sides for all samples.

Ours: version 0.1.0, commit label v0.1.0, darwin/arm64, 3272034 bytes,
sha256
`7ba770fe2dcb54196d6a08d52c5fa3b62b156d0494b660852671208bfd872cc0`.
Built with
`CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=0.1.0 -X main.commit=v0.1.0"`.

Oracle: v0.1.1, sha256
`bc648759fef5491b17258b293290c2a15e43613d92a1e82bbb3ff71674130102`.

## Results

W/T/L counts paired-round wins, ties, and losses for ours against
oracle. All five metrics are robust wins. Peak RSS wins because its
CI upper bound is below 1.0.

| Metric (lower is better) | Ours median (IQR) | Oracle median (IQR) | Paired median ratio | 95% CI | W/T/L | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| Add wall (s) | 0.2111521455 (0.2068874375-0.218407781) | 0.2506101875 (0.248276094-0.25293681275) | **0.8391120073882428** | 0.8335282966109556-0.8664391085445157 | 10/0/0 | Robust win |
| Peak RSS (bytes) | 10371072 (10321920-10510336) | 10616832 (10584064-10743808) | **0.9798761609907121** | 0.9544407152067554-0.9876530186514446 | 9/0/1 | Robust win |
| Cold list (s) | 0.0090386875 (0.008809094-0.00980324) | 0.0136917085 (0.01359645875-0.0142215835) | **0.6694912647277188** | 0.6318135935571277-0.7296141953100808 | 9/0/1 | Robust win |
| Warm list (s) | 0.008559396 (0.00850608375-0.00870533325) | 0.0135161455 (0.0134835-0.01358103125) | **0.6362835874174408** | 0.6298133667748599-0.6410320488277689 | 10/0/0 | Robust win |
| Disk df delta (bytes) | 1216512 (1161216-1232896) | 1359872 (1355776-1362944) | **0.884226093563443** | 0.831097805117752-0.9362712237945252 | 10/0/0 | Robust win, equal work only |

Verdicts:

- Add wall: robust win, 10/0/0.
- Peak RSS: robust win because the CI upper bound is below 1.0 (9/0/1).
  One paired round is a loss.
- Cold list: robust win, 10/0/0.
- Warm list: robust win, 10/0/0.
- Disk: robust win for the equal-work ours-vs-oracle comparison, 10/0/0.

## Four-side harness

Separate run from the paired campaign above. It uses the non-compare
harness with four sides: native `git worktree add`, `cp -c -R`, ours,
and oracle v0.1.1. Host: darwin/arm64, Apple M2, 8 cores, 24 GB,
macOS 27.0.1, APFS. Git 2.56.1, Go 1.27.4. 10 runs per side after
2 warmups. Load average before: 7.54 4.70 4.13. After: 6.81 4.89 4.22.
Loaded-host caveat: this run also used a loaded host, not a quiesced
machine, so treat its medians as conditional on this host and run.

| Side | Work placed | Median wall (s) | Wall range (s) | df delta MB, median (range) | Errors | Status clean |
| --- | --- | --- | --- | --- | --- | --- |
| native `git worktree add` | tracked only | 0.075 | 0.073-0.079 | 37.7 (37.7-37.8) | 0 | yes |
| copy `cp -c -R` | tracked only | 0.135 | 0.129-0.143 | 37.7 | 0 | yes |
| ours | tracked plus payload | 0.250 | 0.217-0.275 | 1.1 (1.1-1.2) | 0 | yes |
| oracle v0.1.1 | tracked plus payload | 0.288 | 0.256-0.300 | 1.3 (1.3-2.3) | 0 | yes |

Notes:

- Scope: native and copy place tracked files only. Ours and oracle
  place tracked plus payload. Native disk is not same-work.
- Disk vs native: passes, 97.0 percent lower (1.1 MB vs 37.7 MB).
- Time vs native: fails, because native skips payload. The 0.250 s
  vs 0.075 s medians are not equal-work evidence.
- Equal-work ours vs oracle: df delta 13.6 percent lower, and median
  wall 0.250 s vs 0.288 s.

Reproduce this run from the repo root. Replace each
`/path/to/...` placeholder:

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=0.1.0 -X main.commit=v0.1.0" -o /path/to/git-coworktree ./cmd/git-coworktree
go run ./bench -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -out=/path/to/results.md
```

## Scale scenarios

`-deep-depth=N` places tracked files under N deterministic `dXX`
directory levels below `src`. `-adds=N` starts N adds through one shared
gate per timed round and records batch wall, batch `df` delta, and summed
child peak RSS. `-size-matrix` cycles tracked and payload file sizes over
0, 1, 4096, 131072, and 1048576 bytes; `-sparse-bytes` still sets the
sparse file. `-tracked-bytes` and `-payload-bytes` accept 0. Default
flags keep the flat fixture and one add per round.

`-compare` exits 1 when a median ratio or correctness check loses. Add
`-json=-` to write the full machine-readable report to stdout. The JSON
holds per-side medians, paired medians, CI95, W/T/L counts, and failures.

Run the CI-safe smoke from the repo root:

```sh
go test ./bench -run 'TestScaleSmoke|TestFileSizeSmoke|TestSizeMatrixCLI' -v
```

Set `COWORKTREE_ORACLE` to a binary path to add wall, `df`, and RSS loss
counts to the smoke JSON. Without it, the smoke still gates correctness
and reports medians with empty loss metrics. The smoke uses small counts
and a 1 MiB sparse file. The large mixed case uses 1 MiB files and a
50 MiB sparse file and appears only in the reproduce commands below.
Measured rows in the results file are provisional on a loaded host; the
full matrix awaits a quiet rerun.

`TestSizeMatrixCLI` runs the CLI with `-size-matrix` and writes JSON.
`TestGenerateFixtureSizeMatrix` checks that tracked and payload files
really use 0, 1, 4096, 131072, and 1048576 bytes.

Reproduce the local scenarios with these commands. Replace each
`/path/to/...` placeholder:

```sh
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=2000 -payload=4000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -deep-depth=8 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=1000 -payload=2000 -tracked-bytes=512 -payload-bytes=512 -sparse-bytes=52428800 -adds=8 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=0 -payload-bytes=0 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=1 -payload-bytes=1 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=4096 -payload-bytes=4096 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=30 -payload=60 -tracked-bytes=131072 -payload-bytes=131072 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=20 -payload=40 -tracked-bytes=1048576 -payload-bytes=1048576 -sparse-bytes=0 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=20 -payload=40 -tracked-bytes=1 -payload-bytes=1 -sparse-bytes=52428800 -json=-
go run ./bench -compare -runs=3 -warmup=1 -ours=/path/to/ours -oracle=/path/to/oracle -tracked=25 -payload=50 -sparse-bytes=52428800 -size-matrix -json=-
```

Measured results and failures are in
[results-20261208-darwin.md](results-20261208-darwin.md).

## Method

- Add wall: 10 timed add runs per side after 2 discarded warmups,
  paired by round, side order counterbalanced, fresh destination and
  branch per run, same generated fixture repository.
- Cold list: one first `git coworktree list` in each of 10 independent
  fresh fixture repositories per side, interleaved and counterbalanced
  by round. Warm list: per-round median of calls 2-10 in that round's
  fresh repository, paired by round.
- Peak RSS: child max RSS captured on every timed add sample; per-side
  median.
- Disk: free-space delta per timed add sample; raw samples recorded;
  equal-work comparison only between ours and oracle.
- Statistics: per-round paired ratios ours/oracle; median ratio;
  deterministic percentile-bootstrap 95 percent CI with fixed seed and
  10000 resamples; W/T/L counts; per-side median and IQR. A win claim
  requires CI upper bound at or below 1.0.
- Correctness checks per add: clean status, tracked count, payload
  count, sha256 tree equality.

## Reproduce

Run from the repo root. Replace each `/path/to/...` placeholder:

```sh
CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=0.1.0 -X main.commit=v0.1.0" -o /path/to/git-coworktree ./cmd/git-coworktree
go run ./bench -compare -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -json=/path/to/compare.json
```
