package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func spreadOf(tb testing.TB, tries, offsets, near string) Feature {
	tb.Helper()
	s, err := testBook(tb).Feature(json.RawMessage(`{"type":"random_neighbor_spread","block":{"id":"gold_block"},"accepted_neighbors":` + near + `,
		"attempts":` + tries + `,"can_replace":{"type":"matching_block_tag","tag":"minecraft:air"},` + offsets + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

const nearby = `"xz_offset":{"type":"uniform","min_inclusive":-4,"max_inclusive":4},"y_offset":{"type":"uniform","min_inclusive":-4,"max_inclusive":4}`

// TestSpreadGrowsThreads sees that every block but the first one had one neighbour when it came, so that no ring is ever closed.
func TestSpreadGrowsThreads(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	for _, at := range [][3]int32{{8, 100, 8}, {0, 100, 15}, {8, -64, 8}, {15, 319, 0}} { // inside of a chunk, in its corner, at the ends of the world
		for seed := range int64(50) {
			a := flatArea(f, -64)
			spreadOf(t, "4000", nearby, `"gold_block"`).Place(a, random.NewXoroshiro(seed), at[0], at[1], at[2])
			l, sides := a.ofBlock(gold), 0
			has := map[[3]int32]bool{}
			for _, p := range l {
				has[p] = true
			}
			for _, p := range l {
				for _, d := range sideOf {
					if has[[3]int32{p[0] + d[0], p[1] + d[1], p[2] + d[2]}] {
						sides++
					}
				}
			}
			if len(l) < 20 || sides != 2*(len(l)-1) {
				t.Fatalf("at %v: %d blocks with %d sides in common", at, len(l), sides/2)
			}
		}
	}
}

func TestSpreadStart(t *testing.T) {
	f := realFacts(t)
	gold, stone := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:stone")
	a := flatArea(f, 60)
	if !spreadOf(t, "0", nearby, `"stone"`).Place(a, random.NewXoroshiro(1), 8, 30, 8) || a.Get(8, 30, 8) != gold {
		t.Error("the start inside of rock is not taken")
	}
	// A place on flat rock has one neighbour of rock, in the air none, and in a hole for one block five.
	for _, c := range []struct {
		y, hole int32
		grows   bool
	}{{60, 0, true}, {61, 0, false}, {59, 1, false}} {
		a := flatArea(f, 60)
		if c.hole > 0 {
			a.Set(10, 59, 8, a.Air)
		}
		one := spreadOf(t, "1", `"xz_offset":{"type":"uniform","min_inclusive":0,"max_inclusive":0},"y_offset":0`, `"stone"`)
		a.Set(8, c.y, 8, a.Air)
		one.Place(a, random.NewXoroshiro(1), 8, c.y, 8)
		if a.Get(8, 59, 8) != stone && c.y == 60 {
			t.Error("the ground is gone")
		}
		if got := one.(*spread).oneNear(a, 10, c.y, 8); got != c.grows {
			t.Errorf("one neighbour at %d: %v", c.y, got)
		}
	}
}

func BenchmarkGlowstone(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"glowstone_extra"`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), -64)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		p.Place(a, r, 8, 100, 8)
		b.StopTimer()
		for y := int32(88); y <= 101; y++ {
			for i := range int32(256) {
				a.Set(i&15, y, i>>4, a.Air)
			}
		}
		b.StartTimer()
	}
}
