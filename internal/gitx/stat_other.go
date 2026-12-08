//go:build !darwin && !linux

package gitx

import "os"

func statForPatch(info os.FileInfo) (patchStat, error) {
	return patchStat{}, errIndexUnsupported
}
