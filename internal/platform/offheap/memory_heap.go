//go:build arenaheap

package offheap

import "unsafe"

// The race detector only watches Go memory, so this variant keeps the slots there.
func reserve(size uintptr) (unsafe.Pointer, error) {
	return unsafe.Pointer(unsafe.SliceData(make([]uint64, size/8))), nil
}

func commit(unsafe.Pointer, uintptr) error { return nil }

func decommit(p unsafe.Pointer, size uintptr) error {
	clear(unsafe.Slice((*byte)(p), size))
	return nil
}
