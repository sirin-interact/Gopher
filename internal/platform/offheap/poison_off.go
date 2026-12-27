//go:build !stale

package offheap

import "unsafe"

const poisonFreed = false

func poison(unsafe.Pointer, uintptr) {}
