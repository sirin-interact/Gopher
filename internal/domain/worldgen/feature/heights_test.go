package feature

import (
	"math/bits"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// slowMeasure is measure as it was before it was made quick. It is the reference of TestMeasureAgainstSlow.
func slowMeasure(a *Facts, c *Chunk, bottom int32, kinds uint8) {
	for i := range 256 {
		left := kinds
		for y := len(c.States)>>8 - 1; y >= 0 && left != 0; y-- {
			for found := a.counts(c.States[y<<8|i]) & left; found != 0; found &= found - 1 {
				kind := bits.TrailingZeros8(found)
				c.Heights[kind][i] = bottom + int32(y) + 1
				left &^= 1 << kind
			}
		}
		for ; left != 0; left &= left - 1 {
			c.Heights[bits.TrailingZeros8(left)][i] = bottom
		}
	}
}

// slowBiomeSet is biomeSet as it was before it was made quick.
func slowBiomeSet(c *Chunk) *Set {
	var top uint16
	for _, b := range c.Biomes {
		top = max(top, b)
	}
	s := &Set{make([]uint64, (int(top)>>6)+1)}
	for _, b := range c.Biomes {
		s.words[b>>6] |= 1 << (b & 63)
	}
	return s
}

// firstHeight finds the first height that differs, as the map and the column of it. It returns -1 when all are equal.
func firstHeight(got, want [maps][256]int32) (int, int) {
	for k := range maps {
		for i := range 256 {
			if got[k][i] != want[k][i] {
				return k, i
			}
		}
	}
	return -1, 0
}

// TestMeasureAgainstSlow measures 200 random chunks twice, once the quick way and once the slow one, and compares them.
func TestMeasureAgainstSlow(t *testing.T) {
	f := realFacts(t)
	names := []string{"minecraft:stone", "minecraft:dirt", "minecraft:oak_leaves", "minecraft:water", "minecraft:cave_air", "minecraft:deepslate",
		"minecraft:grass_block", "minecraft:oak_log", "minecraft:glowstone", "minecraft:granite"}
	blocks := make([]State, len(names))
	for i, n := range names {
		blocks[i] = parse(t, f, n)
	}
	r := random.NewXoroshiro(11)
	for round := range 200 {
		c := &Chunk{X: 3, Z: 5, States: make([]State, 384<<8), Biomes: make([]uint16, 384<<8)}
		for k := range c.States {
			c.States[k] = blocks[r.IntN(int32(len(blocks)))] // a place counts for some of the maps and not for others
			c.Biomes[k] = uint16(r.IntN(97))
		}
		// water and leaves in between, some columns empty, some full to the top
		for i := range 256 {
			switch round % 5 {
			case 0: // nothing but air
			case 1: // stone up to below the ground, water above
				for y := range 384 {
					if y < 134+i%20 {
						c.States[y<<8|i] = blocks[0]
					} else {
						c.States[y<<8|i] = blocks[3]
					}
				}
			case 2: // stone up to the top, leaves and dirt in between
				for y := range 384 {
					if y < 384 {
						c.States[y<<8|i] = blocks[0]
					}
					if y > 200 && y < 260 && y%3 == 0 {
						c.States[y<<8|i] = blocks[1+r.IntN(2)]
					}
				}
			case 3: // a little of everything from the bottom to a height of one column
				for y := range 384 {
					if y < 60+int(r.IntN(200)) {
						c.States[y<<8|i] = blocks[r.IntN(int32(len(blocks)))]
					} else {
						c.States[y<<8|i] = f.Air
					}
				}
			case 4: // cave air with stone around it, the three kinds of air
				for y := range 384 {
					c.States[y<<8|i] = blocks[0]
					if y > 70 && y%7 < 3 {
						c.States[y<<8|i] = []State{f.Air, f.CaveAir, f.Nothing, blocks[3], blocks[2]}[y%5]
					}
				}
			}
		}
		for _, kinds := range []uint8{living, 1<<SurfaceOfGround | 1<<FloorOfGround, 1<<maps - 1} {
			fast, slow := &Chunk{States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes)}, &Chunk{States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes)}
			f.measure(fast, -64, kinds)
			slowMeasure(f, slow, -64, kinds)
			if where, at := firstHeight(fast.Heights, slow.Heights); where != -1 {
				t.Errorf("round %d, kinds %08b: map %d, column %d is %d, want %d", round, kinds, where, at, fast.Heights[where][at], slow.Heights[where][at])
			}
		}
		// with a height from which on there is only air, as chunks are made
		full := len(c.States)
		for full > 256 && c.States[full-1] == f.Air {
			full--
		}
		fast, slow := &Chunk{States: c.States, Above: int32(full-1)>>8 + 1 - 64}, &Chunk{States: c.States}
		f.measure(fast, -64, 1<<maps-1)
		slowMeasure(f, slow, -64, 1<<maps-1)
		if where, at := firstHeight(fast.Heights, slow.Heights); where != -1 {
			t.Errorf("round %d, air above %d: map %d, column %d is %d, want %d", round, fast.Above, where, at, fast.Heights[where][at], slow.Heights[where][at])
		}
		// and the two maps of the ground of Measure itself, at another bottom
		for _, bottom := range []int32{-64, 0} {
			fast, slow := &Chunk{States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes)}, &Chunk{States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes)}
			f.Measure(fast, bottom)
			slowMeasure(f, slow, bottom, 1<<SurfaceOfGround|1<<FloorOfGround)
			if where, at := firstHeight(fast.Heights, slow.Heights); where != -1 {
				t.Errorf("round %d, bottom %d: map %d, column %d is %d, want %d", round, bottom, where, at, fast.Heights[where][at], slow.Heights[where][at])
			}
		}
	}
}

