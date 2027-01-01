package feature

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// dealt deals numbers that a test has chosen and counts them.
type dealt struct {
	random.Source
	n     int
	value func(n int) float32
}

func (r *dealt) Float() float32 {
	r.n++
	return r.value(r.n - 1)
}

func magmaOf(tb testing.TB, search, radius int, chance float64) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(fmt.Sprintf(`{"type":"underwater_magma","floor_search_range":%d,"placement_radius_around_floor":%d,"placement_probability_per_valid_position":%v}`, search, radius, chance)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// flooded returns stone up to 39 and water from 40 to 62.
func flooded(tb testing.TB, f *Facts) *Area {
	a, water := flatArea(f, 40), parse(tb, f, "minecraft:water[level=0]")
	for x := int32(-16); x < 32; x++ {
		for z := int32(-16); z < 32; z++ {
			for y := int32(40); y < 63; y++ {
				a.Set(x, y, z, water)
			}
		}
	}
	return a
}

func lowest(int) float32 { return 0 }

// The floor has to lie less far below the start than the range says, and the start has to be water.
func TestMagmaLooksForTheFloor(t *testing.T) {
	f := realFacts(t)
	magma := parse(t, f, "minecraft:magma_block")
	for _, c := range []struct {
		search int
		y      int32
		want   int // blocks of magma with a radius of 1: two layers of nine, as the third is water
	}{{5, 39, 0}, {5, 40, 18}, {5, 43, 18}, {5, 44, 0}, {1, 40, 0}, {2, 40, 18}, {2, 41, 0}, {5, 70, 0}} {
		a, r := flooded(t, f), &dealt{value: lowest}
		some := magmaOf(t, c.search, 1, 1).Place(a, r, 8, c.y, 8)
		if got := len(a.ofBlock(magma)); got != c.want || some != (c.want > 0) {
			t.Errorf("range %d from %d: %d blocks of magma and %v, want %d", c.search, c.y, got, some, c.want)
		}
		if want := map[bool]int{true: 27}[c.want > 0]; r.n != want {
			t.Errorf("range %d from %d: %d numbers, want %d", c.search, c.y, r.n, want)
		}
	}
}

// Each place takes a number, by z, then y, then x.
func TestMagmaNumbers(t *testing.T) {
	f := realFacts(t)
	magma := parse(t, f, "minecraft:magma_block")
	for i := range 27 {
		a := flooded(t, f)
		magmaOf(t, 5, 1, 0.5).Place(a, &dealt{value: func(n int) float32 {
			if n == i {
				return 0.49
			}
			return 0.5
		}}, 8, 41, 8)
		x, y, z := int32(7+i%3), int32(38+i/3%3), int32(7+i/9)
		got := a.ofBlock(magma)
		if y == 40 && len(got) == 0 {
			continue // water
		}
		if len(got) != 1 || got[0] != [3]int32{x, y, z} {
			t.Errorf("the number %d: %v, want %d %d %d", i, got, x, y, z)
		}
	}
}

// Nothing may be open below and beside. What counts is the face towards the block, and it has to hide what is behind it. Above everything may be.
func TestMagmaNeedsClosedSides(t *testing.T) {
	f := realFacts(t)
	magma := parse(t, f, "minecraft:magma_block")
	for _, c := range []struct {
		beside, name string
		at           [3]int32
		want         bool
	}{
		{"stone", "stone below", [3]int32{0, -1, 0}, true},
		{"water[level=0]", "water below", [3]int32{0, -1, 0}, false},
		{"water[level=0]", "water above", [3]int32{0, 1, 0}, true},
		{"air", "air in the north", [3]int32{0, 0, -1}, false},
		{"glass", "glass in the south", [3]int32{0, 0, 1}, false},
		{"ice", "ice in the east", [3]int32{1, 0, 0}, false},
		{"soul_sand", "soul sand in the west", [3]int32{-1, 0, 0}, true},
		{"snow[layers=8]", "a full block of snow in the west", [3]int32{-1, 0, 0}, true},
		{"oak_slab[type=top]", "the full face of a slab below", [3]int32{0, -1, 0}, true},
		{"oak_slab[type=bottom]", "the low slab below", [3]int32{0, -1, 0}, false},
		{"oak_slab[type=top]", "a slab in the east", [3]int32{1, 0, 0}, false},
		{"oak_stairs[facing=north]", "the back of stairs in the south", [3]int32{0, 0, 1}, true},
		{"oak_stairs[facing=south]", "the front of stairs in the south", [3]int32{0, 0, 1}, false},
	} {
		a := flooded(t, f)
		a.Set(8+c.at[0], 39+c.at[1], 8+c.at[2], parse(t, f, "minecraft:"+c.beside))
		magmaOf(t, 9, 0, 1).Place(a, &dealt{value: lowest}, 8, 41, 8)
		if got := a.Get(8, 39, 8) == magma; got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
	shut := f.shutFaces()
	for name, want := range map[string]uint8{"stone": 63, "air": 0, "glass": 0, "oak_leaves": 0, "oak_slab[type=bottom]": 1 << geom.Down, "farmland": 1 << geom.Down} {
		if got := shut[parse(t, f, "minecraft:"+name)]; got != want {
			t.Errorf("%s hides at %06b, want %06b", name, got, want)
		}
	}
	for s := range f.Data.States {
		if shut[s] != 0 && f.Data.States[s].Flags&registry.Occludes == 0 {
			t.Fatalf("the state %d hides something", s)
		}
	}
}

func TestMagmaTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	m, a, r := magmaOf(t, 5, 1, 0.5), flooded(t, f), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { m.Place(a, r, 8, 42, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkMagma(b *testing.B) {
	f := realFacts(b)
	m, a, r := magmaOf(b, 5, 1, 0.5), flooded(b, f), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		m.Place(a, r, 8, 42, 8)
	}
}
