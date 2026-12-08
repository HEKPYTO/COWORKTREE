//go:build darwin

package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type darwinEngine struct{}

func New() Engine { return darwinEngine{} }

func (darwinEngine) Probe(dst string) error {
	dir, err := probeTempDir(dst)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("probe"), 0o644); err != nil {
		return err
	}
	return unix.Clonefile(src, filepath.Join(dir, "dst"), unix.CLONE_NOFOLLOW)
}

func (e darwinEngine) CloneFile(src, dst string, perm fs.FileMode) error {
	_, err := e.cloneFileMode(src, dst, perm)
	return err
}

func (e darwinEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	return cloneQualified(e, srcRoot, dstRoot, rels)
}
func (darwinEngine) cloneDirMode(src, dst string) (Mode, error) {
	if err := unix.Clonefile(src, dst, unix.CLONE_NOFOLLOW); err != nil {
		_ = os.RemoveAll(dst)
		return FullCopy, err
	}
	return Reflinked, nil
}

func (e darwinEngine) cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return Refused, err
	}
	atime, mtime := e.fileTimes(info)
	if err := unix.Clonefile(src, dst, unix.CLONE_NOFOLLOW); err == nil {
		if err := finishClone(dst, perm, atime, mtime); err != nil {
			return FullCopy, err
		}
		return Reflinked, nil
	}
	if _, err := os.Lstat(dst); err == nil {
		os.Remove(dst)
	}
	if err := copyFullFile(src, dst, perm, atime, mtime); err != nil {
		return Refused, err
	}
	if err := copyXattrs(src, dst); err != nil {
		return FullCopy, err
	}
	return FullCopy, nil
}

func (darwinEngine) hardlinkID(src string, info fs.FileInfo) (string, uint64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", 0, false
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino), uint64(st.Nlink), true
}

func (darwinEngine) fileTimes(info fs.FileInfo) (time.Time, time.Time) {
	mtime := info.ModTime()
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return mtime, mtime
	}
	atime := time.Unix(st.Atimespec.Sec, st.Atimespec.Nsec)
	return atime, mtime
}
