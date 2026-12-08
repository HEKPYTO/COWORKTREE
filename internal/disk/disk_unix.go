//go:build !windows

package disk

import "golang.org/x/sys/unix"

func Free(path string) (uint64, error) {
	var buf unix.Statfs_t
	if err := unix.Statfs(path, &buf); err != nil {
		return 0, err
	}
	return uint64(buf.Bavail) * uint64(buf.Bsize), nil
}
