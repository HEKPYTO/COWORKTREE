package main

import (
	"encoding/json"
	"math"
	"os"
	"runtime"
	"strings"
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

func eff(m float64) *PairedEffect { return new(PairedEffect{N: 10, Median: new(m)}) }

func TestComputeMaxRatioAndPass(t *testing.T) {
	r := CompareRatios{AddWall: eff(0.5), PeakRSS: eff(1.0), ColdStart: eff(0.9), WarmStart: eff(0.8), Disk: eff(1.0)}
	m, ok := computeMaxRatio(r)
	if !ok || math.Abs(m-1.0) > 1e-9 {
		t.Fatalf("max=%v ok=%v want 1 true", m, ok)
	}
	if !comparePass(r, true) {
		t.Fatal("all ratios at or below 1 with correctness must pass")
	}
	r.Disk = eff(1.000001)
	if comparePass(r, true) {
		t.Fatal("any ratio above 1 must fail")
	}
	r.Disk = eff(0.5)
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
	r.Disk = new(PairedEffect{N: 0})
	if _, ok := computeMaxRatio(r); ok {
		t.Fatal("effect without median must not produce max")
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
		Schema: "coworktree-compare/v2", LowerIsBetter: true, Target: 1.0,
		Method: compareMethods(10, 2, DefaultFixtureConfig()),
		Ratios: CompareRatios{AddWall: pairedEffect([]float64{1, 2}, []float64{2, 2}), Disk: nil},
		Sides: []CompareSide{{
			Name: "ours", AddMedianSeconds: new(1.25),
			PeakRSSMedianBytes: new(int64(4096)), PeakRSSUnit: "bytes",
			ColdSamples: []ListSample{{Round: 0, Seconds: 0.1}, {Round: 1, Seconds: 0.2}}, WarmSamples: []ListSample{{Round: 0, Seconds: 0.05}, {Round: 1, Seconds: 0.06}},
			AddSamples: []CompareSample{{Round: 0, Seconds: 1, DFBytes: 10, PeakRSSBytes: 4096, PeakRSSRaw: 4096}},
		}},
	}
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	mp := new(map[string]any)
	if err := json.Unmarshal(data, mp); err != nil {
		t.Fatal(err)
	}
	m := *mp
	if m["schema"] != "coworktree-compare/v2" {
		t.Fatalf("schema=%v want v2", m["schema"])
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
		t.Fatalf("absent disk effect must be null, got %v", ratios["disk"])
	}
	if ratios["max_ratio"] != nil {
		t.Fatalf("absent max ratio must be null before finish, got %v", ratios["max_ratio"])
	}
	addWall := ratios["add_wall"].(map[string]any)
	for _, k := range []string{"n", "median", "ci95_low", "ci95_high", "wins", "ties", "losses"} {
		if _, present := addWall[k]; !present {
			t.Fatalf("missing paired effect key %s in %v", k, addWall)
		}
	}
	if addWall["n"] != float64(2) || addWall["median"] != 0.75 {
		t.Fatalf("add_wall effect=%v want n=2 median=0.75", addWall)
	}
	method := m["method"].(map[string]any)
	for _, k := range []string{"add_wall", "peak_rss", "cold_start", "warm_start", "statistics", "disk", "load", "correctness"} {
		v, present := method[k].(string)
		if !present || v == "" {
			t.Fatalf("missing or empty method %s", k)
		}
	}
	sides := m["sides"].([]any)
	side := sides[0].(map[string]any)
	for _, k := range []string{"name", "add_median_seconds", "add_samples", "add_median_df_bytes", "peak_rss_median_bytes", "peak_rss_unit", "cold_samples", "warm_samples", "list_ok"} {
		if _, present := side[k]; !present {
			t.Fatalf("missing side key %s", k)
		}
	}
	for _, k := range []string{"peak_rss_bytes", "peak_rss_raw", "peak_rss_run_seconds", "peak_rss_work_ok", "list_seconds", "cold_start_seconds", "warm_start_seconds"} {
		if _, present := side[k]; present {
			t.Fatalf("obsolete one-sample side key %s must be absent", k)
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

func TestDefaultOutputUnchanged(t *testing.T) {
	fixtureJSON, err := json.Marshal(compareFixtureFrom(DefaultFixtureConfig()))
	if err != nil {
		t.Fatal(err)
	}
	wantFixture := `{"tracked":300,"payload":4000,"tracked_bytes":131072,"payload_bytes":32768,"sparse_bytes":52428800}`
	if string(fixtureJSON) != wantFixture {
		t.Fatalf("default fixture json = %s, want %s", fixtureJSON, wantFixture)
	}
	wantRegen := "go run ./bench -runs=10 -warmup=2 -ours=/tmp/ours -oracle=/tmp/oracle -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800"
	if got := regenCommand(10, 2, "/tmp/ours", "/tmp/oracle", DefaultFixtureConfig(), ""); got != wantRegen {
		t.Fatalf("default regen = %q, want %q", got, wantRegen)
	}
}

func TestCompareVerifyCommandSizeMatrix(t *testing.T) {
	cfg := DefaultFixtureConfig()
	cfg.SizeMatrix = true
	got := compareVerifyCommand(3, 1, "/tmp/ours", "/tmp/oracle", "/tmp/matrix.json", cfg)
	want := "go run ./bench -compare -runs=3 -warmup=1 -ours=/tmp/ours -oracle=/tmp/oracle -json=/tmp/matrix.json -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -size-matrix"
	if got != want {
		t.Fatalf("verify command:\n got %q\nwant %q", got, want)
	}
}
func TestCompareVerifyCommandScale(t *testing.T) {
	cfg := DefaultFixtureConfig()
	cfg.DeepDepth = 6
	cfg.Adds = 8
	got := compareVerifyCommand(3, 1, "/tmp/ours", "/tmp/oracle", "/tmp/scale.json", cfg)
	want := "go run ./bench -compare -runs=3 -warmup=1 -ours=/tmp/ours -oracle=/tmp/oracle -json=/tmp/scale.json -tracked=300 -payload=4000 -tracked-bytes=131072 -payload-bytes=32768 -sparse-bytes=52428800 -deep-depth=6 -adds=8"
	if got != want {
		t.Fatalf("verify command:\n got %q\nwant %q", got, want)
	}
}

func TestCompareFailures(t *testing.T) {
	rep := CompareReport{
		Error: "setup failed",
		Sides: []CompareSide{
			{Name: "ours", Errors: 2, WorkOK: false, ListOK: false, Error: "ours add failed"},
			{Name: "oracle", Errors: 0, WorkOK: true, ListOK: true},
		},
	}
	got := compareFailures(rep)
	want := []string{"setup failed", "ours: 2 errors", "ours: work check failed", "ours: list check failed", "ours add failed"}
	if len(got) != len(want) {
		t.Fatalf("failures = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("failures = %q, want %q", got, want)
		}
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
			return CompareSide{Name: name, WorkOK: true, ListOK: true}
		}
		return new(CompareReport{
			Sides:  []CompareSide{side("ours"), side("oracle")},
			Ratios: CompareRatios{AddWall: eff(0.5), PeakRSS: eff(0.5), ColdStart: eff(0.5), WarmStart: eff(0.5), Disk: eff(disk)},
		})
	}
	p1 := t.TempDir() + "/pass.json"
	if code := finishCompare(mkRep(0.5), p1); code != 0 {
		t.Fatalf("pass case code=%d want 0", code)
	}
	data, err := os.ReadFile(p1)
	if err != nil {
		t.Fatal(err)
	}
	mp := new(map[string]any)
	if err := json.Unmarshal(data, mp); err != nil {
		t.Fatal(err)
	}
	m := *mp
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

func TestPairedEffect(t *testing.T) {
	e := pairedEffect([]float64{1, 2, 3, 4}, []float64{2, 2, 2, 2})
	if e.N != 4 || e.Wins != 1 || e.Ties != 1 || e.Losses != 2 {
		t.Fatalf("effect=%+v want N=4 W/T/L=1/1/2", e)
	}
	if e.Median == nil || math.Abs(*e.Median-1.25) > 1e-9 {
		t.Fatalf("median=%v want 1.25", e.Median)
	}
	if e.CI95Low == nil || e.CI95High == nil || *e.CI95Low > *e.CI95High {
		t.Fatalf("CI=%v-%v", e.CI95Low, e.CI95High)
	}
	if 0.5 > *e.CI95Low || *e.CI95High > 2 {
		t.Fatalf("CI %v-%v outside ratio range", *e.CI95Low, *e.CI95High)
	}
	again := pairedEffect([]float64{1, 2, 3, 4}, []float64{2, 2, 2, 2})
	if *again.CI95Low != *e.CI95Low || *again.CI95High != *e.CI95High {
		t.Fatalf("bootstrap not deterministic: %v-%v vs %v-%v", *e.CI95Low, *e.CI95High, *again.CI95Low, *again.CI95High)
	}
	constant := pairedEffect([]float64{1, 1, 1}, []float64{2, 2, 2})
	if constant.Median == nil || *constant.Median != 0.5 || *constant.CI95Low != 0.5 || *constant.CI95High != 0.5 {
		t.Fatalf("constant effect=%+v want median/CI 0.5", constant)
	}
	excluded := pairedEffect([]float64{1, 1}, []float64{0, 2})
	if excluded.N != 1 || excluded.Wins != 1 {
		t.Fatalf("excluded=%+v want N=1 wins=1 (zero oracle pair dropped)", excluded)
	}
	empty := pairedEffect(nil, nil)
	if empty.N != 0 || empty.Median != nil || empty.CI95Low != nil {
		t.Fatalf("empty=%+v want N=0 nil median/CI", empty)
	}
}

func TestPairedByRoundOffsetSamples(t *testing.T) {
	ours := CompareSide{Name: "ours", ListOK: true,
		AddSamples: []CompareSample{
			{Round: 0, Seconds: 1, PeakRSSBytes: 100, DFBytes: 100},
			{Round: 1, Seconds: 2, PeakRSSBytes: 200, DFBytes: 200},
			{Round: 2, Seconds: 4, PeakRSSBytes: 400, DFBytes: 400},
		},
		ColdSamples: []ListSample{{Round: 0, Seconds: 1}, {Round: 1, Seconds: 2}},
		WarmSamples: []ListSample{{Round: 0, Seconds: 1}, {Round: 1, Seconds: 2}},
	}
	oracle := CompareSide{Name: "oracle", ListOK: true,
		AddSamples: []CompareSample{
			{Round: 1, Seconds: 2, PeakRSSBytes: 100, DFBytes: 200},
			{Round: 2, Seconds: 2, PeakRSSBytes: 200, DFBytes: 400},
			{Round: 3, Seconds: 100, PeakRSSBytes: 9999, DFBytes: 9999},
		},
		ColdSamples: []ListSample{{Round: 1, Seconds: 2}, {Round: 2, Seconds: 100}},
		WarmSamples: []ListSample{{Round: 1, Seconds: 2}, {Round: 2, Seconds: 100}},
	}
	wall := pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return s.Seconds })
	if wall.N != 2 || wall.Wins != 0 || wall.Ties != 1 || wall.Losses != 1 || wall.Median == nil || *wall.Median != 1.5 {
		t.Fatalf("wall=%+v want N=2 W/T/L=0/1/1 median=1.5", wall)
	}
	rss := pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return float64(s.PeakRSSBytes) })
	if rss.N != 2 || rss.Wins != 0 || rss.Ties != 0 || rss.Losses != 2 || rss.Median == nil || *rss.Median != 2 {
		t.Fatalf("rss=%+v want N=2 W/T/L=0/0/2 median=2", rss)
	}
	disk := pairedFromSamples(ours, oracle, func(s CompareSample) float64 { return clampedDFBytes(s.DFBytes) })
	if disk.N != 2 || disk.Ties != 2 {
		t.Fatalf("disk=%+v want N=2 ties=2", disk)
	}
	cold := pairedListSamples(ours, oracle, func(s CompareSide) []ListSample { return s.ColdSamples })
	if cold.N != 1 || cold.Ties != 1 || cold.Median == nil || *cold.Median != 1 {
		t.Fatalf("cold=%+v want N=1 ties=1 median=1", cold)
	}
	oracleBad := oracle
	oracleBad.ListOK = false
	if got := pairedListSamples(ours, oracleBad, func(s CompareSide) []ListSample { return s.WarmSamples }); got != nil {
		t.Fatalf("warm with ListOK=false=%+v want nil", got)
	}
	if e := pairedEffect([]float64{1, 2}, []float64{2}); e.N != 0 || e.Median != nil {
		t.Fatalf("unequal pairedEffect=%+v want N=0 nil median", e)
	}
}

