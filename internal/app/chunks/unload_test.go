package chunks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Every world has its own delay, so the chunks of one that keeps them for hours must not hold back the others.
func TestAPatientWorldDoesNotKeepTheChunksOfOthers(t *testing.T) {
	f := open(t)
	f.opt.Linger = func(d *world.Dimension) int {
		if d == f.level(1).Dim {
			return 100_000
		}
		return 5
	}
	here := geom.ChunkPos{}
	patient, usual := f.Ticket(f.level(1), here, 0, -1), f.Ticket(f.level(0), here, 0, -1)
	f.until("both chunks", func() bool { return f.in(here) && f.level(1).Blocks.Column(here) != nil })
	patient.Release()
	f.tick()
	usual.Release()
	f.until("the chunk is gone", func() bool { return !f.in(here) })
	if f.level(1).Blocks.Column(here) == nil {
		t.Error("the other world has lost its chunk too early")
	}
}
