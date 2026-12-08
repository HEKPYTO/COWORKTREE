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
for every side in the results file.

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

## Results file

Write `bench/results-<YYYYMMDD>-<os>.md`. Use one table with these columns:
Side, Binary and version, Median seconds, Range seconds, `df` delta MB,
Errors, Status clean. Add machine, core count, load average before and
after the timed runs, and git and Go versions above the table. Link the
command that regenerates the table.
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
(fixture counts and sizes), `-out` (results path override).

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

## Baseline table (2026-12-08, darwin/arm64)

Native and copy place tracked files only. Ours and the oracle place
tracked files plus the ignored payload, so the ours-versus-oracle rows are
the equal-work comparison. APFS volume, 8-core Apple Silicon,
macOS 27, load average 7.50 8.80 8.24 recorded after the runs; the host
was loaded, not quiesced. Git 2.56.1, Go 1.27.4. Ten alternating runs
per side after two discarded warmups. This table is a loaded-host baseline, not an isolated measurement.

All metrics: lower is better. Bold marks the best value per metric. Native and copy place tracked files only, so they are not the equal-work comparison.

| Side | Binary and version | Median seconds | Range seconds | df delta MB | Errors | Status clean |
| --- | --- | --- | --- | --- | --- | --- |
| native | git 2.56.1 | **0.121** | 0.086-0.155 | 37.7 (37.7-37.8) | 0 | yes |
| copy | cp -c -R | 0.163 | 0.147-0.191 | 37.8 (37.8-37.8) | 0 | yes |
| ours | early | 0.997 | 0.984-1.020 | 1.7 (1.6-1.8) | 0 | yes |
| oracle | v0.1.1 | 0.330 | 0.298-0.353 | **1.2 (1.2-1.2)** | 0 | yes |

Disk comparison vs native tracked-only: ours uses 95.5% less df; the work differs, so this is not an equal-work claim. Time claim vs
native: fail, ours is slower. Equal-work claim vs the oracle: ours median
`df` 1.7 MB vs oracle 1.2 MB (higher), ours median wall 0.997 s vs oracle
0.330 s (slower), errors 0 on both sides, status clean on both sides.
Payload placement was the new per-file clone cost profiled
and reduced; the losses above are recorded as measured.

## Comparison results (final quiesced run pending)

The final quiesced ours-vs-oracle comparison run lands with the release gate
and replaces the loaded-host figures above. This section will hold the
final per-metric ratios (add wall, peak RSS, cold list, warm list,
`df`), the gate verdict (every ratio at most 1.0), and a link to the
comparison JSON output. Until then, treat earlier tables as loaded-host
observations, not final numbers.

Regenerate with a release binary and an oracle path:

```sh
go run ./bench -runs 10 -warmup 2 -ours /path/to/git-coworktree -oracle /path/to/oracle
```

## Profile and smoke (2026-12-08, darwin/arm64)

Profile method: a temporary harness (deleted after use, not shipped)
replicated the seed sequence on the default fixture (300 tracked
files, 4000 payload files) for 5 iterations, timing each phase, plus a
Go CPU profile over the same loop. Load average before the profiled
loop: 1.89 3.11 3.32.

Top five wall costs per iteration:

| Phase | ms per iteration | Share |
| --- | --- | --- |
| payload per-file clone | 567 | 61.9% |
| index refresh (`update-index --really-refresh`) | 234 | 25.5% |
| tracked clone | 40 | 4.3% |
| qualification | 26 | 2.8% |
| worktree add (locked, no-checkout) | 14 | 1.6% |

CPU profile cumulative top: payload `CloneFileMode` 88.7% of samples,
`unix.Clonefile` 72.9%, `finishClone` (chmod plus chtimes) 21.0%,
tracked `cloneQualified` 6.5%. Git subprocess wall time does not
appear as CPU samples; the phase timings above are the wall evidence.

Ablation smokes: 3 alternating runs per side after 1 warmup on the
APFS bench volume, git 2.56.1, Go 1.27.4, oracle sha256
bc648759fef5491b17258b293290c2a15e43613d92a1e82bbb3ff71674130102.
The one-minute load stayed above 2 for every smoke; these are
loaded-host observations.
Raw results were kept outside git.

All metrics: lower is better. Bold marks the best value per metric. Native places tracked files only.

| Configuration | Ours median seconds | Range seconds | df delta MB | Errors | Status clean | Load 1-min before to after |
| --- | --- | --- | --- | --- | --- | --- |
| before (pre-optimization code) | 0.960 | 0.955-0.971 | 1.7 | 0 | yes | 4.23 to 3.88 |
| index stat patch only | 0.784 | 0.781-0.787 | 1.9 | 0 | yes | 2.63 to 2.46 |
| both optimizations (ours) | 0.333 | 0.325-0.436 | **1.2** | 0 | yes | 2.48 to 3.40 |
| oracle (same run as both) | 0.334 | 0.310-0.340 | **1.2** | 0 | yes | same run |
| native (same run as both) | **0.123** | 0.083-0.135 | 37.7 | 0 | yes | same run |

Verdicts: the index stat patch improves wall 18% against the before
smoke on this fixture. The payload directory clone improves wall a
further 58% over index-only (0.784 to 0.333). Combined improvement is
65% against before, with zero errors and clean status in every run.
On the combined smoke median, ours matches the oracle (0.333 s vs
0.334 s, df 1.2 MB vs 1.2 MB); ours reached 0.436 s once, so parity is
a median observation on a loaded host, not an isolated claim. Time
against native still fails: native places tracked files only.

Directory clone qualification: darwin `Clonefile` on a directory
preserves modes, times, xattrs, symlinks, sparse files, and
executable bits (probe-verified on APFS), and breaks hardlink groups.
The payload fast path walks the selected subtree first (exact
selected-set match, no special files, no empty directories, no
cross-entry hardlink groups), clones in one operation, then relinks
in-subtree hardlink twins onto the first cloned twin. Cross-entry
twins and any disqualified subtree keep the per-file path. The Linux
and Windows engines have no directory clone operation and keep the
per-file path.

Post-review correction: the first fast-index verification trusted
`git status`, which trusts the patched stat itself. It now hashes each
qualified destination file in parallel and compares against the index
object id, falling back to `--really-refresh` (and removing mismatched
files so reset restores HEAD) on any mismatch, and stays off after any
clone error. The payload directory clone now also re-walks the staged
tree and requires exact equality with the selected set before hardlink
fixup; any mismatch discards staging and keeps the per-file path. On a
3-run smoke after these fixes (one-minute load 2.10 before, 2.60
after), ours measured 0.439 s median (0.437-0.467, df 1.2 MB, 0
errors, status clean) against oracle 0.328 s and native 0.124 s on the
same runs. Content verification costs wall time against the pre-fix
smoke; the combined result stays 54% under the 0.960 s before
baseline. 
