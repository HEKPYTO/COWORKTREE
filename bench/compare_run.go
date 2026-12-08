package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func ratioOfPtrs(ours, oracle *float64) *float64 {
	if ours == nil || oracle == nil {
		return nil
	}
	return ratioPtr(*ours, *oracle)
}

func clampedDF(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	if 0 > v {
		v = 0
	}
	return &v
}

func ratioOfIntPtrs(ours, oracle *int64) *float64 {
	if ours == nil || oracle == nil {
		return nil
	}
	return ratioPtr(float64(*ours), float64(*oracle))
}

func finishCompare(rep *CompareReport, jsonPath string) int {
	if rep.LoadAfter == "" {
		rep.LoadAfter = loadAverage()
	}
	m, ok := computeMaxRatio(rep.Ratios)
	if ok {
		rep.Ratios.Max = &m
	}
	corrOK := len(rep.Sides) == 2 && rep.Sides[0].correctnessOK() && rep.Sides[1].correctnessOK()
	rep.Pass = rep.Error == "" && comparePass(rep.Ratios, corrOK)
	data, err := json.MarshalIndent(rep, "", "  ")
	writeErr := err
	if err == nil {
		writeErr = os.WriteFile(jsonPath, append(data, '\n'), 0o644)
	}
	if ok {
		fmt.Printf("%.6f\n", m)
	} else {
		fmt.Println("NaN")
	}
	if writeErr != nil {
		fmt.Fprintf(os.Stderr, "compare: write json: %v\n", writeErr)
		return 2
	}
	fmt.Fprintf(os.Stderr, "compare: wrote %s pass=%v\n", jsonPath, rep.Pass)
	if !ok {
		fmt.Fprintln(os.Stderr, "compare: ratio unavailable (missing side or non-positive oracle metric)")
		return 2
	}
	if !rep.Pass {
		fmt.Fprintln(os.Stderr, "compare: FAIL ratio above 1.0 or correctness not ok")
		return 1
	}
	return 0
}

func compareSideFrom(name, binPath string, s SideResult) CompareSide {
	out := CompareSide{Name: name, Binary: s.Binary, BinarySHA256: sha256Hex(binPath), Errors: s.Errors}
	for _, sm := range s.Samples {
		out.AddSamples = append(out.AddSamples, CompareSample{Seconds: secondsFloat(sm.Seconds), DFBytes: sm.DFBytes, Tracked: sm.Tracked, Payload: sm.Payload, StatusClean: sm.StatusClean, WorkOK: sm.WorkOK})
	}
	if d, ok := medianDuration(s.Samples); ok {
		f := secondsFloat(d)
		out.AddMedianSeconds = &f
	}
	if v, ok := medianDF(s.Samples); ok {
		out.AddMedianDFBytes = &v
	}
	out.StatusClean = allStatusClean(s.Samples)
	out.WorkOK = len(s.Samples) > 0
	for _, sm := range s.Samples {
		if !sm.WorkOK {
			out.WorkOK = false
		}
	}
	return out
}

func runCompare(cfg FixtureConfig, runs, warmup int, oursPath, oraclePath, jsonPath string) int {
	hostname, _ := os.Hostname()
	rep := CompareReport{
		Schema:        "coworktree-compare/v1",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Hostname:      hostname,
		OS:            runtime.GOOS + "/" + runtime.GOARCH,
		Cores:         coreCount(),
		LoadBefore:    loadAverage(),
		Git:           gitVersion(),
		Go:            goVersion(),
		Fixture:       compareFixture{Tracked: cfg.Tracked, Payload: cfg.Payload, TrackedBytes: cfg.TrackedBytes, PayloadBytes: cfg.PayloadBytes, SparseBytes: cfg.SparseBytes},
		Runs:          runs,
		Warmup:        warmup,
		OursPath:      oursPath,
		OraclePath:    oraclePath,
		VerifyCommand: compareVerifyCommand(runs, warmup, oursPath, oraclePath, jsonPath, cfg),
		Method:        compareMethods(runs, warmup),
		LowerIsBetter: true,
		Target:        1.0,
	}
	if !resolveBinary(oursPath) || !resolveBinary(oraclePath) {
		rep.Error = "ours and oracle binaries required for -compare"
		return finishCompare(&rep, jsonPath)
	}
	tmpRoot, err := os.MkdirTemp("", "coworktree-compare-*")
	if err != nil {
		rep.Error = err.Error()
		return finishCompare(&rep, jsonPath)
	}
	defer os.RemoveAll(tmpRoot)
	rep.FreeStartBytes, _ = freeBytes(tmpRoot)
	src := filepath.Join(tmpRoot, "repo")
	if err := GenerateFixture(src, cfg); err != nil {
		rep.Error = err.Error()
		return finishCompare(&rep, jsonPath)
	}
	return runCompareCollected(&rep, src, cfg, runs, warmup, oursPath, oraclePath, tmpRoot, jsonPath)
}

