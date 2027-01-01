package feature

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// lichenOf reads growth that may begin on all sides of stone and slabs.
func lichenOf(tb testing.TB, block, more string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(`{"type":"multiface_growth","block":"minecraft:` + block + `","can_be_placed_on":["stone","oak_slab"],` + more + `"search_range":20}`))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

const allLichen = `"can_place_on_floor":true,"can_place_on_ceiling":true,"can_place_on_wall":true,`

// cell puts blocks around a place in the air, each at an offset from it.
type cell map[[3]int32]string

func (c cell) area(tb testing.TB, f *Facts) *Area {
	a := flatArea(f, -64)
	for p, name := range c {
		a.Set(8+p[0], 100+p[1], 8+p[2], parse(tb, f, "minecraft:"+name))
	}
	return a
}

// grown returns what stands at each offset from the place that the cell did not put there.
func (c cell) grown(tb testing.TB, f *Facts, a *Area) map[[3]int32]string {
	tb.Helper()
	m, before := map[[3]int32]string{}, c.area(tb, f)
	for dy := int32(-3); dy <= 3; dy++ {
		for dz := int32(-3); dz <= 3; dz++ {
			for dx := int32(-3); dx <= 3; dx++ {
				if s := a.Get(8+dx, 100+dy, 8+dz); s != before.Get(8+dx, 100+dy, 8+dz) {
					m[[3]int32{dx, dy, dz}] = sidesOf(f, s)
				}
			}
		}
	}
	return m
}

// sidesOf names the sides of a growth by their first letters, and w at the end when it holds water.
func sidesOf(f *Facts, s State) (l string) {
	for _, side := range [6]string{"down", "up", "north", "south", "west", "east"} {
		if f.Value(s, side) == "true" {
			l += side[:1]
		}
	}
	if f.Value(s, "waterlogged") == "true" {
		l += " wet"
	}
	return l
}

// TestLichenBegins sees where one side comes when there is one way only.
func TestLichenBegins(t *testing.T) {
	f := realFacts(t)
	at := func(x, y, z int32, sides string) map[[3]int32]string { return map[[3]int32]string{{x, y, z}: sides} }
	for _, c := range []struct {
		name  string
		where string
		cell  cell
		want  map[[3]int32]string
	}{
		{"on the floor", allLichen, cell{{0, -1, 0}: "stone"}, at(0, 0, 0, "d")},
		{"on a wall", allLichen, cell{{1, 0, 0}: "stone"}, at(0, 0, 0, "e")},
		{"only on ceilings", `"can_place_on_ceiling":true,`, cell{{0, -1, 0}: "stone", {1, 0, 0}: "stone"}, nil},
		{"one step up", allLichen, cell{{0, 2, 0}: "stone"}, at(0, 1, 0, "u")},
		{"one step to the side", allLichen, cell{{0, -1, 0}: "tuff", {1, -1, 0}: "stone"}, at(1, 0, 0, "d")},
		{"not two steps up", allLichen, cell{{0, 3, 0}: "stone"}, nil},
		{"a step only in a direction that is allowed", `"can_place_on_floor":true,`, cell{{1, -1, 0}: "stone"}, nil},
		{"not inside of blocks", allLichen, cell{{0, 0, 0}: "tuff", {0, -1, 0}: "stone"}, nil},
		{"not inside of grass", allLichen, cell{{0, 0, 0}: "short_grass", {0, -1, 0}: "stone"}, nil},
		{"on what is not listed", allLichen, cell{{0, -1, 0}: "tuff"}, nil},
		{"in still water", allLichen, cell{{0, 0, 0}: "water[level=0]", {0, -1, 0}: "stone"}, at(0, 0, 0, "d wet")},
		{"in running water", allLichen, cell{{0, 0, 0}: "water[level=3]", {0, -1, 0}: "stone"}, at(0, 0, 0, "d")},
		{"on the lower half of a block", allLichen, cell{{0, -1, 0}: "oak_slab[type=bottom,waterlogged=false]"}, nil},
		{"on the upper half of a block", allLichen, cell{{0, -1, 0}: "oak_slab[type=top,waterlogged=false]"}, at(0, 0, 0, "d")},
	} {
		for seed := range int64(8) {
			a := c.cell.area(t, f)
			ok := lichenOf(t, "glow_lichen", c.where+`"chance_of_spreading":0.0,`).Place(a, random.NewXoroshiro(seed), 8, 100, 8)
			got := c.cell.grown(t, f, a)
			if ok != (len(c.want) > 0) || !equalGrowth(got, c.want) {
				t.Errorf("%s: got %v, want %v", c.name, got, c.want)
				break
			}
		}
	}
}

func equalGrowth(got, want map[[3]int32]string) bool {
	for p, s := range want {
		if got[p] != s {
			return false
		}
	}
	return len(got) == len(want)
}

