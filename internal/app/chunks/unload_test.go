package chunks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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

// TestChunksThatSomebodyWantsWhileTheyGo has a plugin that asks for a chunk again, or closes its world, when it hears that an entity goes.
func TestChunksThatSomebodyWantsWhileTheyGo(t *testing.T) {
	for _, keeps := range []bool{true, false} { // what has changed
		f := open(t)
		here := geom.ChunkPos{}
		hold := f.Ticket(f.level(0), here, 0, -1)
		f.until("the chunk", func() bool { return f.in(here) })
		f.mobs.Load(f.level(0), here, []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:cow")})
		f.heard.onUnload = func(*tick.Level, geom.ChunkPos, bool) bool { return keeps }
		var again *Ticket
		f.mobs.leaves = func(p geom.ChunkPos) {
			if p == here && again == nil {
				again = f.Ticket(f.level(0), here, 0, -1)
			}
		}
		hold.Release()
		f.until("the chunk goes", func() bool { return again != nil })
		f.until("the chunk comes back", func() bool { return f.in(here) })
		cows := 0
		if keeps {
			cows = 1
		}
		if n := len(f.mobs.Freeze(f.level(0), here)); n != cows {
			t.Errorf("with changes kept %t: %d cows", keeps, n)
		}
		again.Release()
		f.until("the chunk goes for good", func() bool { return !f.in(here) })
		must(t, f.save())
	}
}

func TestWorldsStayWhileAChunkGoes(t *testing.T) {
	f := open(t)
	l, here := f.add(t), geom.ChunkPos{}
	hold := f.Ticket(l, here, 0, -1)
	f.until("the chunk", func() bool { return l.Blocks.Column(here) != nil })
	asked := false
	f.mobs.leaves = func(p geom.ChunkPos) {
		if p == here && !asked {
			asked = true
			if f.CloseLevel(t.Context(), l, true) == nil {
				t.Error("the world is closed in the middle of it")
			}
		}
	}
	hold.Release()
	f.until("the chunk goes", func() bool { return asked })
	f.ticks(2)
	must(t, f.CloseLevel(t.Context(), l, true))
}

// TestChunksFollowOthers names a chunk that has to be saved because another one was, in a world that saves nothing by itself.
func TestChunksFollowOthers(t *testing.T) {
	f := open(t)
	l, here := f.level(0), geom.ChunkPos{}
	f.Ticket(l, here, 0, -1)
	f.until("the chunk", func() bool { return f.in(here) })
	must(t, f.save())
	f.mobs.Load(l, here, []*nbt.Compound{nbt.NewCompound().Put("id", "minecraft:cow")})
	cows := func() int {
		_, list := f.disk.saved(l.Dim.Key, here)
		return len(list)
	}
	f.SetSaves(l, false)
	f.mobs.stale = []geom.ChunkPos{here}
	if f.ticks(20); f.stale.len() != 0 || cows() != 0 {
		t.Errorf("%d cows are on the disk although nothing may be saved", cows())
	}
	f.SetSaves(l, true)
	f.mobs.stale = []geom.ChunkPos{here, here, {X: 99}}
	f.until("the cow on the disk", func() bool { return cows() == 1 })
}
