package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func deltaOf(tb testing.TB, size, rim string) Feature {
	tb.Helper()
	d, err := testBook(tb).Feature(json.RawMessage(`{"type":"delta_feature","contents":{"id":"gold_block"},"rim":{"id":"emerald_block"},"size":` + size + `,"rim_size":` + rim + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return d
}

func TestDeltaShape(t *testing.T) {
	f := realFacts(t)
	gold, green, stone := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:emerald_block"), parse(t, f, "minecraft:stone")
	plain, edged := 0, 0
	for seed := range int64(200) {
		a := flatArea(f, 60)
		if !deltaOf(t, "3", "1").Place(a, random.NewXoroshiro(seed), 8, 59, 8) {
			t.Fatal("no delta on flat ground")
		}
		for x := int32(-8); x < 24; x++ {
			for z := int32(-8); z < 24; z++ {
				if a.Get(x, 58, z) != stone || a.Get(x, 60, z) != a.Air {
					t.Fatal("another layer changed")
				}
			}
		}
		// A diamond of 3 has 25 cells. Without an edge that is all.
		switch inner, outer := len(a.ofBlock(gold)), len(a.ofBlock(green)); {
		case outer == 0 && inner == 25:
			plain++
		case outer > 0 && a.Get(5, 59, 8) == green && a.Get(8, 59, 5) == green && a.Get(9, 59, 9) == gold:
			edged++
		default:
			t.Fatalf("seed %d: %d cells of the contents, %d of the edge", seed, inner, outer)
		}
	}
	if plain < 8 || plain > 40 || edged+plain != 200 {
		t.Errorf("%d deltas without an edge, %d with one", plain, edged)
	}
}

func TestDeltaLeavesAlone(t *testing.T) {
	f := realFacts(t)
	gold, bedrock := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:bedrock")
	a := flatArea(f, 60)
	a.Set(9, 59, 8, bedrock)
	a.Set(7, 60, 8, bedrock) // something above
	a.Set(8, 59, 10, a.Air)  // a pit: it is filled, but the cell that came before it stays
	a.Set(8, 58, 6, a.Air)   // nothing below
	deltaOf(t, "3", "0").Place(a, random.NewXoroshiro(1), 8, 59, 8)
	for _, p := range [][2]int32{{9, 8}, {7, 8}, {8, 9}, {8, 6}} {
		if a.Get(p[0], 59, p[1]) == gold {
			t.Errorf("the block at %v changed", p)
		}
	}
	if n := len(a.ofBlock(gold)); n != 25-4 {
		t.Errorf("%d cells changed", n)
	}
	// Above and below the top of the ground nothing happens.
	for _, y := range []int32{58, 60, -64, 319} {
		if a := flatArea(f, 60); deltaOf(t, "3", "1").Place(a, random.NewXoroshiro(1), 8, y, 8) || len(a.ofBlock(gold)) > 0 {
			t.Errorf("a delta at %d", y)
		}
	}
}

// TestDeltaShift moves a pool by two to the south without an edge. The cell two steps further then comes from the cell in between, unless that
// one was made before its turn: of two cells that are equally far the southern one is the first.
func TestDeltaShift(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	seen := map[int]bool{}
	for seed := range int64(300) {
		a := flatArea(f, 60)
		deltaOf(t, "1", `{"type":"weighted_list","distribution":[{"data":0,"weight":1},{"data":2,"weight":1}]}`).Place(a, random.NewXoroshiro(seed), 8, 59, 8)
		l := a.ofBlock(gold)
		south := len(l) == 5
		for _, p := range l {
			south = south && p[2] >= 9 && p[2] <= 11
		}
		if south { // the whole diamond around (8, 10)
			seen[len(l)] = true
		}
	}
	if !seen[5] {
		t.Error("no pool that moved to the south as a whole")
	}
}

func BenchmarkDelta(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"delta"`))
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name string
		y    int32
	}{{"ground", 59}, {"rock", 50}} {
		b.Run(c.name, func(b *testing.B) {
			a := flatArea(realFacts(b), 60)
			bed := parse(b, a.Facts, "minecraft:bedrock")
			stone := a.Get(0, 0, 0)
			for i := range int32(256) { // every second cell can be changed, but a neighbour cannot
				if (i+i>>4)&1 == 0 {
					a.Set(i&15, 59, i>>4, bed)
				}
			}
			var r random.Source = random.NewXoroshiro(3)
			b.ReportAllocs()
			for b.Loop() {
				p.Place(a, r, 8, c.y, 8)
				if c.y == 59 {
					for i := range int32(256) {
						if (i+i>>4)&1 == 1 {
							a.Chunks[4].States[(59+64)<<8|i] = stone
						}
					}
				}
			}
		})
	}
}
