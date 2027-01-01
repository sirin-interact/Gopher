//go:build !linux && !darwin && !arenaheap

package offheap

import (
	"errors"
	"unsafe"
)

// shared is missing. Windows has such memory, but takes none of it back before the end of the process.
type shared struct{ private }

func (*shared) reserve(_, _ uintptr) (unsafe.Pointer, error) { return nil, errors.ErrUnsupported }
