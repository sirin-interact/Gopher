package light

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

func seeded(a, b uint64) *rand.Rand { return rand.New(rand.NewPCG(a, b)) }

// landscape fills a column with hills, caves, trees and single lamps.
func landscape(tb testing.TB, c *world.Column, r *rand.Rand) {
	tb.Helper()
	var cells [world.Volume]uint16
	height := int(c.Dim.Height())
	base := 16 + r.IntN(max(height/2-16, 1))
	for i := 1; i <= int(c.Dim.Sections); i++ {
		for n := range cells {
			y := (i-1)*16 + n>>8
			x, z := n&15, n>>4&15
			top := base + (x*x+z*3)%11
			v := uint16(air)
			switch {
			case y < top && (x+y*3+z*7)%13 > 3:
				v = stone
			case y < top && r.IntN(40) == 0, r.IntN(900) == 0:
				v = uint16(r.IntN(kinds))
			case y == top+6 && (x+z)%5 > 1:
				v = leaves
			}
			cells[n] = v
		}
		must(tb, c.Fill(i, &cells))
	}
	c.BuildHeights()
}

func addLandscape(tb testing.TB, f *fixture, k *Worker, r *rand.Rand, x, z int32) *world.Column {
	tb.Helper()
	c := f.world.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
	landscape(tb, c, r)
	k.Fill(c)
	must(tb, f.world.Add(c))
	return c
}

// settle lights everything that needs it.
func settle(k *Worker, g *Islands, w *world.World) {
	for _, island := range g.Group(w.Changed()) {
		k.Update(w, island)
	}
	w.ClearChanges()
}

// often is how many times a test does something for which one goroutine is enough, so that the race detector finds nothing in the rest.
func often(n int) int {
	if race.Enabled {
		return max(n/5, 1)
	}
	return n
}

func TestFillAloneAndJoined(t *testing.T) {
	for _, sky := range []bool{true, false} {
		for seed := range uint64(often(6)) {
			f := newFixture(t, testData(), -32, 5, sky)
			k, g, r := NewWorker(f.rules), new(Islands), seeded(1, seed)
			o := newOracle(f.data, f.world)
			addLandscape(t, f, k, r, 0, 0)
			o.check(t, "alone")
			for _, p := range [][2]int32{{1, 0}, {0, 1}, {-1, -1}, {-1, 0}, {1, 1}, {3, 0}, {0, -1}, {2, 0}} {
				addLandscape(t, f, k, r, p[0], p[1])
				if r.IntN(2) == 0 {
					settle(k, g, f.world)
					o.check(t, fmt.Sprint("joined ", p))
				}
			}
			settle(k, g, f.world)
			o.check(t, "all")
		}
	}
}

func randomEdit(w *world.World, r *rand.Rand, side int32) {
	p := geom.BlockPos{X: r.Int32N(side * 16), Y: w.Dim.MinY + r.Int32N(w.Dim.Height()), Z: r.Int32N(side * 16)}
	switch r.IntN(12) {
	case 0: // a platform
		v := registry.State([]int{air, stone, slabLow, leaves}[r.IntN(4)])
		for dx := range int32(6) {
			for dz := range int32(6) {
				w.Set(geom.BlockPos{X: p.X + dx, Y: p.Y, Z: p.Z + dz}, v)
			}
		}
	case 1: // a shaft
		v := registry.State([]int{air, air, stone, stairs}[r.IntN(4)])
		for y := range int32(20) {
			w.Set(geom.BlockPos{X: p.X, Y: p.Y - y, Z: p.Z}, v)
		}
	default:
		w.Set(p, registry.State(r.IntN(kinds)))
	}
}

