package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHashTreeEqual(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "src")
	dst := filepath.Join(root, "dst")
	mk := func(base, rel, content string) {
		p := filepath.Join(base, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk(src, "a.txt", "alpha\n")
	mk(dst, "a.txt", "alpha\n")
	mk(src, "sub/b.bin", "beta\n")
	mk(dst, "sub/b.bin", "beta\n")
	if !hashTreeEqual(src, dst) {
		t.Fatal("equal trees must match")
	}
	mk(dst, "sub/b.bin", "wrong\n")
	if hashTreeEqual(src, dst) {
		t.Fatal("differing content must fail")
	}
	mk(dst, "sub/b.bin", "beta\n")
	mk(src, "extra.txt", "extra\n")
	if hashTreeEqual(src, dst) {
		t.Fatal("missing counterpart must fail")
	}
}

func TestAggregateConcurrentAdds(t *testing.T) {
	results := []concurrentAdd{
		{
			m:      measuredRun{Seconds: time.Second, PeakRSSBytes: 100, PeakRSSRaw: 100, PeakRSSUnit: "bytes"},
			sample: RunSample{Tracked: 5, Payload: 7, StatusClean: true, WorkOK: true},
		},
		{
			m:      measuredRun{Seconds: time.Second, PeakRSSBytes: 200, PeakRSSRaw: 200, PeakRSSUnit: "bytes"},
			sample: RunSample{Tracked: 5, Payload: 7, StatusClean: true, WorkOK: false},
		},
	}
	sample, failures := aggregateConcurrentAdds(results, 1500*time.Millisecond, 4096)
	if failures != 1 {
		t.Fatalf("failures = %d, want 1", failures)
	}
	if sample.Seconds != 1500*time.Millisecond || sample.DFBytes != 4096 {
		t.Fatalf("batch sample = %+v", sample)
	}
	if sample.Tracked != 10 || sample.Payload != 14 || sample.PeakRSSBytes != 300 || sample.PeakRSSRaw != 300 {
		t.Fatalf("aggregate counts = %+v", sample)
	}
	if sample.WorkOK || !sample.StatusClean {
		t.Fatalf("aggregate correctness = %+v", sample)
	}
	if sample.PeakRSSUnit != "bytes" {
		t.Fatalf("rss unit = %q", sample.PeakRSSUnit)
	}
}
