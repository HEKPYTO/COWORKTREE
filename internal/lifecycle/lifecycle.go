package lifecycle

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"coworktree/internal/gitx"
)

type Row struct {
	Path     string
	Head     string
	Branch   string
	Detached bool
	Bare     bool
	Locked   bool
	Apparent int64
	Disk     int64
}

func (r Row) Label() string {
	if r.Bare {
		return "bare"
	}
	if r.Branch != "" {
		return r.Branch
	}
	if r.Detached {
		if len(r.Head) >= 7 {
			return "detached:" + r.Head[:7]
		}
		return "detached"
	}
	if len(r.Head) >= 7 {
		return r.Head[:7]
	}
	return "-"
}

func ParsePorcelainZ(data []byte) []Row {
	var rows []Row
	var cur Row
	flush := func() {
		if cur.Path != "" {
			rows = append(rows, cur)
		}
		cur = Row{}
	}
	for _, rec := range strings.Split(string(data), "\x00") {
		if rec == "" {
			flush()
			continue
		}
		switch {
		case strings.HasPrefix(rec, "worktree "):
			cur.Path = rec[len("worktree "):]
		case strings.HasPrefix(rec, "HEAD "):
			cur.Head = rec[len("HEAD "):]
		case strings.HasPrefix(rec, "branch "):
			ref := rec[len("branch "):]
			cur.Branch = strings.TrimPrefix(ref, "refs/heads/")
		case rec == "detached":
			cur.Detached = true
		case rec == "bare":
			cur.Bare = true
		case rec == "locked" || strings.HasPrefix(rec, "locked "):
			cur.Locked = true
		}
	}
	flush()
	return rows
}

func DirSizes(root string) (int64, int64) {
	var apparent, disk int64
	gitEntry := filepath.Join(root, ".git")
	var jobs []fs.DirEntry
	flush := func() {
		if len(jobs) == 0 {
			return
		}
		infos := make([]fs.FileInfo, len(jobs))
		errs := make([]error, len(jobs))
		workers := runtime.GOMAXPROCS(0) * 2
		if workers > len(jobs) {
			workers = len(jobs)
		}
		if workers > 1 {
			ch := make(chan int)
			var wg sync.WaitGroup
			for range workers {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for idx := range ch {
						infos[idx], errs[idx] = jobs[idx].Info()
					}
				}()
			}
			for idx := range jobs {
				ch <- idx
			}
			close(ch)
			wg.Wait()
		} else {
			for idx, d := range jobs {
				infos[idx], errs[idx] = d.Info()
			}
		}
		for idx := range jobs {
			if errs[idx] != nil {
				continue
			}
			apparent += infos[idx].Size()
			disk += diskBytes(infos[idx])
		}
		jobs = jobs[:0]
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == gitEntry {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		jobs = append(jobs, d)
		if len(jobs) >= 2048 {
			flush()
		}
		return nil
	})
	flush()
	return apparent, disk
}

func List(ctx context.Context, dir string) ([]Row, error) {
	return list(ctx, dir)
}

func list(ctx context.Context, dir string) ([]Row, error) {
	out, err := gitx.New(dir).Output(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	rows := ParsePorcelainZ(out)
	workers := runtime.NumCPU()
	if workers < 1 {
		workers = 1
	}
	sem := make(chan struct{}, workers)
	var wg sync.WaitGroup
	for i := range rows {
		if rows[i].Bare {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rows[i].Apparent, rows[i].Disk = DirSizes(rows[i].Path)
		}(i)
	}
	wg.Wait()
	return rows, nil
}

func Format(rows []Row) string {
	var b strings.Builder
	b.WriteString("path\tbranch.head\tapparent_bytes\tdisk_bytes\n")
	for _, row := range rows {
		fmt.Fprintf(&b, "%s\t%s\t%d\t%d\n", row.Path, row.Label(), row.Apparent, row.Disk)
	}
	return b.String()

}
