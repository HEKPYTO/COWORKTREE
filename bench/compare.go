package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

type PairedEffect struct {
	N        int      `json:"n"`
	Median   *float64 `json:"median"`
	CI95Low  *float64 `json:"ci95_low"`
	CI95High *float64 `json:"ci95_high"`
	Wins     int      `json:"wins"`
	Ties     int      `json:"ties"`
	Losses   int      `json:"losses"`
}

type CompareRatios struct {
	AddWall   *PairedEffect `json:"add_wall"`
	PeakRSS   *PairedEffect `json:"peak_rss"`
	ColdStart *PairedEffect `json:"cold_start"`
	WarmStart *PairedEffect `json:"warm_start"`
	Disk      *PairedEffect `json:"disk"`
	Max       *float64      `json:"max_ratio"`
}

type CompareSample struct {
	Round        int     `json:"round"`
	Seconds      float64 `json:"seconds"`
	DFBytes      int64   `json:"df_bytes"`
	PeakRSSBytes int64   `json:"peak_rss_bytes"`
	PeakRSSRaw   int64   `json:"peak_rss_raw"`
	Tracked      int64   `json:"tracked"`
	Payload      int64   `json:"payload"`
	StatusClean  bool    `json:"status_clean"`
	WorkOK       bool    `json:"work_ok"`
}

type ListSample struct {
	Round   int     `json:"round"`
	Seconds float64 `json:"seconds"`
}

type compareFixture struct {
	Tracked      int   `json:"tracked"`
	Payload      int   `json:"payload"`
	TrackedBytes int64 `json:"tracked_bytes"`
	PayloadBytes int64 `json:"payload_bytes"`
	SparseBytes  int64 `json:"sparse_bytes"`
	DeepDepth    int   `json:"deep_depth,omitempty"`
	Adds         int   `json:"adds,omitempty"`
	SizeMatrix   bool  `json:"size_matrix,omitempty"`
}

func compareFixtureFrom(cfg FixtureConfig) compareFixture {
	adds := cfg.Adds
	if adds <= 1 {
		adds = 0
	}
	return compareFixture{
		Tracked:      cfg.Tracked,
		Payload:      cfg.Payload,
		TrackedBytes: cfg.TrackedBytes,
		PayloadBytes: cfg.PayloadBytes,
		SparseBytes:  cfg.SparseBytes,
		DeepDepth:    cfg.DeepDepth,
		SizeMatrix:   cfg.SizeMatrix,
		Adds:         adds,
	}
}

type CompareSide struct {
	Name               string          `json:"name"`
	Binary             string          `json:"binary"`
	BinarySHA256       string          `json:"binary_sha256,omitempty"`
	AddMedianSeconds   *float64        `json:"add_median_seconds"`
	AddSamples         []CompareSample `json:"add_samples"`
	AddMedianDFBytes   *int64          `json:"add_median_df_bytes"`
	Errors             int             `json:"errors"`
	StatusClean        bool            `json:"status_clean"`
	WorkOK             bool            `json:"work_ok"`
	PeakRSSMedianBytes *int64          `json:"peak_rss_median_bytes"`
	PeakRSSUnit        string          `json:"peak_rss_unit,omitempty"`
	ColdSamples        []ListSample    `json:"cold_samples"`
	WarmSamples        []ListSample    `json:"warm_samples"`
	ListOK             bool            `json:"list_ok"`
	Error              string          `json:"error,omitempty"`
}

func (s CompareSide) correctnessOK() bool {
	return s.WorkOK && s.ListOK && s.Errors == 0 && s.Error == ""
}

type CompareReport struct {
	Schema         string            `json:"schema"`
	GeneratedAt    string            `json:"generated_at"`
	Hostname       string            `json:"hostname"`
	OS             string            `json:"os"`
	Cores          int               `json:"cores"`
	LoadBefore     string            `json:"load_before"`
	LoadAfter      string            `json:"load_after"`
	Git            string            `json:"git"`
	Go             string            `json:"go"`
	FreeStartBytes int64             `json:"free_start_bytes"`
	Fixture        compareFixture    `json:"fixture"`
	Runs           int               `json:"runs"`
	Warmup         int               `json:"warmup"`
	OursPath       string            `json:"ours_path"`
	OraclePath     string            `json:"oracle_path"`
	VerifyCommand  string            `json:"verify_command"`
	Method         map[string]string `json:"method"`
	Sides          []CompareSide     `json:"sides"`
	Ratios         CompareRatios     `json:"ratios"`
	LowerIsBetter  bool              `json:"lower_is_better"`
	Target         float64           `json:"target_max_ratio"`
	Pass           bool              `json:"pass"`
	Error          string            `json:"error,omitempty"`
	Failures       []string          `json:"failures,omitempty"`
}

func ratioOf(ours, oracle float64) (float64, bool) {
	if 0 >= oracle || 0 > ours {
		return 0, false
	}
	return ours / oracle, true
}

