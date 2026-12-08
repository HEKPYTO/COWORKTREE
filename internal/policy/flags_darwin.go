//go:build darwin

package policy

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func hasImmutableFlags(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}
	return st.Flags&unix.UF_IMMUTABLE != 0 || st.Flags&unix.SF_IMMUTABLE != 0
}
