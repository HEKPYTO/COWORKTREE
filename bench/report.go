package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

type Report struct {
	Date      string
	OS        string
	Machine   string
	Cores     int
	Load      string
	Git       string
	Go        string
	FreeStart int64
	Fixture   FixtureConfig
	Runs      int
	Warmup    int
	Regen     string
	Sides     []SideResult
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

func verdict(r Report) string {
	ours, ok := findSide(r.Sides, "ours")
	if !ok || ours.NotRun || len(ours.Samples) == 0 {
		return "Verdict: inconclusive (ours not run)."
	}
	if ours.Errors > 0 {
		return "Verdict: inconclusive (our error count is above zero)."
	}
	native, ok := findSide(r.Sides, "native")
	if ok && len(native.Samples) > 0 {
		oursLo := ours.Samples[0].Seconds
		oursHi := ours.Samples[0].Seconds
		for _, s := range ours.Samples {
			if oursLo > s.Seconds {
				oursLo = s.Seconds
			}
			if s.Seconds > oursHi {
				oursHi = s.Seconds
			}
		}
		nativeLo := native.Samples[0].Seconds
		nativeHi := native.Samples[0].Seconds
		for _, s := range native.Samples {
			if nativeLo > s.Seconds {
				nativeLo = s.Seconds
			}
			if s.Seconds > nativeHi {
				nativeHi = s.Seconds
			}
		}
		if oursHi >= nativeLo && nativeHi >= oursLo {
			return "Verdict: inconclusive (wall ranges overlap native)."
		}
	}
	return "Verdict: inconclusive (no limiter profile recorded by this harness)."
}

func FormatReport(r Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Benchmark results - %s (%s)\n\n", r.Date, r.OS)
	b.WriteString("Claim: our `add` uses at least 90% less `df` bytes than native `git worktree add` at the same commit on the large generated fixture.\n\n")
	fmt.Fprintf(&b, "Machine: %s\n", r.Machine)
	fmt.Fprintf(&b, "Core count: %d\n", r.Cores)
	fmt.Fprintf(&b, "Load average: %s\n", r.Load)
	fmt.Fprintf(&b, "Git: %s\n", r.Git)
	fmt.Fprintf(&b, "Go: %s\n", r.Go)
	fmt.Fprintf(&b, "Free bytes at start: %d\n", r.FreeStart)
	fmt.Fprintf(&b, "Fixture: tracked %d x %d bytes, payload %d x %d bytes, sparse %d bytes; %d runs per side after %d warmups discarded\n", r.Fixture.Tracked, r.Fixture.TrackedBytes, r.Fixture.Payload, r.Fixture.PayloadBytes, r.Fixture.SparseBytes, r.Runs, r.Warmup)
	fmt.Fprintf(&b, "Payload support: %s\n", payloadSupport(r.Sides))
	if payloadSupportDiffers(r.Sides) {
		b.WriteString("Scope note: payload placement differs by side, so `df` deltas are not same-work comparisons across sides with different support; the copy side seeds the tracked tree only.\n")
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
			if med, ok := medianDF(s.Samples); ok {
				dfText = fmt.Sprintf("%.1f", float64(med)/1048576)
			}
			if s.StatusClean {
				cleanText = "yes"
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %s |\n", s.Name, s.Binary, medianText, rangeText, dfText, s.Errors, cleanText)
	}
	b.WriteString("\n")
	b.WriteString(verdict(r) + "\n\n")
	b.WriteString("Regenerate:\n\n```sh\n")
	b.WriteString(r.Regen + "\n")
	b.WriteString("```\n")
	return b.String()
}
