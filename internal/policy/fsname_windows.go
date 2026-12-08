//go:build windows

package policy

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func fsName(path string) string {
	if path == "" {
		path = "."
	}
	dir := path
	for {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	rootPtr, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return "unknown"
	}
	var volBuf [261]uint16
	if err := windows.GetVolumePathName(rootPtr, &volBuf[0], uint32(len(volBuf))); err != nil {
		return "unknown"
	}
	volPtr, err := windows.UTF16PtrFromString(windows.UTF16ToString(volBuf[:]))
	if err != nil {
		return "unknown"
	}
	var nameBuf [32]uint16
	if err := windows.GetVolumeInformation(volPtr, nil, 0, nil, nil, nil, &nameBuf[0], uint32(len(nameBuf))); err != nil {
		return "unknown"
	}
	name := strings.ToLower(windows.UTF16ToString(nameBuf[:]))
	if name == "" {
		return "unknown"
	}
	return name
}
