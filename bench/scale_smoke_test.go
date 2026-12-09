package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

var (
	smokeOnce sync.Once
	smokePath string
	smokeErr  error
)

func smokeBinary(t *testing.T) string {
	t.Helper()
	smokeOnce.Do(func() {
		base := os.Getenv("GITHUB_WORKSPACE")
		if base == "" {
			base = os.TempDir()
		}
		dir := filepath.Join(base, ".smoke-bin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			smokeErr = err
			return
		}
		smokePath = filepath.Join(dir, fmt.Sprintf("git-coworktree-smoke-%d", os.Getpid()))
		if runtime.GOOS == "windows" {
			smokePath += ".exe"
		}
		build := exec.Command("go", "build", "-o", smokePath, "../cmd/git-coworktree")
		if out, err := build.CombinedOutput(); err != nil {
			smokeErr = fmt.Errorf("build ours: %v: %s", err, out)
		}
	})
	if smokeErr != nil {
		t.Fatal(smokeErr)
	}
	return smokePath
}

func smokeOracle(t *testing.T) string {
	t.Helper()
	path := os.Getenv("COWORKTREE_ORACLE")
	if path != "" && !resolveBinary(path) {
		t.Fatalf("COWORKTREE_ORACLE is not executable: %s", path)
	}
	return path
}

func runScaleSmoke(t *testing.T, scenario string, cfg FixtureConfig, runs, warmup int) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	bin := smokeBinary(t)
	oraclePath := smokeOracle(t)
	tmpRoot := t.TempDir()
	src := filepath.Join(tmpRoot, "repo")
	if err := GenerateFixture(src, cfg); err != nil {
		t.Fatal(err)
	}
	sides := []SideResult{{Name: "ours", Binary: bin, PayloadPlaced: true}}
	if oraclePath != "" {
		sides = append(sides, oracleSide(oraclePath))
	}
	results := collectRuns(src, cfg, sides, bin, oraclePath, warmup, runs, tmpRoot)

	type sideSummary struct {
		Name               string  `json:"name"`
		MedianWallSeconds  float64 `json:"median_wall_seconds"`
		MedianDFBytes      int64   `json:"median_df_bytes"`
		MedianPeakRSSBytes int64   `json:"median_peak_rss_bytes"`
	}
	type summary struct {
		Scenario string                   `json:"scenario"`
		Fixture  compareFixture           `json:"fixture"`
		Runs     int                      `json:"runs"`
		Warmup   int                      `json:"warmup"`
		Oracle   string                   `json:"oracle"`
		Sides    []sideSummary            `json:"sides"`
		Metrics  map[string]*PairedEffect `json:"metrics"`
		Failures []string                 `json:"failures"`
	}
	rep := summary{
		Scenario: scenario,
		Fixture:  compareFixtureFrom(cfg),
		Runs:     runs,
		Warmup:   warmup,
		Oracle:   "not configured",
		Metrics:  make(map[string]*PairedEffect),
		Failures: []string{},
	}
	repFailures := CompareReport{}
	for _, s := range results {
		medianWall := 0.0
		if d, ok := medianDuration(s.Samples); ok {
			medianWall = d.Seconds()
		}
		medianDFBytes := int64(0)
		if v, ok := medianDF(s.Samples); ok {
			medianDFBytes = v
		}
		rssVals := make([]float64, len(s.Samples))
		for i, sm := range s.Samples {
			rssVals[i] = float64(sm.PeakRSSBytes)
			if !sm.WorkOK {
				t.Fatalf("correctness mismatch: %s round %d tracked=%d payload=%d status_clean=%v error=%s", s.Name, sm.Round, sm.Tracked, sm.Payload, sm.StatusClean, sm.Error)
			}
		}
		rep.Sides = append(rep.Sides, sideSummary{
			Name:               s.Name,
			MedianWallSeconds:  medianWall,
			MedianDFBytes:      medianDFBytes,
			MedianPeakRSSBytes: int64(medianFloats(rssVals)),
		})
		cs := compareSideFrom(s.Name, bin, s)
		cs.ListOK = true
		repFailures.Sides = append(repFailures.Sides, cs)
		if s.Errors != 0 || !allStatusClean(s.Samples) {
			t.Fatalf("correctness mismatch: %s errors=%d status_clean=%v error=%s", s.Name, s.Errors, allStatusClean(s.Samples), s.Error)
		}
	}
	rep.Failures = compareFailures(repFailures)
	if len(results) == 2 {
		rep.Oracle = results[1].Binary
		ours, oracle := repFailures.Sides[0], repFailures.Sides[1]
		rep.Metrics["wall"] = pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return s.Seconds })
		rep.Metrics["df"] = pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return clampedDFBytes(s.DFBytes) })
		rep.Metrics["rss"] = pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return float64(s.PeakRSSBytes) })
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(string(data))
}

func TestScaleSmoke(t *testing.T) {
	cfg := FixtureConfig{
		Tracked:      24,
		Payload:      36,
		TrackedBytes: 512,
		PayloadBytes: 512,
		SparseBytes:  1024 * 1024,
		DeepDepth:    6,
		Adds:         4,
	}
	runScaleSmoke(t, "deep-concurrent-smoke", cfg, 3, 1)
}

func TestFileSizeSmoke(t *testing.T) {
	cfg := FixtureConfig{
		Tracked:     15,
		Payload:     20,
		SparseBytes: 1024 * 1024,
		SizeMatrix:  true,
	}
	runScaleSmoke(t, "size-matrix-smoke", cfg, 3, 1)
}

func TestSizeMatrixCLI(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	bin := smokeBinary(t)
	jsonPath := filepath.Join(t.TempDir(), "matrix.json")
	cmd := exec.Command("go", "run", ".", "-compare",
		"-runs=1", "-warmup=0", "-ours="+bin, "-oracle="+bin,
		"-tracked=5", "-payload=5", "-tracked-bytes=0", "-payload-bytes=0",
		"-sparse-bytes=0", "-size-matrix", "-json="+jsonPath)
	out, err := cmd.CombinedOutput()
	if _, statErr := os.Stat(jsonPath); statErr != nil {
		t.Fatalf("-size-matrix produced no JSON: %v: %s", statErr, out)
	}

	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	rep := new(CompareReport)
	if err := json.Unmarshal(data, rep); err != nil {
		t.Fatal(err)
	}
	if !rep.Fixture.SizeMatrix {
		t.Fatalf("matrix flag missing from JSON fixture: %+v", rep.Fixture)
	}
	if len(rep.Sides) != 2 {
		t.Fatalf("sides = %d, want 2", len(rep.Sides))
	}
	for _, side := range rep.Sides {
		if !side.WorkOK || !side.ListOK || side.Errors != 0 || side.Error != "" {
			t.Fatalf("side correctness failed: %+v", side)
		}
		if len(side.AddSamples) != 1 {
			t.Fatalf("add samples = %d, want 1", len(side.AddSamples))
		}
	}
}
