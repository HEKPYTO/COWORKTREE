package lifecycle

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"coworktree/internal/gitx"
)

type PruneOptions struct {
	DryRun    bool
	Merged    bool
	HasAge    bool
	OlderThan time.Duration
	HasSize   bool
	MaxSize   int64
}

type PruneVerdict struct {
	Row
	Verdict string
	Reason  string
}

func parseAgeDuration(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		n, err := strconv.ParseInt(strings.TrimSuffix(s, "d"), 10, 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "w") {
		n, err := strconv.ParseInt(strings.TrimSuffix(s, "w"), 10, 64)
		if err != nil {
			return 0, err
		}
		return time.Duration(n) * 7 * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

func isPruneExtensionFlag(t string) bool {
	return t == "--merged" || t == "--older-than" || t == "--max-size" || strings.HasPrefix(t, "--older-than=") || strings.HasPrefix(t, "--max-size=")
}

func ParsePruneArgs(args []string) (PruneOptions, bool, error) {
	found := false
	for _, t := range args {
		if isPruneExtensionFlag(t) {
			found = true
		}
	}
	if !found {
		return PruneOptions{}, false, nil
	}
	var opts PruneOptions
	extension := false
	for i := 0; i != len(args); i++ {
		t := args[i]
		name, value, hasValue := t, "", false
		if strings.HasPrefix(t, "--older-than=") {
			name, value, hasValue = "--older-than", strings.TrimPrefix(t, "--older-than="), true
		} else if strings.HasPrefix(t, "--max-size=") {
			name, value, hasValue = "--max-size", strings.TrimPrefix(t, "--max-size="), true
		}
		switch name {
		case "--dry-run":
			opts.DryRun = true
		case "--merged":
			opts.Merged = true
			extension = true
		case "--older-than":
			extension = true
			opts.HasAge = true
			if !hasValue {
				if i+1 >= len(args) {
					return PruneOptions{}, extension, fmt.Errorf("--older-than needs a value")
				}
				i++
				value = args[i]
			}
			d, err := parseAgeDuration(value)
			if err != nil {
				return PruneOptions{}, extension, fmt.Errorf("--older-than %q: %w", value, err)
			}
			if 0 >= d {
				return PruneOptions{}, extension, fmt.Errorf("--older-than must be positive")
			}
			opts.OlderThan = d
		case "--max-size":
			extension = true
			opts.HasSize = true
			if !hasValue {
				if i+1 >= len(args) {
					return PruneOptions{}, extension, fmt.Errorf("--max-size needs a value")
				}
				i++
				value = args[i]
			}
			n, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return PruneOptions{}, extension, fmt.Errorf("--max-size %q: %w", value, err)
			}
			if 0 > n {
				return PruneOptions{}, extension, fmt.Errorf("--max-size must not be negative")
			}
			opts.MaxSize = n
		default:
			return PruneOptions{}, extension, fmt.Errorf("unknown prune flag %q", t)
		}
	}
	return opts, extension, nil
}

func HasPruneExtension(args []string) bool {
	if len(args) == 0 || args[0] != "prune" {
		return false
	}
	for _, t := range args[1:] {
		if isPruneExtensionFlag(t) {
			return true
		}
	}
	return false
}

func EvaluatePrune(ctx context.Context, dir string, opts PruneOptions, now time.Time) ([]PruneVerdict, error) {
	rows, err := list(ctx, dir)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	mainRepo := gitx.New(rows[0].Path)
	type result struct {
		v       PruneVerdict
		include bool
		err     error
	}
	eval := func(row Row) result {
		v := PruneVerdict{Row: row}
		info, serr := os.Stat(row.Path)
		if serr != nil {
			v.Verdict = "refused"
			v.Reason = "missing"
			return result{v: v, include: true}
		}
		if row.Locked {
			v.Verdict = "refused"
			v.Reason = "locked"
			return result{v: v, include: true}
		}
		status, serr := gitx.New(row.Path).Output(ctx, "status", "--porcelain")
		if serr != nil {
			return result{err: serr}
		}
		if strings.TrimSpace(string(status)) != "" {
			v.Verdict = "refused"
			v.Reason = "dirty"
			return result{v: v, include: true}
		}
		var fails []string
		var matched []string
		if opts.HasAge {
			if now.Sub(info.ModTime()) >= opts.OlderThan {
				matched = append(matched, "age")
			} else {
				fails = append(fails, "age")
			}
		}
		if opts.Merged {
			merged := false
			if row.Head != "" {
				merged, serr = mainRepo.IsAncestor(ctx, row.Head)
				if serr != nil {
					return result{err: serr}
				}
			}
			if merged {
				matched = append(matched, "merged")
			} else {
				fails = append(fails, "merged")
			}
		}
		if opts.HasSize {
			if row.Disk >= opts.MaxSize {
				matched = append(matched, "size")
			} else {
				fails = append(fails, "size")
			}
		}
		if len(fails) != 0 {
			v.Verdict = "excluded"
			v.Reason = strings.Join(fails, ",")
		} else {
			v.Verdict = "candidate"
			v.Reason = strings.Join(matched, ",")
			if v.Reason == "" {
				v.Reason = "dry-run"
			}
		}
		return result{v: v, include: true}
	}
	results := make([]result, len(rows))
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i, row := range rows {
		if i == 0 || row.Bare {
			continue
		}
		wg.Add(1)
		go func(i int, row Row) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = eval(row)
		}(i, row)
	}
	wg.Wait()
	var verdicts []PruneVerdict
	for i := range rows {
		if results[i].err != nil {
			return nil, results[i].err
		}
		if results[i].include {
			verdicts = append(verdicts, results[i].v)
		}
	}
	return verdicts, nil
}

func FormatPrune(verdicts []PruneVerdict) string {
	var b strings.Builder
	b.WriteString("path\tverdict\treason\tapparent_bytes\tdisk_bytes\n")
	for _, v := range verdicts {
		fmt.Fprintf(&b, "%s\t%s\t%s\t%d\t%d\n", v.Path, v.Verdict, v.Reason, v.Apparent, v.Disk)
	}
	return b.String()
}
