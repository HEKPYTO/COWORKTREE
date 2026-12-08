//go:build windows

package engine

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsEngine struct{}

type duplicateExtentsData struct {
	FileHandle   windows.Handle
	SourceOffset int64
	TargetOffset int64
	ByteCount    int64
}

func New() Engine { return windowsEngine{} }

func tryDuplicateExtents(src, dst string) error {
	sf, err := os.Open(src)
	if err != nil {
		return err
	}
	defer sf.Close()
	info, err := sf.Stat()
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("empty file")
	}
	df, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o666)
	if err != nil {
		return err
	}
	defer df.Close()
	if err := df.Truncate(info.Size()); err != nil {
		return err
	}
	data := duplicateExtentsData{
		FileHandle: windows.Handle(sf.Fd()),
		ByteCount:  info.Size(),
	}
	var returned uint32
	err = windows.DeviceIoControl(windows.Handle(df.Fd()), windows.FSCTL_DUPLICATE_EXTENTS_TO_FILE, (*byte)(unsafe.Pointer(&data)), uint32(unsafe.Sizeof(data)), nil, 0, &returned, nil)
	if err != nil {
		_ = df.Truncate(0)
		return err
	}
	return nil
}

func (windowsEngine) Probe(dst string) error {
	dir, err := probeTempDir(dst)
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	src := filepath.Join(dir, "src")
	payload := make([]byte, 4096)
	for i := range payload {
		payload[i] = byte(i)
	}
	if err := os.WriteFile(src, payload, 0o644); err != nil {
		return err
	}
	return tryDuplicateExtents(src, filepath.Join(dir, "dst"))
}

func (e windowsEngine) CloneFile(src, dst string, perm fs.FileMode) error {
	_, err := e.cloneFileMode(src, dst, perm)
	return err
}

func (e windowsEngine) CloneDirQualified(srcRoot, dstRoot string, rels []string) (Stats, error) {
	return cloneQualified(e, srcRoot, dstRoot, rels)
}

func (e windowsEngine) cloneFileMode(src, dst string, perm fs.FileMode) (Mode, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return Refused, err
	}
	atime, mtime := e.fileTimes(info)
	if err := tryDuplicateExtents(src, dst); err == nil {
		if err := finishClone(dst, perm, atime, mtime); err != nil {
			return FullCopy, err
		}
		return Reflinked, nil
	}
	if err := copyFullFile(src, dst, perm, atime, mtime); err != nil {
		return Refused, err
	}
	return FullCopy, nil
}

func (windowsEngine) hardlinkID(src string, info fs.FileInfo) (string, uint64, bool) {
	f, err := os.Open(src)
	if err != nil {
		return "", 0, false
	}
	defer f.Close()
	var by windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &by); err != nil {
		return "", 0, false
	}
	id := fmt.Sprintf("%d:%d:%d", by.VolumeSerialNumber, by.FileIndexHigh, by.FileIndexLow)
	return id, uint64(by.NumberOfLinks), true
}

func (windowsEngine) fileTimes(info fs.FileInfo) (time.Time, time.Time) {
	mtime := info.ModTime()
	return mtime, mtime
}
