//go:build unix && !arenaheap

package offheap

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

const private = unix.MAP_PRIVATE | unix.MAP_ANON | unix.MAP_NORESERVE

// reserve aligns to slabs, so that the kernel can back one with a huge page.
func reserve(size uintptr) (unsafe.Pointer, error) {
	p, err := unix.MmapPtr(-1, 0, nil, size+SlabSize, unix.PROT_NONE, private)
	if err != nil {
		return nil, err
	}
	return unsafe.Add(p, -uintptr(p)%SlabSize), nil
}

func commit(p unsafe.Pointer, size uintptr) error {
	return unix.Mprotect(unsafe.Slice((*byte)(p), size), unix.PROT_READ|unix.PROT_WRITE)
}

// decommit maps fresh inaccessible memory over the old one, which frees it on every unix. madvise does not on macOS.
func decommit(p unsafe.Pointer, size uintptr) error {
	_, err := unix.MmapPtr(-1, 0, p, size, unix.PROT_NONE, private|unix.MAP_FIXED)
	return err
}
