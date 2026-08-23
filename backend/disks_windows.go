//go:build windows

package main

// 逻辑盘枚举 + 剩余空间(Windows 专用)。

import "golang.org/x/sys/windows"

type DiskInfo struct {
	Letter     string `json:"letter"`
	Label      string `json:"label"`
	TotalBytes uint64 `json:"totalBytes"`
	FreeBytes  uint64 `json:"freeBytes"`
	UsedBytes  uint64 `json:"usedBytes"`
}

// listDisks 枚举逻辑盘及其容量信息。
func listDisks() []DiskInfo {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	out := []DiskInfo{}
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		root := letter + "\\"
		ptr, _ := windows.UTF16PtrFromString(root)
		var free, total uint64
		if windows.GetDiskFreeSpaceEx(ptr, &free, &total, nil) != nil {
			continue
		}
		out = append(out, DiskInfo{
			Letter:     letter,
			Label:      letter,
			TotalBytes: total,
			FreeBytes:  free,
			UsedBytes:  total - free,
		})
	}
	return out
}
