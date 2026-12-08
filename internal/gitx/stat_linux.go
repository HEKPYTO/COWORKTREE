//go:build linux

package gitx

import (
	"fmt"
	"os"
	"syscall"
)

func statForPatch(info os.FileInfo) (patchStat, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return patchStat{}, fmt.Errorf("%w: no linux stat", errIndexUnsupported)
	}
	cs, cn, err := patchTimes(st.Ctim.Sec, st.Ctim.Nsec)
	if err != nil {
		return patchStat{}, err
	}
	ms, mn, err := patchTimes(st.Mtim.Sec, st.Mtim.Nsec)
	if err != nil {
		return patchStat{}, err
	}
	return patchStat{
		ctimeSec:  cs,
		ctimeNsec: cn,
		mtimeSec:  ms,
		mtimeNsec: mn,
		dev:       uint32(st.Dev),
		ino:       uint32(st.Ino),
		uid:       st.Uid,
		gid:       st.Gid,
		size:      uint64(info.Size()),
	}, nil
}
