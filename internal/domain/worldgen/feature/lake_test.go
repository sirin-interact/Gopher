package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const plainLake = `{"type":"lake","fluid":{"id":"water","properties":{"level":"0"}},"barrier":{"id":"glass"},"can_place_feature":{"type":"true"},"can_replace_with_air_or_fluid":{"type":"true"},"can_replace_with_barrier":{"type":"true"}}`

// lakeOf reads the plain lake with one thing of its data changed.
func lakeOf(tb testing.TB, field, value string) Feature {
	tb.Helper()
	var o map[string]json.RawMessage
	if err := json.Unmarshal([]byte(plainLake), &o); err != nil {
		tb.Fatal(err)
	}
	if field != "" {
		o[field] = json.RawMessage(value)
	}
	raw, err := json.Marshal(o)
	if err != nil {
		tb.Fatal(err)
	}
	f, err := testBook(tb).Feature(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// The lower half of the box around the start holds the fluid, the upper half air, and nothing of it reaches the outermost blocks. Every block below and beside the fluid
// that is no part of it is glass, and about half of those around the air are.
func TestLakeInRock(t *testing.T) {
	f := realFacts(t)
	water, glass, stone := parse(t, f, "minecraft:water[level=0]"), parse(t, f, "minecraft:glass"), parse(t, f, "minecraft:stone")
	turned, stayed := 0, 0
	for seed := range int64(40) {
		a := flatArea(f, 100)
		if !lakeOf(t, "", "").Place(a, random.NewXoroshiro(seed), 8, 20, 8) {
			t.Fatal("no lake")
		}
		if len(a.ofBlock(water)) == 0 || len(a.ofBlock(f.CaveAir)) == 0 {
			t.Fatal("an empty lake")
		}
		for _, l := range [][][3]int32{a.ofBlock(water), a.ofBlock(f.CaveAir)} {
			for _, p := range l {
				low, high := int32(17), int32(19)
				if a.Get(p[0], p[1], p[2]) == f.CaveAir {
					low, high = 20, 22
				}
				if p[0] < 1 || p[0] > 14 || p[2] < 1 || p[2] > 14 || p[1] < low || p[1] > high {
					t.Fatalf("a hollow at %v", p)
				}
				for _, q := range [][3]int32{{p[0] - 1, p[1], p[2]}, {p[0] + 1, p[1], p[2]}, {p[0], p[1] - 1, p[2]}, {p[0], p[1] + 1, p[2]}, {p[0], p[1], p[2] - 1}, {p[0], p[1], p[2] + 1}} {
					switch a.Get(q[0], q[1], q[2]) {
					case stone:
						if q[1] < 20 {
							t.Fatalf("no glass at %v", q)
						}
						stayed++
					case glass:
						if q[1] >= 20 {
							turned++
						}
					}
				}
			}
		}
		ticks := 0
		for _, c := range a.Chunks {
			ticks += len(c.Ticks)
		}
		if n := len(a.ofBlock(f.CaveAir)); ticks != n {
			t.Errorf("%d of %d blocks of air are looked at again", ticks, n)
		}
	}
	if share := float64(turned) / float64(turned+stayed); share < 0.45 || share > 0.55 {
		t.Errorf("%.3f of the border above the fluid is glass", share)
	}
}

// Where the land does not hold a lake nothing changes at all.
func TestLakeNeedsItsBorder(t *testing.T) {
	f := realFacts(t)
	free := flatArea(f, 100)
	lakeOf(t, "", "").Place(free, random.NewXoroshiro(5), 8, 20, 8)
	bottom, top := [3]int32{}, [3]int32{} // blocks below the fluid and above the air
	for _, p := range free.ofBlock(parse(t, f, "minecraft:water[level=0]")) {
		if free.Get(p[0], p[1]-1, p[2]) != free.Get(p[0], p[1], p[2]) {
			bottom = [3]int32{p[0], p[1] - 1, p[2]}
		}
	}
	for _, p := range free.ofBlock(f.CaveAir) {
		if free.Get(p[0], p[1]+1, p[2]) != f.CaveAir {
			top = [3]int32{p[0], p[1] + 1, p[2]}
		}
	}
	for _, c := range []struct {
		name       string
		below, top bool // whether there is a lake with this block below its fluid, and above its air
	}{
		{"stone", true, true}, {"air", false, true}, {"water[level=0]", true, false}, {"water[level=3]", false, false}, {"lava[level=0]", false, false}, {"bubble_column", false, false},
		{"kelp", false, true}, {"short_grass", false, true}, {"snow[layers=8]", false, true}, {"powder_snow", false, true}, {"cobweb", true, true}, {"oak_sign", true, true}, {"oak_slab[waterlogged=true]", true, true},
	} {
		for _, at := range []struct {
			p    [3]int32
			want bool
		}{{bottom, c.below}, {top, c.top}} {
			a, s := flatArea(f, 100), parse(t, f, "minecraft:"+c.name)
			a.Set(at.p[0], at.p[1], at.p[2], s)
			got := lakeOf(t, "", "").Place(a, random.NewXoroshiro(5), 8, 20, 8)
			if got != at.want {
				t.Errorf("%s at %v: %v", c.name, at.p, got)
			}
			if air := len(a.ofBlock(f.CaveAir)); (air > 0) != at.want {
				t.Errorf("%s at %v: %d blocks of air", c.name, at.p, air)
			}
		}
	}
}

// The condition of the data has to hold for each block of the border, and only for those.
func TestLakeAsksItsBorder(t *testing.T) {
	f := realFacts(t)
	l := lakeOf(t, "can_place_feature", `{"type":"matching_blocks","blocks":"stone"}`)
	stone, dirt := parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:dirt")
	made := flatArea(f, 100)
	if !l.Place(made, random.NewXoroshiro(3), 8, 20, 8) {
		t.Fatal("no lake in stone")
	}
	hollow := func(x, y, z int32) bool {
		s := made.Get(x, y, z)
		return s == f.CaveAir || s == parse(t, f, "minecraft:water[level=0]")
	}
	border := 0
	for x := int32(0); x < 16; x += 3 {
		for z := int32(0); z < 16; z++ {
			for y := int32(15); y < 25; y++ {
				a := flatArea(f, 100)
				a.Set(x, y, z, dirt)
				beside := !hollow(x, y, z) && (hollow(x-1, y, z) || hollow(x+1, y, z) || hollow(x, y-1, z) || hollow(x, y+1, z) || hollow(x, y, z-1) || hollow(x, y, z+1))
				if got := l.Place(a, random.NewXoroshiro(3), 8, 20, 8); got == beside {
					t.Fatalf("dirt at %d %d %d, which is %v of the border: %v", x, y, z, beside, got)
				}
				if beside {
					border++
				}
			}
		}
	}
	if border == 0 {
		t.Error("no block of the border was tried")
	}
	// What the lake takes the place of has conditions of its own, and keeps the rest.
	for field, kept := range map[string]bool{"can_replace_with_air_or_fluid": true, "can_replace_with_barrier": false} {
		a := flatArea(f, 100)
		for x := int32(0); x < 16; x++ {
			for z := int32(0); z < 16; z += 2 {
				for y := int32(16); y < 24; y++ {
					a.Set(x, y, z, dirt)
				}
			}
		}
		lakeOf(t, field, `{"type":"matching_blocks","blocks":"stone"}`).Place(a, random.NewXoroshiro(3), 8, 20, 8)
		for x := int32(0); x < 16; x++ {
			for z := int32(0); z < 16; z++ {
				for y := int32(16); y < 24; y++ {
					was := map[bool]State{true: dirt, false: stone}[z%2 == 0]
					if now := a.Get(x, y, z); was == dirt && now != dirt && hollow(x, y, z) == kept {
						t.Fatalf("%s: dirt at %d %d %d did not stay", field, x, y, z)
					}
				}
			}
		}
	}
}

// The box has to end above the lowest block of the world.
func TestLakeAtTheBottom(t *testing.T) {
	f := realFacts(t)
	for y, want := range map[int32]bool{-64: false, -60: false, -59: true} {
		if got := lakeOf(t, "", "").Place(flatArea(f, 100), random.NewXoroshiro(3), 8, y, 8); got != want {
			t.Errorf("from %d: %v", y, got)
		}
	}
}

func BenchmarkLake(b *testing.B) {
	f := realFacts(b)
	l, a, r := lakeOf(b, "", ""), flatArea(f, 100), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		l.Place(a, r, 8, 20, 8)
		for _, c := range a.Chunks {
			c.Ticks = c.Ticks[:0]
		}
	}
}
