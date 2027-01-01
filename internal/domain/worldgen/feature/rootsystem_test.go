package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const goldOverACave = `{"type":"root_system","allowed_tree_position":{"type":"matching_block_tag","tag":"minecraft:air"},"allowed_vertical_water_for_tree":2,
	"feature":{"feature":{"type":"simple_block","to_place":"gold_block"},"placement":[]},"hanging_root_placement_attempts":20,"hanging_root_radius":3,
	"hanging_root_state_provider":"hanging_roots","hanging_roots_vertical_span":2,"level_test_distance":0,"max_level_deviation":0,
	"required_vertical_space_for_tree":3,"root_column_max_height":100,"root_placement_attempts":20,"root_radius":3,"root_replaceable":"stone",
	"root_state_provider":"diamond_block"}`

func rootsOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(goldOverACave)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// caveBelow returns ground up to 60 with a cave from 40 to 45.
func caveBelow(f *Facts) *Area {
	a := flatArea(f, 60)
	for x := int32(0); x < 16; x++ {
		for z := int32(0); z < 16; z++ {
			for y := int32(40); y < 46; y++ {
				a.Set(x, y, z, f.Air)
			}
		}
	}
	return a
}

func TestRootsReachTheTree(t *testing.T) {
	f := realFacts(t)
	gold, _ := f.Parse("minecraft:gold_block")
	roots, _ := f.Parse("minecraft:diamond_block")
	hanging, _ := f.Parse("minecraft:hanging_roots")
	a := caveBelow(f)
	if !rootsOf(t).Place(a, random.NewXoroshiro(1), 8, 45, 8) || a.Get(8, 60, 8) != gold {
		t.Fatal("no tree on the ground")
	}
	for y := int32(46); y < 59; y++ {
		if n := len(layerOf(a, y, roots)); n < 6 || n > 20 {
			t.Errorf("%d roots at %d", n, y)
		}
	}
	if len(layerOf(a, 59, roots)) != 0 {
		t.Error("roots right below the tree")
	}
	if n := len(layerOf(a, 45, hanging)); n == 0 || len(layerOf(a, 44, hanging)) != 0 {
		t.Errorf("%d roots hang from the ceiling, %d from nothing", n, len(layerOf(a, 44, hanging)))
	}
	if rootsOf(t).Place(caveBelow(f), random.NewXoroshiro(1), 8, 50, 8) {
		t.Error("a tree without a cave")
	}
}

func layerOf(a *Area, y int32, s State) (l [][2]int32) {
	for x := int32(0); x < 16; x++ {
		for z := int32(0); z < 16; z++ {
			if a.Get(x, y, z) == s {
				l = append(l, [2]int32{x, z})
			}
		}
	}
	return l
}

func TestRootsAskForRoom(t *testing.T) {
	f := realFacts(t)
	glass, _ := f.Parse("minecraft:glass")
	water, _ := f.Parse("minecraft:water")
	for _, c := range []struct {
		what  string
		above int32
		block State
		want  bool
	}{{"glass", 1, glass, false}, {"glass", 3, glass, false}, {"glass", 4, glass, true}, {"water", 1, water, true}, {"water", 2, water, false}, {"water", 4, water, true}} {
		a := caveBelow(f)
		a.Set(8, 60+c.above, 8, c.block)
		if got := rootsOf(t).Place(a, random.NewXoroshiro(1), 8, 45, 8); got != c.want && !(got && a.Get(8, 60, 8) == f.Air) {
			t.Errorf("%s %d above the ground: %v", c.what, c.above, got)
		}
	}
}

func TestRootsAskForLevelGround(t *testing.T) {
	f := realFacts(t)
	level := rootsOf(t, `"level_test_distance":0,"max_level_deviation":0`, `"level_test_distance":8,"max_level_deviation":2`)
	stone := flatArea(f, 60).Get(8, 0, 8)
	for _, c := range []struct {
		side int32 // how high the ground lies eight blocks to the east, next to that at the tree
		want bool
	}{{0, true}, {2, true}, {3, false}, {-1, true}, {-2, false}} {
		a := caveBelow(f)
		for y := int32(55); y < 60+c.side; y++ {
			a.Set(16, y, 8, stone)
		}
		for y := 60 + c.side; y < 60; y++ {
			a.Set(16, y, 8, f.Air)
		}
		if got := level.Place(a, random.NewXoroshiro(1), 8, 45, 8); got != c.want {
			t.Errorf("ground %d higher at one side: %v", c.side, got)
		}
	}
}
