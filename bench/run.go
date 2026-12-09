package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type RunSample struct {
	Round        int
	Seconds      time.Duration
	DFBytes      int64
	PeakRSSBytes int64
	PeakRSSRaw   int64
	PeakRSSUnit  string
	Tracked      int64
	Payload      int64
	StatusClean  bool
	WorkOK       bool
	Error        string
}

type concurrentAdd struct {
	m      measuredRun
	sample RunSample
	dest   string
	branch string
}

type SideResult struct {
	Name          string
	Binary        string
	NotRun        bool
	PayloadPlaced bool
	Samples       []RunSample
	Errors        int
	Error         string
	StatusClean   bool
}

func execCmd(dir string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, out)
	}
	return nil
}

func countRegular(root string) int64 {
	var count int64
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			count++
		}
		return nil
	})
	return count
}

func hashFile(path string) ([32]byte, error) {
	var sum [32]byte
	f, err := os.Open(path)
	if err != nil {
		return sum, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return sum, err
	}
	copy(sum[:], h.Sum(nil))
	return sum, nil
}

func hashEqual(a string, b string) bool {
	ha, err := hashFile(a)
	if err != nil {
		return false
	}
	hb, err := hashFile(b)
	if err != nil {
		return false
	}
	return ha == hb
}

func resolveBinary(path string) bool {
	if path == "" {
		return false
	}
	if strings.Contains(path, "/") {
		info, err := os.Stat(path)
		return err == nil && !info.IsDir()
	}
	_, err := exec.LookPath(path)
	return err == nil
}

func gitVersion() string {
	out, err := exec.Command("git", "--version").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}

func goVersion() string {
	out, err := exec.Command("go", "version").Output()
	if err == nil {
		return strings.TrimSpace(string(out))
	}
	return runtime.Version()
}

func runTimedRetry(src string, dest string, branch string, side string, ours string, oracle string) measuredRun {
	var m measuredRun
	for range 3 {
		m = runTimedSide(src, dest, branch, side, ours, oracle)
		if m.Err == nil || !strings.Contains(m.Err.Error(), "fork/exec") {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	return m
}

func runTimedSide(src string, dest string, branch string, side string, ours string, oracle string) measuredRun {
	switch side {
	case "native":
		return runMeasured(src, "git", "worktree", "add", "-b", branch, dest)
	case "copy":
		start := time.Now()
		err := runCopySide(src, dest, branch)
		return measuredRun{Seconds: time.Since(start), PeakRSSUnit: rssUnit(), Err: err}
	case "ours":
		return runMeasured(src, ours, "add", "-b", branch, dest)
	case "oracle":
		return runMeasured(src, oracle, "add", "-b", branch, dest)
	}
	return measuredRun{Err: fmt.Errorf("unknown side %s", side)}
}

func runCopySide(src string, dest string, branch string) error {
	if err := execCmd(src, "git", "worktree", "add", "--no-checkout", "-b", branch, dest); err != nil {
		return err
	}
	var cpArgs []string
	switch runtime.GOOS {
	case "darwin":
		cpArgs = []string{"-c", "-R"}
	case "linux":
		cpArgs = []string{"--reflink=auto", "-a"}
	default:
		return fmt.Errorf("copy side not run on %s", runtime.GOOS)
	}
	args := append(append([]string{}, cpArgs...), filepath.Join(src, "src"), dest)
	if err := execCmd(src, "cp", args...); err != nil {
		return err
	}
	return execCmd(src, "git", "-C", dest, "reset", "--hard", "HEAD")
}

func cleanupWorktree(src string, dest string, branch string) {
	_ = execCmd(src, "git", "worktree", "remove", "--force", dest)
	if _, err := os.Stat(dest); err == nil {
		_ = os.RemoveAll(dest)
		_ = execCmd(src, "git", "worktree", "prune")
	}
	_ = execCmd(src, "git", "branch", "-D", branch)
}

func expectedPayloadFor(side string, cfg FixtureConfig) int64 {
	if side == "oracle" || side == "ours" {
		return ExpectedPayloadRegular(cfg)
	}
	return 0
}

func verifyRun(src string, dest string, side string, cfg FixtureConfig) RunSample {
	sample := RunSample{
		Tracked: countRegular(filepath.Join(dest, "src")),
		Payload: countRegular(filepath.Join(dest, "node_modules")),
	}
	cmd := exec.Command("git", "-C", dest, "status", "--porcelain")
	out, err := cmd.Output()
	sample.StatusClean = err == nil && len(strings.TrimSpace(string(out))) == 0
	ok := sample.StatusClean && sample.Tracked == int64(cfg.Tracked)
	ok = ok && sample.Payload == expectedPayloadFor(side, cfg)
	if cfg.Tracked > 0 {
		ok = ok && hashTreeEqual(filepath.Join(src, "src"), filepath.Join(dest, "src"))
	}
	if expectedPayloadFor(side, cfg) > 0 {
		ok = ok && hashTreeEqual(filepath.Join(src, "node_modules"), filepath.Join(dest, "node_modules"))
	}
	sample.WorkOK = ok
	if !ok {
		_, destErr := os.Lstat(dest)
		sample.Error = fmt.Sprintf("tracked=%d/%d payload=%d/%d status_clean=%v dest=%v", sample.Tracked, cfg.Tracked, sample.Payload, expectedPayloadFor(side, cfg), sample.StatusClean, destErr)
	}
	return sample
}
func hashTreeEqual(srcDir, dstDir string) bool {
	equal := true
	err := filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			equal = false
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, rerr := filepath.Rel(srcDir, path)
		if rerr != nil {
			equal = false
			return rerr
		}
		if !hashEqual(path, filepath.Join(dstDir, rel)) {
			equal = false
			return fmt.Errorf("hash mismatch at %s", rel)
		}
		return nil
	})
	return equal && err == nil
}

