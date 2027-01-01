//go:build (linux || darwin) && !arenaheap

package offheap_test

import (
	"testing"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/domain/world/worldtest"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// listedArena comes with a reader that has mapped the memory for itself.
func listedArena(t testing.TB, limit int64) (*offheap.Arena[world.Class, world.Ref], *world.Directory, *worldtest.Reader) {
	t.Helper()
	a, err := offheap.NewShared[world.Class, world.Ref](limit, world.DirectorySize(limit), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := world.NewDirectory(a.Front(), a)
	if err != nil {
		t.Fatal(err)
	}
	f, size := a.File()
	b, err := unix.Mmap(int(f.Fd()), 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = unix.Munmap(b) })
	r, err := worldtest.NewReader(b[:len(a.Front())], b[len(a.Front()):])
	if err != nil {
		t.Fatal(err)
	}
	return a, d, r
}
