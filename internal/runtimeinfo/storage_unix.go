//go:build android || linux

package runtimeinfo

import "syscall"

func detectStorage(path string) (*StorageInfo, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return nil, err
	}
	blockSize := uint64(stat.Bsize)
	return &StorageInfo{
		TotalBytes:     uint64(stat.Blocks) * blockSize,
		AvailableBytes: uint64(stat.Bavail) * blockSize,
		FreeBytes:      uint64(stat.Bfree) * blockSize,
	}, nil
}
