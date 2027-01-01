package feature

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// TestSmallIsland compares the layers of islands with those of the game: how many blocks each of the eleven sizes has.
func TestSmallIsland(t *testing.T) {
	blocks := map[int]int32{9: 2, 21: 3, 25: 4, 37: 5, 45: 6, 69: 7, 77: 8, 97: 9, 109: 10, 137: 11, 145: 12}
	f, seen := endOf(t, `{"type":"end_island"}`), map[string]bool{}
	for seed := range int64(300) {
		a := flatArea(realFacts(t), 20)
		stone := parse(t, a.Facts, "minecraft:end_stone")
		f.Place(a, random.NewXoroshiro(seed), 8, 100, 0)
		r, y := random.NewXoroshiro(seed), int32(100)
		for size := r.IntN(3)*2 + 8; size >= 2; y-- {
			n := 0
			for x := int32(0); x < 16; x++ {
				for z := int32(-8); z < 8; z++ {
					if a.Get(x, y, z) == stone {
						n++
					}
				}
			}
			if blocks[n] != size {
				t.Fatalf("seed %d: the layer %d has %d blocks, want the size %d", seed, y, n, size)
			}
			step := r.IntN(2)*2 + 1
			seen[fmt.Sprint(size, step)] = true
			size -= step
		}
		if a.Get(8, y, 0) != a.Air || a.Get(8, 101, 0) != a.Air {
			t.Fatalf("seed %d: the island goes on", seed)
		}
		checkHeights(t, a)
	}
	if len(seen) != 22 {
		t.Errorf("only %d of 22 steps occurred", len(seen))
	}
}

func BenchmarkSmallIsland(b *testing.B) {
	f := endOf(b, `{"type":"end_island"}`)
	a := flatArea(realFacts(b), 20)
	r := random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		f.Place(a, r, 8, 100, 8)
	}
}
