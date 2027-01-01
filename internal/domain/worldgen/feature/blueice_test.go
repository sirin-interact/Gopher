package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func blueIceOf(tb testing.TB) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(`{"type":"blue_ice"}`))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// A lump begins below the level of the sea, in water or right above it, with packed ice above or at a side.
func TestBlueIceBegins(t *testing.T) {
	f := realFacts(t)
	ice := parse(t, f, "minecraft:blue_ice")
	type block struct {
		at   [3]int32
		name string
	}
	here, below, above, east, north := [3]int32{8, 50, 8}, [3]int32{8, 49, 8}, [3]int32{8, 51, 8}, [3]int32{9, 50, 8}, [3]int32{8, 50, 7}
	for _, c := range []struct {
		name   string
		blocks []block
		up     int32 // how much higher all of it is
		want   bool
	}{
		{"ice at a side", []block{{here, "water"}, {east, "packed_ice"}}, 0, true},
		{"ice at another side", []block{{here, "water"}, {north, "packed_ice"}}, 0, true},
		{"ice above", []block{{here, "water"}, {above, "packed_ice"}}, 0, true},
		{"ice below only", []block{{here, "water"}, {below, "packed_ice"}}, 0, false},
		{"in the ice, with water below", []block{{here, "packed_ice"}, {below, "water"}, {east, "packed_ice"}}, 0, true},
		{"no water", []block{{here, "packed_ice"}, {east, "packed_ice"}}, 0, false},
		{"water that flows", []block{{here, "water[level=3]"}, {east, "packed_ice"}}, 0, true},
		{"another ice", []block{{here, "water"}, {east, "ice"}, {north, "blue_ice"}}, 0, false},
		{"below the level of the sea", []block{{here, "water"}, {east, "packed_ice"}}, 12, true},
		{"at the level of the sea", []block{{here, "water"}, {east, "packed_ice"}}, 13, false},
	} {
		a := flatArea(f, 100)
		for _, b := range c.blocks {
			a.Set(b.at[0], b.at[1]+c.up, b.at[2], parse(t, f, "minecraft:"+b.name))
		}
		if got := blueIceOf(t).Place(a, random.NewXoroshiro(1), 8, 50+c.up, 8); got != c.want || got != (a.Get(8, 50+c.up, 8) == ice) {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// Without anything in its way a lump stays in its shape and hangs together, and blocks that are no water, ice or air stay.
func TestBlueIceGrows(t *testing.T) {
	f := realFacts(t)
	ice, packed, stone := parse(t, f, "minecraft:blue_ice"), parse(t, f, "minecraft:packed_ice"), parse(t, f, "minecraft:stone")
	wide := map[int32]int32{4: 2, 3: 2, 2: 2, 1: 2, 0: 2, -1: 2, -2: 1, -3: 1, -4: 0, -5: 0} // how far it reaches to the sides at each height
	var far [10]int32
	for seed := range int64(60) {
		a := flatArea(f, 40)
		for x := int32(0); x < 16; x++ {
			for z := int32(0); z < 16; z++ {
				for y := int32(40); y < 60; y++ {
					if x == 9 {
						a.Set(x, y, z, stone)
					} else {
						a.Set(x, y, z, packed)
					}
				}
			}
		}
		a.Set(8, 50, 8, parse(t, f, "minecraft:water[level=0]"))
		blueIceOf(t).Place(a, random.NewXoroshiro(seed), 8, 50, 8)
		for _, p := range a.ofBlock(ice) {
			dx, dy, dz := p[0]-8, p[1]-50, p[2]-8
			w, ok := wide[dy]
			if !ok || dx > 0 || -dx > w || max(dz, -dz) > w {
				t.Fatalf("blue ice at %d %d %d from the start", dx, dy, dz)
			}
			far[dy+5] = max(far[dy+5], -dx, dz, -dz)
			if dx == 0 && dy == 0 && dz == 0 {
				continue
			}
			if a.Get(p[0]-1, p[1], p[2]) != ice && a.Get(p[0]+1, p[1], p[2]) != ice && a.Get(p[0], p[1]-1, p[2]) != ice && a.Get(p[0], p[1]+1, p[2]) != ice && a.Get(p[0], p[1], p[2]-1) != ice && a.Get(p[0], p[1], p[2]+1) != ice {
				t.Fatalf("a block on its own at %v", p)
			}
		}
	}
	for h, w := range wide {
		if h < 4 && far[h+5] != w { // it rarely gets to the corners at the top
			t.Errorf("at the height %d it reaches %d, want %d", h, far[h+5], w)
		}
	}
}

func BenchmarkBlueIce(b *testing.B) {
	f := realFacts(b)
	l, a, r := blueIceOf(b), flatArea(f, 100), random.NewXoroshiro(1)
	water, packed := parse(b, f, "minecraft:water[level=0]"), parse(b, f, "minecraft:packed_ice")
	b.ReportAllocs()
	for b.Loop() {
		a.Set(8, 50, 8, water)
		a.Set(8, 51, 8, packed)
		l.Place(a, r, 8, 50, 8)
	}
}
