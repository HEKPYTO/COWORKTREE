//go:build !windows

package gitx

import (
	"os"
	"syscall"
)

func statIno(info os.FileInfo) (uint64, bool) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Ino), true
}
