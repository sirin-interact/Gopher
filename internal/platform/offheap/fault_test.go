//go:build !arenaheap

package offheap

import (
	"runtime/debug"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func faults(f func()) (fault bool) {
	defer debug.SetPanicOnFault(debug.SetPanicOnFault(true))
	work.Roomy(func() {
		defer func() { fault = recover() != nil }()
		f()
	})
	return fault
}

func TestMissingMemoryFaults(t *testing.T) {
	a := newArena(t, 8)
	var sink uint64
	if !faults(func() { sink += *(*uint64)(a.Base()) }) {
		t.Error("reference 0 is readable")
	}
	slot := a.Alloc(world.Slot16)
	if !faults(func() { sink += *(*uint64)(unsafe.Add(a.Base(), uintptr(slot)*unitSize+SlabSize)) }) {
		t.Error("a slab without slots is readable")
	}
	sink += *at(a, slot)
	slots := []world.Ref{slot}
	for range 2 * SlabSize / slotSizes[world.Slot16] {
		slots = append(slots, a.Alloc(world.Slot16))
	}
	for _, s := range slots {
		a.Free(s)
	}
	a.Reclaim()
	if !faults(func() { sink += *at(a, slots[len(slots)-1]) }) {
		t.Error("a slab is readable after it was given back")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if !faults(func() { sink += *at(a, slot) }) {
		t.Error("a slot is readable after Close")
	}
}

func TestLargestArena(t *testing.T) {
	a, err := New[world.Class, world.Ref](MaxLimit, nil)
	if err != nil {
		t.Fatal(err)
	}
	*at(a, a.Alloc(world.Slot4)) = 1
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}
