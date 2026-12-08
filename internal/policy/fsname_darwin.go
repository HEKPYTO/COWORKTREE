//go:build darwin

package policy

import (
	"bytes"
	"strings"

	"golang.org/x/sys/unix"
)

func fsName(path string) string {
	if path == "" {
		path = "."
	}
	var buf unix.Statfs_t
	if err := unix.Statfs(path, &buf); err != nil {
		return "unknown"
	}
	name := strings.ToLower(strings.TrimSpace(string(bytes.TrimRight(buf.Fstypename[:], "\x00"))))
	if name == "" {
		return "unknown"
	}
	return name
}
