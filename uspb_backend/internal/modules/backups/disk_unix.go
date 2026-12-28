//go:build !windows

package backups

import (
	"fmt"
	"syscall"
)

// GetDiskUsage returns total, free, and used disk space for the filesystem containing path.
func GetDiskUsage(path string) (DiskUsage, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return DiskUsage{}, fmt.Errorf("get disk usage for %s: %w", path, err)
	}
	blockSize := uint64(stat.Bsize)
	total := stat.Blocks * blockSize
	free := stat.Bavail * blockSize
	var used uint64
	if total >= free {
		used = total - free
	}
	var usedPercent float64
	if total > 0 {
		usedPercent = (float64(used) / float64(total)) * 100
	}
	return DiskUsage{
		TotalBytes:  total,
		FreeBytes:   free,
		UsedBytes:   used,
		UsedPercent: usedPercent,
	}, nil
}
