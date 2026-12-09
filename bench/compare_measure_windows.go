package main

import (
	"bytes"
	"fmt"
	"os/exec"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

type measuredRun struct {
	Seconds      time.Duration
	PeakRSSBytes int64
	PeakRSSRaw   int64
	PeakRSSUnit  string
	Err          error
	Output       string
}

func rssUnit() string { return "bytes" }

func rssMethodText() string {
	return "child max RSS captured on every timed add sample per side (no separate one-off add); sampled peak working set via psapi GetProcessMemoryInfo polled every 1ms while child runs (windows has no rusage); bytes; may miss sub-ms peaks, same method both sides; reported as per-side median and paired ratio"
}

var (
	compareKernel32      = syscall.NewLazyDLL("kernel32.dll")
	compareOpenProcess   = compareKernel32.NewProc("OpenProcess")
	comparePsapi         = syscall.NewLazyDLL("psapi.dll")
	compareGetProcessMem = comparePsapi.NewProc("GetProcessMemoryInfo")
	processQueryInfo     = uintptr(0x1000)
	processVMRead        = uintptr(0x0010)
)

type processMemoryCounters struct {
	CB                      uint32
	PageFaultCount          uint32
	PeakWorkingSetSize      uintptr
	WorkingSetSize          uintptr
	QuotaPeakPagedPoolUsage uintptr
	QuotaPagedPoolUsage     uintptr
	QuotaPeakNonPagedPool   uintptr
	QuotaNonPagedPool       uintptr
	PagefileUsage           uintptr
	PeakPagefileUsage       uintptr
}

func peakWorkingSetBytes(pid int) int64 {
	h, _, _ := compareOpenProcess.Call(processQueryInfo|processVMRead, 0, uintptr(pid))
	if h == 0 {
		return 0
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var pmc processMemoryCounters
	pmc.CB = uint32(unsafe.Sizeof(pmc))
	r, _, _ := compareGetProcessMem.Call(h, uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.CB))
	if r == 0 {
		return 0
	}
	return int64(pmc.PeakWorkingSetSize)
}

func runMeasured(dir, name string, args ...string) measuredRun {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	m := measuredRun{PeakRSSUnit: rssUnit()}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		m.Seconds = time.Since(start)
		m.Err = fmt.Errorf("%w: %s", err, out.String())
		m.Output = out.String()
		return m
	}
	var mu sync.Mutex
	var waitErr error
	var finished uint32
	go func() {
		e := cmd.Wait()
		mu.Lock()
		waitErr = e
		mu.Unlock()
		atomic.StoreUint32(&finished, 1)
	}()
	for atomic.LoadUint32(&finished) == 0 {
		if ws := peakWorkingSetBytes(cmd.Process.Pid); ws > m.PeakRSSBytes {
			m.PeakRSSBytes = ws
		}
		time.Sleep(time.Millisecond)
	}
	mu.Lock()
	m.Err = waitErr
	mu.Unlock()
	if m.Err != nil {
		m.Err = fmt.Errorf("%w: %s", m.Err, out.String())
	}
	m.Output = out.String()
	m.PeakRSSRaw = m.PeakRSSBytes
	m.Seconds = time.Since(start)
	return m
}
