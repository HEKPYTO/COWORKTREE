//go:build windows

package gitx

import "os"

func statIno(info os.FileInfo) (uint64, bool) {
	return 0, false
}
