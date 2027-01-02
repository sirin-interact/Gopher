package world

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestSectionHeaderSize(t *testing.T) {
	if n := unsafe.Sizeof(Section{}); n != 32 {
		t.Fatalf("section header has %d bytes", n)
	}
	for c, n := range map[Class]uintptr{Slot2: unsafe.Sizeof(slot2{}), Slot4: unsafe.Sizeof(slot4{}), Slot8: unsafe.Sizeof(slot8{}), Slot16: unsafe.Sizeof(slot16{}), SlotNoise: unsafe.Sizeof(slotNoise{}), SlotLight: unsafe.Sizeof(Levels{})} {
		if int(n) > slotSize[c] {
			t.Errorf("class %d needs %d bytes, its slots have %d", c, n, slotSize[c])
		}
	}
}

func checkSection(t *testing.T, m *memory, s *Section, want *[Volume]uint16) {
	t.Helper()
	var got [Volume]uint16
	s.blocks(m).Unpack(got[:])
	if got != *want {
		t.Fatalf("unpacked cells differ, kind %d", s.Kind)
	}
	for i, v := range want {
		if g := s.get(m, i); g != v {
			t.Fatalf("cell %d is %d, want %d", i, g, v)
		}
	}
	if p := s.blocks(m).Palette; p != nil {
		seen := map[uint16]bool{}
		for _, v := range p {
			if seen[v] {
				t.Fatalf("palette holds %d twice", v)
			}
			seen[v] = true
		}
	}
}

func TestSectionAgainstModel(t *testing.T) {
	for _, span := range []int{1, 3, 12, 16, 17, 40, 200, 256, 257, 900, testStates} {
		t.Run(fmt.Sprint(span), func(t *testing.T) {
			w, slots := testWorld(t, 24)
			m := &w.Dim.mem
			r := seeded(1, uint64(span))
			var s Section
			var model [Volume]uint16
			for n := range 200_000 {
				i, v := r.IntN(Volume), uint16(r.IntN(span)*37%testStates)
				if n%5000 < 200 {
					v = uint16(n / 5000)
				}
				if old, ok := s.set(m, nil, i, v); old != model[i] || !ok {
					t.Fatalf("write %d returned %d %v, want %d", n, old, ok, model[i])
				}
				model[i] = v
				if n%512 == 0 {
					slots.Reclaim()
				}
				switch {
				case n%40_000 == 39_999:
					checkSection(t, m, &s, &model)
					s.compact(m)
					checkSection(t, m, &s, &model)
				case n%25_000 == 24_999:
					must(t, s.fill(m, nil, &model))
					checkSection(t, m, &s, &model)
				}
			}
			checkSection(t, m, &s, &model)
			distinct := map[uint16]bool{}
			for _, v := range model {
				distinct[v] = true
			}
			s.compact(m)
			checkSection(t, m, &s, &model)
			want := uint8(direct)
			switch n := len(distinct); {
			case n == 1:
				want = uniform
			case n <= 16:
				want = fourBit
			case n <= 256:
				want = eightBit
			}
			if s.Kind != want || (s.Kind == fourBit || s.Kind == eightBit) && int(s.Single) != len(distinct) {
				t.Fatalf("%d states end as kind %d with palette %d", len(distinct), s.Kind, s.Single)
			}
			s.freeBlocks(m)
			if n := slots.inUse(); n != 0 {
				t.Fatalf("%d slots leaked", n)
			}
		})
	}
}

func TestFullPaletteWithoutDeadEntriesIsPromoted(t *testing.T) {
	w, slots := testWorld(t, 24)
	m := &w.Dim.mem
	var s Section
	for i := range 300 {
		s.set(m, nil, i, uint16(i))
		want := uint8(fourBit)
		switch {
		case i == 0:
			want = uniform
		case i >= 256:
			want = direct
		case i >= 16:
			want = eightBit
		}
		if s.Kind != want {
			t.Fatalf("%d states are kind %d, want %d", i+1, s.Kind, want)
		}
		slots.Reclaim()
	}
	if n := slots.inUse(); n != 1 {
		t.Fatalf("%d slots in use", n)
	}
}

