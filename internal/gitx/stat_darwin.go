//go:build darwin

package gitx

import (
	"fmt"
	"os"
	"syscall"
)

func statForPatch(info os.FileInfo) (patchStat, error) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return patchStat{}, fmt.Errorf("%w: no darwin stat", errIndexUnsupported)
	}
	cs, cn, err := patchTimes(st.Ctimespec.Sec, st.Ctimespec.Nsec)
	if err != nil {
		return patchStat{}, err
	}
	ms, mn, err := patchTimes(st.Mtimespec.Sec, st.Mtimespec.Nsec)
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
