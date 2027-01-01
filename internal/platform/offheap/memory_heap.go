//go:build arenaheap

package offheap

import (
	"errors"
	"os"
	"unsafe"
)

// The race detector only watches Go memory, so this variant keeps the slots there.
type private struct{}

func (private) reserve(_, size uintptr) (unsafe.Pointer, error) {
	return unsafe.Pointer(unsafe.SliceData(make([]uint64, size/8))), nil
}

func (private) commit(unsafe.Pointer, uintptr) error { return nil }

func (private) decommit(p unsafe.Pointer, size uintptr) error {
	clear(unsafe.Slice((*byte)(p), size))
	return nil
}

func (private) used(_, _ unsafe.Pointer) {}

func (private) file() *os.File { return nil }
func (private) close() error   { return nil }

// shared is missing, because no other process can read the Go heap.
type shared struct{ private }

func (*shared) reserve(_, _ uintptr) (unsafe.Pointer, error) { return nil, errors.ErrUnsupported }