func TestQuartiles(t *testing.T) {
	q1, med, q3, ok := quartiles([]float64{4, 1, 3, 2})
	if !ok || q1 != 1.75 || med != 2.5 || q3 != 3.25 {
		t.Fatalf("quartiles=%v,%v,%v ok=%v want 1.75,2.5,3.25", q1, med, q3, ok)
	}
	if _, _, _, ok := quartiles(nil); ok {
		t.Fatal("empty quartiles ok")
	}
}

func TestCompareSideFromPeakRSS(t *testing.T) {
	s := SideResult{Name: "ours", Samples: []RunSample{
		{Round: 0, Seconds: time.Second, PeakRSSBytes: 100, PeakRSSRaw: 100, PeakRSSUnit: "bytes", WorkOK: true, StatusClean: true},
		{Round: 1, Seconds: time.Second, PeakRSSBytes: 300, PeakRSSRaw: 300, PeakRSSUnit: "bytes", WorkOK: true, StatusClean: true},
	}}
	out := compareSideFrom("ours", os.Args[0], s)
	if len(out.AddSamples) != 2 || out.AddSamples[1].PeakRSSBytes != 300 || out.AddSamples[1].Round != 1 {
		t.Fatalf("add samples=%+v", out.AddSamples)
	}
	if out.PeakRSSMedianBytes == nil || *out.PeakRSSMedianBytes != 200 {
		t.Fatalf("peak median=%v want 200", out.PeakRSSMedianBytes)
	}
	if out.PeakRSSUnit != "bytes" {
		t.Fatalf("peak unit=%q", out.PeakRSSUnit)
	}
}

