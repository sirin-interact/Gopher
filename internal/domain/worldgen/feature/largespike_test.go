package feature

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const goldSpike = `{"type":"large_speleothem","base_block":"minecraft:gold_block","column_radius":{"type":"clamped","max_inclusive":16,"min_inclusive":3,
	"source":{"type":"uniform","max_inclusive":19,"min_inclusive":3}},"height_scale":{"type":"uniform","max_exclusive":2.0,"min_inclusive":0.4},
	"max_column_radius_to_cave_height_ratio":0.33,"min_bluntness_for_wind":0.6,"min_radius_for_wind":4,
	"replaceable_blocks":"#minecraft:dripstone_replaceable_blocks","stalactite_bluntness":{"type":"uniform","max_exclusive":0.9,"min_inclusive":0.3},
	"stalagmite_bluntness":{"type":"uniform","max_exclusive":1.0,"min_inclusive":0.4},"wind_speed":{"type":"uniform","max_exclusive":0.3,"min_inclusive":0.0}}`

// plainSpike has a radius of 5 in high caves, the scale 1, the bluntness 0.5 and no wind.
const plainSpike = `{"type":"large_speleothem","base_block":"minecraft:gold_block","column_radius":5,"height_scale":1.0,"max_column_radius_to_cave_height_ratio":1.0,
	"min_bluntness_for_wind":0.6,"min_radius_for_wind":100,"replaceable_blocks":"minecraft:stone","stalactite_bluntness":0.5,"stalagmite_bluntness":0.5,"wind_speed":0.0}`

func largeSpikeOf(tb testing.TB, form string, changes ...string) *largeSpikes {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(form)))
	if err != nil {
		tb.Fatal(err)
	}
	return f.(*largeSpikes)
}

// hall returns stone up to 200 with a cave between two heights, which are its lowest and its highest open blocks.
func hall(f *Facts, low, high int32) *Area {
	a := flatArea(f, 200)
	for x := int32(-16); x < 32; x++ {
		for z := int32(-16); z < 32; z++ {
			for y := low; y <= high; y++ {
				a.Set(x, y, z, f.Air)
			}
		}
	}
	return a
}

// goldAt returns how many blocks of a column hang from the ceiling and stand on the floor of a hall.
func goldAt(a *Area, gold State, low, high, x, z int32) (hang, stand int32) {
	for hang = 0; a.Get(x, high-hang, z) == gold; hang++ {
	}
	for stand = 0; a.Get(x, low+stand, z) == gold; stand++ {
	}
	return hang, stand
}

// The lengths are those that the game gave spikes of radius 8 with the scale 1 and the bluntness 0.5, by the square of the distance: lab larA of the oracle.
func TestLargeSpikeHasTheOutlineOfTheGame(t *testing.T) {
	f := realFacts(t)
	l, gold := largeSpikeOf(t, plainSpike, `"column_radius":5`, `"column_radius":8`), parse(t, f, "minecraft:gold_block")
	want := map[int32]int32{0: 23, 1: 17, 2: 14, 4: 11, 5: 10, 8: 8, 9: 7, 10: 7, 13: 6, 16: 5, 17: 4, 18: 4, 20: 4, 25: 3, 26: 3, 29: 2, 32: 2, 34: 1, 36: 1, 37: 1, 40: 1}
	longest := map[int32]int32{}
	for seed := range int64(30) {
		a := hall(f, 50, 105)
		if !l.Place(a, random.NewXoroshiro(seed), 8, 77, 8) {
			t.Fatalf("seed %d: no spike", seed)
		}
		for dx := int32(-9); dx <= 9; dx++ {
			for dz := int32(-9); dz <= 9; dz++ {
				d := dx*dx + dz*dz
				hang, stand := goldAt(a, gold, 50, 105, 8+dx, 8+dz)
				for _, n := range [2]int32{hang, stand} {
					// A short column has at least 0.8 of the whole height, which is one more than its blocks.
					if n > want[d] || n < int32(float64(want[d]+1)*0.8)-1 {
						t.Errorf("seed %d: %d blocks at %d %d, usually %d", seed, n, dx, dz, want[d])
					}
					longest[d] = max(longest[d], n)
				}
			}
		}
	}
	for d, n := range want {
		if longest[d] != n {
			t.Errorf("at most %d blocks at the squared distance %d, want %d", longest[d], d, n)
		}
	}
}

