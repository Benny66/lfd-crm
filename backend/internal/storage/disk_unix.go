//go:build !windows

package storage

import "syscall"

// freeBytes 返回 root 所在文件系统的可用字节数。
func (s *LocalStore) freeBytes() (uint64, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(s.root, &stat); err != nil {
		return 0, err
	}
	return stat.Bavail * uint64(stat.Bsize), nil
}
