//go:build unix && !arenaheap

package offheap

import (
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

const anonymous = unix.MAP_PRIVATE | unix.MAP_ANON | unix.MAP_NORESERVE

// private is memory of this process alone.
type private struct{}

// reserve aligns to slabs, so that the kernel can back one with a huge page.
func (private) reserve(_, size uintptr) (unsafe.Pointer, error) {
	p, err := unix.MmapPtr(-1, 0, nil, size+SlabSize, unix.PROT_NONE, anonymous)
	if err != nil {
		return nil, err
	}
	return unsafe.Add(p, -uintptr(p)%SlabSize), nil
}

func (private) commit(p unsafe.Pointer, size uintptr) error {
	return unix.Mprotect(unsafe.Slice((*byte)(p), size), unix.PROT_READ|unix.PROT_WRITE)
}

// decommit maps fresh inaccessible memory over the old one, which frees it on every unix. madvise does not on macOS.
func (private) decommit(p unsafe.Pointer, size uintptr) error {
	_, err := unix.MmapPtr(-1, 0, p, size, unix.PROT_NONE, anonymous|unix.MAP_FIXED)
	return err
}

func (private) used(_, _ unsafe.Pointer) {}

func (private) file() *os.File { return nil }
func (private) close() error   { return nil }
