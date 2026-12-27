//go:build !arenaheap

package offheap

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

func reserve(size uintptr) (unsafe.Pointer, error) {
	address, err := windows.VirtualAlloc(0, size, windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	return *(*unsafe.Pointer)(unsafe.Pointer(&address)), err
}

func commit(p unsafe.Pointer, size uintptr) error {
	_, err := windows.VirtualAlloc(uintptr(p), size, windows.MEM_COMMIT, windows.PAGE_READWRITE)
	return err
}

func decommit(p unsafe.Pointer, size uintptr) error {
	return windows.VirtualFree(uintptr(p), size, windows.MEM_DECOMMIT)
}