// TestLichenKeepsToOneSide sees that the first listed block decides: one without a face to hold on to ends the search of a place, though the
// next side would hold. So some orders of the sides let it grow and others do not.
func TestLichenKeepsToOneSide(t *testing.T) {
	f := realFacts(t)
	c := cell{{0, -1, 0}: "oak_slab[type=bottom,waterlogged=false]", {0, 1, 0}: "stone"}
	here, none := 0, 0
	for seed := range int64(200) {
		a := c.area(t, f)
		lichenOf(t, "glow_lichen", allLichen+`"chance_of_spreading":0.0,`).Place(a, random.NewXoroshiro(seed), 8, 100, 8)
		switch got := c.grown(t, f, a); {
		case equalGrowth(got, map[[3]int32]string{{0, 0, 0}: "u"}):
			here++
		case len(got) == 0:
			none++
		default:
			t.Fatal(got)
		}
	}
	if here < 70 || none < 70 {
		t.Errorf("%d times at the start and %d times not at all, want a half each", here, none)
	}
}

// TestLichenSpreads sees the three ways to go on from the first side, and what gives way to it.
func TestLichenSpreads(t *testing.T) {
	f := realFacts(t)
	floor := func(more cell) cell {
		c := cell{{0, -1, 0}: "stone"}
		for p, name := range more {
			c[p] = name
		}
		return c
	}
	ring := func(name string) cell { // a place with one block on all four sides and ground below these
		return floor(cell{{1, 0, 0}: name, {-1, 0, 0}: name, {0, 0, 1}: name, {0, 0, -1}: name, {1, -1, 0}: "tuff", {-1, -1, 0}: "tuff", {0, -1, 1}: "tuff", {0, -1, -1}: "tuff"})
	}
	for _, c := range []struct {
		name, block string
		cell        cell
		ok          func(p [3]int32, sides string) bool // of the one side more
	}{
		{"around the edge", "glow_lichen", floor(nil), func(p [3]int32, _ string) bool { return p[1] == -1 }},
		{"beside", "glow_lichen", ring("air"), func(p [3]int32, sides string) bool { return p[1] == 0 && p != [3]int32{} && sides == "d" }},
		{"to another side", "glow_lichen", ring("tuff"), func(p [3]int32, sides string) bool { return p == [3]int32{} && len(sides) == 2 }},
		{"a vein over grass", "sculk_vein", ring("short_grass"), func(p [3]int32, sides string) bool { return p != [3]int32{} && sides == "d" }},
		{"a vein over glow lichen", "sculk_vein", ring("glow_lichen[down=true]"), func(p [3]int32, sides string) bool { return p != [3]int32{} && sides == "d" }},
		{"lichen not over grass", "glow_lichen", ring("short_grass"), nil},
		{"lichen not over veins", "glow_lichen", ring("sculk_vein[down=true]"), nil},
		{"a vein beside sculk", "sculk_vein", ring("sculk"), nil},
		{"a vein beside a catalyst", "sculk_vein", ring("sculk_catalyst"), nil},
		{"lichen to the side of sculk", "glow_lichen", ring("sculk"), func(p [3]int32, sides string) bool { return p == [3]int32{} && len(sides) == 2 }},
		{"a vein not in running water", "sculk_vein", ring("water[level=2]"), nil},
		{"a vein in still water", "sculk_vein", ring("water[level=0]"), func(p [3]int32, sides string) bool { return sides == "d wet" }},
	} {
		for seed := range int64(8) {
			a := c.cell.area(t, f)
			lichenOf(t, c.block, allLichen+`"chance_of_spreading":1.0,`).Place(a, random.NewXoroshiro(seed), 8, 100, 8)
			got := c.cell.grown(t, f, a)
			good := got[[3]int32{}] != "" && got[[3]int32{}][0] == 'd'
			if len(got) == 1 && c.ok != nil {
				good = good && c.ok([3]int32{}, got[[3]int32{}])
			}
			for p, sides := range got {
				if p != [3]int32{} && (c.ok == nil || !c.ok(p, sides)) {
					good = false
				}
			}
			if !good || len(got) > 2 {
				t.Errorf("%s: got %v", c.name, got)
				break
			}
		}
	}
}

func TestLichenOfOtherBlocks(t *testing.T) {
	_, err := testBook(t).Feature(json.RawMessage(`{"type":"multiface_growth","block":"minecraft:resin_clump","can_be_placed_on":"stone","search_range":20}`))
	if !errors.Is(err, ErrUnsupported) {
		t.Errorf("resin_clump: %v", err)
	}
}

func BenchmarkLichen(b *testing.B) {
	f := realFacts(b)
	c := cell{{0, -1, 0}: "stone", {1, 1, 0}: "stone", {-1, -1, 0}: "stone"}
	a, air := c.area(b, f), f.Air
	g, r := lichenOf(b, "glow_lichen", allLichen+`"chance_of_spreading":1.0,`), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		g.Place(a, r, 8, 100, 8)
		for _, p := range [...]geom.BlockPos{{X: 8, Y: 100, Z: 8}, {X: 7, Y: 100, Z: 8}, {X: 9, Y: 100, Z: 8}, {X: 8, Y: 100, Z: 7}, {X: 8, Y: 100, Z: 9}} {
			a.Set(p.X, p.Y, p.Z, air)
		}
	}
}
