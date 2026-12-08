//go:build !windows

package main

import (
	"os/exec"
	"runtime"
	"strconv"
	"strings"
)

func freeBytes(dir string) (int64, error) {
	out, err := exec.Command("df", "-k", "-P", dir).Output()
	if err != nil {
		return 0, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return 0, errNoFreeBytes
	}
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) == 0 {
		return 0, errNoFreeBytes
	}
	availIdx := len(fields) - 3
	if availIdx == 0 {
		return 0, errNoFreeBytes
	}
	kb, err := strconv.ParseInt(fields[availIdx], 10, 64)
	if err != nil {
		return 0, err
	}
	return kb * 1024, nil
}

func loadAverage() string {
	out, err := exec.Command("uptime").Output()
	if err != nil {
		return "unknown"
	}
	text := strings.TrimSpace(string(out))
	idx := strings.Index(text, "load average")
	if idx == -1 {
		return "unknown"
	}
	rest := text[idx+len("load average"):]
	rest = strings.TrimLeft(rest, "s: ")
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return "unknown"
	}
	return strings.Join(fields[:min(3, len(fields))], " ")
}

func coreCount() int {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("sysctl", "-n", "hw.ncpu").Output()
		if err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && n > 0 {
				return n
			}
		}
	case "linux":
		out, err := exec.Command("nproc").Output()
		if err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && n > 0 {
				return n
			}
		}
	}
	return runtime.NumCPU()
}
