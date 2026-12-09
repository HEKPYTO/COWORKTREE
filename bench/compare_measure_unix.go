//go:build !windows

package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

type measuredRun struct {
	Seconds      time.Duration
	PeakRSSBytes int64
	PeakRSSRaw   int64
	PeakRSSUnit  string
	Err          error
	Output       string
}

func rssUnit() string {
	if runtime.GOOS == "linux" {
		return "KiB"
	}
	return "bytes"
}

func rssMethodText() string {
	return "child max RSS captured on every timed add sample per side (no separate one-off add); child ru_maxrss via ProcessState.SysUsage().(*syscall.Rusage) after cmd.Run; raw unit " + rssUnit() + " on " + runtime.GOOS + " (darwin bytes, linux KiB), converted to bytes, raw recorded per sample; reported as per-side median and paired ratio"
}

func runMeasured(dir, name string, args ...string) measuredRun {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	start := time.Now()
	err := cmd.Run()
	m := measuredRun{Seconds: time.Since(start), PeakRSSUnit: rssUnit(), Output: out.String()}
	if err != nil {
		m.Err = fmt.Errorf("%w: %s", err, out.String())
	}
	if cmd.ProcessState != nil {
		if ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage); ok {
			m.PeakRSSRaw = ru.Maxrss
			m.PeakRSSBytes = maxrssToBytes(ru.Maxrss, runtime.GOOS)
		}
	}
	return m
}
