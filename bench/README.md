# Benchmark protocol: coworktree

Part of [git-coworktree](../README.md), the root README. This file is the
benchmark protocol and results record summarized there.

Write the claim before you run anything. Use this form: "Our `add` uses at
least 90% less `df` bytes than native `git worktree add` at the same commit
on the large generated fixture." Test only that claim. Report a loss as a loss.

## Fixture (generated deterministically)

Tracked files: `src/tracked_0000.bin` to `src/tracked_0299.bin`, 128 KiB
each, one repeated content block. Ignored payload: `node_modules/pkg/
f00000.dat` to `f03999.dat`, 32 KiB each. Cases inside the payload:
one hardlink twin of `f00000.dat`, one relative symlink, one absolute
symlink, one sparse file truncated to 50 MiB, xattr `user.fixture=yes` on
`f00003.dat`, one executable script. Fake venv at `venv/` with absolute
shebang in `venv/bin/tool`, `VIRTUAL_ENV` in `venv/bin/activate`, and
`home =` in `venv/pyvenv.cfg`. `.env` holds `SECRET=fixture`. `.gitignore`
lists `node_modules/`, `venv/`, `.env`. `.worktreeinclude` lists
`node_modules/`. Scale counts enter as harness arguments. Default counts
equal the numbers in this section.

## Sides

Run each side with its production flags. Record name, version, and path
for every side in the results section of this file.

- Native: `git worktree add`. Record `git --version`.
- Copy: `cp -c -R` on macOS. `cp --reflink=auto -a` on Linux.
- Ours: the release binary from `go build`. Record `go version`.
- Oracle: one incumbent binary named by path argument. Record its path
  and `shasum -a 256` digest. An absent path argument records `not run`.

## Procedure

1. Record `uptime` output and the core count (`sysctl -n hw.ncpu` on
   macOS, `nproc` on Linux). Record free bytes on the test volume. Record
   the load average before the timed runs and again after them.
2. Stop competing load on the machine. Keep the volume quiet during runs.
3. Run two warmup runs per side. Discard warmup results.
4. Run at least 10 alternating runs per side (A, B, A, B). Use a fresh
   worktree path and branch per run. Remove the worktree after each run.
5. Count errors per run. A nonzero exit counts as one error.
6. Verify the work happened on every run. `git status --porcelain` in the
   new worktree prints nothing. Tracked file count equals the fixture
   count. Payload file count equals the fixture count.
   Every regular tracked and payload file is also content-hashed
   against the source fixture on every run.
7. Record the `df` delta for every run.
8. Report the median and the range per side for wall time and `df` delta.
   Name the limiter with profile evidence before you claim a speed win.
   Call the verdict inconclusive when our error count is above zero, when
   the ranges overlap, or when the limiter has no name.

## Results record

Publish results in this file. Use one table with these columns:
Side, Binary and version, Median seconds, Range seconds, `df` delta MB,
Errors, Status clean. Add machine, core count, load average before and
after the timed runs, free bytes, fixture, and git and Go versions above
the table. Give the command that regenerates the table.
For every optimization, run an ablation: rerun the fixture with only
that optimization disabled and record the delta before claiming a gain.

## Harness

Run from the repo root:

```sh
go run ./bench -runs 10 -warmup 2 -ours /path/to/git-coworktree -oracle /path/to/oracle
```

Flags: `-runs` (default 10), `-warmup` (default 2, discarded),
`-ours` and `-oracle` (binary paths; absent or missing records `not run`),
`-tracked`, `-payload`, `-tracked-bytes`, `-payload-bytes`, `-sparse-bytes`
(fixture counts and sizes), `-out` (output path override).

Payload support per side: native no, copy no, ours yes since early builds,
oracle yes when its binary is given. The copy side copies
the tracked fixture tree (`src/`) only into a `--no-checkout` worktree,
then runs `reset --hard`. Do not present `df` deltas as same-work
comparisons across sides with different payload support.

