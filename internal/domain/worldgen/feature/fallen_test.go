package feature

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

const oakFallen = `{"type":"fallen_tree",
	"log_decorators":[{"type":"attached_to_logs","block_provider":{"type":"weighted","entries":[{"data":"minecraft:red_mushroom","weight":2},
		{"data":"minecraft:brown_mushroom","weight":1}]},"directions":["up"],"probability":0.1}],
	"log_length":{"type":"uniform","max_inclusive":7,"min_inclusive":4},
	"stump_decorators":[{"type":"trunk_vine"}],
	"trunk_provider":{"id":"minecraft:oak_log","properties":{"axis":"y"}}}`

func fallenOf(tb testing.TB, changes ...string) Feature {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(strings.NewReplacer(changes...).Replace(oakFallen)))
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// A fallen tree leaves its stump where it was asked for and a log of two to five blocks that lies on the ground beside it.
func TestFallenTreeLiesBesideItsStump(t *testing.T) {
	f := realFacts(t)
	standing := parse(t, f, "minecraft:oak_log[axis=y]")
	lying := [2]State{parse(t, f, "minecraft:oak_log[axis=x]"), parse(t, f, "minecraft:oak_log[axis=z]")}
	one := fallenOf(t)
	total := 0
	for seed := range int64(20) {
		a := flatArea(f, 60)
		if !one.Place(a, random.NewXoroshiro(seed), 8, 60, 8) {
			t.Fatalf("seed %d: no tree", seed)
		}
		if a.Get(8, 60, 8) != standing {
			t.Errorf("seed %d: no stump at 8 60 8", seed)
		}
		var alongX, alongZ, n int // the logs of each of the two ways
		var where [][3]int32
		for _, s := range lying {
			for _, p := range a.ofBlock(s) {
				if p == [3]int32{8, 60, 8} {
					continue
				}
				if p[1] != 60 || p[0] != 8 && p[2] != 8 {
					t.Errorf("seed %d: a log at %v", seed, p)
				}
				if p[0] != 8 && s != lying[0] || p[2] != 8 && s != lying[1] {
					t.Errorf("seed %d: a log at %v of the wrong axis", seed, p)
				}
				n, where = n+1, append(where, p)
				if s == lying[0] {
					alongX++
				} else {
					alongZ++
				}
			}
		}
		if alongX > 0 && alongZ > 0 {
			t.Errorf("seed %d: %d along x and %d along z", seed, alongX, alongZ)
		}
		if n < 2 || n > 5 {
			t.Errorf("seed %d: %d logs", seed, n)
		}
		nearest := int32(99)
		for _, p := range where {
			gap := p[0] - 8
			if p[2] != 8 {
				gap = p[2] - 8
			}
			if gap < 0 {
				gap = -gap
			}
			if gap < nearest {
				nearest = gap
			}
		}
		if n > 0 && (nearest < 2 || nearest > 3) {
			t.Errorf("seed %d: the log begins %d away", seed, nearest)
		}
		total += n
	}
	if total < 40 || total > 100 {
		t.Errorf("%d logs in 20, want 40 to 100", total)
	}
}

// fallenOf places a fallen tree on flat ground and returns how many stumps and how many logs there are.
func fallen(tb testing.TB, f *Facts, one Feature, wood string, seed int64) (stumps, logs int) {
	tb.Helper()
	a := flatArea(f, 60)
	one.Place(a, random.NewXoroshiro(seed), 8, 60, 8)
	stumps = len(a.ofBlock(parse(tb, f, "minecraft:"+wood+"[axis=y]")))
	for _, axis := range []string{"x", "z"} {
		logs += len(a.ofBlock(parse(tb, f, "minecraft:"+wood+"[axis="+axis+"]")))
	}
	return stumps, logs
}

