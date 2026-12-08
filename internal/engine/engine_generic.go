//go:build !darwin && !linux && !windows

package engine

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

type genericEngine struct{}

func New() Engine { return genericEngine{} }

func (genericEngine) Probe(dst string) error {
	return errors.New("reflink unsupported on this platform")
}

func (e genericEngine) CloneFile(src, dst string, perm fs.FileMode) error {
	_, err := e.cloneFileMode(src, dst, perm)
	return err
}

func (e genericEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	return cloneQualified(e, srcRoot, dstRoot, rels)
}

func (e genericEngine) cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return Refused, err
	}
	atime, mtime := e.fileTimes(info)
	if err := copyFullFile(src, dst, perm, atime, mtime); err != nil {
		return Refused, err
	}
	return FullCopy, nil
}

func (genericEngine) hardlinkID(src string, info fs.FileInfo) (string, uint64, bool) {
	return "", 0, false
}

func (genericEngine) fileTimes(info fs.FileInfo) (time.Time, time.Time) {
	mtime := info.ModTime()
	return mtime, mtime
}
