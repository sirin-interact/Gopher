package crypt

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

// fenced returns memory between two pages that nobody may touch.
func fenced(t testing.TB, pages int) []byte {
	const page = 4 << 10
	size := uintptr(pages+2) * page
	base, err := windows.VirtualAlloc(0, size, windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { windows.VirtualFree(base, 0, windows.MEM_RELEASE) })
	var old uint32
	for _, at := range []uintptr{base, base + size - page} {
		if err := windows.VirtualProtect(at, page, windows.PAGE_NOACCESS, &old); err != nil {
			t.Fatal(err)
		}
	}
	first := base + page // not memory of Go, so nothing moves or frees it
	return unsafe.Slice(*(**byte)(unsafe.Pointer(&first)), pages*page)
}
