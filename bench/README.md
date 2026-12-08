# Benchmark: git-coworktree vs oracle

Part of [git-coworktree](../README.md), the root README. This file holds
the controlled paired campaign protocol and results. All metrics are
lower is better. A bold paired ratio marks a 95 percent CI whose upper
bound is below 1.0.

## Campaign

- Harness: `coworktree-compare/v2`, 10 paired rounds per side, 2 warmups
  discarded.
- Generated: 2026-12-08T12:44:50Z. Pass: true. Maximum median ratio:
  0.956393.
- Host: Apple M2, 8 cores, 24 GB, macOS 27.0.1, APFS. Git 2.56.1,
  Go 1.27.4.
- Load average before: 2.84 2.59 2.52. After: 5.46 3.21 2.75.
- Loaded-host caveat: this run used a loaded host, not a quiesced
  machine. CIs are conditional on this host and run.
- Fixture: 300 tracked files x 128 KiB, 4000 payload files x 32 KiB,
  sparse file 52428800 bytes.
- Correctness: errors 0, `work_ok` true, `status_clean` true on both
  sides for all samples.

Ours: version 0.1.0, commit label v0.1.0, darwin/arm64, 3272034 bytes,
sha256
`5aa72eba71ab6c75e74d50715380700f5dc76011131c58ad82637e38e84efa38`,
`vcs.modified` false. Built with
`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=0.1.0 -X main.commit=v0.1.0"`.

Oracle: v0.1.1, sha256
`bc648759fef5491b17258b293290c2a15e43613d92a1e82bbb3ff71674130102`.

## Results

W/T/L counts paired-round wins, ties, and losses for ours against
oracle. Peak RSS is parity because its CI crosses 1.0.

| Metric (lower is better) | Ours median (IQR) | Oracle median (IQR) | Paired median ratio | 95% CI | W/T/L | Verdict |
| --- | --- | --- | --- | --- | --- | --- |
| Add wall (s) | 0.2115004795 (0.20772909375-0.21828110425) | 0.2565503955 (0.25454388575-0.263634323) | **0.8246681693710319** | 0.8007429031656919-0.8584666261381084 | 9/0/1 | Robust win |
| Peak RSS (bytes) | 10420224 (10256384-10506240) | 10805248 (10694656-10870784) | 0.9563931401280799 | 0.9430920143686101-1.0075528700906344 | 7/0/3 | Parity |
| Cold list (s) | 0.009313604 (0.0089643965-0.009506063) | 0.013744271 (0.01350034375-0.013827302) | **0.6708468397801953** | 0.6126678879050987-0.6954704403748493 | 10/0/0 | Robust win |
| Warm list (s) | 0.0087279165 (0.0085844475-0.00875799975) | 0.013615375 (0.0135529165-0.013673656) | **0.6372052030694113** | 0.6307523764134135-0.6489093998681438 | 10/0/0 | Robust win |
| Disk df delta (bytes) | 1208320 (1176576-1229824) | 1368064 (1360896-1375232) | **0.8773593570608496** | 0.8463855421686747-0.905688622754491 | 10/0/0 | Robust win, equal work only |

Verdicts:

- Add wall: robust win. One paired round is a loss (9/0/1).
- Peak RSS: parity. The CI crosses 1.0 and three paired rounds are
  losses (7/0/3).
- Cold list: robust win, 10/0/0.
- Warm list: robust win, 10/0/0.
- Disk: robust win for the equal-work ours-vs-oracle comparison, 10/0/0.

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
go build -o /path/to/git-coworktree ./cmd/git-coworktree
go run ./bench -compare -runs=10 -warmup=2 -ours=/path/to/git-coworktree -oracle=/path/to/oracle -json=/path/to/compare.json
```
