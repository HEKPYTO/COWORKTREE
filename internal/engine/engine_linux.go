//go:build linux

package engine

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type linuxEngine struct{}

func New() Engine { return linuxEngine{} }

func (linuxEngine) Probe(dst string) error {
	dir, err := probeTempDir(dst)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	if err := os.WriteFile(src, []byte("probe"), 0o644); err != nil {
		return err
	}
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()
	df, err := os.Create(filepath.Join(dir, "dst"))
	if err != nil {
		return err
	}
	defer df.Close()
	return unix.IoctlFileClone(int(df.Fd()), int(sf.Fd()))
}

func (e linuxEngine) CloneFile(src, dst string, perm fs.FileMode) error {
	_, err := e.cloneFileMode(src, dst, perm)
	return err
}

func (e linuxEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	return cloneQualified(e, srcRoot, dstRoot, rels)
}

func (e linuxEngine) cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return Refused, err
	}
	atime, mtime := e.fileTimes(info)
	sf, err := os.Open(src)
	if err != nil {
		return Refused, err
	}
	defer sf.Close()
	df, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return Refused, err
	}
	if err := unix.IoctlFileClone(int(df.Fd()), int(sf.Fd())); err == nil {
		df.Close()
		if err := finishClone(dst, perm, atime, mtime); err != nil {
			return FullCopy, err
		}
		if err := copyXattrs(src, dst); err != nil {
			return FullCopy, err
		}
		return Reflinked, nil
	}
	if _, err := df.Seek(0, 0); err != nil {
		df.Close()
		return Refused, err
	}
	if err := df.Truncate(0); err != nil {
		df.Close()
		return Refused, err
	}
	if _, err := io.Copy(df, sf); err != nil {
		df.Close()
		return Refused, err
	}
	if err := df.Close(); err != nil {
		return Refused, err
	}
	if err := finishClone(dst, perm, atime, mtime); err != nil {
		return FullCopy, err
	}
	if err := copyXattrs(src, dst); err != nil {
		return FullCopy, err
	}
	return FullCopy, nil
}

func (linuxEngine) hardlinkID(src string, info fs.FileInfo) (string, uint64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", 0, false
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino), uint64(st.Nlink), true
}

func (linuxEngine) fileTimes(info fs.FileInfo) (time.Time, time.Time) {
	mtime := info.ModTime()
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return mtime, mtime
	}
	atime := time.Unix(st.Atim.Sec, st.Atim.Nsec)
	return atime, mtime
}
