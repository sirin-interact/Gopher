package feature

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// grove puts two crowns of leaves beside each other, each with one log, and returns the area with the second as the tree that grows.
func grove(t *testing.T) (*Facts, *Area, func(name string) State) {
	t.Helper()
	f := realFacts(t)
	parse := func(name string) State {
		s, err := f.Parse("minecraft:" + name)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a := flatArea(f, 60)
	for x := int32(1); x <= 4; x++ { // the older tree: a log at 0 and leaves as far as 4
		a.Set(x, 70, 8, parse("oak_leaves[distance="+string(rune('0'+x))+"]"))
	}
	a.Set(0, 70, 8, parse("oak_log"))
	a.grown.clear()
	a.Set(10, 70, 8, parse("oak_log"))
	a.grown.logs = append(a.grown.logs, [3]int32{10, 70, 8})
	for x := int32(5); x < 10; x++ {
		a.Set(x, 70, 8, parse("oak_leaves[distance=7]"))
		a.grown.leaves = append(a.grown.leaves, [3]int32{x, 70, 8})
	}
	return f, a, parse
}

func TestLeavesCountInTheirBox(t *testing.T) {
	f, a, _ := grove(t)
	a.grown.mark()
	a.countLeaves()
	got := ""
	for x := int32(1); x < 10; x++ {
		got += f.Value(a.Get(x, 70, 8), "distance")
	}
	if got != "123454321" { // the count stops at the box of the tree, which begins at 5
		t.Errorf("the leaves are %s steps away", got)
	}
}

// TestVineFallsOff replaces the upper one of three vines with leaves. The one below it has nothing to hang on, and the one below that
// is not asked.
func TestVineFallsOff(t *testing.T) {
	_, a, parse := grove(t)
	vine := parse("vine[south=true]")
	for y := int32(67); y < 70; y++ {
		a.Set(8, y, 8, vine)
	}
	a.grown.mark()
	a.countLeaves()
	a.settle()
	if !a.IsAir(a.Get(8, 69, 8)) || a.Get(8, 68, 8) != vine || a.Get(8, 67, 8) != vine {
		t.Errorf("below the leaves are %v %v %v", a.Get(8, 69, 8), a.Get(8, 68, 8), a.Get(8, 67, 8))
	}
}

// TestEmptyTrapezoid holds that a trapezoid from 0 to 0 takes two numbers.
func TestEmptyTrapezoid(t *testing.T) {
	r, same := random.NewLegacy(3), random.NewLegacy(3)
	if v := (intTrapezoid{}).draw(r); v != 0 {
		t.Errorf("drew %d", v)
	}
	same.Consume(2)
	if got, want := r.Int(), same.Int(); got != want {
		t.Errorf("the next number is %d, want %d", got, want)
	}
}

// Sand and gravel beside a tree are looked at again, and a path only when something comes to lie on it (world lab_jigwait of the oracle).
func TestGroundBesideTreesWakes(t *testing.T) {
	f, a, parse := grove(t)
	a.Set(9, 69, 8, parse("sand"))      // below a leaf
	a.Set(10, 70, 9, parse("gravel"))   // beside the log
	a.Set(8, 69, 8, parse("dirt_path")) // below a leaf
	a.Set(10, 71, 8, parse("farmland")) // above the log
	a.Set(7, 69, 8, parse("dirt"))
	a.Set(5, 68, 8, parse("sand")) // two below a leaf
	a.grown.mark()
	a.countLeaves()
	a.settle()
	got := map[string]bool{}
	for _, k := range a.chunk(8, 8).Ticks {
		if name := string(f.Data.Blocks[k.Kind].Key); !k.Fluid && name != "minecraft:oak_leaves" {
			got[fmt.Sprint(strings.TrimPrefix(name, "minecraft:"), " ", k.X, " ", k.Y, " ", k.Z, " ", k.Delay)] = true
		}
	}
	want := map[string]bool{"sand 9 69 8 0": true, "gravel 10 70 9 0": true, "dirt_path 8 69 8 0": true}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("these wake up: %v, want %v", got, want)
	}
}

// TestSunkenPlants takes one half of a plant in the water: tall seagrass leaves a hole there, small dripleaf the water that it stood in.
func TestSunkenPlants(t *testing.T) {
	f := realFacts(t)
	log, water := parse(t, f, "minecraft:mangrove_roots"), parse(t, f, "minecraft:water")
	for kind, left := range map[string]State{"tall_seagrass[half=": f.Air, "small_dripleaf[waterlogged=true,half=": water} {
		for taken := int32(60); taken < 62; taken++ {
			a := flatArea(f, 60)
			a.Set(8, 59, 8, parse(t, f, "minecraft:clay"))
			a.Set(8, 60, 8, parse(t, f, "minecraft:"+kind+"lower]"))
			a.Set(8, 61, 8, parse(t, f, "minecraft:"+kind+"upper]"))
			a.Set(8, taken, 8, log)
			side, other := geom.Up, int32(60)
			if taken == 60 {
				side, other = geom.Down, 61
			}
			if got := a.FitSide(a.Get(8, other, 8), 8, other, 8, side); got != left {
				t.Errorf("%s: %v is left at %d, want %v", kind, got, other, left)
			}
		}
	}
}

// TestHalvedPlants lets a log take one half of a plant of two blocks, or stand beside it.
func TestHalvedPlants(t *testing.T) {
	f := realFacts(t)
	log := parse(t, f, "minecraft:oak_log")
	for _, kind := range []string{"tall_grass", "sunflower", "pitcher_plant"} {
		low, up := parse(t, f, "minecraft:"+kind+"[half=lower]"), parse(t, f, "minecraft:"+kind+"[half=upper]")
		for at, want := range map[[3]int32][2]State{{0, 1, 0}: {f.Air, log}, {0, 0, 0}: {log, f.Air}, {1, 0, 0}: {low, up}, {1, 1, 0}: {low, up}} {
			a := flatArea(f, 60)
			a.Set(8, 59, 8, parse(t, f, "minecraft:grass_block"))
			a.Set(8, 60, 8, low)
			a.Set(8, 61, 8, up)
			paleTree(a, log, f.Air, [][3]int32{{8 + at[0], 60 + at[1], 8 + at[2]}}, nil)
			a.grown.mark()
			a.countLeaves()
			a.settle()
			if got := [2]State{a.Get(8, 60, 8), a.Get(8, 61, 8)}; got != want {
				t.Errorf("%s with a log at %v: %v, want %v", kind, at, got, want)
			}
		}
	}
}