func ratioPtr(ours, oracle float64) *float64 {
	r, ok := ratioOf(ours, oracle)
	if !ok {
		return nil
	}
	return &r
}

func computeMaxRatio(r CompareRatios) (float64, bool) {
	vals := []*PairedEffect{r.AddWall, r.PeakRSS, r.ColdStart, r.WarmStart, r.Disk}
	m := 0.0
	for i, v := range vals {
		if v == nil || v.Median == nil {
			return 0, false
		}
		if i == 0 || *v.Median > m {
			m = *v.Median
		}
	}
	return m, true
}

const bootstrapResamples = 10000

func percentileOf(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	pos := p * float64(len(sorted)-1)
	lo := int(pos)
	hi := lo + 1
	if hi >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}

func quartiles(vals []float64) (q1, med, q3 float64, ok bool) {
	if len(vals) == 0 {
		return 0, 0, 0, false
	}
	sorted := make([]float64, len(vals))
	copy(sorted, vals)
	sort.Float64s(sorted)
	return percentileOf(sorted, 0.25), percentileOf(sorted, 0.5), percentileOf(sorted, 0.75), true
}

func bootstrapMedianCI(ratios []float64) (lo, hi float64) {
	rng := rand.New(rand.NewPCG(1, 2))
	boot := make([]float64, bootstrapResamples)
	sample := make([]float64, len(ratios))
	for i := range boot {
		for j := range sample {
			sample[j] = ratios[rng.IntN(len(ratios))]
		}
		boot[i] = medianFloats(sample)
	}
	sort.Float64s(boot)
	return percentileOf(boot, 0.025), percentileOf(boot, 0.975)
}

func pairedEffect(ours, oracle []float64) *PairedEffect {
	if len(ours) != len(oracle) {
		return &PairedEffect{}
	}
	n := len(ours)
	ratios := make([]float64, 0, n)
	eff := &PairedEffect{}
	for i := 0; i < n; i++ {
		r, ok := ratioOf(ours[i], oracle[i])
		if !ok {
			continue
		}
		ratios = append(ratios, r)
		switch {
		case r < 1:
			eff.Wins++
		case r == 1:
			eff.Ties++
		default:
			eff.Losses++
		}
	}
	eff.N = len(ratios)
	if len(ratios) == 0 {
		return eff
	}
	med := medianFloats(ratios)
	lo, hi := bootstrapMedianCI(ratios)
	eff.Median, eff.CI95Low, eff.CI95High = &med, &lo, &hi
	return eff
}

func pairedByRound[T any](ours, oracle []T, round func(T) int, value func(T) float64) *PairedEffect {
	oracleByRound := make(map[int]T, len(oracle))
	for _, s := range oracle {
		if _, dup := oracleByRound[round(s)]; !dup {
			oracleByRound[round(s)] = s
		}
	}
	oursByRound := make(map[int]T, len(ours))
	var rounds []int
	for _, s := range ours {
		r := round(s)
		if _, dup := oursByRound[r]; dup {
			continue
		}
		oursByRound[r] = s
		if _, ok := oracleByRound[r]; ok {
			rounds = append(rounds, r)
		}
	}
	sort.Ints(rounds)
	o := make([]float64, len(rounds))
	x := make([]float64, len(rounds))
	for i, r := range rounds {
		o[i] = value(oursByRound[r])
		x[i] = value(oracleByRound[r])
	}
	return pairedEffect(o, x)
}

func comparePass(r CompareRatios, correctnessOK bool) bool {
	m, ok := computeMaxRatio(r)
	return ok && correctnessOK && 1.0 >= m
}

func maxrssToBytes(raw int64, goos string) int64 {
	if goos == "linux" {
		return raw * 1024
	}
	return raw
}

func secondsFloat(d time.Duration) float64 { return d.Seconds() }

func sha256Hex(path string) string {
	sum, err := hashFile(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sum)
}

func timedExec(dir string, env []string, name string, args ...string) (time.Duration, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if env != nil {
		cmd.Env = env
	}
	start := time.Now()
	err := cmd.Run()
	return time.Since(start), err
}

func envWithPath(pathVal string) []string {
	return envWithPathIn(os.Environ(), pathVal)
}

func envWithPathIn(env []string, pathVal string) []string {
	const prefix = "PATH="
	for i, e := range env {
		if len(e) >= len(prefix) && strings.EqualFold(e[:len(prefix)], prefix) {
			env[i] = "PATH=" + pathVal
			return env
		}
	}
	return append(env, "PATH="+pathVal)
}

func medianFloats(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sorted := make([]float64, len(vals))
	copy(sorted, vals)
	sort.Float64s(sorted)
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return sorted[mid]
	}
	return (sorted[mid-1] + sorted[mid]) / 2
}

func stageBinary(srcBin, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	name := "git-coworktree"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	dst := filepath.Join(dir, name)
	b, err := os.ReadFile(srcBin)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(dst, b, 0o755); err != nil {
		return "", err
	}
	return dst, nil
}