func roundOrder[T any](items []T, round int) []T {
	out := make([]T, len(items))
	if round%2 == 0 {
		copy(out, items)
		return out
	}
	for i, v := range items {
		out[len(items)-1-i] = v
	}
	return out
}

func aggregateConcurrentAdds(results []concurrentAdd, elapsed time.Duration, dfBytes int64) (RunSample, int) {
	sample := RunSample{
		Seconds:     elapsed,
		DFBytes:     dfBytes,
		StatusClean: 0 < len(results),
		WorkOK:      0 < len(results),
	}
	failures := 0
	for i, r := range results {
		if i == 0 {
			sample.PeakRSSUnit = r.m.PeakRSSUnit
		}
		sample.Tracked += r.sample.Tracked
		sample.Payload += r.sample.Payload
		sample.PeakRSSBytes += r.m.PeakRSSBytes
		sample.PeakRSSRaw += r.m.PeakRSSRaw
		if !r.sample.StatusClean {
			sample.StatusClean = false
		}
		if r.m.Err != nil {
			failures++
			sample.WorkOK = false
			if sample.Error == "" {
				sample.Error = r.m.Err.Error()
			}
			continue
		}
		if !r.sample.WorkOK {
			failures++
			sample.WorkOK = false
			if sample.Error == "" {
				sample.Error = r.sample.Error
			}
		}
	}
	return sample, failures
}

func collectRuns(src string, cfg FixtureConfig, sides []SideResult, ours string, oracle string, warmup int, runs int, tmpRoot string) []SideResult {
	results := make([]SideResult, len(sides))
	copy(results, sides)
	runsDir := filepath.Join(tmpRoot, "runs")
	_ = os.MkdirAll(runsDir, 0o755)
	indexOf := func(name string) int {
		for i := range results {
			if results[i].Name == name {
				return i
			}
		}
		return -1
	}
	var active []string
	for i := range results {
		if !results[i].NotRun {
			active = append(active, results[i].Name)
		}
	}
	runOnce := func(side string, tag string, n int, record bool) {
		idx := indexOf(side)
		fail := func(count int) {
			if record {
				results[idx].Errors += count
			}
		}
		before, err := freeBytes(runsDir)
		if err != nil {
			fail(1)
			return
		}
		if cfg.Adds <= 1 {
			branch := fmt.Sprintf("bench-%s-%s%d", side, tag, n)
			dest := filepath.Join(runsDir, fmt.Sprintf("%s-%s%d", side, tag, n))
			m := runTimedRetry(src, dest, branch, side, ours, oracle)
			if m.Err != nil {
				results[idx].Error = m.Err.Error()
				fail(1)
				cleanupWorktree(src, dest, branch)
				return
			}
			after, err := freeBytes(runsDir)
			if err != nil {
				fail(1)
				cleanupWorktree(src, dest, branch)
				return
			}
			sample := verifyRun(src, dest, side, cfg)
			sample.Round = n
			sample.Seconds = m.Seconds
			sample.DFBytes = before - after
			sample.PeakRSSBytes = m.PeakRSSBytes
			sample.PeakRSSRaw = m.PeakRSSRaw
			sample.PeakRSSUnit = m.PeakRSSUnit
			if record {
				results[idx].Samples = append(results[idx].Samples, sample)
				if !sample.WorkOK {
					fail(1)
				}
			}
			cleanupWorktree(src, dest, branch)
			return
		}
		outcomes := make([]concurrentAdd, cfg.Adds)
		start := make(chan struct{})
		var wg sync.WaitGroup
		batchStart := time.Now()
		for k := range outcomes {
			wg.Add(1)
			go func(k int) {
				defer wg.Done()
				<-start
				branch := fmt.Sprintf("bench-%s-%s%d-%d", side, tag, n, k)
				dest := filepath.Join(runsDir, fmt.Sprintf("%s-%s%d-%d", side, tag, n, k))
				m := runTimedRetry(src, dest, branch, side, ours, oracle)
				outcomes[k] = concurrentAdd{m: m, dest: dest, branch: branch}
				if m.Err != nil {
					outcomes[k].sample.WorkOK = false
					outcomes[k].sample.Error = m.Err.Error()
					return
				}
				s := verifyRun(src, dest, side, cfg)
				s.Round = n
				s.Seconds = m.Seconds
				outcomes[k].sample = s
			}(k)
		}
		close(start)
		wg.Wait()
		elapsed := time.Since(batchStart)
		after, err := freeBytes(runsDir)
		sample, failures := aggregateConcurrentAdds(outcomes, elapsed, before-after)
		sample.Round = n
		if err != nil {
			failures++
		}
		if record {
			results[idx].Samples = append(results[idx].Samples, sample)
			fail(failures)
		}
		for _, o := range outcomes {
			cleanupWorktree(src, o.dest, o.branch)
		}
	}
	for w := range make([]struct{}, warmup) {
		for _, side := range roundOrder(active, w) {
			runOnce(side, "w", w, false)
		}
	}
	for i := range results {
		results[i].StatusClean = false
	}
	for r := range make([]struct{}, runs) {
		for _, side := range roundOrder(active, r) {
			runOnce(side, "r", r, true)
		}
	}
	for i := range results {
		results[i].StatusClean = allStatusClean(results[i].Samples)
	}
	return results
}

func allStatusClean(samples []RunSample) bool {
	if len(samples) == 0 {
		return false
	}
	for _, s := range samples {
		if !s.StatusClean {
			return false
		}
	}
	return true
}
