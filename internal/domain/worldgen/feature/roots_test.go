package feature

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func mangroveOf(tb testing.TB, width, length, skew, above, more string) *tree {
	tb.Helper()
	p, err := testBook(tb).Feature(json.RawMessage(mangrove(width, length, skew, above, more)))
	if err != nil {
		tb.Fatal(err)
	}
	return p.(*tree)
}

// crossCut draws the blocks from x 3 to 13 in the layer z 8 or, turned, from z 3 to 13 in the layer x 8, from high down to low.
func crossCut(a *Area, high, low int32, turned bool) string {
	var b strings.Builder
	for y := high; y >= low; y-- {
		for w := int32(3); w <= 13; w++ {
			x, z := w, int32(8)
			if turned {
				x, z = 8, w
			}
			s := a.Get(x, y, z)
			switch n := strings.TrimPrefix(a.name(s), "minecraft:"); {
			case n == "air":
				b.WriteByte(' ')
			case n == "mangrove_roots" && a.Value(s, "waterlogged") == "true":
				b.WriteByte('w')
			case n == "moss_carpet":
				b.WriteByte('-')
			default:
				b.WriteByte(n[0])
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestRootSteps(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name, width, skew string
		bool              bool
		draws             int // floats and coins
		drawn             string
	}{
		// The trunk begins at 66, 6 above the ground. Each block of a root is as far away as it is out from the trunk and down together.
		{"outwards, then down", "5", "0", true, 4 * (5 + 2), "" +
			"  mmm mmm  \n  m  m  m  \n  m     m  \n  m     m  \n  m     m  \n  m     m  \n  m     m  \n"},
		{"down", "5", "0", false, 4 * (5 + 2), "" +
			"    m m    \n    mmm    \n    m m    \n    m m    \n    m m    \n    m m    \n    m m    \n"},
		// Always askew: down alone near the trunk, and both ways from 3 steps before the width on.
		{"askew", "4", "1", true, 4 * 5, "" +
			"    m m    \n    mmm    \n   mm mm   \n  mmm mmm  \n  mmm mmm  \n  mmm mmm  \n  mmm mmm  \n"},
	} {
		a := flatArea(f, 60)
		r := &rootDraws{fixed: fixed{Source: random.NewXoroshiro(1), ints: []int32{0}, float: 0.5}, bool: c.bool}
		tr := mangroveOf(t, c.width, "30", c.skew, "6", "")
		a.grown.clear()
		if !tr.under.grow(tr, a, r, 8, 60, 8, 66) {
			t.Fatalf("%s: no roots", c.name)
		}
		for _, turned := range []bool{false, true} {
			if got := crossCut(a, 66, 60, turned); got != c.drawn {
				t.Errorf("%s:\n%swant\n%s", c.name, got, c.drawn)
			}
		}
		if r.n != c.draws {
			t.Errorf("%s: %d numbers, want %d", c.name, r.n, c.draws)
		}
	}
}

// rootDraws draws always the same coin, and counts floats and coins.
type rootDraws struct {
	fixed
	bool bool
}

func (r *rootDraws) Bool() bool     { r.n++; return r.bool }
func (r *rootDraws) Float() float32 { r.n++; return r.float }

func TestRootLength(t *testing.T) {
	f := realFacts(t)
	// Straight down from 66 a root finds 6 blocks before the ground, and has to go as many steps and one more.
	for length, want := range map[string]bool{"6": false, "7": true} {
		a := flatArea(f, 60)
		tr := mangroveOf(t, "1", length, "0", "6", "")
		a.grown.clear()
		if got := tr.under.grow(tr, a, &rootDraws{fixed: fixed{Source: random.NewXoroshiro(1), float: 0.5}}, 8, 60, 8, 66); got != want {
			t.Errorf("at most %s: %v", length, got)
		}
		if n := len(a.ofBlock(parse(t, f, "minecraft:mangrove_roots[waterlogged=false]"))); want != (n > 0) {
			t.Errorf("at most %s: %d blocks of roots", length, n)
		}
	}
}

func TestRootsAmongBlocks(t *testing.T) {
	f := realFacts(t)
	set := func(a *Area, name string, l ...[3]int32) {
		for _, p := range l {
			a.Set(p[0], p[1], p[2], parse(t, f, "minecraft:"+name))
		}
	}
	plain := func() (*Area, *tree, *rootDraws) {
		a := flatArea(f, 60)
		a.grown.clear()
		return a, mangroveOf(t, "1", "30", "0", "3", `,"above_root_placement":{"above_root_placement_chance":1,"above_root_provider":{"id":"minecraft:moss_carpet"}}`), &rootDraws{fixed: fixed{Source: random.NewXoroshiro(1), float: 0.5}}
	}
	a, tr, r := plain()
	set(a, "water[level=3]", [3]int32{7, 61, 8})              // a root in water that flows
	set(a, "mud", [3]int32{9, 60, 8})                         // a muddy one, without moss
	set(a, "stone", [3]int32{8, 61, 7})                       // ends a root
	set(a, "bedrock", [3]int32{8, 63, 9}, [3]int32{8, 64, 9}) // the first block of a root is not asked
	if !tr.under.grow(tr, a, r, 8, 60, 8, 63) {
		t.Fatal("no roots")
	}
	// Moss comes on every block that has air above it at that time, and the next block of a root or the trunk may take its place.
	if got, want := crossCut(a, 64, 60, false), "    - -    \n    m-m    \n    mmm    \n    w m    \n    m m    \n"; got != want {
		t.Errorf("west and east:\n%swant\n%s", got, want)
	}
	if got, want := crossCut(a, 64, 60, true), "    - b    \n    m-b    \n    mmm    \n    s m    \n      m    \n"; got != want {
		t.Errorf("north and south:\n%swant\n%s", got, want)
	}
	if a.name(a.Get(9, 60, 8)) != "minecraft:muddy_mangrove_roots" {
		t.Error("no muddy root in mud")
	}
	// Something below the trunk ends the tree before the first number, unless roots go through it.
	for name, want := range map[string]bool{"stone": false, "glass": true, "mud": true, "water": true, "oak_log": false} {
		a, tr, r := plain()
		set(a, name, [3]int32{8, 61, 8})
		if got := tr.under.grow(tr, a, r, 8, 60, 8, 63); got != want || !got && (r.n > 0 || len(a.ofBlock(parse(t, f, "minecraft:mangrove_roots[waterlogged=false]"))) > 0) {
			t.Errorf("%s below the trunk: %v after %d numbers", name, got, r.n)
		}
	}
	if !slices.Equal(compass[:], [][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}) { // the order of the roots
		t.Error("the ways of the roots changed")
	}
}

func BenchmarkMangroveRoots(b *testing.B) {
	p, err := testBook(b).Feature(json.RawMessage(mangrove("8", "15", "0.2", "3", `,"above_root_placement":{"above_root_placement_chance":0.5,"above_root_provider":{"id":"minecraft:moss_carpet"}}`)))
	if err != nil {
		b.Fatal(err)
	}
	t, a := p.(*tree), flatArea(realFacts(b), 60)
	var r random.Source = random.NewXoroshiro(3)
	b.ReportAllocs()
	for b.Loop() { // roots grow through roots and moss, so the next ones do the same again
		a.grown.clear()
		t.under.grow(t, a, r, 8, 60, 8, 63) // now and then one gets too long
	}
}

// mangrove is the JSON of a small tree on roots. More comes last in the root placer.
func mangrove(width, length, skew, above, more string) string {
	return `{"type":"tree","below_trunk_provider":{"id":"gold_block"},"decorators":[],"foliage_placer":{"type":"random_spread_foliage_placer","foliage_height":2,"leaf_placement_attempts":1,"offset":0,"radius":1},
		"foliage_provider":{"id":"mangrove_leaves"},"ignore_vines":true,"minimum_size":{"type":"two_layers_feature_size","limit":2,"upper_size":2},
		"root_placer":{"type":"mangrove_root_placer","mangrove_root_placement":{"can_grow_through":["mud","mangrove_roots","moss_carpet","glass"],"max_root_length":` + length + `,"max_root_width":` + width + `,"muddy_roots_in":["mud"],
		"muddy_roots_provider":{"id":"muddy_mangrove_roots"},"random_skew_chance":` + skew + `},"root_provider":{"id":"mangrove_roots"},"trunk_offset_y":` + above + more + `},
		"trunk_placer":{"type":"upwards_branching_trunk_placer","base_height":3,"can_grow_through":"#minecraft:mangrove_logs_can_grow_through","extra_branch_length":{"type":"uniform","min_inclusive":0,"max_inclusive":1},
		"extra_branch_steps":{"type":"uniform","min_inclusive":1,"max_inclusive":4},"height_rand_a":0,"height_rand_b":0,"place_branch_per_log_probability":0.0},"trunk_provider":{"id":"mangrove_log"}}`
}
