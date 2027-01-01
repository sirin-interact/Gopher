package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// fixed is a Source that draws the same again and again: whole numbers from a list, and always one float.
type fixed struct {
	random.Source
	ints  []int32
	float float32
	n     int // of the whole numbers that were drawn
}

func (f *fixed) IntN(n int32) int32 {
	v := f.ints[min(f.n, len(f.ints)-1)]
	f.n++
	return min(v, n-1)
}
func (f *fixed) Float() float32 { return f.float }

func spikeOf(tb testing.TB, on, over, state string) Feature {
	tb.Helper()
	s, err := testBook(tb).Feature(json.RawMessage(`{"type":"spike","can_place_on":{"type":"matching_blocks","blocks":"` + on + `"},"can_replace":{"type":"matching_blocks","blocks":"` + over + `"},"state":"` + state + `"}`))
	if err != nil {
		tb.Fatal(err)
	}
	return s
}

// slice draws the blocks of a kind in the layer z from high down to low, between x 4 and 12.
func slice(a *Area, s State, high, low, z int32) string {
	var b strings.Builder
	for y := high; y >= low; y-- {
		for x := int32(4); x <= 12; x++ {
			if a.Get(x, y, z) == s {
				b.WriteByte('#')
			} else {
				b.WriteByte('.')
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestSpikeShape(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	spike := spikeOf(t, "stone", "stone", "gold_block")
	// The height is 7 + the second number, the width a quarter of it + the third. The float decides whether the edges stay.
	for _, c := range []struct {
		name  string
		draw  *fixed
		z     int32
		low   int32
		drawn string
	}{
		{"thin", &fixed{ints: []int32{0, 0, 0}, float: 0.74}, 8, 58, "" + // the lower half has no edges
			"....#....\n....#....\n....#....\n....#....\n....#....\n...###...\n...###...\n....#....\n"},
		{"thin, bare", &fixed{ints: []int32{0, 0, 0}, float: 0.75}, 8, 58, "" +
			"....#....\n....#....\n....#....\n....#....\n....#....\n....#....\n....#....\n....#....\n"},
		{"wide", &fixed{ints: []int32{0, 1, 1, 5, 0}, float: 0.5}, 8, 54, "" +
			"....#....\n....#....\n...###...\n...###...\n..#####..\n..#####..\n..#####..\n.#######.\n..#####..\n..#####..\n..#####..\n...###...\n...###...\n"},
		{"wide, beside the middle", &fixed{ints: []int32{0, 1, 1, 5, 0}, float: 0.5}, 11, 54, "" +
			".........\n.........\n.........\n.........\n.........\n.........\n.........\n...###...\n.........\n.........\n.........\n.........\n.........\n"},
	} {
		a := flatArea(f, 60)
		if !spike.Place(a, c.draw, 8, 60, 8) {
			t.Fatalf("%s: no spike", c.name)
		}
		if got := slice(a, gold, c.low+int32(strings.Count(c.drawn, "\n"))-1, c.low, c.z); got != c.drawn {
			t.Errorf("%s:\n%swant\n%s", c.name, got, c.drawn)
		}
	}
}

func TestSpikeStem(t *testing.T) {
	f := realFacts(t)
	gold, bedrock := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:bedrock")
	spike := spikeOf(t, "stone", "stone", "gold_block")
	has := func(a *Area, x, z int32, want func(y int32) bool) {
		t.Helper()
		for y := int32(40); y < 145; y++ {
			if got := a.Get(x, y, z) == gold; got != want(y) {
				t.Errorf("a block at %d %d %d: %v", x, y, z, got)
			}
		}
	}
	// The stem of a spike with the middle at 149 begins at 148. Its straight columns are 50 blocks long, then there is a gap of 1 + 2 blocks and
	// two more blocks, and so on. The corners begin with two blocks. All end above 50.
	a := flatArea(f, 150)
	spike.Place(a, &fixed{ints: []int32{0, 1, 0, 9, 2}}, 8, 150, 8)
	has(a, 8, 8, func(y int32) bool { return y > 50 && (y > 98 || (98-y)%5 >= 3) })
	has(a, 7, 8, func(y int32) bool { return y > 50 && (y > 98 || (98-y)%5 >= 3) })
	has(a, 7, 7, func(y int32) bool { return y > 50 && y < 145 && (146-y)%5 >= 3 })
	// A block in the way ends one column and nothing else.
	a = flatArea(f, 90)
	a.Set(8, 70, 8, bedrock)
	spike.Place(a, &fixed{ints: []int32{0, 1, 0, 9, 2}}, 8, 90, 8)
	has(a, 8, 8, func(y int32) bool { return y > 70 && y < 97 })
	has(a, 8, 9, func(y int32) bool { return y > 50 && y < 94 })
	// Below 50 there is no stem, and the lower half ends where the spike gets thinner than its stem.
	a = flatArea(f, 40)
	spike.Place(a, &fixed{ints: []int32{0, 1, 1, 9, 2}}, 8, 40, 8)
	if got, want := slice(a, gold, 40, 33, 8), "..#####..\n.#######.\n..#####..\n..#####..\n..#####..\n...###...\n...###...\n.........\n"; got != want {
		t.Errorf("a low one:\n%swant\n%s", got, want)
	}
}

func TestSpikeStart(t *testing.T) {
	f := realFacts(t)
	gold, water := parse(t, f, "minecraft:gold_block"), parse(t, f, "minecraft:water")
	spike := spikeOf(t, "stone", "stone", "gold_block")
	draw := func() *fixed { return &fixed{ints: []int32{0, 1, 0, 9, 2}} }
	a := flatArea(f, 60) // it falls through the air
	if !spike.Place(a, draw(), 8, 200, 8) || a.Get(8, 66, 8) != gold || a.Get(8, 67, 8) == gold {
		t.Error("no spike below a place in the air")
	}
	a = flatArea(f, 60)
	a.Set(8, 80, 8, water) // but not through water
	if spike.Place(a, draw(), 8, 200, 8) || spikeOf(t, "glass", "stone", "gold_block").Place(a, draw(), 8, 60, 8) || len(a.ofBlock(gold)) > 0 {
		t.Error("a spike on the wrong ground")
	}
	for ground, want := range map[int32]bool{-61: true, -62: false} { // it looks no farther than two blocks above the lowest
		if got := spike.Place(flatArea(f, ground), draw(), 8, 100, 8); got != want {
			t.Errorf("ground up to %d: %v", ground-1, got)
		}
	}
	// A stem that begins above the world goes on below.
	a = flatArea(f, 319)
	spike.Place(a, &fixed{ints: []int32{3, 1, 0, 9, 2}}, 8, 319, 8)
	if a.Get(8, 319, 8) != gold || a.Get(8, 280, 8) != gold {
		t.Error("no stem below the top of the world")
	}
}

func BenchmarkIceSpike(b *testing.B) {
	p, err := testBook(b).Feature(json.RawMessage(`{"type":"spike","can_place_on":{"type":"matching_blocks","blocks":"snow_block"},"can_replace":{"type":"matching_blocks","blocks":["snow_block","dirt","stone"]},"state":"snow_block"}`))
	if err != nil {
		b.Fatal(err)
	}
	a := flatArea(realFacts(b), 60)
	a.Set(8, 59, 8, parse(b, a.Facts, "minecraft:snow_block")) // and so it stays: each spike does the work of the first one
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() {
		if !p.Place(a, r, 8, 59, 8) {
			b.Fatal("no spike")
		}
	}
}