func compareMethods(runs, warmup int, cfg FixtureConfig) map[string]string {
	methods := map[string]string{
		"add_wall":    fmt.Sprintf("%d timed add runs per side after %d discarded warmups, paired by round; side order counterbalanced per round (reversed on odd rounds), fresh dest+branch per run, same generated fixture repo (existing collectRuns)", runs, warmup),
		"peak_rss":    rssMethodText(),
		"cold_start":  fmt.Sprintf("first `git coworktree list` in each of %d fresh generated fixture repos per side (one cold sample per repo), PATH staged with that side as git-coworktree; wall includes git spawning coworktree; rounds interleaved with alternating side order", runs),
		"warm_start":  "per-round median of warm list calls 2-10 in that round's fresh repo (paired per round), interleaved with alternating side order per round",
		"statistics":  "per-round paired ratios ours/oracle per metric; report median ratio, deterministic percentile-bootstrap 95% CI (fixed seed, 10000 resamples), wins/ties/losses, and per-side median/IQR; unpaired means never compared. Pass gate uses correctness and median ratios (max_ratio over medians); a claim that ours is faster/lighter requires the CI upper bound ci95_high at or below 1.0",
		"disk":        "free-space delta per timed add run: freeBytes(dest runs dir) before minus after run (statfs via internal/disk on unix, GetDiskFreeSpaceEx on windows), existing harness; same fixture both sides; negative values (volume noise) clamped to 0 for paired ratios only, raw samples recorded",
		"load":        "loadAverage() parses uptime load averages (unix) before first timed run and after last; windows records unknown",
		"correctness": "verifyRun per add: git status --porcelain empty, tracked regular count equals fixture tracked, payload regular count equals ExpectedPayloadRegular, sha256 hashTreeEqual of tracked src and payload node_modules against source fixture",
		"tempdir":     "os.MkdirTemp under TMPDIR (default); set TMPDIR to target APFS volume for APFS runs",
	}
	if 0 < cfg.DeepDepth {
		methods["deep_paths"] = fmt.Sprintf("tracked files placed under %d nested directory levels below src, deterministic dXX path components derived from the file index", cfg.DeepDepth)
	}
	if 1 < cfg.Adds {
		methods["add_wall"] = fmt.Sprintf("%d rounds per side after %d discarded warmups; each round starts %d simultaneous adds after a shared gate and records batch wall to last completion; paired by round, side order counterbalanced", runs, warmup, cfg.Adds)
		methods["peak_rss"] = "sum of child peak RSS across each concurrent add batch; " + rssMethodText()
		methods["disk"] = "free-space delta for the whole concurrent add batch: freeBytes(dest runs dir) before minus after the batch; negative values clamped to 0 for paired ratios only, raw samples recorded"
		methods["correctness"] = "verifyRun on every add in the batch; batch fails if any add has nonzero error, dirty status, wrong tracked or payload count, or sha256 tree mismatch"
	}
	if cfg.SizeMatrix {
		methods["size_matrix"] = "tracked and payload files cycle deterministically over sizes 0, 1, 4096, 131072, and 1048576 bytes; sparse file keeps -sparse-bytes"
	}
	return methods
}

func compareFailures(rep CompareReport) []string {
	var failures []string
	if rep.Error != "" {
		failures = append(failures, rep.Error)
	}
	for _, s := range rep.Sides {
		if s.Errors > 0 {
			failures = append(failures, fmt.Sprintf("%s: %d errors", s.Name, s.Errors))
		}
		if !s.WorkOK {
			failures = append(failures, s.Name+": work check failed")
		}
		if !s.ListOK {
			failures = append(failures, s.Name+": list check failed")
		}
		if s.Error != "" {
			failures = append(failures, s.Error)
		}
	}
	return failures
}

func compareVerifyCommand(runs, warmup int, ours, oracle, jsonPath string, cfg FixtureConfig) string {
	parts := []string{"go", "run", "./bench", "-compare",
		fmt.Sprintf("-runs=%d", runs), fmt.Sprintf("-warmup=%d", warmup),
		"-ours=" + ours, "-oracle=" + oracle, "-json=" + jsonPath}
	if cfg != DefaultFixtureConfig() {
		parts = append(parts,
			fmt.Sprintf("-tracked=%d", cfg.Tracked),
			fmt.Sprintf("-payload=%d", cfg.Payload),
			fmt.Sprintf("-tracked-bytes=%d", cfg.TrackedBytes),
			fmt.Sprintf("-payload-bytes=%d", cfg.PayloadBytes),
			fmt.Sprintf("-sparse-bytes=%d", cfg.SparseBytes))
		if 0 < cfg.DeepDepth {
			parts = append(parts, fmt.Sprintf("-deep-depth=%d", cfg.DeepDepth))
		}
		if 1 < cfg.Adds {
			parts = append(parts, fmt.Sprintf("-adds=%d", cfg.Adds))
		}
		if cfg.SizeMatrix {
			parts = append(parts, "-size-matrix")
		}
	}
	return strings.Join(parts, " ")
}
