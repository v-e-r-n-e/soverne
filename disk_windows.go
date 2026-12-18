package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"unsafe"
)

var diskFreeSpace = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetDiskFreeSpaceW")

func spaceInfo(p string) (int64, int64, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return 0, 0, err
	}
	var free uint64
	if err = windows.GetDiskFreeSpaceEx(u, &free, nil, nil); err != nil {
		return 0, 0, err
	}
	// GetDiskFreeSpaceEx accounts for quotas, while GetDiskFreeSpaceW
	// reports the allocation unit for the particular volume.
	var volume [1024]uint16
	if err := windows.GetVolumePathName(u, &volume[0], uint32(len(volume))); err != nil {
		return 0, 0, err
	}
	var sectors, bytesPerSector, available, total uint32
	ok, _, callErr := diskFreeSpace.Call(uintptr(unsafe.Pointer(&volume[0])),
		uintptr(unsafe.Pointer(&sectors)), uintptr(unsafe.Pointer(&bytesPerSector)),
		uintptr(unsafe.Pointer(&available)), uintptr(unsafe.Pointer(&total)))
	if ok == 0 {
		return 0, 0, callErr
	}
	unit := int64(sectors) * int64(bytesPerSector)
	if unit <= 0 || unit > 1<<30 {
		return 0, 0, fmt.Errorf("unexpected filesystem allocation unit")
	}
	return int64(free), unit, nil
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

func sameDevice(a, b string) (bool, error) {
	var ids [2]uint32
	for i, folder := range []string{a, b} {
		d, err := os.Open(folder)
		if err != nil {
			return false, err
		}
		var info windows.ByHandleFileInformation
		err = windows.GetFileInformationByHandle(windows.Handle(d.Fd()), &info)
		d.Close()
		if err != nil {
			return false, err
		}
		ids[i] = info.VolumeSerialNumber
	}
	return ids[0] == ids[1], nil
}
