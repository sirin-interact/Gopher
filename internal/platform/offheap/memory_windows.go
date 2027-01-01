//go:build !arenaheap

package offheap

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// private is memory of this process alone.
type private struct{}

func (private) reserve(_, size uintptr) (unsafe.Pointer, error) {
	address, err := windows.VirtualAlloc(0, size, windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	return *(*unsafe.Pointer)(unsafe.Pointer(&address)), err
}

func (private) commit(p unsafe.Pointer, size uintptr) error {
	_, err := windows.VirtualAlloc(uintptr(p), size, windows.MEM_COMMIT, windows.PAGE_READWRITE)
	return err
}

func (private) decommit(p unsafe.Pointer, size uintptr) error {
	return windows.VirtualFree(uintptr(p), size, windows.MEM_DECOMMIT)
}

func (private) used(_, _ unsafe.Pointer) {}

func (private) file() *os.File { return nil }
func (private) close() error   { return nil }
