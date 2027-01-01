package light

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func runTasks(w *world.World, workers []*Worker, tasks []Task) {
	var wg sync.WaitGroup
	for n, k := range workers {
		wg.Go(func() {
			for i := n; i < len(tasks); i += len(workers) {
				k.Run(w, tasks[i])
			}
		})
	}
	wg.Wait()
}

func checkSettled(t *testing.T, w *world.World) {
	t.Helper()
	for c := range w.All() {
		if c.NeedsLight() {
			t.Fatalf("%v still needs light", c.Pos)
		}
		for i := range c.Sec {
			if c.Editing(world.Glow, i) || c.Editing(world.Sky, i) {
				t.Fatalf("%v section %d still has an edit", c.Pos, i)
			}
		}
	}
}

// A single connected island, with edits and light sources on both sides of
// every possible cut. Vary which axis is longer, where cuts fall and which
// worker reconciles them. Compare before ClearChanges drops the dirty bits.
func TestSplitIslandMatchesWhole(t *testing.T) {
	for _, size := range [][2]int32{{8, 2}, {3, 6}, {4, 4}} {
		xs, zs := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", xs, zs), func(t *testing.T) {
			sky := xs != zs
			f := newFixture(t, testData(), -16, 3, sky)
			whole := f.newWorld(t, -16, 3, sky)
			workers := []*Worker{NewWorker(f.rules), NewWorker(f.rules), NewWorker(f.rules), NewWorker(f.rules)}
			k, serial, parallel := NewWorker(f.rules), new(Islands), new(Islands)
			r := seeded(309, uint64(xs))
			for x := int32(-1); x <= xs; x++ {
				for z := int32(-1); z <= zs; z++ {
					p := geom.ChunkPos{X: x - xs/2, Z: z - zs/2}
					c := whole.Dim.NewColumn(p)
					landscape(t, c, r)
					other := copyColumn(t, f.world.Dim, c, false)
					if (x+z)&1 == 0 {
						k.Fill(c)
						k.Fill(other)
					}
					must(t, f.world.Add(other))
					must(t, whole.Add(c))
				}
			}
			for round := range 3 + often(12) {
				if round != 0 {
					for c := range whole.All() {
						if x, z := c.Pos.X+xs/2, c.Pos.Z+zs/2; x < 0 || x == xs || z < 0 || z == zs {
							continue // where a neighbour is missing a corner may keep light that has gone
						}
						other := f.world.Column(c.Pos)
						if round%5 == 0 && r.IntN(3) == 0 {
							c.Unlit()
							other.Unlit()
						}
						for _, x := range []int32{0, 15} {
							for _, z := range []int32{0, 15} {
								y := []int32{-16, -1, 0, 15, 16, 31}[r.IntN(6)]
								v := registry.State(r.IntN(kinds))
								c.Set(x, y, z, v)
								other.Set(x, y, z, v)
							}
						}
						v := []registry.State{air, torch, slabLow, glowstone}[round&3]
						c.Set(0, 9, 0, v)
						other.Set(0, 9, 0, v)
					}
				}
				for _, island := range serial.Group(whole.Changed()) {
					k.Update(whole, island)
				}
				tasks := parallel.Tasks(f.world.Changed(), 2+round%3)
				if len(tasks) < 2 || tasks[0].part == nil || tasks[0].part.division.alongX != (xs > zs) {
					t.Fatalf("round %d: expected a split island, got %d tasks", round, len(tasks))
				}
				if round&1 == 0 {
					slices.Reverse(tasks)
				}
				runTasks(f.world, workers[:1+round%len(workers)], tasks)
				checkSettled(t, f.world)
				sameLight(t, whole, f.world)
				for c := range whole.All() {
					other := f.world.Column(c.Pos)
					if c.Rev != other.Rev || c.Dirty != other.Dirty {
						t.Fatalf("round %d: different change records at %v", round, c.Pos)
					}
					for _, kind := range []world.Light{world.Glow, world.Sky} {
						if c.ChangedLight(kind) != other.ChangedLight(kind) {
							t.Fatalf("round %d: changed light %d differs at %v", round, kind, c.Pos)
						}
					}
				}
				f.world.ClearChanges()
				whole.ClearChanges()
				f.slots.Reclaim()
			}
			newOracle(f.data, f.world).check(t, "after splitting")
		})
	}
}

func TestSplitIslandDoesNotAllocate(t *testing.T) {
	f := newFixture(t, testData(), 0, 2, true)
	k, g := NewWorker(f.rules), new(Islands)
	emptyColumns(t, f, 4)
	settle(k, g, f.world)
	round := func() {
		for _, v := range []registry.State{torch, air} {
			for c := range f.world.All() {
				c.Set(0, 8, 0, v)
			}
			for _, task := range g.Tasks(f.world.Changed(), 4) {
				k.Run(f.world, task)
			}
			f.world.ClearChanges()
			f.slots.Reclaim()
		}
	}
	round()
	round()
	if a := testing.AllocsPerRun(10, round); a != 0 {
		t.Fatalf("%v allocations to split and join an island", a)
	}
	checkSettled(t, f.world)
}