func TestBiomes(t *testing.T) {
	for _, size := range []int{64, Volume} {
		for _, span := range []int{1, 2, 4, 5, 16, 17, 256, 400} {
			w, slots := testWorld(t, 24)
			w.Dim.mem.states = testStatesOf(t, size)
			c := w.Dim.NewColumn(geom.ChunkPos{})
			r := seeded(2, uint64(span))
			cells := make([]uint16, size)
			for i := range cells {
				cells[i] = uint16(r.IntN(span))
			}
			must(t, c.FillBiomes(3, cells))
			must(t, w.Add(c))
			got := make([]uint16, size)
			c.Biomes(3).Unpack(got)
			if !slices.Equal(got, cells) {
				t.Fatalf("size %d, %d biomes: unpacked cells differ", size, span)
			}
			at := func(x, y, z int32) uint16 {
				if size == 64 {
					return cells[y>>2<<4|z>>2<<2|x>>2]
				}
				return cells[y<<8|z<<4|x]
			}
			for range 500 {
				x, y, z := r.Int32N(16), r.Int32N(16), r.Int32N(16)
				if g := c.Biome(x, y-32, z); uint16(g) != at(x, y, z) {
					t.Fatalf("size %d, %d biomes: %d,%d,%d is %d, want %d", size, span, x, y, z, g, at(x, y, z))
				}
			}
			if !c.SetBiome(5, -32+6, 7, 77) || c.Biome(5, -32+6, 7) != 77 || c.SetBiome(0, 4000, 0, 1) {
				t.Fatalf("size %d, %d biomes: SetBiome", size, span)
			}
			if c.Biome(1, -100, 1) != 0 || c.Biome(5, 5000, 5) != 0 {
				t.Fatal("biome outside the world")
			}
			w.Remove(c.Pos)
			if n := slots.inUse(); n != 0 {
				t.Fatalf("%d slots leaked", n)
			}
		}
	}
}

func TestBiomeWritesAgainstModel(t *testing.T) {
	for _, size := range []int{64, Volume} {
		for _, span := range []int{2, 4, 9, 16, 40, 256, 300} {
			w, slots := testWorld(t, 24)
			w.Dim.mem.states = testStatesOf(t, size)
			c := addColumn(t, w, 0, 0)
			r := seeded(14, uint64(span))
			side := int32(4)
			if size == Volume {
				side = 16
			}
			step := 16 / side
			model := make([]uint16, size)
			for range 20_000 {
				x, y, z, id := r.Int32N(side), r.Int32N(side), r.Int32N(side), uint16(r.IntN(span))
				if !c.SetBiome(x*step, y*step-64, z*step, registry.ID(id)) {
					t.Fatal("no memory")
				}
				model[(y*side+z)*side+x] = id
			}
			check := func() {
				got := make([]uint16, size)
				if c.Biomes(1).Unpack(got); !slices.Equal(got, model) {
					t.Fatalf("size %d, %d biomes: cells differ", size, span)
				}
				for _, bits := range []uint64{c.BiomeBits(), c.findBiomes()} {
					if i := slices.IndexFunc(model, func(id uint16) bool { return bits>>(id&63)&1 == 0 }); i >= 0 {
						t.Fatalf("size %d, %d biomes: nobody knows of %d", size, span, model[i])
					}
				}
			}
			check()
			if n := len(slots.queued); n > 20 {
				t.Fatalf("size %d, %d biomes: %d slots wait for Reclaim", size, span, n)
			}
			for i := range model {
				model[i] &= 3
				x, y, z := int32(i)%side, int32(i)/(side*side), int32(i)/side%side
				c.SetBiome(x*step, y*step-64, z*step, registry.ID(model[i]))
			}
			c.Compact()
			check()
			if want, _ := biomeWidthFor(min(span, 4), size); c.Sec[1].biomeKind() != want {
				t.Fatalf("size %d, %d biomes: kind %d after Compact, want %d", size, span, c.Sec[1].biomeKind(), want)
			}
			w.Remove(c.Pos)
			if n := slots.inUse(); n != 0 {
				t.Fatalf("%d slots leaked", n)
			}
		}
	}
}

// TestCompactAfterWrites builds something of many blocks and takes it away again.
func TestCompactAfterWrites(t *testing.T) {
	w, slots := testWorld(t, 24)
	c := addColumn(t, w, 0, 0)
	before := slots.inUse()
	for i := range int32(40) {
		c.Set(i&15, 32+i>>4, 3, registry.State(i+1))
	}
	if c.Sec[7].Kind != eightBit {
		t.Fatalf("the section has kind %d", c.Sec[7].Kind)
	}
	for i := range int32(40) {
		c.Set(i&15, 32+i>>4, 3, air)
	}
	if c.Compact(); c.Sec[7].Kind != uniform || slots.inUse() != before {
		t.Fatalf("kind %d, %d slots more than before", c.Sec[7].Kind, slots.inUse()-before)
	}
	c.Set(1, 33, 3, stone)
	at := c.Sec[7].Blocks
	c.Compact()
	if c.Set(1, 33, 3, stone); c.changes.worn.Any() || c.Sec[7].Blocks != at {
		t.Fatal("a section that is as small as it can be has to stay where it is")
	}
	checkColumn(t, c)
}

// BenchmarkCompact is for a chunk in which nothing was written, one with an edited section, and one that was edited everywhere.
func BenchmarkCompact(b *testing.B) {
	for _, edited := range []int{0, 1, 10} {
		b.Run(fmt.Sprint(edited), func(b *testing.B) {
			w, _ := benchWorld(b)
			c := w.Column(geom.ChunkPos{})
			b.ReportAllocs()
			for b.Loop() {
				for i := range edited {
					c.changes.worn.Add(i + 1)
				}
				c.Compact()
			}
		})
	}
}