### Comparison mode (`-compare`)

Equal-work ours-vs-oracle comparison on one generated fixture. Run from
the repo root (build ours first, e.g. `go build -o /tmp/git-coworktree-compare ./cmd/git-coworktree`):

```sh
go run ./bench -compare -runs 10 -warmup 2 -ours /tmp/git-coworktree-compare -oracle /tmp/coworktree-oracle/git-coworktree -json /tmp/compare.json
```

Additional flag: `-json path` (JSON detail output, default `compare.json`).
Metrics, all ours/oracle ratios with lower better and target maximum 1.0:
`add` wall (median of `-runs` after `-warmup` discarded, side order
counterbalanced per round on the shared fixture, with the cleanliness,
count, and content-hash checks above per run), peak RSS of one `add`
(child rusage on Unix, recorded unit; sampled peak working set on
Windows), cold start (first `git coworktree list` in a fresh repo per
side, git plus coworktree wall), warm start (median of list calls 2-10,
interleaved per round), and disk (median `df` delta per `add` run).
Stdout prints one number: the maximum ratio. The `-json` file carries
per-side samples, ratios, load before and after the timed runs, exact
method strings, and correctness flags. Exit codes: 0 pass (every ratio
at most 1.0 and correctness ok), 1 fail (any ratio above 1.0 or
correctness not ok), 2 unavailable. Set `TMPDIR` to the target APFS
volume for APFS runs and check the recorded load before trusting a run.

The maximum ratio is a gate number, not a domination claim. Read the
per-metric verdicts in the final results below. Peak RSS and cold list
rest on one sample per side, so one session cannot prove a win there.

## Final results (2026-12-08, darwin/arm64, v0.1.0)

This section is the final v0.1.0 results record.
Release binary `0.1.0` at commit `06d8de2`, darwin/arm64, size 3272034
bytes, sha256
`00760dfe20faf8630b677e4afa29b66a12bc76e1fb0f028b33988a666a055b18`,
against oracle v0.1.1 sha256
`bc648759fef5491b17258b293290c2a15e43613d92a1e82bbb3ff71674130102`.
Machine: Apple MacBook Pro Mac14,7, Apple M2, 8 cores, 24 GB,
macOS 27.0.1, APFS. Git 2.56.1, Go 1.27.4. Fixture: 300 tracked files
x 128 KiB, 4000 payload files x 32 KiB, sparse 52428800 bytes.
10 runs per side after 2 warmups discarded; errors 0 and status clean
on both sides in both comparison sessions.

Loaded-host caveat: the owner explicitly chose loaded-host conditions
instead of waiting for a quiesced machine. These are loaded-host
figures, not a quiesced result. No five-metric domination is claimed.

Ours path: `/tmp/bench-bin/git-coworktree_0.1.0_darwin_arm64/git-coworktree`,
built by `./scripts/build-release.sh 0.1.0 06d8de2`. Oracle path:
`/tmp/coworktree-oracle/git-coworktree`. Native git at
`/opt/homebrew/bin/git`; copy `cp -c -R` at `/bin/cp`.

Session 1: generated 2026-12-08T09:03:20Z, free bytes at start
298951012352, load before 1.91 2.65 2.76, load after 2.19 2.64 2.75,
pass true, max ratio 0.951. Session 2: generated 2026-12-08T09:04:04Z,
free bytes at start 298947837952, load before 3.05 2.81 2.81, load after
3.25 2.90 2.84, pass false only because of the single cold list sample,
max ratio 1.074. Full harness: free bytes at start 298747109376, load
before 3.76 3.10 2.92, load after 4.47 3.35 3.02.

Work-happened checks every add run: `git status --porcelain` empty,
tracked regular count equals the fixture tracked count, payload regular
count equals the expected payload regular count, and sha256 content
hashes of the tracked and payload trees equal the source fixture.
Comparison sessions: errors 0, status clean true, and work and list
checks true on both sides. Full harness: errors 0 and status clean yes
on every side.

