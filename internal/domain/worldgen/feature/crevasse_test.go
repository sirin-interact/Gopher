package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const crackInStone = `{"type":"crevasse","acceptable_barrier":{"type":"matching_block_tag","tag":"minecraft:blocks_fluid_flow"},
	"carvable_blocks":{"type":"matching_block_tag","tag":"minecraft:blocks_fluid_flow"},"carve_depth":8,"column_surface_search_range":8,
	"cursor_surface_search_range":8,"fill_block":{"id":"minecraft:water","properties":{"level":"0"}},"fill_depth":5,"max_length":16,
	"max_width":4,"min_footprint":10,"surface_block":"minecraft:gold_block","tapering":0.6,"turn_factor":0.05,"twistiness":4.0}`

func crevasseOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(crackInStone)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// cracked returns flat ground up to 60 with a crevasse around 8 8, and its columns.
func cracked(tb testing.TB, c Feature, seed int64, change func(*Area)) (*Area, [][3]int32) {
	tb.Helper()
	f := realFacts(tb)
	a := flatArea(f, 60)
	if change != nil {
		change(a)
	}
	gold, _ := f.Parse("minecraft:gold_block")
	c.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
	return a, a.ofBlock(gold)
}

// below counts the blocks of a state below the lid of a column.
func (a *Area) below(p [3]int32, s State) (n int32) {
	for y := p[1] - 1; a.Get(p[0], y, p[2]) == a.Air || a.Get(p[0], y, p[2]) != a.Nothing && a.Fluid(a.Get(p[0], y, p[2])).Amount > 0; y-- {
		if a.Get(p[0], y, p[2]) == s {
			n++
		}
	}
	return n
}

func TestCrevasseIsDeepAndWetInTheMiddle(t *testing.T) {
	f := realFacts(t)
	water, _ := f.Parse("minecraft:water[level=0]")
	for seed := range int64(40) {
		a, lid := cracked(t, crevasseOf(t), seed, nil)
		if len(lid) < 30 || len(lid) > 70 {
			t.Fatalf("seed %d: %d columns", seed, len(lid))
		}
		for _, p := range lid {
			dx, dz := p[0]-8, p[2]-8
			far := dx*dx + dz*dz
			air, wet := a.below(p, f.Air), a.below(p, water)
			if p[1] != 59 || air > 3 || wet > 4 {
				t.Errorf("seed %d: a column at %v with %d of air and %d of water", seed, p, air, wet)
			}
			if far <= 2 && (air != 3 || wet != 4) {
				t.Errorf("seed %d: %d of air and %d of water in the middle", seed, air, wet)
			}
			if far > 110 || far > 81 && wet > 0 {
				t.Errorf("seed %d: a column at %v with %d of water", seed, p, wet)
			}
		}
	}
}

func TestCrevasseValues(t *testing.T) {
	for name, c := range map[string]struct {
		changes  []string
		min, max int // columns of 20 crevasses
	}{
		"short":               {[]string{`"max_length":16`, `"max_length":5`}, 20 * 14, 20 * 26},
		"narrow":              {[]string{`"max_width":4`, `"max_width":2`}, 20 * 10, 20 * 40},
		"wide":                {[]string{`"max_width":4`, `"max_width":8`}, 20 * 110, 20 * 220},
		"too small":           {[]string{`"max_width":4`, `"max_width":2`, `"max_length":16`, `"max_length":4`, `"min_footprint":10`, `"min_footprint":20`}, 0, 0},
		"no ground that fits": {[]string{`"carvable_blocks":{"type":"matching_block_tag","tag":"minecraft:blocks_fluid_flow"}`, `"carvable_blocks":{"type":"matching_block_tag","tag":"minecraft:ice"}`}, 0, 0},
	} {
		n, one := 0, crevasseOf(t, c.changes...)
		for seed := range int64(20) {
			_, lid := cracked(t, one, seed, nil)
			n += len(lid)
		}
		if n < c.min || n > c.max {
			t.Errorf("%s: %d columns in 20, want %d to %d", name, n, c.min, c.max)
		}
	}
	for _, size := range []string{`"max_length":18`, `"max_width":9`} {
		part := strings.Split(size, ":")[0]
		was := map[string]string{`"max_length"`: `"max_length":16`, `"max_width"`: `"max_width":4`}[part]
		if _, err := testBook(t).Feature(json.RawMessage(strings.Replace(crackInStone, was, size, 1))); err == nil {
			t.Errorf("no error for %s", size)
		}
	}
}

// A cliff ends a crevasse: it does not go on above a step of two blocks.
func TestCrevasseEndsAtACliff(t *testing.T) {
	f := realFacts(t)
	stone, _ := f.Parse("minecraft:stone")
	for seed := range int64(20) {
		_, lid := cracked(t, crevasseOf(t, `"min_footprint":10`, `"min_footprint":1`), seed, func(a *Area) {
			for x := int32(10); x < 32; x++ {
				for z := int32(-16); z < 32; z++ {
					a.Set(x, 60, z, stone)
					a.Set(x, 61, z, stone)
				}
			}
		})
		for _, p := range lid {
			if p[0] >= 10 {
				t.Errorf("seed %d: a column at %v", seed, p)
			}
		}
	}
}

// Water never runs out of a crevasse: where a cave lies beside its water, the top of the column closes it. A fluid beside a dry block ends the
// column before it.
func TestCrevasseKeepsItsWater(t *testing.T) {
	f := realFacts(t)
	water, _ := f.Parse("minecraft:water[level=0]")
	lava, _ := f.Parse("minecraft:lava[level=0]")
	for _, c := range []struct {
		name string
		s    State
		y    int32
	}{{"a cave", f.Air, 53}, {"lava in the wall", lava, 53}, {"water above the level", water, 57}} {
		for seed := range int64(20) {
			a, lid := cracked(t, crevasseOf(t), seed, func(a *Area) {
				for x := int32(-16); x < 32; x++ {
					for z := int32(10); z < 32; z++ {
						a.Set(x, c.y, z, c.s)
					}
				}
			})
			if len(lid) < 10 {
				t.Errorf("%s, seed %d: %d columns", c.name, seed, len(lid))
			}
			for _, p := range a.ofBlock(water) {
				if p[1] == c.y && c.s == water {
					continue
				}
				if p[1] > 55 {
					t.Errorf("%s, seed %d: water at %v", c.name, seed, p)
				}
				for _, d := range [][3]int32{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}, {0, -1, 0}} {
					if s := a.Get(p[0]+d[0], p[1]+d[1], p[2]+d[2]); s == f.Air || s == lava {
						t.Errorf("%s, seed %d: nothing holds the water at %v", c.name, seed, p)
					}
				}
			}
		}
	}
}

func TestCrevasseTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	c, a, r := crevasseOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { c.Place(a, r, 8, 60, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkCrevasse(b *testing.B) {
	f := realFacts(b)
	c, a, r := crevasseOf(b), flatArea(f, 60), random.NewXoroshiro(1)
	lid, _ := f.Parse("minecraft:gold_block")
	stone, _ := f.Parse("minecraft:stone")
	b.ReportAllocs()
	for b.Loop() {
		c.Place(a, r, 8, 60, 8)
		for x := int32(-4); x < 21; x++ {
			for z := int32(-4); z < 21; z++ {
				if a.Get(x, 59, z) == lid {
					for y := int32(51); y < 60; y++ {
						a.Set(x, y, z, stone)
					}
				}
			}
		}
	}
}
