//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// cutoutFreeDisk returns the free bytes for this user on the disk of an existing folder.
func cutoutFreeDisk(dir string) (int64, bool) {
	p, e := syscall.UTF16PtrFromString(dir)
	if e != nil {
		return 0, false
	}
	var free int64
	ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), 0, 0)
	return free, ok != 0
}

// cutoutMemory returns the size of the main memory in bytes, 0 when unknown.
func cutoutMemory() uint64 {
	m := struct {
		length, load uint32
		sizes        [7]uint64
	}{length: 64}
	if ok, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); ok == 0 {
		return 0
	}
	return m.sizes[0]
}
