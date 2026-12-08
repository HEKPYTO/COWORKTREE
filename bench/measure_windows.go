package main

import (
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var procGetDiskFreeSpaceExW = kernel32.NewProc("GetDiskFreeSpaceExW")

func freeBytes(dir string) (int64, error) {
	root := filepath.VolumeName(dir) + "\\"
	p, err := syscall.UTF16PtrFromString(root)
	if err != nil {
		return 0, err
	}
	var freeAvail uint64
	var totalFree uint64
	var total uint64
	r, _, callErr := procGetDiskFreeSpaceExW.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&totalFree)),
		uintptr(unsafe.Pointer(&total)),
	)
	if r == 0 {
		return 0, callErr
	}
	return int64(freeAvail), nil
}

func loadAverage() string {
	return "unknown"
}

func coreCount() int {
	return runtime.NumCPU()
}
