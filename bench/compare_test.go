package main

import (
	"encoding/json"
	"math"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestRatioOf(t *testing.T) {
	cases := []struct {
		ours, oracle, want float64
		ok                 bool
	}{
		{1, 2, 0.5, true},
		{2, 2, 1, true},
		{3, 2, 1.5, true},
		{0, 2, 0, true},
		{1, 0, 0, false},
		{1, -2, 0, false},
		{-1, 2, 0, false},
	}
	for _, c := range cases {
		got, ok := ratioOf(c.ours, c.oracle)
		if ok != c.ok {
			t.Fatalf("ratioOf(%v,%v) ok=%v want %v", c.ours, c.oracle, ok, c.ok)
		}
		if ok && math.Abs(got-c.want) > 1e-9 {
			t.Fatalf("ratioOf(%v,%v)=%v want %v", c.ours, c.oracle, got, c.want)
		}
	}
}

func TestComputeMaxRatioAndPass(t *testing.T) {
	r := CompareRatios{AddWall: new(0.5), PeakRSS: new(1.0), ColdStart: new(0.9), WarmStart: new(0.8), Disk: new(1.0)}
	m, ok := computeMaxRatio(r)
	if !ok || math.Abs(m-1.0) > 1e-9 {
		t.Fatalf("max=%v ok=%v want 1 true", m, ok)
	}
	if !comparePass(r, true) {
		t.Fatal("all ratios at or below 1 with correctness must pass")
	}
	r.Disk = new(1.000001)
	if comparePass(r, true) {
		t.Fatal("any ratio above 1 must fail")
	}
	r.Disk = new(0.5)
	if comparePass(r, false) {
		t.Fatal("correctness fail must fail")
	}
	r.Disk = nil
	if _, ok := computeMaxRatio(r); ok {
		t.Fatal("missing ratio must not produce max")
	}
	if comparePass(r, true) {
		t.Fatal("missing ratio must fail")
	}
}

func TestMaxrssToBytes(t *testing.T) {
	if got := maxrssToBytes(1024, "darwin"); got != 1024 {
		t.Fatalf("darwin raw is bytes, got %d", got)
	}
	if got := maxrssToBytes(1024, "linux"); got != 1024*1024 {
		t.Fatalf("linux raw is KiB, got %d", got)
	}
	if got := maxrssToBytes(7, "other"); got != 7 {
		t.Fatalf("other raw passthrough, got %d", got)
	}
}

func TestMedianDurationSamples(t *testing.T) {
	samples := []RunSample{{Seconds: 3 * time.Second}, {Seconds: 1 * time.Second}, {Seconds: 2 * time.Second}}
	d, ok := medianDuration(samples)
	if !ok || d != 2*time.Second {
		t.Fatalf("odd median=%v ok=%v", d, ok)
	}
	samples = append(samples, RunSample{Seconds: 4 * time.Second})
	d, ok = medianDuration(samples)
	if !ok || d != 2500*time.Millisecond {
		t.Fatalf("even median=%v ok=%v want 2.5s", d, ok)
	}
}

func TestCompareJSONShape(t *testing.T) {
	rep := CompareReport{
		Schema: "coworktree-compare/v1", LowerIsBetter: true, Target: 1.0,
		Method: compareMethods(10, 2),
		Ratios: CompareRatios{AddWall: new(0.5), Disk: nil},
		Sides: []CompareSide{{
			Name: "ours", AddMedianSeconds: new(1.25),
			PeakRSSBytes: new(int64(4096)), PeakRSSUnit: "bytes", ListSeconds: []float64{0.1, 0.2},
		}},
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"schema", "generated_at", "load_before", "load_after", "method", "sides", "ratios", "lower_is_better", "target_max_ratio", "pass", "verify_command"} {
		if _, present := m[k]; !present {
			t.Fatalf("missing top-level key %s in %s", k, data)
		}
	}
	if m["lower_is_better"] != true {
		t.Fatalf("lower_is_better=%v", m["lower_is_better"])
	}
	ratios := m["ratios"].(map[string]any)
	for _, k := range []string{"add_wall", "peak_rss", "cold_start", "warm_start", "disk", "max_ratio"} {
		if _, present := ratios[k]; !present {
			t.Fatalf("missing ratio key %s", k)
		}
	}
	if ratios["disk"] != nil {
		t.Fatalf("absent disk ratio must be null, got %v", ratios["disk"])
	}
	if ratios["max_ratio"] != nil {
		t.Fatalf("absent max ratio must be null before finish, got %v", ratios["max_ratio"])
	}
	method := m["method"].(map[string]any)
	for _, k := range []string{"add_wall", "peak_rss", "cold_start", "warm_start", "disk", "load", "correctness"} {
		v, present := method[k].(string)
		if !present || v == "" {
			t.Fatalf("missing or empty method %s", k)
		}
	}
	sides := m["sides"].([]any)
	side := sides[0].(map[string]any)
	for _, k := range []string{"name", "add_median_seconds", "add_samples", "add_median_df_bytes", "peak_rss_bytes", "peak_rss_raw", "peak_rss_unit", "list_seconds", "cold_start_seconds", "warm_start_seconds"} {
		if _, present := side[k]; !present {
			t.Fatalf("missing side key %s", k)
		}
	}
}

func TestRunMeasuredHelper(t *testing.T) {
	m := runMeasured(".", os.Args[0], "-test.run=^TestNonexistentCompareXYZ$")
	if m.Err != nil {
		t.Fatalf("runMeasured test binary: %v", m.Err)
	}
	if m.PeakRSSUnit == "" {
		t.Fatal("peak rss unit must be recorded")
	}
	if runtime.GOOS != "windows" && m.PeakRSSBytes == 0 {
		t.Fatal("unix peak rss bytes must be positive for test binary")
	}
}

func TestRunMeasuredMissingCommand(t *testing.T) {
	m := runMeasured(".", "coworktree-definitely-missing-cmd-xyz")
	if m.Err == nil {
		t.Fatal("missing command must error")
	}
}

func TestTimedExecAndEnvHelpers(t *testing.T) {
	d, err := timedExec(".", nil, os.Args[0], "-test.run=^TestNonexistentCompareXYZ$")
	if err != nil {
		t.Fatalf("timedExec: %v", err)
	}
	if 0 > d {
		t.Fatalf("duration negative: %v", d)
	}
	env := envWithPath("/staged")
	found := false
	for _, e := range env {
		if e == "PATH=/staged" {
			found = true
		}
	}
	if !found {
		t.Fatal("envWithPath must replace PATH")
	}
}

func TestCompareVerifyCommand(t *testing.T) {
	got := compareVerifyCommand(10, 2, "/tmp/git-coworktree-compare", "/tmp/coworktree-oracle/git-coworktree", "/tmp/compare.json", DefaultFixtureConfig())
	want := "go run ./bench -compare -runs=10 -warmup=2 -ours=/tmp/git-coworktree-compare -oracle=/tmp/coworktree-oracle/git-coworktree -json=/tmp/compare.json"
	if got != want {
		t.Fatalf("verify command:\n got %q\nwant %q", got, want)
	}
}

func TestClampedDF(t *testing.T) {
	neg := int64(-5)
	if got := clampedDF(&neg); got == nil || *got != 0 {
		t.Fatalf("negative df must clamp to 0, got %v", got)
	}
	pos := int64(7)
	if got := clampedDF(&pos); got == nil || *got != 7 {
		t.Fatalf("positive df unchanged, got %v", got)
	}
	if clampedDF(nil) != nil {
		t.Fatal("nil stays nil")
	}
}

func TestRoundOrderAlternates(t *testing.T) {
	in := []string{"ours", "oracle"}
	if got := roundOrder(in, 0); got[0] != "ours" || got[1] != "oracle" {
		t.Fatalf("round0=%v", got)
	}
	if got := roundOrder(in, 1); got[0] != "oracle" || got[1] != "ours" {
		t.Fatalf("round1 must reverse, got %v", got)
	}
	if got := roundOrder(in, 2); got[0] != "ours" {
		t.Fatalf("round2=%v", got)
	}
	if in[0] != "ours" {
		t.Fatal("roundOrder must not mutate input")
	}
	if got := roundOrder([]int{0, 1}, 3); got[0] != 1 || got[1] != 0 {
		t.Fatalf("int round3=%v", got)
	}
}

func TestEnvWithPathInCaseInsensitive(t *testing.T) {
	env := envWithPathIn([]string{"Path=/orig", "PA=x", "FOO=1"}, "/staged")
	if len(env) != 3 {
		t.Fatalf("must replace not append, len=%d env=%v", len(env), env)
	}
	found := false
	for _, e := range env {
		if e == "PATH=/staged" {
			found = true
		}
		if e == "Path=/orig" {
			t.Fatalf("original Path survived: %v", env)
		}
	}
	if !found {
		t.Fatalf("PATH=/staged missing in %v", env)
	}
	env2 := envWithPathIn([]string{"FOO=1"}, "/staged")
	if len(env2) != 2 || env2[1] != "PATH=/staged" {
		t.Fatalf("append when absent: %v", env2)
	}
}

func TestMedianFloats(t *testing.T) {
	in := []float64{0.3, 0.1, 0.2}
	if got := medianFloats(in); got != 0.2 {
		t.Fatalf("odd median=%v want 0.2", got)
	}
	if in[0] != 0.3 {
		t.Fatal("medianFloats must not mutate input")
	}
	if got := medianFloats([]float64{4, 1, 3, 2}); got != 2.5 {
		t.Fatalf("even median=%v want 2.5", got)
	}
}

func TestFinishCompareTempJSON(t *testing.T) {
	mkRep := func(disk float64) *CompareReport {
		side := func(name string) CompareSide {
			return CompareSide{Name: name, WorkOK: true, PeakRSSWorkOK: true, ListOK: true}
		}
		return &CompareReport{
			Sides:  []CompareSide{side("ours"), side("oracle")},
			Ratios: CompareRatios{AddWall: new(0.5), PeakRSS: new(0.5), ColdStart: new(0.5), WarmStart: new(0.5), Disk: new(disk)},
		}
	}
	p1 := t.TempDir() + "/pass.json"
	if code := finishCompare(mkRep(0.5), p1); code != 0 {
		t.Fatalf("pass case code=%d want 0", code)
	}
	data, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m["pass"] != true {
		t.Fatalf("pass case json pass=%v", m["pass"])
	}
	ratios := m["ratios"].(map[string]any)
	if ratios["max_ratio"] != 0.5 {
		t.Fatalf("max_ratio=%v want 0.5", ratios["max_ratio"])
	}
	p2 := t.TempDir() + "/fail.json"
	if code := finishCompare(mkRep(1.5), p2); code != 1 {
		t.Fatalf("fail case code=%d want 1", code)
	}
}
