package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func copySide() SideResult {
	switch runtime.GOOS {
	case "darwin":
		if path, err := exec.LookPath("cp"); err == nil {
			return SideResult{Name: "copy", Binary: "cp -c -R (" + path + ")"}
		}
	case "linux":
		if path, err := exec.LookPath("cp"); err == nil {
			return SideResult{Name: "copy", Binary: "cp --reflink=auto -a (" + path + ")"}
		}
	}
	return SideResult{Name: "copy", Binary: "not run", NotRun: true}
}

func oracleSide(path string) SideResult {
	if !resolveBinary(path) {
		return SideResult{Name: "oracle", Binary: "not run", NotRun: true, PayloadPlaced: true}
	}
	label := path
	if sum, err := hashFile(path); err == nil {
		label = fmt.Sprintf("%s sha256:%x", path, sum)
	}
	return SideResult{Name: "oracle", Binary: label, PayloadPlaced: true}
}

func regenCommand(runs int, warmup int, ours string, oracle string, cfg FixtureConfig, out string) string {
	parts := []string{"go", "run", "./bench", fmt.Sprintf("-runs=%d", runs), fmt.Sprintf("-warmup=%d", warmup)}
	if ours != "" {
		parts = append(parts, "-ours="+ours)
	}
	if oracle != "" {
		parts = append(parts, "-oracle="+oracle)
	}
	parts = append(parts,
		fmt.Sprintf("-tracked=%d", cfg.Tracked),
		fmt.Sprintf("-payload=%d", cfg.Payload),
		fmt.Sprintf("-tracked-bytes=%d", cfg.TrackedBytes),
		fmt.Sprintf("-payload-bytes=%d", cfg.PayloadBytes),
		fmt.Sprintf("-sparse-bytes=%d", cfg.SparseBytes),
	)
	if 0 < cfg.DeepDepth {
		parts = append(parts, fmt.Sprintf("-deep-depth=%d", cfg.DeepDepth))
	}
	if 1 < cfg.Adds {
		parts = append(parts, fmt.Sprintf("-adds=%d", cfg.Adds))
	}
	if cfg.SizeMatrix {
		parts = append(parts, "-size-matrix")
	}
	if out != "" {
		parts = append(parts, "-out="+out)
	}
	return strings.Join(parts, " ")
}

func fixtureConfigError(cfg FixtureConfig) string {
	checks := []struct {
		name string
		bad  bool
	}{
		{"-tracked must be >= 1", 1 > cfg.Tracked},
		{"-payload must be >= 1", 1 > cfg.Payload},
		{"-tracked-bytes must be >= 0", 0 > cfg.TrackedBytes},
		{"-payload-bytes must be >= 0", 0 > cfg.PayloadBytes},
		{"-sparse-bytes must be >= 0", 0 > cfg.SparseBytes},
		{"-deep-depth must be >= 0", 0 > cfg.DeepDepth},
		{"-adds must be >= 1", 1 > cfg.Adds},
	}
	for _, check := range checks {
		if check.bad {
			return check.name
		}
	}
	return ""
}

func main() {
	cfg := DefaultFixtureConfig()
	runs := flag.Int("runs", 10, "timed runs per side")
	warmup := flag.Int("warmup", 2, "warmup runs per side, discarded")
	ours := flag.String("ours", "", "path to ours binary (for example /tmp/git-coworktree-test/git-coworktree)")
	oracle := flag.String("oracle", "", "path to oracle binary")
	out := flag.String("out", "", "results file path (default bench/results-DATE-OS.md)")
	flag.IntVar(&cfg.Tracked, "tracked", cfg.Tracked, "tracked file count")
	flag.IntVar(&cfg.Payload, "payload", cfg.Payload, "payload file count")
	compare := flag.Bool("compare", false, "Compare mode: ours-vs-oracle ratios, one-number stdout, detail to -json")
	jsonOut := flag.String("json", "", "Compare mode JSON detail path (default compare.json)")
	flag.Int64Var(&cfg.TrackedBytes, "tracked-bytes", cfg.TrackedBytes, "bytes per tracked file")
	flag.Int64Var(&cfg.PayloadBytes, "payload-bytes", cfg.PayloadBytes, "bytes per payload file")
	flag.Int64Var(&cfg.SparseBytes, "sparse-bytes", cfg.SparseBytes, "sparse file size")
	flag.IntVar(&cfg.DeepDepth, "deep-depth", cfg.DeepDepth, "nested directory levels for tracked files (0 keeps flat paths)")
	flag.IntVar(&cfg.Adds, "adds", cfg.Adds, "concurrent adds started per timed round")
	flag.BoolVar(&cfg.SizeMatrix, "size-matrix", cfg.SizeMatrix, "cycle tracked and payload file sizes over 0, 1, 4096, 131072, and 1048576 bytes")
	flag.Parse()
	if !(*runs > 0) {
		fmt.Fprintln(os.Stderr, "-runs must be positive")
		os.Exit(2)
	}
	if 0 > *warmup {
		fmt.Fprintln(os.Stderr, "-warmup must not be negative")
		os.Exit(2)
	}
	if msg := fixtureConfigError(cfg); msg != "" {
		fmt.Fprintln(os.Stderr, msg)
		os.Exit(2)
	}
	if *compare {
		jp := *jsonOut
		if jp == "" {
			jp = "compare.json"
		}
		os.Exit(runCompare(cfg, *runs, *warmup, *ours, *oracle, jp))
	}
	tmpRoot, err := os.MkdirTemp("", "coworktree-bench-*")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpRoot)
	src := filepath.Join(tmpRoot, "repo")
	if err := GenerateFixture(src, cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	gitPath, _ := exec.LookPath("git")
	gitLabel := gitVersion()
	if gitPath != "" {
		gitLabel = gitLabel + " (" + gitPath + ")"
	}
	oursSide := SideResult{Name: "ours", Binary: "not run", NotRun: true}
	if resolveBinary(*ours) {
		oursSide = SideResult{Name: "ours", Binary: *ours, PayloadPlaced: true}
	}
	sides := []SideResult{
		{Name: "native", Binary: gitLabel},
		copySide(),
		oursSide,
		oracleSide(*oracle),
	}
	freeStart, freeErr := freeBytes(tmpRoot)
	if freeErr != nil {
		fmt.Fprintf(os.Stderr, "free bytes at start: %v\n", freeErr)
	}
	loadBefore := loadAverage()
	results := collectRuns(src, cfg, sides, *ours, *oracle, *warmup, *runs, tmpRoot)
	loadAfter := loadAverage()
	now := time.Now()
	hostname, _ := os.Hostname()
	outPath := *out
	if outPath == "" {
		outPath = filepath.Join("bench", fmt.Sprintf("results-%s-%s.md", now.Format("20060102"), runtime.GOOS))
	}
	report := Report{
		Date:       now.Format("2006-01-02"),
		OS:         runtime.GOOS + "/" + runtime.GOARCH,
		Machine:    hostname,
		Cores:      coreCount(),
		LoadBefore: loadBefore,
		LoadAfter:  loadAfter,
		Git:        gitVersion(),
		Go:         goVersion(),
		FreeStart:  freeStart,
		Fixture:    cfg,
		Runs:       *runs,
		Warmup:     *warmup,
		Regen:      regenCommand(*runs, *warmup, *ours, *oracle, cfg, *out),
		Sides:      results,
	}
	text := FormatReport(report)
	if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Print(text)
	fmt.Fprintf(os.Stderr, "wrote %s\n", outPath)
}
