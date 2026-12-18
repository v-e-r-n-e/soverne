//go:build linux || darwin

package main

import (
	"fmt"
	"golang.org/x/sys/unix"
	"os"
	"syscall"
)

func spaceInfo(p string) (int64, int64, error) {
	var st unix.Statfs_t
	if err := unix.Statfs(p, &st); err != nil {
		return 0, 0, err
	}
	unit := int64(st.Bsize)
	if unit <= 0 || unit > 1<<30 {
		return 0, 0, fmt.Errorf("unexpected filesystem allocation unit")
	}
	return int64(st.Bavail) * unit, unit, nil
}
func lock(f *os.File) error {
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return fmt.Errorf("cannot lock Library. Close other builders or check filesystem locking support (%w)", err)
	}
	return nil
}
func singleLink(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Nlink == 1
}

func sameDevice(a, b string) (bool, error) {
	var x, y unix.Stat_t
	if err := unix.Stat(a, &x); err != nil {
		return false, err
	}
	if err := unix.Stat(b, &y); err != nil {
		return false, err
	}
	return x.Dev == y.Dev, nil
}