// A bad save can send light beyond the neighbours of one island and
// into another. Mark those neighbours for a retry after all strips stop.
func TestSplitIslandsWithStaleNeighbours(t *testing.T) {
	f := newFixture(t, testData(), 0, 2, false)
	k, g := NewWorker(f.rules), new(Islands)
	for z := range int32(8) {
		for x := range int32(4) {
			must(t, f.world.Add(f.world.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})))
		}
		f.world.Set(geom.BlockPos{X: 15, Y: 8, Z: z*16 + 8}, torch)
	}
	settle(k, g, f.world)
	for z := range int32(8) {
		placeUnlit(t, f, geom.BlockPos{X: 27, Y: 8, Z: z*16 + 8}, glowstone)
	}
	settle(k, g, f.world)
	for z := range int32(8) {
		f.world.Set(geom.BlockPos{X: 15, Y: 8, Z: z*16 + 8}, air)
		f.world.Set(geom.BlockPos{X: 48, Y: 8, Z: z*16 + 8}, torch)
	}
	tasks := g.Tasks(f.world.Changed(), 4)
	if len(tasks) != 4 || tasks[0].part == nil || tasks[2].part == nil {
		t.Fatalf("expected two split islands, got %d tasks", len(tasks))
	}
	workers := []*Worker{k, NewWorker(f.rules), NewWorker(f.rules), NewWorker(f.rules)}
	runTasks(f.world, workers, tasks)
	f.world.ClearChanges()
	if len(f.world.Changed()) == 0 {
		t.Fatal("the bad light was not marked for a retry")
	}
	runTasks(f.world, workers, g.Tasks(f.world.Changed(), len(workers)))
	checkSettled(t, f.world)
	newOracle(f.data, f.world).check(t, "after the retry")
}

func TestSplitIslandRollsBack(t *testing.T) {
	t.Run("glow", func(t *testing.T) { checkRollback(t, false, []int{0, 1, 3, 4}) })
	t.Run("both", func(t *testing.T) { checkRollback(t, true, []int{3, 4, 11, 19, 20}) })
}

// The lamp needs three arrays locally and three more across the cut.
// With skylight, each of the eight stones needs two more arrays, one
// in its own section and one in the section below the world.
func checkRollback(t *testing.T, sky bool, limits []int) {
	f := newFixture(t, testData(), 0, 2, sky)
	k, g := NewWorker(f.rules), new(Islands)
	for x := range int32(8) {
		must(t, f.world.Add(f.world.Dim.NewColumn(geom.ChunkPos{X: x})))
	}
	settle(k, g, f.world)
	for x := range int32(8) {
		f.world.Set(geom.BlockPos{X: x*16 + 8, Z: 8}, stone)
	}
	f.world.Set(geom.BlockPos{X: 63, Y: 8, Z: 8}, torch)
	mem, used := f.slots.mem, f.slots.inUse()
	for _, available := range limits {
		f.slots.mem = mem[:f.slots.next*8+available*slotSize[world.SlotLight]/8]
		tasks := g.Tasks(f.world.Changed(), 2)
		if len(tasks) != 2 {
			t.Fatalf("got %d tasks, want 2", len(tasks))
		}
		for _, task := range tasks {
			k.Run(f.world, task)
		}
		if !k.failed || f.slots.inUse() != used {
			t.Fatalf("%d arrays available: failed %t, %d slots in use instead of %d", available, k.failed, f.slots.inUse(), used)
		}
		for c := range f.world.All() {
			glow, sun := c.ChangedLight(world.Glow), c.ChangedLight(world.Sky)
			if !c.NeedsLight() || !c.LightValid || glow.Any() || sun.Any() {
				t.Fatalf("lost the work or published partial light at %v", c.Pos)
			}
			for i := range c.Sec {
				if c.Editing(world.Glow, i) || c.Levels(world.Glow, i) != world.Uniform(false) ||
					c.Editing(world.Sky, i) || c.Levels(world.Sky, i) != world.Uniform(sky) {
					t.Fatalf("a partial edit survived at %v section %d", c.Pos, i)
				}
			}
		}
		f.world.ClearChanges()
	}
	f.slots.mem = mem
	f.slots.Reclaim()
	runTasks(f.world, []*Worker{k, NewWorker(f.rules)}, g.Tasks(f.world.Changed(), 2))
	checkSettled(t, f.world)
	newOracle(f.data, f.world).check(t, "retry")
}
