package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type Report struct {
	Date       string
	OS         string
	Machine    string
	Cores      int
	LoadBefore string
	LoadAfter  string
	Git        string
	Go         string
	FreeStart  int64
	Fixture    FixtureConfig
	Runs       int
	Warmup     int
	Regen      string
	Sides      []SideResult
}

func medianDuration(samples []RunSample) (time.Duration, bool) {
	if len(samples) == 0 {
		return 0, false
	}
	values := make([]time.Duration, len(samples))
	for i, s := range samples {
		values[i] = s.Seconds
	}
	sort.Slice(values, func(i int, j int) bool { return values[j] > values[i] })
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid], true
	}
	return (values[mid-1] + values[mid]) / 2, true
}

func medianDF(samples []RunSample) (int64, bool) {
	if len(samples) == 0 {
		return 0, false
	}
	values := make([]int64, len(samples))
	for i, s := range samples {
		values[i] = s.DFBytes
	}
	sort.Slice(values, func(i int, j int) bool { return values[j] > values[i] })
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid], true
	}
	return (values[mid-1] + values[mid]) / 2, true
}

func rangeSeconds(samples []RunSample) string {
	if len(samples) == 0 {
		return "-"
	}
	lo := samples[0].Seconds
	hi := samples[0].Seconds
	for _, s := range samples {
		if lo > s.Seconds {
			lo = s.Seconds
		}
		if s.Seconds > hi {
			hi = s.Seconds
		}
	}
	return fmt.Sprintf("%.3f-%.3f", lo.Seconds(), hi.Seconds())
}

func payloadSupport(sides []SideResult) string {
	parts := make([]string, 0, len(sides))
	for _, s := range sides {
		state := "no"
		if s.NotRun {
			state = "not run"
		} else if s.PayloadPlaced {
			state = "yes"
		}
		parts = append(parts, s.Name+" "+state)
	}
	return strings.Join(parts, ", ")
}

func payloadSupportDiffers(sides []SideResult) bool {
	seen := ""
	for _, s := range sides {
		if s.NotRun {
			continue
		}
		state := "no"
		if s.PayloadPlaced {
			state = "yes"
		}
		if seen == "" {
			seen = state
		} else if seen != state {
			return true
		}
	}
	return false
}

func findSide(sides []SideResult, name string) (SideResult, bool) {
	for _, s := range sides {
		if s.Name == name {
			return s, true
		}
	}
	return SideResult{}, false
}

func secondsRange(samples []RunSample) (time.Duration, time.Duration, bool) {
	if len(samples) == 0 {
		return 0, 0, false
	}
	lo := samples[0].Seconds
	hi := samples[0].Seconds
	for _, s := range samples {
		if lo > s.Seconds {
			lo = s.Seconds
		}
		if s.Seconds > hi {
			hi = s.Seconds
		}
	}
	return lo, hi, true
}

func dfRange(samples []RunSample) (int64, int64, bool) {
	if len(samples) == 0 {
		return 0, 0, false
	}
	lo := samples[0].DFBytes
	hi := samples[0].DFBytes
	for _, s := range samples {
		if lo > s.DFBytes {
			lo = s.DFBytes
		}
		if s.DFBytes > hi {
			hi = s.DFBytes
		}
	}
	return lo, hi, true
}

func mb(bytes int64) float64 {
	return float64(bytes) / 1048576
}

func dfCell(samples []RunSample) string {
	med, ok := medianDF(samples)
	if !ok {
		return "-"
	}
	lo, hi, _ := dfRange(samples)
	return fmt.Sprintf("%.1f (%.1f-%.1f)", mb(med), mb(lo), mb(hi))
}

func claimBlocker(ours SideResult, found bool) string {
	if !found || ours.NotRun || len(ours.Samples) == 0 {
		return "ours not run"
	}
	if ours.Errors > 0 {
		return "our error count is above zero"
	}
	if !ours.StatusClean {
		return "ours status is not clean"
	}
	return ""
}

func diskClaim(r Report) string {
	ours, okOurs := findSide(r.Sides, "ours")
	if blocker := claimBlocker(ours, okOurs); blocker != "" {
		if blocker == "ours not run" {
			return fmt.Sprintf("Disk claim: inconclusive (%s).", blocker)
		}
		return fmt.Sprintf("Disk claim: fail (%s).", blocker)
	}
	native, _ := findSide(r.Sides, "native")
	oursDF, okOursDF := medianDF(ours.Samples)
	nativeDF, okNativeDF := medianDF(native.Samples)
	if !okOursDF || !okNativeDF {
		return "Disk claim: inconclusive (no df samples)."
	}
	if 0 >= oursDF {
		return "Disk claim: inconclusive (ours df median is not positive)."
	}
	if 0 >= nativeDF {
		return "Disk claim: inconclusive (native median df is not positive)."
	}
	reduction := (1 - float64(oursDF)/float64(nativeDF)) * 100
	word := "fail"
	if reduction >= 90 {
		word = "pass"
	}
	return fmt.Sprintf("Disk claim: %s (ours tracked plus payload vs native tracked-only; ours median df %.1f MB vs native %.1f MB, %.1f%% lower).", word, mb(oursDF), mb(nativeDF), reduction)
}

