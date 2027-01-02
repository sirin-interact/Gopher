package mem

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Reserve takes 4 GiB of addresses. They cost nothing until Commit.
func Reserve() (*Space, error) {
	a, err := windows.VirtualAlloc(0, Size, windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	if err != nil {
		return nil, err
	}
	return &Space{*(*unsafe.Pointer)(unsafe.Pointer(&a))}, nil
}

// Commit makes a part usable. It is zero unless it was committed before. Arguments are multiples of 64 KiB.
func (s *Space) Commit(from, size uint32) error {
	_, err := windows.VirtualAlloc(uintptr(s.base)+uintptr(from), uintptr(size), windows.MEM_COMMIT, windows.PAGE_READWRITE)
	return err
}

// Decommit gives the memory of a part back. It is zero after the next Commit.
func (s *Space) Decommit(from, size uint32) error {
	return windows.VirtualFree(uintptr(s.base)+uintptr(from), uintptr(size), windows.MEM_DECOMMIT)
}

// Close ends the use of the space.
func (s *Space) Close() error { return windows.VirtualFree(uintptr(s.base), 0, windows.MEM_RELEASE) }

// Pages returns zeros that the collector of Go knows nothing about. They cost memory when they are written.
func Pages(n uintptr) ([]byte, error) {
	a, err := windows.VirtualAlloc(0, n, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if err != nil {
		return nil, err
	}
	return unsafe.Slice((*byte)(*(*unsafe.Pointer)(unsafe.Pointer(&a))), n), nil
}

// FreePages is the end of what Pages has returned.
func FreePages(b []byte) { windows.VirtualFree(uintptr(unsafe.Pointer(&b[0])), 0, windows.MEM_RELEASE) }
