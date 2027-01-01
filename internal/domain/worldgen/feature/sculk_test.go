package feature

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const sculkInStone = `{"type":"sculk_patch","charge_count":10,"amount_per_charge":32,"spread_attempts":64,"spread_rounds":1,"growth_rounds":0}`

func sculkOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(sculkInStone)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// sculkGround returns flat ground up to 60 of a block instead of stone, and a patch of sculk at 8 60 8, being the lowest air.
func sculkGround(tb testing.TB, f *Facts, ground string, c Feature, seed int64) (*Area, bool) {
	tb.Helper()
	a := flatArea(f, 60)
	stone, s := parse(tb, f, "minecraft:stone"), parse(tb, f, ground)
	for _, ch := range a.Chunks {
		for i, was := range ch.States {
			if was == stone {
				ch.States[i] = s
			}
		}
	}
	return a, c.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
}

// blockStates returns the states of the blocks with these names.
func blockStates(tb testing.TB, f *Facts, names ...string) []State {
	tb.Helper()
	ids := make([]registry.ID, len(names))
	for i, n := range names {
		s, err := f.Parse(n)
		if err != nil {
			tb.Fatal(err)
		}
		ids[i] = f.Data.States[s].Block
	}
	s := f.Blocks(ids)
	l := []State{}
	for i := range f.Data.States {
		if s.Has(State(i)) {
			l = append(l, State(i))
		}
	}
	if len(l) == 0 {
		tb.Fatalf("no state of %v", names)
	}
	return l
}

// near lists the places within a reach of one, in the order in which they lie.
func near(a *Area, here [3]int32, reach int32) (l [][3]int32) {
	for y := here[1] - 3; y <= here[1]+2; y++ {
		for x := here[0] - reach; x <= here[0]+reach; x++ {
			for z := here[2] - reach; z <= here[2]+reach; z++ {
				if p := [3]int32{x, y, z}; near2(p, here, reach, 3) {
					l = append(l, p)
				}
			}
		}
	}
	return l
}

// near2 reports whether two places lie within a reach of a block beside them.
func near2(p, q [3]int32, reach, up int32) bool {
	dx, dz := p[0]-q[0], p[2]-q[2]
	return dx*dx+dz*dz <= reach*reach && p[1]-q[1] <= up && q[1]-p[1] <= up
}

// inStates reports whether a state is one of these.
func inStates(l []State, s State) bool {
	for _, v := range l {
		if v == s {
			return true
		}
	}
	return false
}

// The charges wander over the ground, never more than 12 from where they began, and they leave sculk enough behind.
func TestSculkStaysNearItsStart(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t)
	sculk := blockStates(t, f, "minecraft:sculk")
	for seed := range int64(40) {
		a, placed := sculkGround(t, f, "minecraft:stone", one, seed)
		if !placed {
			t.Fatalf("seed %d: no patch on stone", seed)
		}
		here, n := [3]int32{8, 60, 8}, 0
		for _, p := range a.ofBlock(sculk[0]) {
			n++
			if dx, dz := p[0]-here[0], p[2]-here[2]; dx*dx+dz*dz > 145 {
				t.Errorf("seed %d: sculk at %v, farther than 12", seed, p)
			}
		}
		if n <= 100 {
			t.Errorf("seed %d: %d blocks of sculk", seed, n)
		}
	}
}

// Every vein of a patch clings to something at each of its sides, which is never sculk.
func TestSculkHasVeinsAtItsEdge(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t).(*sculkPatch)
	stone, vein, n := parse(t, f, "minecraft:stone"), parse(t, f, "minecraft:sculk_vein"), 0
	for seed := range int64(40) {
		a, _ := sculkGround(t, f, "minecraft:stone", one, seed)
		for x := int32(-8); x < 24; x++ {
			for z := int32(-8); z < 24; z++ {
				for y := int32(30); y < 62; y++ {
					s := a.Get(x, y, z)
					if f.Block(s) != f.Block(vein) {
						continue
					}
					n++
					for side, name := range [6]string{"down", "up", "north", "south", "west", "east"} {
						d := sideSteps[side]
						if f.Value(s, name) == "true" && a.Get(x+d[0], y+d[1], z+d[2]) != stone {
							t.Errorf("seed %d: the vein at %d %d %d has nothing to cling to at %s", seed, x, y, z, name)
						}
					}
				}
			}
		}
	}
	if n < 1000 {
		t.Errorf("%d veins", n)
	}
}

