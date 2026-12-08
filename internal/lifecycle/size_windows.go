//go:build windows

package lifecycle

import "io/fs"

func diskBytes(info fs.FileInfo) int64 {
	return info.Size()
}
