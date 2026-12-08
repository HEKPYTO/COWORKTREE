//go:build darwin || linux

package engine

import (
	"bytes"

	"golang.org/x/sys/unix"
)

func copyXattrs(src, dst string) error {
	sz, err := unix.Llistxattr(src, nil)
	if err != nil || sz == 0 {
		return nil
	}
	buf := make([]byte, sz)
	n, err := unix.Llistxattr(src, buf)
	if err != nil {
		return nil
	}
	buf = buf[:n]
	for _, name := range bytes.Split(buf, []byte{0}) {
		if len(name) == 0 {
			continue
		}
		attr := string(name)
		vsz, err := unix.Lgetxattr(src, attr, nil)
		if err != nil {
			continue
		}
		val := make([]byte, vsz)
		got, err := unix.Lgetxattr(src, attr, val)
		if err != nil {
			continue
		}
		_ = unix.Lsetxattr(dst, attr, val[:got], 0)
	}
	return nil
}