func timeClaim(r Report) string {
	ours, okOurs := findSide(r.Sides, "ours")
	if blocker := claimBlocker(ours, okOurs); blocker != "" {
		if blocker == "ours not run" {
			return fmt.Sprintf("Time claim: inconclusive (%s).", blocker)
		}
		return fmt.Sprintf("Time claim: fail (%s).", blocker)
	}
	native, _ := findSide(r.Sides, "native")
	oursMed, okOursMed := medianDuration(ours.Samples)
	nativeMed, okNativeMed := medianDuration(native.Samples)
	if !okOursMed || !okNativeMed {
		return "Time claim: inconclusive (no timed samples)."
	}
	oursLo, oursHi, _ := secondsRange(ours.Samples)
	nativeLo, nativeHi, _ := secondsRange(native.Samples)
	if oursHi >= nativeLo && nativeHi >= oursLo {
		return fmt.Sprintf("Time claim: inconclusive (ranges overlap native; ours median %.3fs vs native %.3fs).", oursMed.Seconds(), nativeMed.Seconds())
	}
	word := "pass"
	if oursMed > nativeMed {
		word = "fail"
	}
	return fmt.Sprintf("Time claim: %s (ours median %.3fs vs native %.3fs).", word, oursMed.Seconds(), nativeMed.Seconds())
}

func equalWorkClaim(r Report) string {
	ours, okOurs := findSide(r.Sides, "ours")
	oracle, okOracle := findSide(r.Sides, "oracle")
	if !okOracle || oracle.NotRun || len(oracle.Samples) == 0 {
		return "Equal-work claim: inconclusive (oracle not run)."
	}
	if !okOurs || ours.NotRun || len(ours.Samples) == 0 {
		return "Equal-work claim: inconclusive (ours not run)."
	}
	oursDF, okOursDF := medianDF(ours.Samples)
	oracleDF, okOracleDF := medianDF(oracle.Samples)
	oursMed, okOursMed := medianDuration(ours.Samples)
	oracleMed, okOracleMed := medianDuration(oracle.Samples)
	if !okOursDF || !okOracleDF || !okOursMed || !okOracleMed {
		return "Equal-work claim: inconclusive (no samples)."
	}
	if 0 >= oracleDF {
		return "Equal-work claim: inconclusive (oracle median df is not positive)."
	}
	if 0 >= oursDF {
		return "Equal-work claim: inconclusive (ours median df is not positive)."
	}
	reduction := (1 - float64(oursDF)/float64(oracleDF)) * 100
	return fmt.Sprintf("Equal-work claim: ours median df %.1f MB vs oracle %.1f MB (%.1f%% lower), ours median %.3fs vs oracle %.3fs, errors ours=%d oracle=%d, status clean ours=%v oracle=%v.", mb(oursDF), mb(oracleDF), reduction, oursMed.Seconds(), oracleMed.Seconds(), ours.Errors, oracle.Errors, ours.StatusClean, oracle.StatusClean)
}
func metricVals(s CompareSide, metric string) []float64 {
	vals := make([]float64, 0)
	switch metric {
	case "add_wall":
		for _, sm := range s.AddSamples {
			vals = append(vals, sm.Seconds)
		}
	case "peak_rss":
		for _, sm := range s.AddSamples {
			vals = append(vals, float64(sm.PeakRSSBytes))
		}
	case "disk":
		for _, sm := range s.AddSamples {
			vals = append(vals, float64(sm.DFBytes))
		}
	case "cold_start":
		for _, sm := range s.ColdSamples {
			vals = append(vals, sm.Seconds)
		}
	case "warm_start":
		for _, sm := range s.WarmSamples {
			vals = append(vals, sm.Seconds)
		}
	}
	return vals
}

func medianIQR(vals []float64, format string) string {
	q1, med, q3, ok := quartiles(vals)
	if !ok {
		return "-"
	}
	return fmt.Sprintf(format+" ("+format+"-"+format+")", med, q1, q3)
}

