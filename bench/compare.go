package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// -compare: equal-work ours-vs-oracle on one fixture. Ratios ours/oracle,
// lower is better, target max 1.0. Stdout: one number (max ratio).
// Detail: -json path. Exit 0 pass, 1 fail (ratio>1/correctness), 2 unavailable.

type compareRatios struct {
	AddWall   *float64 `json:"add_wall"`
	PeakRSS   *float64 `json:"peak_rss"`
	ColdStart *float64 `json:"cold_start"`
	WarmStart *float64 `json:"warm_start"`
	Disk      *float64 `json:"disk"`
	Max       *float64 `json:"max_ratio"`
}

type compareSample struct {
	Seconds     float64 `json:"seconds"`
	DFBytes     int64   `json:"df_bytes"`
	Tracked     int64   `json:"tracked"`
	Payload     int64   `json:"payload"`
	StatusClean bool    `json:"status_clean"`
	WorkOK      bool    `json:"work_ok"`
}

type compareFixture struct {
	Tracked      int   `json:"tracked"`
	Payload      int   `json:"payload"`
	TrackedBytes int64 `json:"tracked_bytes"`
	PayloadBytes int64 `json:"payload_bytes"`
	SparseBytes  int64 `json:"sparse_bytes"`
}

type compareSide struct {
	Name              string       `json:"name"`
	Binary            string       `json:"binary"`
	BinarySHA256      string       `json:"binary_sha256,omitempty"`
	AddMedianSeconds  *float64     `json:"add_median_seconds"`
	AddSamples        []compareSample `json:"add_samples"`
	AddMedianDFBytes  *int64       `json:"add_median_df_bytes"`
	Errors            int          `json:"errors"`
	StatusClean       bool         `json:"status_clean"`
	WorkOK            bool         `json:"work_ok"`
	PeakRSSBytes      *int64       `json:"peak_rss_bytes"`
	PeakRSSRaw        *int64       `json:"peak_rss_raw"`
	PeakRSSUnit       string       `json:"peak_rss_unit,omitempty"`
	PeakRSSRunSeconds *float64     `json:"peak_rss_run_seconds"`
	PeakRSSWorkOK     bool         `json:"peak_rss_work_ok"`
	ListSeconds       []float64    `json:"list_seconds"`
	ListOK            bool         `json:"list_ok"`
	ColdStartSeconds  *float64     `json:"cold_start_seconds"`
	WarmStartSeconds  *float64     `json:"warm_start_seconds"`
	Error             string       `json:"error,omitempty"`
}

func (s compareSide) correctnessOK() bool {
	return s.WorkOK && s.PeakRSSWorkOK && s.ListOK && s.Errors == 0 && s.Error == ""
}

type compareReport struct {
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
	Fixture        compareFixture       `json:"fixture"`
	Runs           int               `json:"runs"`
	Warmup         int               `json:"warmup"`
	OursPath       string            `json:"ours_path"`
	OraclePath     string            `json:"oracle_path"`
	VerifyCommand  string            `json:"verify_command"`
	Method         map[string]string `json:"method"`
	Sides          []compareSide        `json:"sides"`
	Ratios         compareRatios        `json:"ratios"`
	LowerIsBetter  bool              `json:"lower_is_better"`
	Target         float64           `json:"target_max_ratio"`
	Pass           bool              `json:"pass"`
	Error          string            `json:"error,omitempty"`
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

func computeMaxRatio(r compareRatios) (float64, bool) {
	vals := []*float64{r.AddWall, r.PeakRSS, r.ColdStart, r.WarmStart, r.Disk}
	m := 0.0
	for i, v := range vals {
		if v == nil {
			return 0, false
		}
		if i == 0 || *v > m {
			m = *v
		}
	}
	return m, true
}

func comparePass(r compareRatios, correctnessOK bool) bool {
	m, ok := computeMaxRatio(r)
	return ok && correctnessOK && 1.0 >= m
}

// maxrssToBytes converts ru_maxrss raw units to bytes.
// Verified on darwin: raw is bytes. Linux: raw is KiB.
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

// envWithPathIn replaces the first PATH entry case-insensitively
// (Windows commonly stores "Path="), or appends PATH when absent.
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

func compareMethods(runs, warmup int) map[string]string {
	return map[string]string{
		"add_wall":    fmt.Sprintf("median of %d timed add runs per side after %d discarded warmups, side order counterbalanced per round (reversed on odd rounds), fresh dest+branch per run, same generated fixture repo (existing collectRuns)", runs, warmup),
		"peak_rss":    rssMethodText(),
		"cold_start":  "first `git coworktree list` per side in a fresh generated fixture repo, PATH staged with that side as git-coworktree; wall includes git spawning coworktree; list_seconds[0]; calls interleaved per round with alternating side order",
		"warm_start":  "median of warm list samples list_seconds[1:10] (calls 2-10) in same fresh repo, interleaved with alternating side order per round",
		"disk":        "median df delta per timed add run: freeBytes(dest runs dir) before minus after run, existing harness; same fixture both sides; negative median (volume noise) clamped to 0 for ratio only, raw samples recorded",
		"load":        "loadAverage() parses uptime load averages (unix) before first timed run and after last; windows records unknown",
		"correctness": "verifyRun per add: git status --porcelain empty, tracked regular count equals fixture tracked, payload regular count equals ExpectedPayloadRegular, sha256 hashTreeEqual of tracked src and payload node_modules against source fixture",
		"tempdir":     "os.MkdirTemp under TMPDIR (default); set TMPDIR to target APFS volume for APFS runs",
	}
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
	}
	return strings.Join(parts, " ")
}