func runCompareCollected(rep *CompareReport, src string, cfg FixtureConfig, runs, warmup int, oursPath, oraclePath, tmpRoot, jsonPath string) int {
	rep.LoadBefore = loadAverage()
	bins := map[string]string{"ours": oursPath, "oracle": oraclePath}
	sidesIn := []SideResult{
		{Name: "ours", Binary: oursPath, PayloadPlaced: true},
		oracleSide(oraclePath),
	}
	collected := collectRuns(src, cfg, sidesIn, oursPath, oraclePath, warmup, runs, tmpRoot)
	for _, s := range collected {
		rep.Sides = append(rep.Sides, compareSideFrom(s.Name, bins[s.Name], s))
	}
	for i := range rep.Sides {
		name := rep.Sides[i].Name
		dest := filepath.Join(tmpRoot, "rss-"+name)
		branch := "compare-rss-" + name
		m := runMeasured(src, bins[name], "add", "-b", branch, dest)
		sec := secondsFloat(m.Seconds)
		rep.Sides[i].PeakRSSRunSeconds = &sec
		rep.Sides[i].PeakRSSUnit = m.PeakRSSUnit
		if m.Err != nil {
			rep.Sides[i].Error = fmt.Sprintf("peak rss add: %v", m.Err)
		} else {
			raw := m.PeakRSSRaw
			byt := m.PeakRSSBytes
			rep.Sides[i].PeakRSSRaw = &raw
			rep.Sides[i].PeakRSSBytes = &byt
			rep.Sides[i].PeakRSSWorkOK = verifyRun(src, dest, name, cfg).WorkOK
		}
		cleanupWorktree(src, dest, branch)
	}
	collectListTimes(rep, cfg, bins, tmpRoot)
	if len(rep.Sides) == 2 {
		o, x := rep.Sides[0], rep.Sides[1]
		rep.Ratios.AddWall = ratioOfPtrs(o.AddMedianSeconds, x.AddMedianSeconds)
		rep.Ratios.Disk = ratioOfIntPtrs(clampedDF(o.AddMedianDFBytes), clampedDF(x.AddMedianDFBytes))
		rep.Ratios.PeakRSS = ratioOfIntPtrs(o.PeakRSSBytes, x.PeakRSSBytes)
		rep.Ratios.ColdStart = ratioOfPtrs(o.ColdStartSeconds, x.ColdStartSeconds)
		rep.Ratios.WarmStart = ratioOfPtrs(o.WarmStartSeconds, x.WarmStartSeconds)
	}
	return finishCompare(rep, jsonPath)
}

func collectListTimes(rep *CompareReport, cfg FixtureConfig, bins map[string]string, tmpRoot string) {
	type listTarget struct {
		idx     int
		repoDir string
		env     []string
	}
	var targets []listTarget
	var indices []int
	byIdx := make(map[int]listTarget)
	for i := range rep.Sides {
		name := rep.Sides[i].Name
		repoDir := filepath.Join(tmpRoot, "list-"+name)
		if err := GenerateFixture(repoDir, cfg); err != nil {
			rep.Sides[i].Error = err.Error()
			continue
		}
		stageDir := filepath.Join(tmpRoot, "stage-"+name)
		if _, err := stageBinary(bins[name], stageDir); err != nil {
			rep.Sides[i].Error = err.Error()
			continue
		}
		env := envWithPath(stageDir + string(os.PathListSeparator) + os.Getenv("PATH"))
		t := listTarget{idx: i, repoDir: repoDir, env: env}
		targets = append(targets, t)
		indices = append(indices, i)
		byIdx[i] = t
	}
	failed := make([]bool, len(rep.Sides))
	for round := range 10 {
		for _, idx := range roundOrder(indices, round) {
			if failed[idx] {
				continue
			}
			t := byIdx[idx]
			d, err := timedExec(t.repoDir, t.env, "git", "coworktree", "list")
			rep.Sides[idx].ListSeconds = append(rep.Sides[idx].ListSeconds, secondsFloat(d))
			if err != nil {
				failed[idx] = true
				rep.Sides[idx].Error = fmt.Sprintf("git coworktree list: %v", err)
			}
		}
	}
	for _, t := range targets {
		if failed[t.idx] {
			continue
		}
		if len(rep.Sides[t.idx].ListSeconds) == 10 {
			rep.Sides[t.idx].ListOK = true
			cold := rep.Sides[t.idx].ListSeconds[0]
			warm := medianFloats(rep.Sides[t.idx].ListSeconds[1:10])
			rep.Sides[t.idx].ColdStartSeconds = &cold
			rep.Sides[t.idx].WarmStartSeconds = &warm
		}
	}
}
