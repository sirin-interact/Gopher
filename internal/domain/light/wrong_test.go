package light

import (
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// placeUnlit loads the chunk of p again with a new block at p and the light it had before, as a tool that skips the light engine saves it.
func placeUnlit(t *testing.T, f *fixture, p geom.BlockPos, v registry.State) {
	t.Helper()
	saved := copyColumn(t, f.world.Dim, f.world.Column(p.Chunk()), true)
	f.world.Remove(p.Chunk())
	saved.Set(p.X, p.Y, p.Z, v)
	saved.LightValid = true
	must(t, f.world.Add(saved))
}

func emptyColumns(t *testing.T, f *fixture, side int32) {
	t.Helper()
	for x := range side {
		for z := range side {
			must(t, f.world.Add(f.world.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})))
		}
	}
}

func TestWrongLightStaysInItsIsland(t *testing.T) {
	f := newFixture(t, testData(), 0, 2, false)
	k, g := NewWorker(f.rules), new(Islands)
	emptyColumns(t, f, 4)
	left, right := geom.BlockPos{X: 15, Y: 8, Z: 8}, geom.BlockPos{X: 48, Y: 8, Z: 8}
	f.world.Set(left, torch)
	settle(k, g, f.world)
	placeUnlit(t, f, geom.BlockPos{X: 27, Y: 8, Z: 8}, glowstone)
	settle(k, g, f.world)

	f.world.Set(left, air)
	f.world.Set(right, torch)
	islands := g.Group(f.world.Changed())
	if len(islands) != 2 {
		t.Fatalf("%d islands", len(islands))
	}
	k.Update(f.world, islands[0])
	if all := f.world.Column(geom.ChunkPos{X: 2}).ChangedLight(world.Glow); all.Any() {
		t.Error("the island of the left torch wrote to a column of the other island")
	}
	k.Update(f.world, islands[1])
	f.world.ClearChanges()
	settle(k, g, f.world)
	newOracle(f.data, f.world).check(t, "after two updates")
	if len(f.world.Changed()) != 0 {
		t.Error("columns still need light")
	}
}

// TestUnlitLampsBetweenIslands removes torches of 16 islands at once. Between any two of them stands a lamp that was never lit.
func TestUnlitLampsBetweenIslands(t *testing.T) {
	const side = 12
	f := newFixture(t, testData(), 0, 2, true)
	emptyColumns(t, f, side)
	workers := make([]*Worker, 8)
	for i := range workers {
		workers[i] = NewWorker(f.rules)
	}
	g := new(Islands)
	torches := func(v registry.State) {
		for x := int32(0); x < side; x += 3 {
			for z := int32(0); z < side; z += 3 {
				f.world.Set(geom.BlockPos{X: x * 16, Y: 8, Z: z*16 + 8}, v)
				f.world.Set(geom.BlockPos{X: x*16 + 15, Y: 8, Z: z*16 + 8}, v)
			}
		}
	}
	for round := range 10 {
		torches(torch)
		settle(workers[0], g, f.world)
		for x := int32(1); x < side; x += 3 {
			for z := int32(0); z < side; z += 3 {
				placeUnlit(t, f, geom.BlockPos{X: x*16 + 11, Y: 8, Z: z*16 + 8}, glowstone)
			}
		}
		settle(workers[0], g, f.world)

		torches(air)
		islands := g.Group(f.world.Changed())
		if len(islands) != 16 {
			t.Fatalf("%d islands", len(islands))
		}
		var wg sync.WaitGroup
		for w, k := range workers {
			wg.Go(func() {
				for i := w; i < len(islands); i += len(workers) {
					k.Update(f.world, islands[i])
				}
			})
		}
		wg.Wait()
		f.world.ClearChanges()
		settle(workers[0], g, f.world)
		if round == 9 {
			newOracle(f.data, f.world).check(t, "lamps are lit")
		}
		for x := int32(1); x < side; x += 3 {
			for z := int32(0); z < side; z += 3 {
				f.world.Set(geom.BlockPos{X: x*16 + 11, Y: 8, Z: z*16 + 8}, air)
			}
		}
		settle(workers[0], g, f.world)
		f.slots.Reclaim()
	}
	for c := range f.world.All() {
		c.Compact()
	}
	if n := f.slots.inUse(); n != 0 {
		t.Fatalf("%d slots in use for light without a source", n)
	}
}