func TestLargeSpikeNeedsACave(t *testing.T) {
	f := realFacts(t)
	lava, dirt, gold := parse(t, f, "minecraft:lava"), parse(t, f, "minecraft:dirt"), parse(t, f, "minecraft:gold_block")
	l := largeSpikeOf(t, plainSpike, `"column_radius":5`, `"column_radius":3`)
	for name, c := range map[string]struct {
		low, high, y int32
		change       func(*Area)
		hang, stand  bool
	}{
		"a cave":                     {50, 69, 60, nil, true, true},
		"three blocks high":          {50, 52, 51, nil, false, false},
		"four blocks high":           {50, 53, 51, nil, true, true},
		"29 blocks above the floor":  {50, 90, 78, nil, true, true},
		"30 blocks above the floor":  {50, 90, 79, nil, false, false},
		"29 blocks below the roof":   {50, 90, 62, nil, true, true},
		"30 blocks below the roof":   {50, 90, 61, nil, false, false},
		"in the rock":                {50, 69, 49, nil, false, false},
		"a floor of other blocks":    {50, 69, 60, func(a *Area) { a.Set(8, 49, 8, dirt) }, false, false},
		"a floor of its own":         {50, 69, 60, func(a *Area) { a.Set(8, 49, 8, gold) }, true, true},
		"lava on the floor":          {50, 69, 60, func(a *Area) { a.Set(8, 50, 8, lava) }, true, false},
		"lava below the floor":       {50, 69, 60, func(a *Area) { a.Set(9, 49, 8, f.Air); a.Set(8, 48, 8, lava) }, true, true},
		"a hole at the edge":         {50, 69, 60, func(a *Area) { a.Set(11, 49, 8, f.Air) }, true, true},
		"holes at the edge and lava": {50, 69, 60, func(a *Area) { a.Set(11, 49, 8, f.Air); a.Set(8, 48, 8, lava) }, true, false},
	} {
		a := hall(f, c.low, c.high)
		if c.change != nil {
			c.change(a)
		}
		l.Place(a, random.NewXoroshiro(3), 8, c.y, 8)
		hang, stand := goldAt(a, gold, c.low, c.high, 8, 8)
		if (hang > 0) != c.hang || (stand > 0) != c.stand {
			t.Errorf("%s: %d blocks hang and %d stand", name, hang, stand)
		}
	}
}

// The edge of a spike lies in rock. It goes down for that, and where that does not help it gets half as wide.
func TestLargeSpikeGoesIntoTheRock(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	l := largeSpikeOf(t, plainSpike, `"column_radius":5`, `"column_radius":8`)
	width := func(a *Area) (n int32) {
		for x := int32(-16); x < 32; x++ {
			if a.Get(x, 50, 8) == gold {
				n++
			}
		}
		return n
	}
	pit := func(depth int32) *Area { // beside the start, where one place of the edge is
		a := hall(f, 50, 105)
		for y := 50 - depth; y < 50; y++ {
			a.Set(16, y, 8, f.Air)
		}
		return a
	}
	var got [3]int32
	for i, depth := range [3]int32{0, 4, 9} {
		for seed := range int64(20) {
			a := pit(depth)
			l.Place(a, random.NewXoroshiro(seed), 8, 77, 8)
			got[i] = max(got[i], width(a))
		}
	}
	if got != [3]int32{13, 9, 5} {
		t.Errorf("%v blocks wide on flat ground, beside a pit of 4 and beside one of 9, want 13, 9 and 5", got)
	}
}

func TestLargeSpikeReplacesFluids(t *testing.T) {
	f := realFacts(t)
	water, lava, gold := parse(t, f, "minecraft:water"), parse(t, f, "minecraft:lava"), parse(t, f, "minecraft:gold_block")
	a := hall(f, 50, 69)
	for x := int32(0); x < 17; x++ {
		for z := int32(0); z < 17; z++ {
			if a.Set(x, 50, z, water); x != 8 || z != 8 {
				a.Set(x, 51, z, lava)
			}
		}
	}
	largeSpikeOf(t, plainSpike).Place(a, random.NewXoroshiro(1), 8, 60, 8)
	for _, x := range []int32{7, 8, 9} {
		if a.Get(x, 50, 8) != gold || a.Get(x, 51, 8) != gold {
			t.Errorf("at %d water became the state %d and lava %d", x, a.Get(x, 50, 8), a.Get(x, 51, 8))
		}
	}
}

// A column ends at stone once it has come out, but not at other blocks.
func TestLargeSpikeEndsAtStone(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	for name, ends := range map[string]bool{"stone": true, "granite": true, "diorite": true, "andesite": true, "tuff": true, "deepslate": true, "dirt": false, "calcite": false, "dripstone_block": false} {
		a := hall(f, 50, 105)
		a.Set(9, 52, 8, parse(t, f, "minecraft:"+name))
		largeSpikeOf(t, plainSpike, `"column_radius":5`, `"column_radius":8`).Place(a, random.NewXoroshiro(1), 8, 77, 8)
		if a.Get(9, 51, 8) != gold || (a.Get(9, 53, 8) == gold) == ends {
			t.Errorf("%s: gold below it %v, above it %v", name, a.Get(9, 51, 8) == gold, a.Get(9, 53, 8) == gold)
		}
	}
}

// Under the open sky only the spike that hangs comes out of the ground.
func TestLargeSpikeStaysInTheGround(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	a := hall(f, 50, 69)
	for z := int32(-16); z < 32; z++ {
		for x := int32(-16); x < 8; x++ {
			for y := int32(50); y < 200; y++ {
				a.Set(x, y, z, f.Air)
			}
		}
	}
	for _, c := range a.Chunks {
		a.Measure(c, a.Bottom)
	}
	largeSpikeOf(t, plainSpike).Place(a, random.NewXoroshiro(2), 8, 60, 8)
	_, open := goldAt(a, gold, 50, 69, 7, 8)
	_, roofed := goldAt(a, gold, 50, 69, 9, 8)
	if open != 0 || roofed == 0 {
		t.Errorf("%d blocks stand under the sky and %d under the roof", open, roofed)
	}
}

