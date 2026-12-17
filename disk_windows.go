package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func freeBytes(p string) (int64, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return 0, err
	}
	var free uint64
	if err = windows.GetDiskFreeSpaceEx(u, &free, nil, nil); err != nil {
		return 0, err
	}
	return int64(free), nil
}
func lock(f *os.File) error {
	if err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{}); err != nil {
		return fmt.Errorf("cannot lock Library. Close other builders or check filesystem locking support (%w)", err)
	}
	return nil
}
func singleLink(f *os.File) bool {
	var info windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) == nil && info.NumberOfLinks == 1
}

func smallFilesOnly(dir string) bool {
	u, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return false
	}
	var path [1024]uint16
	if windows.GetVolumePathName(u, &path[0], uint32(len(path))) != nil {
		return false
	}
	var name [64]uint16
	if windows.GetVolumeInformation(&path[0], nil, 0, nil, nil, nil, &name[0], uint32(len(name))) != nil {
		return false
	}
	t := windows.UTF16ToString(name[:])
	return t == "FAT32" || t == "FAT"
}
