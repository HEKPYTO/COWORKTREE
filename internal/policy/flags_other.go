//go:build !darwin

package policy

import "os"

func hasImmutableFlags(info os.FileInfo) bool {
	return false
}