func TestEditsAgainstOracle(t *testing.T) {
	for _, sky := range []bool{true, false} {
		for seed := range uint64(often(3)) {
			f := newFixture(t, testData(), 0, 4, sky)
			k, g, r := NewWorker(f.rules), new(Islands), seeded(2, seed)
			for x := range int32(3) {
				for z := range int32(3) {
					addLandscape(t, f, k, r, x, z)
				}
			}
			o := newOracle(f.data, f.world)
			for round := range often(20) {
				for range 1 + r.IntN(30) {
					randomEdit(f.world, r, 3)
				}
				settle(k, g, f.world)
				f.slots.Reclaim()
				o.check(t, fmt.Sprintf("sky %v seed %d round %d", sky, seed, round))
			}
		}
	}
}

// TestTheTallestWorldAgainstOracle: the highest and the lowest places are at the ends of what light can count.
func TestTheTallestWorldAgainstOracle(t *testing.T) {
	for _, sky := range []bool{true, false} {
		f := newFixture(t, testData(), -64, world.MaxSections, sky)
		k, g, r := NewWorker(f.rules), new(Islands), seeded(4, 4)
		addLandscape(t, f, k, r, 0, 0)
		addLandscape(t, f, k, r, 1, 0)
		o := newOracle(f.data, f.world)
		for round := range often(4) {
			for _, y := range []int32{f.world.Dim.MinY, f.world.Dim.MinY + f.world.Dim.Height() - 1} {
				f.world.Set(geom.BlockPos{X: r.Int32N(32), Y: y, Z: r.Int32N(16)}, []registry.State{glowstone, air, stone}[round%3])
			}
			for range 30 {
				randomEdit(f.world, r, 1)
			}
			settle(k, g, f.world)
			f.slots.Reclaim()
			o.check(t, fmt.Sprintf("sky %v round %d", sky, round))
		}
	}
}

// copyColumn returns the blocks of c, and with lit also its light, as they would come from a file.
func copyColumn(tb testing.TB, d *world.Dimension, c *world.Column, lit bool) *world.Column {
	tb.Helper()
	n := d.NewColumn(c.Pos)
	var cells [world.Volume]uint16
	for i := range c.Sec {
		if i > 0 && i < len(c.Sec)-1 {
			c.Blocks(i).Unpack(cells[:])
			must(tb, n.Fill(i, &cells))
		}
		if lit {
			must(tb, n.SetLevels(world.Sky, i, c.Levels(world.Sky, i)))
			must(tb, n.SetLevels(world.Glow, i, c.Levels(world.Glow, i)))
		}
	}
	n.LightValid = lit
	return n
}

// recompute lights a copy of the blocks of w from nothing.
func recompute(tb testing.TB, f *fixture, w *world.World) *world.World {
	tb.Helper()
	again := f.newWorld(tb, w.Dim.MinY, w.Dim.Sections, w.Dim.SkyLight)
	k := NewWorker(f.rules)
	for c := range w.All() {
		n := copyColumn(tb, again.Dim, c, false)
		k.Fill(n)
		must(tb, again.Add(n))
	}
	settle(k, new(Islands), again)
	return again
}

func sameLight(t *testing.T, a, b *world.World) {
	t.Helper()
	for c := range a.All() {
		d := b.Column(c.Pos)
		for i := range c.Sec {
			if *c.Levels(world.Sky, i) != *d.Levels(world.Sky, i) || *c.Levels(world.Glow, i) != *d.Levels(world.Glow, i) {
				t.Fatalf("section %d of %v differs", i, c.Pos)
			}
			if c.Sec[i].LightKind(world.Sky) != d.Sec[i].LightKind(world.Sky) || c.Sec[i].LightKind(world.Glow) != d.Sec[i].LightKind(world.Glow) {
				t.Fatalf("section %d of %v is stored differently", i, c.Pos)
			}
		}
	}
}