// TestBiomeSetAgainstSlow sets the biomes of 200 random chunks twice, once the quick way and once the slow one, and compares them.
func TestBiomeSetAgainstSlow(t *testing.T) {
	f := realFacts(t)
	r := random.NewXoroshiro(13)
	for round := range 200 {
		c := &Chunk{States: make([]State, 384<<8), Biomes: make([]uint16, 384<<8)}
		for k := range c.States {
			c.States[k] = f.Air
			switch round % 4 {
			case 0:
				c.Biomes[k] = uint16(r.IntN(10))
			case 1:
				c.Biomes[k] = uint16(r.IntN(400))
			case 2:
				c.Biomes[k] = uint16(k >> 8 % 70)
			case 3:
				c.Biomes[k] = 0
				if k>>8 < 100 {
					c.Biomes[k] = 4200 // a gap below a biome has to stay in the set
				}
			}
		}
		if fast, slow := c.biomeSet(), slowBiomeSet(&Chunk{Biomes: slices.Clone(c.Biomes)}); !slices.Equal(fast.words, slow.words) {
			t.Errorf("round %d: the set is %v, want %v", round, fast.words, slow.words)
		}
	}
}

// TestMeasureAllocs and TestBiomeSetAllocs hold that measuring and the set of the biomes take nothing.
func TestMeasureAllocs(t *testing.T) {
	f := realFacts(t)
	c := &Chunk{States: make([]State, 384<<8), Biomes: make([]uint16, 384<<8)}
	for k := range c.States {
		c.States[k] = f.Air
	}
	f.measure(c, -64, living) // the first run may still allocate
	if n := testing.AllocsPerRun(10, func() { f.Measure(c, -64) }); n != 0 {
		t.Fatalf("measure takes %v allocations", n)
	}
	if n := testing.AllocsPerRun(10, func() { c.biomeSet() }); n != 0 {
		t.Fatalf("biomeSet takes %v allocations after the first", n)
	}
}

// chunkMaker makes chunks like those of the ground: 384 blocks, stone up to a height of about 70, dirt and leaves
// around the ground, water at the sea level, air above. It is made once for a benchmark.
type chunkMaker struct {
	f          *Facts
	stone      State
	dirt       State
	leaves     State
	water      State
	scratch    Chunk // the states and the biomes are made again in it
	chunk      *Chunk
	r          *random.Xoroshiro
	biomesOf   int // kinds of biomes to spread over the blocks
	inRuns     int // the blocks of a biome lie so many one after another, 0 for each block on its own
	firstBiome State
}

