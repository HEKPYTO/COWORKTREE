//go:build !darwin && !linux && !windows

package policy

func fsName(path string) string {
	return "unknown"
}