// In the air a patch has nothing to work with and changes nothing.
func TestSculkDoesNothingInTheAir(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t)
	a := flatArea(f, 60)
	before := keepArea(a)
	if one.Place(a, random.NewXoroshiro(7), 8, 70, 8) {
		t.Error("a patch in the air")
	}
	if !before.sameArea(a) {
		t.Error("something changed")
	}
}

// Where nothing can be turned into sculk the charges only leave a vein at their start.
func TestSculkNeedsGroundThatTurns(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t)
	glass, _ := f.Parse("minecraft:glass")
	vein := blockStates(t, f, "minecraft:sculk_vein")
	sculk := blockStates(t, f, "minecraft:sculk")
	for seed := range int64(3) {
		a, placed := sculkGround(t, f, "minecraft:glass", one, seed)
		if !placed {
			t.Errorf("seed %d: no patch on glass", seed)
		}
		for y := int32(56); y < 60; y++ {
			for x := int32(4); x < 13; x++ {
				for z := int32(4); z < 13; z++ {
					if a.Get(x, y, z) != glass {
						t.Errorf("seed %d: %v at %v", seed, a.Get(x, y, z), [3]int32{x, y, z})
					}
				}
			}
		}
		for _, p := range near(a, [3]int32{8, 60, 8}, 20) {
			if inStates(sculk, a.Get(p[0], p[1], p[2])) {
				t.Errorf("seed %d: sculk at %v", seed, p)
			}
		}
		if here := a.Get(8, 60, 8); !inStates(vein, here) {
			t.Errorf("seed %d: no vein at the start but %v", seed, here)
		}
	}
}

// On ground of sculk the charges have plenty to turn and the growth stands thin: there is something to see, not more than 40 of it in a patch,
// and every sensor and shrieker has few others near it. (In what order the places of one patch were taken cannot be told from the land.)
func TestSculkGrowsOnlyAFewThings(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t, `"charge_count":10`, `"charge_count":20`, `"amount_per_charge":32`, `"amount_per_charge":60`)
	grown := blockStates(t, f, "minecraft:sculk_sensor", "minecraft:sculk_shrieker")
	for seed := range int64(3) {
		a, _ := sculkGround(t, f, "minecraft:sculk", one, seed)
		var where [][3]int32
		for _, p := range near(a, [3]int32{8, 60, 8}, 20) {
			if inStates(grown, a.Get(p[0], p[1], p[2])) {
				where = append(where, p)
			}
		}
		if len(where) == 0 {
			t.Errorf("seed %d: nothing grew on sculk", seed)
		}
		if len(where) > 40 {
			t.Errorf("seed %d: %d sensors and shriekers", seed, len(where))
		}
		for _, p := range where {
			n := 0
			for _, q := range where {
				if q == p || !near2(p, q, 4, 1) {
					continue
				}
				if n++; n > 4 {
					t.Errorf("seed %d: %v has %d more of the same kind near it", seed, p, n)
				}
			}
		}
	}
}

// Growth rounds are not measured, so the book refuses them instead of guessing.
// TestSculkBeginsBesideWholeBlocks has one block next to the start and nothing else. Mud and slabs hold veins, but no patch begins beside them.
func TestSculkBeginsBesideWholeBlocks(t *testing.T) {
	f := realFacts(t)
	c := sculkOf(t)
	for _, k := range []struct {
		at, beside string
		begins     bool
	}{
		{"air", "stone", true}, {"air", "oak_leaves", true}, {"air", "sculk", true}, {"water[level=0]", "stone", true}, {"sculk_vein[up=true]", "stone", true},
		{"air", "mud", false}, {"air", "soul_sand", false}, {"air", "stone_slab[type=top,waterlogged=false]", false}, {"air", "oak_fence", false},
		{"short_grass", "stone", false}, {"glow_lichen[down=true]", "stone", false}, {"water[level=3]", "stone", false},
	} {
		a := flatArea(f, -64)
		a.Set(8, 99, 8, parse(t, f, "minecraft:"+k.beside))
		a.Set(8, 100, 8, parse(t, f, "minecraft:"+k.at))
		if got := c.Place(a, random.NewXoroshiro(1), 8, 100, 8); got != k.begins {
			t.Errorf("in %s beside %s it begins: %t, want %t", k.at, k.beside, got, k.begins)
		}
	}
}