func newChunkMaker(tb testing.TB, f *Facts, biomesOf, inRuns int) *chunkMaker {
	m := &chunkMaker{f: f, r: random.NewXoroshiro(5), biomesOf: biomesOf, inRuns: inRuns}
	m.chunk = &m.scratch
	m.stone = parse(tb, f, "minecraft:stone")
	m.dirt = parse(tb, f, "minecraft:dirt")
	m.leaves = parse(tb, f, "minecraft:oak_leaves")
	m.water = parse(tb, f, "minecraft:water")
	m.firstBiome = 3 // any biome, the numbers of the biomes of the data are of the ground
	m.chunk.States = make([]State, 384<<8)
	m.chunk.Biomes = make([]uint16, 384<<8)
	return m
}

func (m *chunkMaker) make() *Chunk {
	c := m.chunk
	for i := range 256 {
		ground := 70 + int(m.r.IntN(7)) // the ground, as y from the bottom
		for y := range 384 {
			at := y<<8 | i
			switch {
			case y < ground-4:
				c.States[at] = m.stone
			case y < ground:
				c.States[at] = m.dirt
			case y < ground+3 && m.r.IntN(3) == 0:
				c.States[at] = m.leaves
			case y == 127:
				c.States[at] = m.water
			default:
				c.States[at] = m.f.Air
			}
		}
	}
	for i := range c.Biomes {
		switch {
		case m.biomesOf <= 1: // 0 takes no biomes at all, as the benchmarks of the ground do
			c.Biomes[i] = m.firstBiome
		case m.inRuns > 0: // as the biomes of a chunk lie, in regions of blocks
			c.Biomes[i] = m.firstBiome + uint16((i>>8/m.inRuns)%m.biomesOf)
		default: // every block on its own, the worst case of the set
			c.Biomes[i] = m.firstBiome + uint16(m.r.IntN(int32(m.biomesOf)))
		}
	}
	return c
}

// groundMaker makes one chunk of the ground once and measures it again and again, so that the time is that of the measuring.
func groundMaker(b *testing.B, f *Facts, kinds uint8) *Chunk {
	b.Helper()
	c := newChunkMaker(b, f, 0, 0).make()
	f.measure(c, -64, kinds) // the first run may still allocate
	return c
}

func BenchmarkMeasure(b *testing.B) {
	f := realFacts(b)
	c := groundMaker(b, f, 1<<SurfaceOfGround|1<<FloorOfGround)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		f.Measure(c, -64)
	}
}

// BenchmarkMeasureWake is the wake of an area, which measures all the maps.
func BenchmarkMeasureWake(b *testing.B) {
	f := realFacts(b)
	c := groundMaker(b, f, living)
	var chunks [9]*Chunk
	for i := range chunks {
		chunks[i] = c
	}
	a := NewArea(f, 1, -64, 320, 63, chunks)
	c.alive = false
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		c.alive = false
		a.wake(c)
	}
}

func BenchmarkBiomeSetSlow(b *testing.B) {
	f := realFacts(b)
	c := newChunkMaker(b, f, 4, 8).make()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		slowBiomeSet(c)
	}
}

func BenchmarkMeasureSlow(b *testing.B) {
	f := realFacts(b)
	c := newChunkMaker(b, f, 0, 0).make()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		slowMeasure(f, c, -64, 1<<SurfaceOfGround|1<<FloorOfGround)
	}
}

func BenchmarkBiomeSet(b *testing.B) {
	f := realFacts(b)
	for _, kinds := range []struct {
		of, runs int
		name     string
	}{
		{1, 0, "1 kind"},
		{4, 8, "4 kinds in regions"},
		{4, 0, "4 kinds, every block on its own"},
	} {
		b.Run(kinds.name, func(b *testing.B) {
			c := newChunkMaker(b, f, kinds.of, kinds.runs).make()
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				c.biomesIn = nil
				c.biomeSet()
			}
		})
	}
}
