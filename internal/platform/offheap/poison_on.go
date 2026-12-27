//go:build stale

package offheap

import "unsafe"

const poisonFreed = true

// poison makes a mistaken read of a freed slot visible.
func poison(slot unsafe.Pointer, size uintptr) {
	b := unsafe.Slice((*uint64)(slot), size/8)
	for i := range b {
		b[i] = ^uint64(0)
	}
}
