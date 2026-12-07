//go:build windows

package storage

import "golang.org/x/sys/windows"

// freeBytes 返回 root 所在卷对当前调用者可用的字节数。
func (s *LocalStore) freeBytes() (uint64, error) {
	p, err := windows.UTF16PtrFromString(s.root)
	if err != nil {
		return 0, err
	}
	var freeToCaller, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(p, &freeToCaller, &total, &totalFree); err != nil {
		return 0, err
	}
	return freeToCaller, nil
}