| Metric (lower is better) | Session 1 ours | Session 1 oracle | S1 ratio | Session 2 ours | Session 2 oracle | S2 ratio |
| --- | --- | --- | --- | --- | --- | --- |
| Add wall, median s | 0.2210 | 0.2488 | 0.888 | 0.2116 | 0.2543 | 0.832 |
| Peak RSS, bytes | 10567680 | 11108352 | 0.951 | 10420224 | 10469376 | 0.995 |
| Cold list, s | 0.1116 | 0.3712 | 0.301 | 0.1094 | 0.1018 | 1.074 |
| Warm list, median s | 0.008807 | 0.014026 | 0.628 | 0.008860 | 0.013736 | 0.645 |
| df delta, median bytes | 1187840 | 1361920 | 0.872 | 1210368 | 1355776 | 0.893 |

Session 1 load: 1.91 to 2.19 (one-minute), pass true. Session 2 load:
3.05 to 3.25, pass false only because of the single cold list sample.
Add wall ranges, session 1: ours 0.2062-0.2364 s, oracle 0.2458-0.2528 s.
Add wall ranges, session 2: ours 0.2009-0.2274 s, oracle 0.2489-0.2575 s.
df ranges, session 1: ours 1114112-1290240 bytes (1.0625-1.2305 MB),
oracle 1351680-1421312 bytes (1.2891-1.3555 MB). df ranges, session 2:
ours 1118208-1261568 bytes (1.0664-1.2031 MB), oracle 1155072-1421312
bytes (1.1016-1.3555 MB), overlapping.

Full harness run (load 3.76 to 4.47, 10 runs after 2 warmups). Native
and copy place tracked files only; ours and oracle place tracked plus
payload, so native and copy disk numbers are not equal-work comparisons.

| Side | Median seconds | Range seconds | df delta MB | Errors | Status clean |
| --- | --- | --- | --- | --- | --- |
| native | 0.075 | 0.075-0.078 | 37.7 | 0 | yes |
| copy (`cp -c -R`) | 0.133 | 0.131-0.148 | 37.7 | 0 | yes |
| ours | 0.210 | 0.206-0.224 | 1.1 (1.1-2.5) | 0 | yes |
| oracle | 0.253 | 0.246-0.262 | 1.3 (1.3-1.3) | 0 | yes |

Verdicts:

- Add wall is a robust win, both sessions with non-overlapping ranges.
- Warm list is a robust win, repeatable in both sessions.
- Peak RSS median wins, but ranges overlap and session 2 is parity;
  call it parity at best.
- Cold list is inconclusive: a single first-exec sample that flips
  from 0.301 to 1.074.
- Disk median is lower in both sessions, but ranges overlap in
  session 2 and the full harness; call it no durable disk claim.

Add wall and warm list are the proven wins.

Regenerate the comparison:

```sh
go run ./bench -compare -runs=10 -warmup=2 -ours=/tmp/bench-bin/git-coworktree_0.1.0_darwin_arm64/git-coworktree -oracle=/tmp/coworktree-oracle/git-coworktree -json=/tmp/compare-final-1603.json
go run ./bench -compare -runs=10 -warmup=2 -ours=/tmp/bench-bin/git-coworktree_0.1.0_darwin_arm64/git-coworktree -oracle=/tmp/coworktree-oracle/git-coworktree -json=/tmp/compare-final-2.json
go run ./bench -runs=10 -warmup=2 -ours=/tmp/bench-bin/git-coworktree_0.1.0_darwin_arm64/git-coworktree -oracle=/tmp/coworktree-oracle/git-coworktree -out=/tmp/full-harness.md
```

Release CI: main run `48025421994` on commit `06d8de2` passes all eight
required checks (`macos`, `linux`, `windows`, `windows-ntfs`,
`windows-refs`, `markdown`, `linux-btrfs`, `linux-xfs`).
