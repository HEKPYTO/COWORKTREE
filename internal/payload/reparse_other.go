//go:build !windows

package payload

import "io/fs"

func hasReparse(string) bool {
	return false
}

func isReparse(string, fs.FileInfo) bool {
	return false
}
