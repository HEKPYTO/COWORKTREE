package main

import (
	"strings"
	"testing"
	"time"
)

func sampleReport() Report {
	return Report{
		Date:       "2026-12-08",
		OS:         "darwin/arm64",
		Machine:    "bench-host",
		Cores:      10,
		LoadBefore: "1.20 1.10 1.00",
		LoadAfter:  "1.30 1.20 1.10",
		Git:        "git version 2.56.1",
		Go:         "go version go1.27.4 darwin/arm64",
		FreeStart:  123456789,
		Fixture:    DefaultFixtureConfig(),
		Runs:       10,
		Warmup:     2,
		Regen:      "go run ./bench -runs=10 -warmup=2",
		Sides: []SideResult{
			{
				Name:        "native",
				Binary:      "git version 2.56.1 (/usr/bin/git)",
				StatusClean: true,
				Samples: []RunSample{
					{Seconds: 100 * time.Millisecond, DFBytes: 40 * 1048576, Tracked: 300, Payload: 0, StatusClean: true, WorkOK: true},
					{Seconds: 300 * time.Millisecond, DFBytes: 42 * 1048576, Tracked: 300, Payload: 0, StatusClean: true, WorkOK: true},
				},
			},
			{
				Name:        "ours",
				Binary:      "/tmp/git-coworktree-test/git-coworktree",
				StatusClean: true,
				Samples: []RunSample{
					{Seconds: 200 * time.Millisecond, DFBytes: 1048576, Tracked: 300, Payload: 0, StatusClean: true, WorkOK: true},
					{Seconds: 400 * time.Millisecond, DFBytes: 2 * 1048576, Tracked: 300, Payload: 0, StatusClean: true, WorkOK: true},
				},
			},
			{Name: "oracle", Binary: "not run", NotRun: true, PayloadPlaced: true},
		},
	}
}

func TestFormatReport(t *testing.T) {
	text := FormatReport(sampleReport())
	for _, want := range []string{
		"Machine: bench-host",
		"Core count: 10",
		"Load average before timed runs: 1.20 1.10 1.00",
		"Load average after timed runs: 1.30 1.20 1.10",
		"Git: git version 2.56.1",
		"Go: go version go1.27.4",
		"| Side | Binary and version | Median seconds | Range seconds | df delta MB | Errors | Status clean |",
		"| native |",
		"| ours |",
		"| oracle | not run | not run | not run | - | 0 | not run |",
		"Payload support:",
		"Regenerate:",
		"go run ./bench -runs=10 -warmup=2",
		"Disk claim: pass (ours tracked plus payload vs native tracked-only; ours median df 1.5 MB vs native 41.0 MB, 96.3% lower).",
		"Time claim: inconclusive (ranges overlap native; ours median 0.300s vs native 0.200s).",
		"Equal-work claim: inconclusive (oracle not run).",
		"41.0 (40.0-42.0)",
		"Speed caveat: no limiter profile recorded",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report missing %q\n%s", want, text)
		}
	}
	report := sampleReport()
	report.Sides[2].NotRun = false
	report.Sides[2].Binary = "/tmp/coworktree-oracle/git-coworktree sha256:abc"
	report.Sides[2].Samples = []RunSample{{Seconds: time.Second, DFBytes: 1048576, StatusClean: true, WorkOK: true}}
	scoped := FormatReport(report)
	if !strings.Contains(scoped, "Scope note: payload placement differs by side") {
		t.Fatalf("scoped report missing scope note\n%s", scoped)
	}
	if !strings.Contains(scoped, "Equal-work claim: ours median df 1.5 MB vs oracle 1.0 MB (-50.0% lower)") {
		t.Fatalf("scoped report missing equal-work claim\n%s", scoped)
	}
	if !strings.Contains(scoped, "errors ours=0 oracle=0") || !strings.Contains(scoped, "status clean ours=true oracle=false") {
		t.Fatalf("scoped equal-work claim missing errors/status\n%s", scoped)
	}
	fast := sampleReport()
	fast.Sides[1].Samples = []RunSample{
		{Seconds: 50 * time.Millisecond, DFBytes: 1048576, Tracked: 300, StatusClean: true, WorkOK: true},
		{Seconds: 60 * time.Millisecond, DFBytes: 2 * 1048576, Tracked: 300, StatusClean: true, WorkOK: true},
	}
	fastText := FormatReport(fast)
	if !strings.Contains(fastText, "Time claim: pass (ours median 0.055s vs native 0.200s).") {
		t.Fatalf("fast report missing time pass\n%s", fastText)
	}
	broken := sampleReport()
	broken.Sides[1].Errors = 1
	brokenText := FormatReport(broken)
	if !strings.Contains(brokenText, "Disk claim: fail (our error count is above zero).") {
		t.Fatalf("broken report missing disk fail\n%s", brokenText)
	}
	if !strings.Contains(brokenText, "Time claim: fail (our error count is above zero).") {
		t.Fatalf("broken report missing time fail\n%s", brokenText)
	}
	negative := sampleReport()
	negative.Sides[1].Samples = []RunSample{{Seconds: 200 * time.Millisecond, DFBytes: -1048576, StatusClean: true, WorkOK: true}}
	negativeText := FormatReport(negative)
	if !strings.Contains(negativeText, "Disk claim: inconclusive (ours df median is not positive).") {
		t.Fatalf("negative df report missing inconclusive guard\n%s", negativeText)
	}
	if strings.Contains(text, "| ours | /tmp/git-coworktree-test/git-coworktree | 0.300 |") == false {
		t.Fatalf("ours median missing\n%s", text)
	}
}

