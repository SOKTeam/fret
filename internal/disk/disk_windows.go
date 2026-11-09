//go:build windows

package disk

import (
	"syscall"
	"unsafe"
)

var getDiskFreeSpaceEx = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

// Of returns the space of the volume holding path.
func Of(path string) (Space, error) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return Space{}, err
	}
	var free, total, totalFree uint64
	r, _, callErr := getDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&free)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r == 0 {
		return Space{}, callErr
	}
	return Space{Free: free, Total: total}, nil
}