func FormatCompareReport(rep CompareReport) string {
	var ours, oracle CompareSide
	for _, s := range rep.Sides {
		if s.Name == "ours" {
			ours = s
		}
		if s.Name == "oracle" {
			oracle = s
		}
	}
	type metric struct {
		name   string
		format string
		effect *PairedEffect
	}
	metrics := []metric{
		{"add_wall", "%.3f", rep.Ratios.AddWall},
		{"peak_rss", "%.0f", rep.Ratios.PeakRSS},
		{"cold_start", "%.3f", rep.Ratios.ColdStart},
		{"warm_start", "%.3f", rep.Ratios.WarmStart},
		{"disk", "%.0f", rep.Ratios.Disk},
	}
	var b strings.Builder
	b.WriteString("# Compare results (ours vs oracle, paired per round)\n\n")
	b.WriteString("| Metric | N | Ours median (IQR) | Oracle median (IQR) | Paired median ratio | 95% CI | W/T/L |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, m := range metrics {
		n := 0
		medText, ciText, wtl := "-", "-", "-"
		if m.effect != nil {
			n = m.effect.N
			if m.effect.Median != nil {
				medText = fmt.Sprintf("%.3f", *m.effect.Median)
			}
			if m.effect.CI95Low != nil && m.effect.CI95High != nil {
				ciText = fmt.Sprintf("%.3f-%.3f", *m.effect.CI95Low, *m.effect.CI95High)
			}
			wtl = fmt.Sprintf("%d/%d/%d", m.effect.Wins, m.effect.Ties, m.effect.Losses)
		}
		fmt.Fprintf(&b, "| %s | %d | %s | %s | %s | %s | %s |\n", m.name, n, medianIQR(metricVals(ours, m.name), m.format), medianIQR(metricVals(oracle, m.name), m.format), medText, ciText, wtl)
	}
	b.WriteString("\nPaired ratios are ours/oracle per round. A claim that ours is faster or lighter requires ci95_high at or below 1.0; the pass gate uses median ratios.\n")
	return b.String()
}

func FormatReport(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Benchmark results - %s (%s)\n\n", r.Date, r.OS)
	b.WriteString("Claim: our `add` uses at least 90% less `df` bytes than native `git worktree add` at the same commit on the large generated fixture.\n\n")
	fmt.Fprintf(&b, "Machine: %s\n", r.Machine)
	fmt.Fprintf(&b, "Core count: %d\n", r.Cores)
	fmt.Fprintf(&b, "Load average before timed runs: %s\n", r.LoadBefore)
	fmt.Fprintf(&b, "Load average after timed runs: %s\n", r.LoadAfter)
	fmt.Fprintf(&b, "Git: %s\n", r.Git)
	fmt.Fprintf(&b, "Go: %s\n", r.Go)
	fmt.Fprintf(&b, "Free bytes at start: %d\n", r.FreeStart)
	fmt.Fprintf(&b, "Fixture: tracked %d x %d bytes, payload %d x %d bytes, sparse %d bytes; %d runs per side after %d warmups discarded\n", r.Fixture.Tracked, r.Fixture.TrackedBytes, r.Fixture.Payload, r.Fixture.PayloadBytes, r.Fixture.SparseBytes, r.Runs, r.Warmup)
	fmt.Fprintf(&b, "Payload support: %s\n", payloadSupport(r.Sides))
	if payloadSupportDiffers(r.Sides) {
		b.WriteString("Scope note: payload placement differs by side, so `df` deltas are not same-work comparisons across sides with different support; native and copy are tracked-only, ours and oracle place tracked plus payload.\n")
	}
	b.WriteString("\n| Side | Binary and version | Median seconds | Range seconds | df delta MB | Errors | Status clean |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
	for _, s := range r.Sides {
		medianText := "-"
		dfText := "-"
		cleanText := "no"
		rangeText := rangeSeconds(s.Samples)
		if s.NotRun {
			medianText = "not run"
			rangeText = "not run"
			cleanText = "not run"
		} else {
			if med, ok := medianDuration(s.Samples); ok {
				medianText = fmt.Sprintf("%.3f", med.Seconds())
			}
			dfText = dfCell(s.Samples)
			if s.StatusClean {
				cleanText = "yes"
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %s |\n", s.Name, s.Binary, medianText, rangeText, dfText, s.Errors, cleanText)
	}
	b.WriteString("\n")
	b.WriteString(diskClaim(r) + "\n")
	b.WriteString(timeClaim(r) + "\n")
	b.WriteString(equalWorkClaim(r) + "\n")
	b.WriteString("Speed caveat: no limiter profile recorded by this harness; a time pass is median evidence only.\n\n")
	b.WriteString("Regenerate:\n\n```sh\n")
	b.WriteString(r.Regen + "\n")
	b.WriteString("```\n")
	return b.String()
}