func TestMedianDuration(t *testing.T) {
	samples := []RunSample{
		{Seconds: 4 * time.Second},
		{Seconds: 1 * time.Second},
		{Seconds: 3 * time.Second},
		{Seconds: 2 * time.Second},
	}
	med, ok := medianDuration(samples)
	if !ok || med != 2500*time.Millisecond {
		t.Fatalf("median = %v ok %v, want 2.5s", med, ok)
	}
	odd := append(samples, RunSample{Seconds: 100 * time.Second})
	med, ok = medianDuration(odd)
	if !ok || med != 3*time.Second {
		t.Fatalf("odd median = %v ok %v, want 3s", med, ok)
	}
	if _, ok := medianDuration(nil); ok {
		t.Fatal("empty median reported ok")
	}
	if got := rangeSeconds(samples); got != "1.000-4.000" {
		t.Fatalf("range = %q", got)
	}
}

func TestExpectedPayloadForOurs(t *testing.T) {
	cfg := DefaultFixtureConfig()
	want := ExpectedPayloadRegular(cfg)
	if got := expectedPayloadFor("ours", cfg); got != want {
		t.Fatalf("ours expected payload = %d want %d", got, want)
	}
	if got := expectedPayloadFor("oracle", cfg); got != want {
		t.Fatalf("oracle expected payload = %d want %d", got, want)
	}
	if got := expectedPayloadFor("native", cfg); got != 0 {
		t.Fatalf("native expected payload = %d want 0", got)
	}
	if got := expectedPayloadFor("copy", cfg); got != 0 {
		t.Fatalf("copy expected payload = %d want 0", got)
	}
}

func TestEqualWorkClaimNonpositiveOursDF(t *testing.T) {
	for _, df := range []int64{-1048576, 0} {
		r := sampleReport()
		r.Sides[1].Samples = []RunSample{{Seconds: time.Second, DFBytes: df, StatusClean: true, WorkOK: true}}
		r.Sides[2].NotRun = false
		r.Sides[2].Binary = "/tmp/oracle"
		r.Sides[2].Samples = []RunSample{{Seconds: time.Second, DFBytes: 1048576, StatusClean: true, WorkOK: true}}
		got := equalWorkClaim(r)
		want := "Equal-work claim: inconclusive (ours median df is not positive)."
		if got != want {
			t.Fatalf("df %d claim = %q want %q", df, got, want)
		}
	}
}
