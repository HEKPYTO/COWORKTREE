package lifecycle

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"coworktree/internal/gitx"
)

type Row struct {
	Path     string
	Head     string
	Branch   string
	Detached bool
	Bare     bool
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
		}
	}
	flush()
	return rows
}

func DirSizes(root string) (int64, int64) {
	var apparent, disk int64
	gitEntry := filepath.Join(root, ".git")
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
		info, ierr := d.Info()
		if ierr != nil {
			return nil
		}
		apparent += info.Size()
		disk += diskBytes(info)
		return nil
	})
	return apparent, disk
}

func List(ctx context.Context, dir string) ([]Row, error) {
	out, err := gitx.New(dir).Output(ctx, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	rows := ParsePorcelainZ(out)
	for i := range rows {
		if rows[i].Bare {
			continue
		}
		rows[i].Apparent, rows[i].Disk = DirSizes(rows[i].Path)
	}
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
