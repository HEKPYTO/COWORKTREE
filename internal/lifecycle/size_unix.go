//go:build !windows

package lifecycle

import (
	"io/fs"
	"syscall"
)

func diskBytes(info fs.FileInfo) int64 {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	return st.Blocks * 512
}
