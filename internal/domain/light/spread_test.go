package light

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Check all word, row, layer and section boundaries in both directions.
func TestBoardSteps(t *testing.T) {
	k := new(Worker)
	for i := range world.Volume {
		b := board{base: 16 | 16<<zShift | 16<<yShift}
		b.wave.Add(i)
		p := b.base + placeOf(i)
		var got, want world.Cells
		var faces place
		for f, step := range steps {
			n := p + step
			if n&^inSection == b.base {
				want.Add(n.index())
			} else {
				faces |= toward(geom.Face(f))
			}
		}
		out := k.expand(&b, &got, nil)
		if got != want {
			t.Fatalf("wrong neighbours of cell %d", i)
		}
		if faces == 0 && len(out) != 0 || faces != 0 && (len(out) != 1 || out[0] != p|faces) {
			t.Fatalf("cell %d: steps out of the section %x, want faces %x", i, out, faces)
		}
	}
}

func fillSection(tb testing.TB, c *world.Column, section int, state uint16) {
	tb.Helper()
	var cells [world.Volume]uint16
	for i := range cells {
		cells[i] = state
	}
	must(tb, c.Fill(section, &cells))
}

func TestUniformSections(t *testing.T) {
	d := testData()
	d.Shapes = append(d.Shapes, []geom.AABB{box(4, 0, 4, 12, 16, 12)})
	post := registry.StateInfo{Flags: registry.Occludes | registry.ShapesLight, Occlusion: uint16(len(d.Shapes) - 1)}
	d.States = append(d.States, registry.StateInfo{Dampening: 4}, registry.StateInfo{Light: 1}, post)
	f := newFixture(t, d, -32, 4, true)
	k := NewWorker(f.rules)
	for i, state := range []uint16{air, glass, leaves, stone, glowstone, ember, lamp, slabLow, slabHigh, kinds, kinds + 1, kinds + 2} {
		c := f.world.Dim.NewColumn(geom.ChunkPos{X: int32(i) - 5})
		fillSection(t, c, 2, state)
		c.Set(8, 0, 8, glowstone)
		k.Fill(c)
		must(t, f.world.Add(c))
	}
	settle(k, new(Islands), f.world)
	newOracle(d, f.world).check(t, "uniform sections")
}

func TestUniformEmitterReportsItsSection(t *testing.T) {
	f := newFixture(t, testData(), 0, 3, false)
	k := NewWorker(f.rules)
	c := f.world.Dim.NewColumn(geom.ChunkPos{})
	fillSection(t, c, 1, stone)
	fillSection(t, c, 2, glowstone)
	fillSection(t, c, 3, stone)
	k.Fill(c)
	if c.ChangedLight(world.Glow) != (world.Sections{1 << 2}) || c.Rev != 2 {
		t.Fatalf("changed light %v, revision %d", c.ChangedLight(world.Glow), c.Rev)
	}
	if c.Levels(world.Glow, 2) != world.Uniform(true) || f.slots.inUse() != 0 {
		t.Fatal("a uniformly bright section kept an array")
	}
}

func TestDenseWavesAgainstOracle(t *testing.T) {
	d := testData()
	for loss := uint8(2); loss < 15; loss++ {
		d.States = append(d.States, registry.StateInfo{Dampening: loss})
	}
	f := newFixture(t, d, -16, 3, true)
	g, k := new(Islands), NewWorker(f.rules)
	for x := range int32(2) {
		for z := range int32(2) {
			c := f.world.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			var cells [world.Volume]uint16
			for i := range cells {
				if i%11 == 0 {
					cells[i] = uint16(i % len(d.States))
				}
			}
			must(t, c.Fill(2, &cells))
			must(t, f.world.Add(c))
		}
	}
	o := newOracle(d, f.world)
	for _, source := range []registry.State{glowstone, lamp, air, torch, stone} {
		for x := range int32(32) {
			for z := range int32(32) {
				if (x+2*z)%5 == 0 {
					f.world.Set(geom.BlockPos{X: x, Y: -1, Z: z}, source)
					f.world.Set(geom.BlockPos{X: x, Y: 16, Z: z}, source)
				}
			}
		}
		settle(k, g, f.world)
		o.check(t, fmt.Sprint("source ", source))
	}
	if cap(k.boards) == 0 {
		t.Fatal("no bitboard was used")
	}
}

// All sections start spreading at the same level. Sections 64 apart
// share a cache entry and the last few have to use the ordinary queues.
func TestMoreSectionsThanBoards(t *testing.T) {
	f := newFixture(t, testData(), 0, maxBoards/2+1, false)
	k, g := NewWorker(f.rules), new(Islands)
	for x := int32(-1); x <= 0; x++ {
		must(t, f.world.Add(f.world.Dim.NewColumn(geom.ChunkPos{X: x})))
	}
	settle(k, g, f.world)
	for _, v := range []registry.State{torch, air} {
		for c := range f.world.All() {
			for y := int32(8); y < c.Dim.Height(); y += 16 {
				c.Set(8, y, 8, v)
			}
		}
		settle(k, g, f.world)
		if cap(k.boards) < maxBoards {
			t.Fatal("too few active sections to reach the board limit")
		}
		newOracle(f.data, f.world).check(t, "board limit")
		f.slots.Reclaim()
	}
}

func BenchmarkFillSections(b *testing.B) {
	for _, name := range []string{"empty", "flat", "solid", "glowstone", "torch", "overhang"} {
		b.Run(name, func(b *testing.B) {
			f := newFixture(b, testData(), -64, 24, true)
			k := NewWorker(f.rules)
			c := f.world.Dim.NewColumn(geom.ChunkPos{})
			switch name {
			case "flat":
				for i := 1; i <= 8; i++ {
					fillSection(b, c, i, stone)
				}
			case "solid":
				for i := 1; i <= 24; i++ {
					fillSection(b, c, i, stone)
				}
			case "glowstone":
				fillSection(b, c, 8, glowstone)
			case "torch":
				c.Set(8, 56, 8, torch)
			case "overhang":
				for z := range int32(16) {
					for x := range int32(12) {
						c.Set(x, 100, z, stone)
					}
				}
			}
			k.Fill(c)
			f.slots.Reclaim()
			b.ReportAllocs()
			for b.Loop() {
				k.Fill(c)
				f.slots.Reclaim()
			}
		})
	}
}

func BenchmarkOpenAir(b *testing.B) {
	f := newFixture(b, testData(), 0, 4, true)
	k, g := NewWorker(f.rules), new(Islands)
	for z := range int32(3) {
		for x := range int32(3) {
			must(b, f.world.Add(f.world.Dim.NewColumn(geom.ChunkPos{X: x, Z: z})))
		}
	}
	settle(k, g, f.world)
	b.ReportAllocs()
	for n := 0; b.Loop(); n++ {
		f.world.Set(geom.BlockPos{X: 16, Y: 32, Z: 16}, []registry.State{torch, air}[n&1])
		settle(k, g, f.world)
		f.slots.Reclaim()
	}
}
