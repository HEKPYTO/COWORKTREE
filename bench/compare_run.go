package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

func pairedFromSamples(ours, oracle CompareSide, pick func(CompareSample) float64) *PairedEffect {
	return pairedByRound(ours.AddSamples, oracle.AddSamples, func(s CompareSample) int { return s.Round }, pick)
}

func pairedListSamples(ours, oracle CompareSide, pick func(CompareSide) []ListSample) *PairedEffect {
	if !ours.ListOK || !oracle.ListOK {
		return nil
	}
	return pairedByRound(pick(ours), pick(oracle), func(s ListSample) int { return s.Round }, func(s ListSample) float64 { return s.Seconds })
}

func clampedDFBytes(v int64) float64 {
	if 0 > v {
		return 0
	}
	return float64(v)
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
	rep.Failures = compareFailures(*rep)
	data, err := json.MarshalIndent(rep, "", "  ")
	writeErr := err
	if err == nil && jsonPath != "-" {
		writeErr = os.WriteFile(jsonPath, append(data, '\n'), 0o644)
	}
	if jsonPath == "-" {
		fmt.Println(string(data))
	} else if ok {
		fmt.Printf("%.6f\n", m)
	} else {
		fmt.Println("NaN")
	}
	if writeErr != nil {
		fmt.Fprintf(os.Stderr, "compare: write json: %v\n", writeErr)
		return 2
	}
	if jsonPath != "-" {
		fmt.Fprintf(os.Stderr, "compare: wrote %s pass=%v\n", jsonPath, rep.Pass)
	}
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
		out.AddSamples = append(out.AddSamples, CompareSample{Round: sm.Round, Seconds: secondsFloat(sm.Seconds), DFBytes: sm.DFBytes, PeakRSSBytes: sm.PeakRSSBytes, PeakRSSRaw: sm.PeakRSSRaw, Tracked: sm.Tracked, Payload: sm.Payload, StatusClean: sm.StatusClean, WorkOK: sm.WorkOK})
		if sm.PeakRSSUnit != "" {
			out.PeakRSSUnit = sm.PeakRSSUnit
		}
	}
	if d, ok := medianDuration(s.Samples); ok {
		f := secondsFloat(d)
		out.AddMedianSeconds = new(f)
	}
	if v, ok := medianDF(s.Samples); ok {
		out.AddMedianDFBytes = new(v)
	}
	rssVals := make([]float64, len(s.Samples))
	for i, sm := range s.Samples {
		rssVals[i] = float64(sm.PeakRSSBytes)
	}
	if len(rssVals) > 0 {
		med := int64(medianFloats(rssVals))
		out.PeakRSSMedianBytes = new(med)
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
		Schema:        "coworktree-compare/v2",
		GeneratedAt:   time.Now().UTC().Format(time.RFC3339),
		Hostname:      hostname,
		OS:            runtime.GOOS + "/" + runtime.GOARCH,
		Cores:         coreCount(),
		LoadBefore:    loadAverage(),
		Git:           gitVersion(),
		Go:            goVersion(),
		Fixture:       compareFixtureFrom(cfg),
		Runs:          runs,
		Warmup:        warmup,
		OursPath:      oursPath,
		OraclePath:    oraclePath,
		VerifyCommand: compareVerifyCommand(runs, warmup, oursPath, oraclePath, jsonPath, cfg),
		Method:        compareMethods(runs, warmup, cfg),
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
	collectListTimes(rep, cfg, bins, tmpRoot, runs)
	if len(rep.Sides) == 2 {
		o, x := rep.Sides[0], rep.Sides[1]
		rep.Ratios.AddWall = pairedFromSamples(o, x, func(s CompareSample) float64 { return s.Seconds })
		rep.Ratios.PeakRSS = pairedFromSamples(o, x, func(s CompareSample) float64 { return float64(s.PeakRSSBytes) })
		rep.Ratios.Disk = pairedFromSamples(o, x, func(s CompareSample) float64 { return clampedDFBytes(s.DFBytes) })
		rep.Ratios.ColdStart = pairedListSamples(o, x, func(s CompareSide) []ListSample { return s.ColdSamples })
		rep.Ratios.WarmStart = pairedListSamples(o, x, func(s CompareSide) []ListSample { return s.WarmSamples })
	}
	return finishCompare(rep, jsonPath)
}

func collectListTimes(rep *CompareReport, cfg FixtureConfig, bins map[string]string, tmpRoot string, runs int) {
	type listTarget struct {
		idx   int
		env   []string
		repos []string
	}
	var indices []int
	byIdx := make(map[int]listTarget)
	failed := make([]bool, len(rep.Sides))
	for i := range rep.Sides {
		name := rep.Sides[i].Name
		stageDir := filepath.Join(tmpRoot, "stage-"+name)
		if _, err := stageBinary(bins[name], stageDir); err != nil {
			rep.Sides[i].Error = err.Error()
			failed[i] = true
			continue
		}
		env := envWithPath(stageDir + string(os.PathListSeparator) + os.Getenv("PATH"))
		t := listTarget{idx: i, env: env}
		ok := true
		for round := range runs {
			repoDir := filepath.Join(tmpRoot, fmt.Sprintf("list-%s-%d", name, round))
			if err := GenerateFixture(repoDir, cfg); err != nil {
				rep.Sides[i].Error = err.Error()
				failed[i] = true
				ok = false
				break
			}
			t.repos = append(t.repos, repoDir)
		}
		if !ok {
			continue
		}
		indices = append(indices, i)
		byIdx[i] = t
	}
	for round := range runs {
		for _, idx := range roundOrder(indices, round) {
			if failed[idx] {
				continue
			}
			t := byIdx[idx]
			repoDir := t.repos[round]
			cold, err := timedExec(repoDir, t.env, "git", "coworktree", "list")
			if err != nil {
				failed[idx] = true
				rep.Sides[idx].Error = fmt.Sprintf("git coworktree list: %v", err)
				continue
			}
			warmVals := make([]float64, 0, 9)
			for call := range 9 {
				_ = call
				d, werr := timedExec(repoDir, t.env, "git", "coworktree", "list")
				if werr != nil {
					failed[idx] = true
					rep.Sides[idx].Error = fmt.Sprintf("git coworktree list: %v", werr)
					break
				}
				warmVals = append(warmVals, secondsFloat(d))
			}
			if failed[idx] {
				continue
			}
			rep.Sides[idx].ColdSamples = append(rep.Sides[idx].ColdSamples, ListSample{Round: round, Seconds: secondsFloat(cold)})
			rep.Sides[idx].WarmSamples = append(rep.Sides[idx].WarmSamples, ListSample{Round: round, Seconds: medianFloats(warmVals)})
		}
	}
	for i := range rep.Sides {
		if !failed[i] && len(rep.Sides[i].ColdSamples) == runs && len(rep.Sides[i].WarmSamples) == runs {
			rep.Sides[i].ListOK = true
		}
	}
}
