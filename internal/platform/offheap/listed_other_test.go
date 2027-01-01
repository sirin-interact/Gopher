//go:build (!linux && !darwin) || arenaheap

package offheap_test

import (
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// listedArena comes with a reader in the same memory, because no other can see it here.
func listedArena(t testing.TB, limit int64) (*offheap.Arena[world.Class, world.Ref], *world.Directory, *worldtest.Reader) {
	t.Helper()
	a, err := offheap.New[world.Class, world.Ref](limit, nil)
	if err != nil {
		t.Fatal(err)
	}
	size := world.DirectorySize(limit)
	front := unsafe.Slice((*byte)(unsafe.Pointer(unsafe.SliceData(make([]uint64, size/8)))), size)
	d, err := world.NewDirectory(front, a)
	if err != nil {
		t.Fatal(err)
	}
	// The first slab is never used, and there is one more behind the last.
	r, err := worldtest.NewReader(front, unsafe.Slice((*byte)(a.Base()), limit+2*offheap.SlabSize))
	if err != nil {
		t.Fatal(err)
	}
	return a, d, r
}
