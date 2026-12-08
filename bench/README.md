# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This file holds
the controlled paired campaign protocol and results. All metrics are
lower is better. A bold paired ratio marks a 95 percent CI whose upper
bound is below 1.0.

## Campaign

- Harness: `coworktree-compare/v2`, 10 paired rounds per side, 2 warmups
  discarded.
- Generated: 2026-12-08T13:33:35Z. Pass: true. Maximum median ratio:
  0.9733645392247824.
- Host: Apple M2, 8 cores, 24 GB, macOS 27.0.1, APFS. Git 2.56.1,
  Go 1.27.4.
- Load average before: 2.85 3.49 3.69. After: 4.91 4.05 3.89.
- Loaded-host caveat: this run used a loaded host, not a quiesced
  machine. CIs are conditional on this host and run.
- Fixture: 300 tracked files x 128 KiB, 4000 payload files x 32 KiB,
  sparse file 52428800 bytes.
- Correctness: errors 0, `work_ok` true, `status_clean` true on both
  sides for all samples.

Ours: version 0.1.0, commit label v0.1.0, darwin/arm64, 3272034 bytes,
sha256
`ba8804e92775eb9d3a4505bbfc61c54040f5eda7331a91823cce287b05783d97`.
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
| Add wall (s) | 0.245461917 (0.24111367675-0.24871587499999998) | 0.2837673125 (0.27997890625-0.2881994995) | **0.8559019381638013** | 0.8243544555857987-0.9153726120984227 | 10/0/0 | Robust win |
| Peak RSS (bytes) | 10403840 (10293248-10657792) | 10633216 (10522624-10768384) | **0.9733645392247824** | 0.9609984399375975-0.9953560371517027 | 9/0/1 | Robust win |
| Cold list (s) | 0.0092089375 (0.00869525025-0.009846781249999999) | 0.013645728999999999 (0.0133960835-0.014221552) | **0.6686651403846999** | 0.5879684594642872-0.7317226580078852 | 10/0/0 | Robust win |
| Warm list (s) | 0.008607708 (0.008527093749999999-0.00864754175) | 0.013441146000000001 (0.0133523545-0.01359410375) | **0.6395855678997788** | 0.628745707258731-0.6433241462005341 | 10/0/0 | Robust win |
| Disk df delta (bytes) | 1175552 (1141760-1215488) | 1372160 (1364992-1379328) | **0.8579338266838267** | 0.8168168168168168-0.8957426393503793 | 10/0/0 | Robust win, equal work only |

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