func BenchmarkSectionSet(b *testing.B) {
	for _, span := range []int{10, 30, 200, 2000} {
		b.Run(fmt.Sprint(span), func(b *testing.B) {
			w, slots := testWorld(b, 24)
			m := &w.Dim.mem
			r := seeded(3, 3)
			var s Section
			var in [1 << 12]struct{ i, v uint16 }
			for k := range in {
				in[k].i, in[k].v = uint16(r.IntN(Volume)), uint16(r.IntN(span))
			}
			b.ReportAllocs()
			for n := 0; b.Loop(); n++ {
				e := &in[n&(len(in)-1)]
				s.set(m, nil, int(e.i), e.v)
			}
			slots.Reclaim()
		})
	}
}

func BenchmarkFill(b *testing.B) {
	w, slots := testWorld(b, 24)
	r := seeded(4, 4)
	var s Section
	var cells [Volume]uint16
	for i := range cells {
		cells[i] = uint16(r.IntN(9))
	}
	b.ReportAllocs()
	for b.Loop() {
		must(b, s.fill(&w.Dim.mem, nil, &cells))
		slots.Reclaim()
	}
}

// BenchmarkColumnFill is BenchmarkFill for a chunk, which also finds out where random ticks have something to do.
func BenchmarkColumnFill(b *testing.B) {
	for _, kind := range []struct {
		name string
		at   func(layer, i int) uint16
	}{
		{"stone", func(int, int) uint16 { return stone }},
		{"field", func(layer, _ int) uint16 { return []uint16{stone, crop, air}[min(layer/8, 1)+min(layer/9, 1)] }},
		{"leaves", func(_, i int) uint16 { return []uint16{air, air, leaves}[i%3] }},
	} {
		b.Run(kind.name, func(b *testing.B) {
			w, slots := testWorld(b, 24)
			c := w.Dim.NewColumn(geom.ChunkPos{})
			var cells [Volume]uint16
			for i := range cells {
				cells[i] = kind.at(i>>8, i)
			}
			b.ReportAllocs()
			for b.Loop() {
				must(b, c.Fill(3, &cells))
				slots.Reclaim()
			}
		})
	}
}

// BenchmarkSetBiome gives the cells of a column one of two biomes after the other, as plugins do that paint land.
func BenchmarkSetBiome(b *testing.B) {
	w, _ := testWorld(b, 24)
	c := addColumn(b, w, 0, 0)
	y0, i := c.Dim.MinY, int32(0)
	for b.Loop() {
		c.SetBiome(i<<2&15, y0+i>>4%96<<2, i>>2<<2&15, registry.ID(1+i/1536&1))
		i++
	}
}

// TestPaletteAgainstSlow has stretches of equal blocks around those where its steps begin and end, among one kind of blocks, a few and very many, in places of every size that a
// section has for blocks and biomes.
func TestPaletteAgainstSlow(t *testing.T) {
	r := seeded(8, 1)
	sc := new(scratch)
	lengths := []int{1, 1, 1, 2, 3, 15, 16, 17, 79, 80, 81, 143, 144, 145, 1000, Volume}
	for round := range 2000 {
		cells := make([]uint16, []int{64, 256, Volume}[round%3])
		kinds := []int{1, 2, 4, 17, 300, maxStates}[r.IntN(6)]
		for i := 0; i < len(cells); {
			v := uint16(r.IntN(kinds))
			for range min(lengths[r.IntN(1+r.IntN(len(lengths)))], len(cells)-i) {
				cells[i] = v
				i++
			}
		}
		var pal []uint16
		count := map[uint16]uint16{}
		for _, v := range cells {
			if count[v] == 0 {
				pal = append(pal, v)
			}
			count[v]++
		}
		n := sc.palette(cells)
		if !slices.Equal(sc.pal[:n], pal) {
			t.Fatalf("round %d: %d kinds instead of %d, or in another order", round, n, len(pal))
		}
		for k, v := range pal {
			if sc.count[k] != count[v] || int(sc.index[v]) != k+1 {
				t.Fatalf("round %d: %d blocks of %d with the index %d, want %d with %d", round, sc.count[k], v, sc.index[v], count[v], k+1)
			}
		}
		sc.done(n)
	}
}

func BenchmarkPalette(b *testing.B) {
	r := seeded(4, 4)
	rows := func(kinds, long int) *[Volume]uint16 {
		cells := new([Volume]uint16)
		for i := 0; i < Volume; {
			v := uint16(r.IntN(kinds))
			for n := 1 + r.IntN(long); n > 0 && i < Volume; n-- {
				cells[i] = v
				i++
			}
		}
		return cells
	}
	for _, tc := range []struct {
		name  string
		cells *[Volume]uint16
	}{{"air", rows(1, 1)}, {"stone and ores", rows(8, 60)}, {"2 mixed", rows(2, 1)}, {"4 mixed", rows(4, 1)}, {"4 in rows of 4", rows(4, 7)}, {"200 mixed", rows(200, 1)}} {
		b.Run(tc.name, func(b *testing.B) {
			sc := new(scratch)
			for b.Loop() {
				sc.done(sc.palette(tc.cells[:]))
			}
		})
	}
}
