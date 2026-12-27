//go:build !arenaheap

package offheap

import (
	"runtime/debug"
	"testing"
	"unsafe"
)

func faults(f func()) (fault bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	defer func() { fault = recover() != nil }()
	f()
	return false
}

func TestMissingMemoryFaults(t *testing.T) {
	a := newArena(t, 8)
	var sink uint64
	if !faults(func() { sink += *(*uint64)(a.Base()) }) {
		t.Error("reference 0 is readable")
	}
	slot := a.Alloc(3)
	if !faults(func() { sink += *(*uint64)(unsafe.Add(a.Base(), uintptr(slot)*unitSize+SlabSize)) }) {
		t.Error("a slab without slots is readable")
	}
	sink += *at(a, slot)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if !faults(func() { sink += *at(a, slot) }) {
		t.Error("a slot is readable after Close")
	}
}
