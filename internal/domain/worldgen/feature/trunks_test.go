package feature

import (
	"encoding/json"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// oneTree reads a tree of the game without what comes onto it.
func oneTree(tb testing.TB, trunk string) *tree {
	tb.Helper()
	f, err := testBook(tb).Feature(json.RawMessage(`{"type":"tree","ignore_vines":true,"decorators":[],"minimum_size":{"type":"two_layers_feature_size","lower_size":0,"upper_size":0},
		"below_trunk_provider":"dirt","trunk_provider":"oak_log","foliage_provider":"oak_leaves","foliage_placer":{"type":"blob_foliage_placer","radius":0,"offset":0,"height":0},"trunk_placer":` + trunk + `}`))
	if err != nil {
		tb.Fatal(err)
	}
	return f.(*tree)
}

// TestDarkOakLayers puts blocks where a layer of the trunk begins. Air and leaves give way, all else keeps the four logs of the layer away.
func TestDarkOakLayers(t *testing.T) {
	f := realFacts(t)
	dark := oneTree(t, `{"type":"dark_oak_trunk_placer","base_height":6,"height_rand_a":0,"height_rand_b":0}`)
	for name, grows := range map[string]bool{"cave_air": true, "birch_leaves": true, "leaf_litter": false, "short_grass": false, "vine": false, "water": false} {
		for corner := range int32(2) {
			a := flatArea(f, 64)
			a.Set(8+corner, 65, 8+corner, parse(t, f, "minecraft:"+name))
			if !dark.Place(a, random.NewXoroshiro(3), 8, 64, 8) {
				t.Fatalf("%s: no tree", name)
			}
			logs := 0
			for _, c := range square {
				if f.Tag("minecraft:logs").Has(a.Get(8+c[0], 65, 8+c[1])) {
					logs++
				}
			}
			if want := map[bool]int{true: 4}[grows || corner == 1]; logs != want {
				t.Errorf("%s in corner %d: a layer of %d logs, want %d", name, corner, logs, want)
			}
		}
	}
}

// TestFancyBranches puts a stone in the way of a branch, or above its end.
func TestFancyBranches(t *testing.T) {
	f := realFacts(t)
	fancy := oneTree(t, `{"type":"fancy_trunk_placer","base_height":3,"height_rand_a":11,"height_rand_b":0}`)
	stone := parse(t, f, "minecraft:stone")
	tried := 0
	for seed := range int64(60) {
		grow := func(stones ...[3]int32) []treeEnd {
			a := flatArea(f, 64)
			for _, p := range stones {
				a.Set(p[0], p[1], p[2], stone)
			}
			if !fancy.Place(a, random.NewXoroshiro(seed), 8, 64, 8) {
				return nil
			}
			return append([]treeEnd(nil), a.grown.ends...)
		}
		has := func(l []treeEnd, e treeEnd) bool {
			for _, q := range l {
				if q == e {
					return true
				}
			}
			return false
		}
		for _, e := range grow() {
			if e.x == 8 && e.z == 8 {
				continue // the top of the trunk, or a branch that goes straight up
			}
			tried++
			for above := int32(0); above <= 6; above++ {
				if l := grow([3]int32{e.x, e.y + above, e.z}); l != nil && has(l, e) != (above == 6) {
					t.Errorf("seed %d: a stone %d above the end of the branch %v: it grows %v", seed, above, e, above != 6)
				}
			}
		}
	}
	if tried < 60 {
		t.Errorf("only %d branches", tried)
	}
	deep := flatArea(f, -40)
	if !fancy.Place(deep, random.NewXoroshiro(1), 8, -40, 8) {
		t.Error("no tree below 0")
	}
}