// What the JSON asks for decides how long the log is and of which wood.
func TestFallenTreeFields(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name     string
		changes  []string
		wood     string
		min, max int // of 20 trees
	}{
		{"four to seven blocks", nil, "oak_log", 20 * 2, 20 * 5},
		{"eight to nine blocks", []string{`"max_inclusive":7,"min_inclusive":4`, `"max_inclusive":9,"min_inclusive":8`}, "oak_log", 20 * 6, 20 * 7},
		{"three blocks", []string{`{"type":"uniform","max_inclusive":7,"min_inclusive":4}`, `3`}, "oak_log", 20, 20},
		{"two blocks", []string{`{"type":"uniform","max_inclusive":7,"min_inclusive":4}`, `2`}, "oak_log", 0, 0},
		{"spruce", []string{`{"id":"minecraft:oak_log","properties":{"axis":"y"}}`, `"minecraft:spruce_log"`}, "spruce_log", 20 * 2, 20 * 5},
	} {
		one, stumps, logs := fallenOf(t, c.changes...), 0, 0
		for seed := range int64(20) {
			s, l := fallen(t, f, one, c.wood, seed)
			stumps, logs = stumps+s, logs+l
		}
		if stumps != 20 {
			t.Errorf("%s: %d stumps", c.name, stumps)
		}
		if logs < c.min || logs > c.max {
			t.Errorf("%s: %d logs in 20, want %d to %d", c.name, logs, c.min, c.max)
		}
	}
}

// Where the log finds neither room nor ground only the stump is left.
func TestFallenTreeStopsWhenTheLogDoesNotFit(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name    string
		changes []string
		dig     func(*Area)
	}{
		{"a wall all around", nil, func(a *Area) {
			stone := a.Get(8, 0, 8)
			for x := int32(3); x < 14; x++ {
				for z := int32(3); z < 14; z++ {
					dx, dz := x-8, z-8
					if dx < 0 {
						dx = -dx
					}
					if dz < 0 {
						dz = -dz
					}
					if max(dx, dz) == 5 {
						a.Set(x, 60, z, stone)
						a.Set(x, 61, z, stone)
					}
				}
			}
		}},
		// Three blocks hang in the air: two of them may, a third one does not.
		{"a hole under the log", []string{`"max_inclusive":7,"min_inclusive":4`, `"max_inclusive":5,"min_inclusive":5`}, func(a *Area) {
			for x := int32(0); x < 16; x++ {
				for z := int32(0); z < 16; z++ {
					for y := int32(40); y < 60; y++ {
						a.Set(x, y, z, f.Air)
					}
				}
			}
			a.Set(8, 60, 8, parse(t, f, "minecraft:stone"))
		}},
	} {
		a := flatArea(f, 60)
		c.dig(a)
		if !fallenOf(t, c.changes...).Place(a, random.NewXoroshiro(1), 8, 60, 8) {
			t.Errorf("%s: no tree", c.name)
		}
		for _, axis := range []string{"x", "z"} {
			if n := len(a.ofBlock(parse(t, f, "minecraft:oak_log[axis="+axis+"]"))); n != 0 {
				t.Errorf("%s: %d logs", c.name, n)
			}
		}
	}
}

// Where the wood gives way nowhere nothing changes at all.
func TestFallenTreeChangesNothingWhenThereIsNoWood(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	before := keepArea(a)
	if !fallenOf(t, `{"id":"minecraft:oak_log","properties":{"axis":"y"}}`, `{"type":"rule_based","rules":[]}`).
		Place(a, random.NewXoroshiro(1), 8, 60, 8) {
		t.Error("no tree")
	}
	if !before.sameArea(a) {
		t.Error("something changed")
	}
}

func TestFallenTreeTakesNoMemory(t *testing.T) {
	f := realFacts(t)
	one, a, r := fallenOf(t), flatArea(f, 60), random.NewXoroshiro(1)
	if n := testing.AllocsPerRun(50, func() { one.Place(a, r, 8, 60, 8) }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkFallenTree(b *testing.B) {
	f := realFacts(b)
	one, a, r := fallenOf(b), flatArea(f, 60), random.NewXoroshiro(1)
	b.ReportAllocs()
	for b.Loop() {
		one.Place(a, r, 8, 60, 8)
	}
}