func TestTenThousandEditsEqualRecompute(t *testing.T) {
	f := newFixture(t, testData(), -64, 24, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(3, 3)
	const side = 6
	for x := range int32(side) {
		for z := range int32(side) {
			addLandscape(t, f, k, r, x, z)
		}
	}
	edits := 0
	for edits < often(10_000) {
		for range 1 + r.IntN(200) {
			randomEdit(f.world, r, side)
			edits++
		}
		settle(k, g, f.world)
		f.slots.Reclaim()
	}
	sameLight(t, f.world, recompute(t, f, f.world))
}

// TestStaleBorders changes blocks while the neighbour is not loaded. The neighbour comes back with the light it was saved with.
func TestStaleBorders(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(4, 4)
	for x := range int32(3) {
		for z := range int32(3) {
			addLandscape(t, f, k, r, x, z)
		}
	}
	settle(k, g, f.world)
	o := newOracle(f.data, f.world)
	for round := range often(40) {
		p := geom.ChunkPos{X: r.Int32N(3), Z: r.Int32N(3)}
		saved := copyColumn(t, f.world.Dim, f.world.Column(p), true)
		f.world.Remove(p)
		for range 12 {
			x, z := p.X*16+r.Int32N(24)-4, p.Z*16+r.Int32N(24)-4
			f.world.Set(geom.BlockPos{X: x, Y: r.Int32N(64), Z: z}, registry.State([]int{air, stone, torch, glowstone, stairs}[r.IntN(5)]))
		}
		settle(k, g, f.world)
		must(t, f.world.Add(saved))
		settle(k, g, f.world)
		f.slots.Reclaim()
		o.check(t, fmt.Sprint("round ", round))
	}
}

// TestStaleNeighboursLoadedTogether loads two chunks at once after a torch at their border became a weaker light unnoticed by one of them.
func TestStaleNeighboursLoadedTogether(t *testing.T) {
	f := newFixture(t, testData(), 0, 1, true)
	k, g := NewWorker(f.rules), new(Islands)
	a, b, at := geom.ChunkPos{}, geom.ChunkPos{X: 1}, geom.BlockPos{X: 15, Y: 8, Z: 8}
	var rock [world.Volume]uint16
	for i := range rock {
		rock[i] = stone
	}
	for _, p := range []geom.ChunkPos{a, b} {
		c := f.world.Dim.NewColumn(p)
		must(t, c.Fill(1, &rock))
		must(t, f.world.Add(c))
	}
	unload := func(p geom.ChunkPos) *world.Column {
		settle(k, g, f.world)
		saved := copyColumn(t, f.world.Dim, f.world.Column(p), true)
		f.world.Remove(p)
		return saved
	}
	for x := range int32(8) {
		f.world.Set(geom.BlockPos{X: at.X + x, Y: at.Y, Z: at.Z}, air)
	}
	f.world.Set(at, torch)
	savedB := unload(b)
	f.world.Set(at, ember)
	savedA := unload(a)
	must(t, f.world.Add(savedA))
	must(t, f.world.Add(savedB))
	settle(k, g, f.world)
	newOracle(f.data, f.world).check(t, "both loaded")
}

// TestChunksComeAndGo mixes edits, loading, unloading, unfinished chunks and lack of memory, then loads everything and compares.
func TestChunksComeAndGo(t *testing.T) {
	for seed := range uint64(30) {
		r := seeded(17, seed)
		f := newFixture(t, testData(), -16, 1+r.Int32N(3), r.IntN(3) > 0)
		k, g, side := NewWorker(f.rules), new(Islands), 2+r.Int32N(3)
		mem, saved := f.slots.mem, map[geom.ChunkPos]*world.Column{}
		load := func(p geom.ChunkPos, status world.Status) {
			c := saved[p]
			if c == nil {
				c = f.world.Dim.NewColumn(p)
				landscape(t, c, r)
			}
			if c.Status = status; !c.LightValid && r.IntN(2) == 0 {
				k.Fill(c)
			}
			must(t, f.world.Add(c))
			delete(saved, p)
		}
		unload := func(p geom.ChunkPos) {
			c := f.world.Column(p)
			saved[p] = copyColumn(t, f.world.Dim, c, world.NewImage(c, nil).LightValid)
			f.world.Remove(p)
		}
		for range 60 {
			p := geom.ChunkPos{X: r.Int32N(side), Z: r.Int32N(side)}
			c := f.world.Column(p)
			switch n := r.IntN(12); {
			case c == nil:
				load(p, world.Status(min(r.IntN(8), 1)))
			case n < 2 || c.Status != world.Full:
				unload(p)
			case n < 8:
				for range 1 + r.IntN(5) {
					f.world.Set(geom.BlockPos{X: p.X*16 + r.Int32N(16), Y: r.Int32N(f.world.Dim.Height()) - 16, Z: p.Z*16 + r.Int32N(16)}, registry.State(r.IntN(kinds)))
				}
			case n < 9:
				f.slots.free = [world.Classes][]world.Ref{}
				f.slots.mem = mem[:f.slots.next*8+r.IntN(4)*slotSize[world.SlotLight]/8]
				settle(k, g, f.world)
				f.slots.mem = mem
			default:
				settle(k, g, f.world)
				f.slots.Reclaim()
			}
		}
		for x := range side {
			for z := range side {
				p := geom.ChunkPos{X: x, Z: z}
				if c := f.world.Column(p); c != nil && c.Status != world.Full {
					unload(p)
				}
				if f.world.Column(p) == nil {
					load(p, world.Full)
				}
			}
		}
		settle(k, g, f.world)
		if n := len(f.world.Changed()); n != 0 {
			t.Fatalf("seed %d: %d columns still need light", seed, n)
		}
		newOracle(f.data, f.world).check(t, fmt.Sprint("seed ", seed))
	}
}

// TestShapesAtSectionBorders covers the lowest layer of a section above one without blocks, and the lowest layer of the world.
func TestShapesAtSectionBorders(t *testing.T) {
	for _, y := range []int32{0, 32} {
		f := newFixture(t, testData(), 0, 3, true)
		k := NewWorker(f.rules)
		c := f.world.Dim.NewColumn(geom.ChunkPos{})
		for x := range int32(16) {
			for z := range int32(16) {
				c.Set(x, y, z, []registry.State{slabLow, slabHigh, stairs, air}[(x>>2+z>>2)&3])
			}
		}
		k.Fill(c)
		must(t, f.world.Add(c))
		newOracle(f.data, f.world).check(t, fmt.Sprint("shapes at y ", y))
	}
}

func TestLoadingDoesNotChangeChunks(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, r := NewWorker(f.rules), seeded(14, 14)
	for x := range int32(4) {
		addLandscape(t, f, k, r, x, 0)
	}
	settle(k, new(Islands), f.world)
	again := f.newWorld(t, 0, 4, true)
	for c := range f.world.All() {
		must(t, again.Add(copyColumn(t, again.Dim, c, true)))
	}
	settle(k, new(Islands), again)
	for c := range again.All() {
		if c.Dirty || c.Rev != 0 {
			t.Fatalf("%v would be saved again", c.Pos)
		}
	}
}

// TestLoadingOneByOneDoesNotChangeChunks has light that goes around the corner of a chunk which is not there yet.
func TestLoadingOneByOneDoesNotChangeChunks(t *testing.T) {
	const side = 3
	f := newFixture(t, testData(), 0, 4, true)
	k, r := NewWorker(f.rules), seeded(15, 15)
	for i := range int32(side * side) {
		addLandscape(t, f, k, r, i%side, i/side)
	}
	settle(k, new(Islands), f.world)
	for round := range often(20) {
		again := f.newWorld(t, 0, 4, true)
		for _, i := range r.Perm(side * side) {
			p := geom.ChunkPos{X: int32(i % side), Z: int32(i / side)}
			must(t, again.Add(copyColumn(t, again.Dim, f.world.Column(p), true)))
			settle(k, new(Islands), again)
			for c := range again.All() {
				if c.Dirty || c.Rev != 0 {
					t.Fatalf("round %d: the light of %v changes when %v comes", round, c.Pos, p)
				}
			}
		}
	}
}

func TestLightWithoutLightInTheFile(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, r := NewWorker(f.rules), seeded(5, 5)
	for x := range int32(4) {
		c := f.world.Dim.NewColumn(geom.ChunkPos{X: x})
		landscape(t, c, r)
		must(t, f.world.Add(c))
		f.world.Set(geom.BlockPos{X: x * 16, Y: 40}, torch)
	}
	settle(k, new(Islands), f.world)
	newOracle(f.data, f.world).check(t, "update of unlit columns")
	if len(f.world.Changed()) != 0 {
		t.Fatal("light is still marked as missing")
	}
}

// TestFullArena lights with too little memory. The levels are wrong then, and right as soon as there is memory again.
func TestFullArena(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(12, 12)
	for x := range int32(4) {
		addLandscape(t, f, k, r, x, 0)
	}
	settle(k, g, f.world)
	o := newOracle(f.data, f.world)
	failures := 0
	for round := range often(20) {
		mem := f.slots.mem
		f.slots.free = [world.Classes][]world.Ref{}
		f.slots.mem = mem[:f.slots.next*8+r.IntN(20)*slotSize[world.SlotLight]/8]
		for range 40 {
			f.world.Set(geom.BlockPos{X: r.Int32N(64), Y: r.Int32N(64), Z: r.Int32N(16)}, registry.State(r.IntN(kinds)))
		}
		c := f.world.Dim.NewColumn(geom.ChunkPos{X: 4 + int32(round)})
		k.Fill(c)
		must(t, f.world.Add(c))
		settle(k, g, f.world)
		if k.failed {
			failures++
		}
		settle(k, g, f.world)
		f.slots.mem = mem
		settle(k, g, f.world)
		if n := len(f.world.Changed()); n != 0 {
			t.Fatalf("round %d: %d columns still need light", round, n)
		}
		o.check(t, fmt.Sprint("round ", round))
	}
	if failures == 0 {
		t.Fatal("memory never ran out")
	}
}

// TestFullArenaKeepsOldLight checks that an edit without memory for its light costs neither the chunk nor its neighbours the light they have.
func TestFullArenaKeepsOldLight(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(16, 16)
	const side = 7
	for x := range int32(side) {
		for z := range int32(side) {
			addLandscape(t, f, k, r, x, z)
		}
	}
	settle(k, g, f.world)
	f.slots.Reclaim()
	c := f.world.Column(geom.ChunkPos{X: 3, Z: 3})
	old := world.NewImage(c, nil)
	used := f.slots.inUse()
	mem := f.slots.mem
	f.slots.free = [world.Classes][]world.Ref{}
	f.slots.mem = mem[:f.slots.next*8+2*slotSize[world.SlotLight]/8]
	f.world.Set(geom.BlockPos{X: 56, Y: 40, Z: 56}, glowstone)
	f.world.Set(geom.BlockPos{X: 56, Y: 63, Z: 56}, stone)
	for range 10 {
		settle(k, g, f.world)
		f.slots.Reclaim()
	}
	if got := f.world.Changed(); !slices.Equal(got, []*world.Column{c}) || !c.LightValid || f.slots.inUse() != used {
		t.Fatalf("%d columns need light, %d slots in use instead of %d", len(got), f.slots.inUse(), used)
	}
	for i := range c.Sec {
		if *c.Levels(world.Sky, i) != *old.Levels(world.Sky, i) || *c.Levels(world.Glow, i) != *old.Levels(world.Glow, i) {
			t.Fatalf("light of section %d is half done", i)
		}
	}
	f.slots.mem = mem
	settle(k, g, f.world)
	newOracle(f.data, f.world).check(t, "memory is back")
}

func TestOnlyChangedSectionsAreReported(t *testing.T) {
	f := newFixture(t, testData(), 0, 4, true)
	k, g := NewWorker(f.rules), new(Islands)
	for x := range int32(3) {
		c := f.world.Dim.NewColumn(geom.ChunkPos{X: x})
		k.Fill(c)
		must(t, f.world.Add(c))
	}
	settle(k, g, f.world)
	revs := []uint32{f.world.Column(geom.ChunkPos{}).Rev, f.world.Column(geom.ChunkPos{X: 1}).Rev, f.world.Column(geom.ChunkPos{X: 2}).Rev}
	f.world.Set(geom.BlockPos{X: 12, Y: 24, Z: 8}, torch)
	for _, island := range g.Group(f.world.Changed()) {
		k.Update(f.world, island)
	}
	a, b, c := f.world.Column(geom.ChunkPos{}), f.world.Column(geom.ChunkPos{X: 1}), f.world.Column(geom.ChunkPos{X: 2})
	if some := (world.Sections{0b1110}); a.ChangedLight(world.Glow) != some || b.ChangedLight(world.Glow) != some || a.ChangedLight(world.Sky) != (world.Sections{}) {
		t.Fatalf("changed light %b %b %b", a.ChangedLight(world.Glow), b.ChangedLight(world.Glow), a.ChangedLight(world.Sky))
	}
	if a.Rev == revs[0] || b.Rev == revs[1] || !b.Dirty || c.Rev != revs[2] {
		t.Fatal("revisions do not follow the light")
	}
	if n := len(f.world.Changed()); n != 2 {
		t.Fatalf("%d columns changed", n)
	}
	if got := b.LightAt(world.Glow, 0, 24, 8); got != 10 {
		t.Fatalf("level across the border is %d", got)
	}
}

func TestIslands(t *testing.T) {
	f := newFixture(t, testData(), 0, 1, false)
	r := seeded(6, 6)
	var cols []*world.Column
	for x := range int32(60) {
		for z := range int32(60) {
			if r.IntN(100) < 7 {
				c := f.world.Dim.NewColumn(geom.ChunkPos{X: x - 30, Z: z - 30})
				must(t, f.world.Add(c))
				cols = append(cols, c)
			}
		}
	}
	partial := f.world.Dim.NewColumn(geom.ChunkPos{X: 1000})
	partial.Status = world.Partial
	r.Shuffle(len(cols), func(i, j int) { cols[i], cols[j] = cols[j], cols[i] })
	g := new(Islands)
	groups := g.Group(append(cols, partial))
	near := func(a, b *world.Column) bool {
		dx, dz := a.Pos.X-b.Pos.X, a.Pos.Z-b.Pos.Z
		return max(dx, -dx, dz, -dz) <= reach
	}
	of, n := map[*world.Column]int{}, 0
	for i, island := range groups {
		if i > 0 && len(island) > len(groups[i-1]) {
			t.Fatal("islands are not ordered by size")
		}
		for _, c := range island {
			of[c] = i
			n++
		}
		linked := island[:1:1]
		for i := 0; i < len(linked); i++ {
			for _, c := range island {
				if near(linked[i], c) && !slices.Contains(linked, c) {
					linked = append(linked, c)
				}
			}
		}
		if len(linked) != len(island) {
			t.Fatalf("island %d falls apart into %d of %d columns", i, len(linked), len(island))
		}
	}
	if n != len(cols) || len(of) != n || len(groups) < 10 {
		t.Fatalf("%d of %d columns in %d islands", n, len(cols), len(groups))
	}
	for _, a := range cols {
		for _, b := range cols {
			if near(a, b) && of[a] != of[b] {
				t.Fatalf("%v and %v are in different islands", a.Pos, b.Pos)
			}
		}
	}
	if g.Group(nil) != nil {
		t.Fatal("islands without columns")
	}
}

func TestParallelIslandsEqualSerial(t *testing.T) {
	const side = 14
	build := func() *fixture {
		f := newFixture(t, testData(), 0, 4, true)
		k, r := NewWorker(f.rules), seeded(7, 7)
		for x := range int32(side) {
			for z := range int32(side) {
				addLandscape(t, f, k, r, x, z)
			}
		}
		settle(k, new(Islands), f.world)
		return f
	}
	serial, parallel := build(), build()
	workers := make([]*Worker, 8)
	for i := range workers {
		workers[i] = NewWorker(serial.rules)
	}
	r := seeded(8, 8)
	g := new(Islands)
	for range 6 {
		for range 14 {
			p := geom.BlockPos{X: r.Int32N(side * 16), Y: r.Int32N(64), Z: r.Int32N(side * 16)}
			v := registry.State(r.IntN(kinds))
			serial.world.Set(p, v)
			parallel.world.Set(p, v)
		}
		settle(workers[0], new(Islands), serial.world)
		islands := g.Group(parallel.world.Changed())
		var wg sync.WaitGroup
		for w, k := range workers {
			wg.Go(func() {
				for i := w; i < len(islands); i += len(workers) {
					k.Update(parallel.world, islands[i])
				}
			})
		}
		wg.Wait()
		parallel.world.ClearChanges()
		sameLight(t, serial.world, parallel.world)
	}
}

func TestUpdateDoesNotAllocate(t *testing.T) {
	f := newFixture(t, testData(), -64, 24, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(9, 9)
	for x := range int32(4) {
		for z := range int32(4) {
			addLandscape(t, f, k, r, x, z)
		}
	}
	settle(k, g, f.world)
	source := rand.NewPCG(0, 0)
	r = rand.New(source)
	round := func() {
		source.Seed(9, 9)
		for _, v := range []registry.State{stone, torch, air} {
			for range 20 {
				f.world.Set(geom.BlockPos{X: r.Int32N(64), Y: r.Int32N(200) - 64, Z: r.Int32N(64)}, v)
			}
			settle(k, g, f.world)
			f.slots.Reclaim()
		}
	}
	round()
	round()
	if a := testing.AllocsPerRun(20, round); a != 0 {
		t.Fatalf("%v allocations for three light updates", a)
	}
	c := f.world.Dim.NewColumn(geom.ChunkPos{})
	landscape(t, c, r)
	k.Fill(c)
	if a := testing.AllocsPerRun(20, func() { k.Fill(c); f.slots.Reclaim() }); a != 0 {
		t.Fatalf("%v allocations to light a column", a)
	}
}

func BenchmarkFill(b *testing.B) {
	f := newFixture(b, testData(), -64, 24, true)
	k := NewWorker(f.rules)
	c := f.world.Dim.NewColumn(geom.ChunkPos{})
	landscape(b, c, seeded(10, 10))
	b.ReportAllocs()
	for b.Loop() {
		k.Fill(c)
		f.slots.Reclaim()
	}
}

func BenchmarkIslands(b *testing.B) {
	f := newFixture(b, testData(), 0, 1, false)
	r := seeded(13, 13)
	for f.world.Len() < 1000 {
		p := geom.ChunkPos{X: r.Int32N(400), Z: r.Int32N(400)}
		if f.world.Column(p) == nil {
			must(b, f.world.Add(f.world.Dim.NewColumn(p)))
		}
	}
	g := new(Islands)
	cols := f.world.Changed()
	b.ReportAllocs()
	for b.Loop() {
		g.Group(cols)
	}
}

func BenchmarkUpdate(b *testing.B) {
	f := newFixture(b, testData(), -64, 24, true)
	k, g, r := NewWorker(f.rules), new(Islands), seeded(11, 11)
	for x := range int32(3) {
		for z := range int32(3) {
			addLandscape(b, f, k, r, x, z)
		}
	}
	settle(k, g, f.world)
	top := f.world.Column(geom.ChunkPos{X: 1, Z: 1}).Height(world.MotionBlocking, 8, 8)
	for _, c := range []struct {
		name string
		y    int32
		v    registry.State
	}{{"torch underground", -60, torch}, {"stone on the surface", top + 3, stone}, {"glass in the open", top + 40, glass}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for n := 0; b.Loop(); n++ {
				v := c.v
				if n&1 != 0 {
					v = air
				}
				f.world.Set(geom.BlockPos{X: 24, Y: c.y, Z: 24}, v)
				settle(k, g, f.world)
				f.slots.Reclaim()
			}
		})
	}
}
