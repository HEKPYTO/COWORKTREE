//go:build linux

package policy

import "golang.org/x/sys/unix"

func fsName(path string) string {
	if path == "" {
		path = "."
	}
	var buf unix.Statfs_t
	if err := unix.Statfs(path, &buf); err != nil {
		return "unknown"
	}
	switch buf.Type {
	case 0x9123683E:
		return "btrfs"
	case 0x58465342:
		return "xfs"
	case 0xEF53:
		return "ext4"
	case 0x1021994:
		return "tmpfs"
	case 0x794c7630:
		return "overlay"
	case 0x41504653:
		return "apfs"
	default:
		return "unknown"
	}
}