// Wind moves the tips to opposite sides, more the farther they are from the start, and never beyond 16 blocks from the middle.
func TestLargeSpikeBendsInTheWind(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	l := largeSpikeOf(t, plainSpike, `"min_radius_for_wind":100`, `"min_radius_for_wind":5`, `"min_bluntness_for_wind":0.6`, `"min_bluntness_for_wind":0.5`, `"wind_speed":0.0`, `"wind_speed":2.0`)
	still := largeSpikeOf(t, plainSpike, `"min_radius_for_wind":100`, `"min_radius_for_wind":6`, `"wind_speed":0.0`, `"wind_speed":2.0`)
	for seed := range int64(20) {
		for _, one := range []*largeSpikes{l, still} {
			a := hall(f, 50, 105)
			one.Place(a, random.NewXoroshiro(seed), 8, 77, 8)
			var sum, n [2]float64
			for _, p := range a.ofBlock(gold) {
				half := 0
				if p[1] > 77 {
					half = 1
				}
				dx, dz := p[0]-8, p[2]-8
				if max(dx, -dx, dz, -dz) > spikeWidest {
					t.Fatalf("seed %d: a block at %v", seed, p)
				}
				sum[half] += float64(dz)
				n[half]++
			}
			if n[0] == 0 || n[1] == 0 {
				t.Fatalf("seed %d: %v blocks below and above", seed, n)
			}
			below, above := sum[0]/n[0], sum[1]/n[1]
			if one == still && math.Abs(below)+math.Abs(above) > 1 {
				t.Errorf("seed %d: without wind %.1f below and %.1f above", seed, below, above)
			}
			if one == l && (below < 0 || above > 0) {
				t.Errorf("seed %d: in the wind %.1f below and %.1f above", seed, below, above)
			}
		}
	}
}

func TestLargeSpikeRadius(t *testing.T) {
	for raw, want := range map[string][2]int32{
		`7`: {7, 7},
		`{"type":"uniform","min_inclusive":2,"max_inclusive":9}`:                                                                                     {2, 9},
		`{"type":"clamped","source":{"type":"uniform","min_inclusive":5,"max_inclusive":9},"min_inclusive":3,"max_inclusive":7}`:                     {5, 7},
		`{"type":"clamped","source":{"type":"uniform","min_inclusive":1,"max_inclusive":5},"min_inclusive":3,"max_inclusive":7}`:                     {3, 5},
		`{"type":"biased_to_bottom","min_inclusive":2,"max_inclusive":6}`:                                                                            {2, 6},
		`{"type":"clamped_normal","mean":4,"deviation":1,"min_inclusive":2,"max_inclusive":6}`:                                                       {2, 6},
		`{"type":"trapezoid","min":2,"max":6,"plateau":0}`:                                                                                           {2, 6},
		`{"type":"weighted_list","distribution":[{"data":6,"weight":1},{"data":{"type":"uniform","min_inclusive":3,"max_inclusive":4},"weight":1}]}`: {3, 6},
	} {
		l := largeSpikeOf(t, plainSpike, `"column_radius":5`, `"column_radius":`+raw)
		if l.least != want[0] || l.most != want[1] {
			t.Errorf("%s: %d to %d, want %v", raw, l.least, l.most, want)
		}
	}
	for _, raw := range []string{`0`, `17`, `{"type":"uniform","min_inclusive":6,"max_inclusive":4}`, `{"type":"very_biased_to_bottom","min_inclusive":2,"max_inclusive":6}`} {
		if _, err := testBook(t).Feature(json.RawMessage(strings.Replace(plainSpike, `"column_radius":5`, `"column_radius":`+raw, 1))); !errors.Is(err, ErrUnsupported) {
			t.Errorf("radius %s: %v", raw, err)
		}
	}
}

func TestLargeSpikeTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	l, a, r := largeSpikeOf(t, goldSpike), hall(f, 50, 99), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { l.Place(a, r, 8, 75, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkLargeSpike(b *testing.B) {
	f := realFacts(b)
	for name, high := range map[string]int32{"cave of 12": 61, "cave of 50": 99} {
		b.Run(name, func(b *testing.B) {
			l, a, r := largeSpikeOf(b, goldSpike), hall(f, 50, high), random.NewXoroshiro(1)
			var clean [9][]State
			for i, c := range a.Chunks {
				clean[i] = append([]State(nil), c.States[(49-a.Bottom)<<8:(high+2-a.Bottom)<<8]...)
			}
			b.ReportAllocs()
			for b.Loop() {
				l.Place(a, r, 8, (50+high)/2, 8)
				b.StopTimer()
				for i, c := range a.Chunks {
					copy(c.States[(49-a.Bottom)<<8:], clean[i])
				}
				b.StartTimer()
			}
		})
	}
}
