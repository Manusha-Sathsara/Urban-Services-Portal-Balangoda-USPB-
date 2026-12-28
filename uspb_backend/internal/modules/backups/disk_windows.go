//go:build windows

package backups

import (
	"fmt"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	kernel32DLL         = syscall.NewLazyDLL("kernel32.dll")
	procGetDiskFreeExW  = kernel32DLL.NewProc("GetDiskFreeSpaceExW")
)

// GetDiskUsage returns total, free, and used disk space for the filesystem containing path.
func GetDiskUsage(path string) (DiskUsage, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return DiskUsage{}, fmt.Errorf("resolve path for disk usage: %w", err)
	}
	ptr, err := syscall.UTF16PtrFromString(absPath)
	if err != nil {
		return DiskUsage{}, fmt.Errorf("encode path for disk usage: %w", err)
	}

	var freeAvailable, totalBytes, totalFree uint64
	r1, _, callErr := procGetDiskFreeExW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvailable)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return DiskUsage{}, fmt.Errorf("get disk usage for %s: %w", absPath, callErr)
	}

	var used uint64
	if totalBytes >= freeAvailable {
		used = totalBytes - freeAvailable
	}
	var usedPercent float64
	if totalBytes > 0 {
		usedPercent = (float64(used) / float64(totalBytes)) * 100
	}
	return DiskUsage{
		TotalBytes:  totalBytes,
		FreeBytes:   freeAvailable,
		UsedBytes:   used,
		UsedPercent: usedPercent,
	}, nil
}