// TestSculkCoversSoftBlocks grows on flat ground below some block. What gives way to blocks is covered at the edge of the patch, unless it is a fluid that runs.
func TestSculkCoversSoftBlocks(t *testing.T) {
	f := realFacts(t)
	veins := f.Blocks([]registry.ID{f.Block(parse(t, f, "minecraft:sculk_vein"))})
	for name, covered := range map[string]bool{"glow_lichen[up=true]": true, "short_grass": true, "snow[layers=8]": true, "water[level=0]": true, "moss_carpet": false, "water[level=3]": false, "lava[level=0]": false} {
		soft, n := parse(t, f, "minecraft:"+name), 0
		for seed := range int64(6) {
			a := flatArea(f, 60)
			for x := int32(-8); x < 24; x++ {
				for z := int32(-8); z < 24; z++ {
					if x != 8 || z != 8 {
						a.Set(x, 60, z, soft)
					}
				}
			}
			sculkOf(t).Place(a, random.NewXoroshiro(seed), 8, 60, 8)
			for x := int32(-8); x < 24; x++ {
				for z := int32(-8); z < 24; z++ {
					if (x != 8 || z != 8) && veins.Has(a.Get(x, 60, z)) {
						n++
					}
				}
			}
		}
		if (n > 0) != covered {
			t.Errorf("%d veins came where %s was, covered should be %t", n, name, covered)
		}
	}
}

func TestSculkRefusesGrowthRounds(t *testing.T) {
	if _, err := testBook(t).Feature(json.RawMessage(`{"type":"sculk_patch","charge_count":10,"amount_per_charge":32,"spread_attempts":64,"spread_rounds":1,"growth_rounds":1}`)); !errors.Is(err, ErrUnsupported) {
		t.Errorf("err = %v", err)
	}
}

func TestSculkTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	c, a, r := sculkOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(20, func() { c.Place(a, r, 8, 60, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkSculk(b *testing.B) {
	f := realFacts(b)
	c, a := sculkOf(b), flatArea(f, 60)
	r := random.NewXoroshiro(3)
	before := keepArea(a)
	b.ReportAllocs()
	for b.Loop() {
		c.Place(a, r, 8, 60, 8)
		for i, ch := range a.Chunks { // the land goes back as it was, which takes a hundredth of the time
			from, to := (40-a.Bottom)<<8, (70-a.Bottom)<<8
			copy(ch.States[from:to], before.states[i][from:to])
		}
	}
}

// A patch begins beside a block that fills its place, and not on stairs that only have a whole upper side (world lab_jigsculk3 of the oracle).
func TestSculkBeginsInAirBesideWholeBlocks(t *testing.T) {
	f := realFacts(t)
	one := sculkOf(t)
	for name, want := range map[string]bool{
		"deepslate": true, "glass": true, "deepslate_brick_stairs[half=top]": false, "deepslate_brick_slab[type=top]": false, "chest": false, "sculk": true,
	} {
		a := flatArea(f, 50)
		a.Set(8, 59, 8, parse(t, f, "minecraft:"+name))
		if got := one.Place(a, random.NewXoroshiro(1), 8, 60, 8); got != want {
			t.Errorf("a patch on %s alone: %v", name, got)
		}
	}
}

// A charge turns bricks, but it does not go to a vein that has nothing else to turn.
func TestSculkIsLuredByLessThanItTurns(t *testing.T) {
	f := realFacts(t)
	s := sculkOf(t).(*sculkPatch)
	for name, want := range map[string][2]bool{"deepslate": {true, true}, "deepslate_bricks": {true, false}, "cobbled_deepslate": {true, false}, "glass": {false, false}} {
		a := flatArea(f, 50)
		a.Set(8, 59, 8, parse(t, f, "minecraft:"+name))
		if got := [2]bool{s.turns(a, 8, 60, 8, 1<<geom.Down), s.lured(a, 8, 60, 8, 1<<geom.Down)}; got != want {
			t.Errorf("%s can be turned and lures a charge: %v, want %v", name, got, want)
		}
	}
}

// A block that has turned has stairs at its east side. The vein above the stairs comes only when they do not have their whole side to the block.
func TestSculkVeinsPassStairs(t *testing.T) {
	f := realFacts(t)
	s := sculkOf(t).(*sculkPatch)
	for name, want := range map[string]bool{"deepslate_brick_stairs[facing=east]": true, "deepslate_brick_stairs[facing=west]": false, "deepslate": false, "chest": true, "air": true} {
		a := flatArea(f, 50)
		a.Set(8, 60, 8, s.sculk)
		a.Set(8, 61, 8, parse(t, f, "minecraft:deepslate"))
		a.Set(9, 60, 8, parse(t, f, "minecraft:"+name))
		s.edge(a, 8, 60, 8, [3]int32{8, 59, 8})
		if got := s.clings[a.Get(9, 61, 8)]&allSculkSides == 1<<geom.West; got != want {
			t.Errorf("past %s comes a vein: %v, want %v", name, got, want)
		}
	}
}