func TestFormatCompareReport(t *testing.T) {
	mkSide := func(name string, secs []float64, cold []float64) CompareSide {
		side := CompareSide{Name: name}
		for i, v := range cold {
			side.ColdSamples = append(side.ColdSamples, ListSample{Round: i, Seconds: v})
			side.WarmSamples = append(side.WarmSamples, ListSample{Round: i, Seconds: v})
		}
		for i, sec := range secs {
			side.AddSamples = append(side.AddSamples, CompareSample{Round: i, Seconds: sec, DFBytes: 100, PeakRSSBytes: 1000})
		}
		return side
	}
	oursS := mkSide("ours", []float64{1, 1}, []float64{1, 1})
	oracleS := mkSide("oracle", []float64{2, 2}, []float64{2, 2})
	rep := CompareReport{Sides: []CompareSide{oursS, oracleS}, Ratios: CompareRatios{AddWall: pairedEffect([]float64{1, 1}, []float64{2, 2}), ColdStart: pairedEffect([]float64{1, 1}, []float64{2, 2})}}
	text := FormatCompareReport(rep)
	for _, want := range []string{"| Metric | N | Ours median (IQR) | Oracle median (IQR) | Paired median ratio | 95% CI | W/T/L |", "| add_wall | 2 | 1.000 (1.000-1.000) | 2.000 (2.000-2.000) | 0.500 | 0.500-0.500 | 2/0/0 |", "| cold_start | 2 |"} {
		if !strings.Contains(text, want) {
			t.Fatalf("compare report missing %q\n%s", want, text)
		}
	}
	if strings.Contains(text, "Session") {
		t.Fatalf("compare report must have no session columns\n%s", text)
	}
}
