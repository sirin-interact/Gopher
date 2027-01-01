package feature

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// geodeOf returns a geode of one point without noise, cracks or chances. Its layers are glass, gold, iron and coal. More is JSON that comes last, and so changes fields.
func geodeOf(tb testing.TB, layers, crack, more string) Feature {
	tb.Helper()
	g, err := testBook(tb).Feature(json.RawMessage(`{"type":"geode","blocks":{"filling_provider":{"id":"glass"},"inner_layer_provider":{"id":"gold_block"},"alternate_inner_layer_provider":{"id":"emerald_block"},
		"middle_layer_provider":{"id":"iron_block"},"outer_layer_provider":{"id":"coal_block"},"inner_placements":["amethyst_cluster"],"cannot_replace":"bedrock","invalid_blocks":["dirt","water"]},
		"layers":{` + layers + `},"crack":{` + crack + `},"invalid_blocks_threshold":1,"use_potential_placements_chance":0,"distribution_points":1,"point_offset":0,"outer_wall_distance":5,"noise_multiplier":0` + more + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return g
}

const whole, unbroken = `"filling":1,"inner_layer":4,"middle_layer":9,"outer_layer":16`, `"generate_crack_chance":0`

func TestGeodeLayers(t *testing.T) {
	f := realFacts(t)
	names := [5]State{geodeFilling: parse(t, f, "minecraft:glass"), geodeInner: parse(t, f, "minecraft:gold_block"), geodeMiddle: parse(t, f, "minecraft:iron_block"), geodeOuter: parse(t, f, "minecraft:coal_block")}
	stone := parse(t, f, "minecraft:stone")
	// Of one point that is 5 away to the east, up and south, a cell is in a layer when the squared distance and the offset are not above its limit, to which 1/5 is added outside of the filling.
	// Two points at one place reach four times as far.
	for _, c := range []struct {
		more   string
		limits [5]float64
		off    int32
	}{
		{"", [5]float64{0, 1, 4.2, 9.2, 16.2}, 0},
		{`,"point_offset":3`, [5]float64{0, 1, 4.2, 9.2, 16.2}, 3},
		{`,"distribution_points":2`, [5]float64{0, 4, 17.6, 37.6, 65.6}, 0},
		{`,"min_gen_offset":9,"max_gen_offset":3`, [5]float64{0, 1, 4.2, 9.2, 16.2}, 0}, // whichever is larger
	} {
		a := flatArea(f, 100)
		if !geodeOf(t, whole, unbroken, c.more).Place(a, random.NewXoroshiro(1), 3, 40, 3) {
			t.Fatal("no geode")
		}
		for x := int32(-8); x <= 24; x++ {
			for y := int32(30); y <= 60; y++ {
				for z := int32(-8); z <= 24; z++ {
					d := (x-8)*(x-8) + (y-45)*(y-45) + (z-8)*(z-8) + c.off
					want := stone
					for i := geodeOuter; i >= geodeFilling; i-- {
						if float64(d) <= c.limits[i] {
							want = names[i]
						}
					}
					if strings.Contains(c.more, "min_gen") && (min(x-3, y-40, z-3) < 3 || max(x-3, y-40, z-3) > 9) {
						want = stone
					}
					if got := a.Get(x, y, z); got != want {
						t.Fatalf("%q: %s at %d %d %d, want %s", c.more, a.name(got), x, y, z, a.name(want))
					}
				}
			}
		}
	}
}

func TestGeodeRefused(t *testing.T) {
	f := realFacts(t)
	dirt, lava := parse(t, f, "minecraft:dirt"), parse(t, f, "minecraft:lava")
	g := geodeOf(t, whole, unbroken, `,"distribution_points":3,"outer_wall_distance":{"type":"uniform","min_inclusive":5,"max_inclusive":7}`)
	for _, c := range []struct {
		n    int32 // of points that lie in something
		in   State
		made bool
	}{{0, dirt, true}, {1, dirt, true}, {2, dirt, false}, {3, dirt, false}, {2, f.CaveAir, false}, {3, lava, true}} {
		a := flatArea(f, 100)
		for i := range c.n {
			a.Set(8+i, 45, 8, c.in)
		}
		// The three points are 5, 6 and 7 to the east. One of them may lie in something that is not wanted, the second one ends it.
		r := &fixed{Source: random.NewXoroshiro(1), ints: []int32{0, 0, 0, 1, 0, 0, 2, 0, 0}}
		numbers := 9
		if !c.made {
			numbers = 6
		}
		if got := g.Place(a, r, 3, 40, 3); got != c.made || r.n != numbers || c.made == (len(a.ofBlock(parse(t, f, "minecraft:gold_block"))) == 0) {
			t.Errorf("%d points in %s: %v after %d numbers", c.n, a.name(c.in), got, r.n)
		}
	}
}

func TestGeodeCrack(t *testing.T) {
	f := realFacts(t)
	water, bedrock := parse(t, f, "minecraft:water"), parse(t, f, "minecraft:bedrock")
	a := flatArea(f, 100)
	a.Set(3, 45, 3, bedrock) // the corner of the geode, where the crack is: it stays, and wakes the water beside it
	a.Set(2, 45, 3, water)
	a.Set(3, 48, 16, water) // far away
	r := &fixed{Source: random.NewXoroshiro(1), ints: []int32{3}}
	if !geodeOf(t, `"filling":1,"inner_layer":4,"middle_layer":9,"outer_layer":50`, `"generate_crack_chance":1,"base_crack_size":2,"crack_point_offset":0`, "").Place(a, r, 3, 40, 3) {
		t.Fatal("no geode")
	}
	// The crack lies around the blocks 1, 5 and 7 above the place.
	split, open := random.NewXoroshiro(1).Double()/2, 0
	for _, p := range a.ofBlock(a.Air) {
		if p[1] >= 100 {
			continue
		}
		open++
		sum := 0.0
		for _, h := range []int32{41, 45, 47} {
			sum += 1 / math.Sqrt(float64((p[0]-3)*(p[0]-3)+(p[1]-h)*(p[1]-h)+(p[2]-3)*(p[2]-3)))
		}
		if sum < 1/math.Sqrt(2+split) {
			t.Errorf("air at %v, where the sum is %f", p, sum)
		}
	}
	if open < 20 || r.n != 1 || a.Get(3, 45, 3) != bedrock || a.Get(4, 45, 4) != a.Air {
		t.Errorf("%d cells are open after %d numbers", open, r.n)
	}
	for i, c := range a.Chunks {
		for _, k := range c.Ticks {
			if k.X != 2 || k.Y != 45 || k.Z != 3 || !k.Fluid {
				t.Errorf("chunk %d: %v wakes", i, k)
			}
		}
	}
	if n := len(a.Chunks[4].Ticks); n != 1 {
		t.Errorf("the water wakes %d times", n)
	}
}

func TestGeodeGrowth(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct{ filling, kind, state, above, below string }{
		// Something grows downwards if it can, and so above the point into the filling and below it into the middle layer.
		{"air", "amethyst_cluster", `"amethyst_cluster"`, "down false", "down false"},
		{"water", "amethyst_cluster", `"amethyst_cluster"`, "down true", "down false"},
		{"water", "chest", `{"id":"chest","properties":{"facing":"east"}}`, "east true", "east false"}, // it cannot look down
	} {
		more := strings.NewReplacer("FILLING", c.filling, "STATE", c.state).Replace(`,"blocks":{"filling_provider":{"id":"FILLING"},"inner_layer_provider":{"id":"gold_block"},"alternate_inner_layer_provider":{"id":"emerald_block"},
			"middle_layer_provider":{"id":"air"},"outer_layer_provider":{"id":"coal_block"},"inner_placements":[STATE],"cannot_replace":"bedrock","invalid_blocks":[]},
			"use_potential_placements_chance":1,"placements_require_layer0_alternate":false`)
		a := flatArea(f, 100)
		if !geodeOf(t, whole, unbroken, more).Place(a, random.NewXoroshiro(1), 3, 40, 3) {
			t.Fatal("no geode")
		}
		for y, want := range map[int32]string{46: c.above, 42: c.below} {
			s := a.Get(8, y, 8)
			if got := a.name(s) + " " + a.Value(s, "facing") + " " + a.Value(s, "waterlogged"); got != "minecraft:"+c.kind+" "+want {
				t.Errorf("%s in %s: %s at the height %d, want %s", c.kind, c.filling, got, y, want)
			}
		}
	}
}

// TestGeodeNoise compares the short ways of look with the sums as they are written down.
func TestGeodeNoise(t *testing.T) {
	f, err := realBook(t).Feature(json.RawMessage(`"amethyst_geode"`))
	if err != nil {
		t.Fatal(err)
	}
	g := f.(*geode)
	seen := [geodeCrack + 1]int{}
	for seed := range int64(6) {
		r := random.NewXoroshiro(seed)
		points := make([]geodePoint, 3+seed%2)
		for i := range points {
			points[i] = geodePoint{random.Between(r, 4, 6), random.Between(r, 4, 6), random.Between(r, 4, 6), random.Between(r, 1, 2)}
		}
		crack, reach, wider := [3]geodePoint{{x: 9, y: 1}, {x: 9, y: 5}, {x: 9, y: 7}}, 1/math.Sqrt(2.3), float64(len(points))/6
		x, y, z := r.IntN(100000), r.IntN(60), r.IntN(100000)
		var room geodeRoom
		g.look(seed, &room, points, &crack, reach, wider, x, y, z)
		of, i := g.noiseOf(seed), 0
		for cz := int32(-16); cz <= 16; cz++ {
			for cy := int32(-16); cy <= 16; cy++ {
				for cx := int32(-16); cx <= 16; cx++ {
					more := float64(of.Get(float64(x+cx), float64(y+cy), float64(z+cz))) * 0.05
					sum := func(points []geodePoint, off int32) (s float64) {
						for _, p := range points {
							s += 1/math.Sqrt(float64((cx-p.x)*(cx-p.x)+(cy-p.y)*(cy-p.y)+(cz-p.z)*(cz-p.z)+p.offset+off)) + more
						}
						return s
					}
					want := uint8(geodeRock)
					switch near := sum(points, 0); {
					case near < 1/math.Sqrt(4.2+wider):
					case near >= 1/math.Sqrt(1.7):
						want = geodeFilling
					case sum(crack[:], 2) >= reach:
						want = geodeCrack
					case near >= 1/math.Sqrt(2.2+wider):
						want = geodeInner
					case near >= 1/math.Sqrt(3.2+wider):
						want = geodeMiddle
					default:
						want = geodeOuter
					}
					if room.cells[i] != want {
						t.Fatalf("seed %d: cell %d %d %d is %d, want %d", seed, cx, cy, cz, room.cells[i], want)
					}
					seen[want]++
					i++
				}
			}
		}
	}
	for kind, n := range seen {
		if n < 100 {
			t.Errorf("only %d cells of kind %d", n, kind)
		}
	}
}

func BenchmarkGeode(b *testing.B) {
	p, err := realBook(b).Feature(json.RawMessage(`"amethyst_geode"`))
	if err != nil {
		b.Fatal(err)
	}
	for _, c := range []struct {
		name string
		y    int32
	}{{"rock", 0}, {"air", 80}} {
		b.Run(c.name, func(b *testing.B) {
			a := flatArea(realFacts(b), 60)
			bare := make([][]State, len(a.Chunks))
			for i, k := range a.Chunks {
				bare[i] = append([]State(nil), k.States...)
			}
			var r random.Source = random.NewXoroshiro(3)
			b.ReportAllocs()
			for b.Loop() {
				if p.Place(a, r, 8, c.y, 8) != (c.y < 60) {
					b.Fatal("a geode or none")
				}
				if c.y < 60 { // the next one needs rock again
					for i, k := range a.Chunks {
						copy(k.States[(c.y+44)<<8:(c.y+84)<<8], bare[i][(c.y+44)<<8:])
					}
				}
			}
		})
	}
}
