package feature

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// patchOf reads a patch of gold on stone and dirt whose plants are fences. The fields that are given come in place of the usual ones.
func patchOf(tb testing.TB, kind, fields string) Feature {
	tb.Helper()
	all := map[string]json.RawMessage{}
	usual := `{"depth":1,"extra_bottom_block_chance":0.0,"extra_edge_column_chance":0.0,"ground_state":{"id":"minecraft:gold_block"},"replaceable":["stone","dirt"],
		"surface":"floor","vegetation_chance":0.0,"vegetation_feature":{"feature":{"type":"simple_block","to_place":{"id":"minecraft:oak_fence"}},"placement":[]},
		"vertical_range":3,"xz_radius":2,"type":"` + kind + `"}`
	for _, s := range []string{usual, "{" + fields + "}"} {
		if err := json.Unmarshal([]byte(s), &all); err != nil {
			tb.Fatal(err)
		}
	}
	raw, err := json.Marshal(all)
	if err != nil {
		tb.Fatal(err)
	}
	f, err := testBook(tb).Feature(raw)
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

// columnOf names the blocks of a column from a height downwards, one letter for each: g gold, s stone, d dirt, w water, f a fence, F one in water.
func columnOf(tb testing.TB, f *Facts, a *Area, x, top, z int32, n int) (l string) {
	tb.Helper()
	letters := map[State]string{f.Air: ".", parse(tb, f, "minecraft:gold_block"): "g", parse(tb, f, "minecraft:stone"): "s", parse(tb, f, "minecraft:dirt"): "d",
		parse(tb, f, "minecraft:water[level=0]"): "w", parse(tb, f, "minecraft:oak_fence"): "f", parse(tb, f, "minecraft:oak_fence[waterlogged=true]"): "F"}
	for i := range int32(n) {
		if s, ok := letters[a.Get(x, top-i, z)]; ok {
			l += s
		} else {
			l += "?"
		}
	}
	return l
}

// TestPatchShape sees a rectangle whose outermost columns come by chance, and no corners.
func TestPatchShape(t *testing.T) {
	f := realFacts(t)
	gold := parse(t, f, "minecraft:gold_block")
	for _, c := range []struct {
		edge     string
		min, max int // of the columns
	}{{"0.0", 25, 25}, {"1.0", 45, 45}, {"0.5", 27, 43}} {
		a := flatArea(f, 60)
		patchOf(t, "vegetation_patch", `"extra_edge_column_chance":`+c.edge).Place(a, random.NewXoroshiro(5), 8, 60, 8)
		n := 0
		for dx := int32(-4); dx <= 4; dx++ {
			for dz := int32(-4); dz <= 4; dz++ {
				if a.Get(8+dx, 59, 8+dz) != gold {
					continue
				}
				if n++; max(dx, -dx) > 3 || max(dz, -dz) > 3 || max(dx, -dx)+max(dz, -dz) == 6 {
					t.Errorf("edge %s: gold at %d %d", c.edge, dx, dz)
				}
			}
		}
		if n < c.min || n > c.max {
			t.Errorf("edge %s: %d columns, want %d to %d", c.edge, n, c.min, c.max)
		}
	}
}

// TestPatchFindsGround sees how far up and down a column looks: three blocks here, and one more for the ground below the air.
func TestPatchFindsGround(t *testing.T) {
	f := realFacts(t)
	for start, want := range map[int32]string{65: "ss", 64: "ss", 63: "gs", 60: "gs", 59: "gs", 57: "gs", 56: "ss", 55: "ss"} {
		a := flatArea(f, 60)
		patchOf(t, "vegetation_patch", ``).Place(a, random.NewXoroshiro(1), 8, start, 8)
		if got := columnOf(t, f, a, 8, 59, 8, 2); got != want {
			t.Errorf("from %d: %s, want %s", start, got, want)
		}
	}
	a := flatArea(f, 60) // a hall below the rock, whose ceiling is at 50
	for y := int32(40); y < 50; y++ {
		for i := range int32(256) {
			a.Set(i&15, y, i>>4, f.Air)
		}
	}
	patchOf(t, "vegetation_patch", `"surface":"ceiling","depth":2,"vegetation_chance":1.0`).Place(a, random.NewXoroshiro(1), 8, 47, 8)
	if got := columnOf(t, f, a, 8, 52, 8, 5); got != "sggf." {
		t.Errorf("below the ceiling: %s", got)
	}
}

// TestPatchColumns looks at one column of other blocks in the middle of the patch.
func TestPatchColumns(t *testing.T) {
	f := realFacts(t)
	for _, c := range []struct {
		name   string
		blocks []string // from the top one downwards
		want   string   // from one above
	}{
		{"all may be replaced", []string{"stone", "dirt", "stone"}, "fggg"},
		{"other blocks end it", []string{"stone", "tuff", "stone"}, "fg?s"},
		{"and on top nothing comes", []string{"tuff", "stone", "stone"}, ".?ss"},
		{"ground on top counts and ends it", []string{"gold_block", "stone", "stone"}, "fgss"},
		{"ground further down ends it", []string{"stone", "gold_block", "stone"}, "fggs"},
		{"half a block below", []string{"oak_slab[type=bottom,waterlogged=false]", "stone", "stone"}, ".?ss"},
	} {
		a := flatArea(f, 60)
		for i, name := range c.blocks {
			a.Set(8, 59-int32(i), 8, parse(t, f, "minecraft:"+name))
		}
		patchOf(t, "vegetation_patch", `"depth":3,"vegetation_chance":1.0,"replaceable":["stone","dirt","oak_slab"]`).Place(a, random.NewXoroshiro(1), 8, 60, 8)
		if got := columnOf(t, f, a, 8, 60, 8, 4); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// TestPatchExtraBlock sees one block more in every column, and no number drawn for a chance of 0.
func TestPatchExtraBlock(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	patchOf(t, "vegetation_patch", `"depth":2,"extra_bottom_block_chance":1.0`).Place(a, random.NewXoroshiro(1), 8, 60, 8)
	if got := columnOf(t, f, a, 8, 60, 8, 5); got != ".gggs" {
		t.Errorf("%s, want .gggs", got)
	}
	r, same := random.NewXoroshiro(1), random.NewXoroshiro(1)
	patchOf(t, "vegetation_patch", ``).Place(a, r, 8, 60, 8)
	if r.Long() != same.Long() {
		t.Error("a patch without chances draws numbers")
	}
}

// TestPatchDrawsGround sees that a column stays at ground that is there already and draws again, so that other ground may still take its place.
func TestPatchDrawsGround(t *testing.T) {
	f := realFacts(t)
	gold, dirt := 0, 0
	for seed := range int64(64) {
		a := flatArea(f, 60)
		a.Set(8, 59, 8, parse(t, f, "minecraft:gold_block"))
		patchOf(t, "vegetation_patch", `"depth":2,"xz_radius":0,"replaceable":["stone","gold_block"],"ground_state":{"type":"weighted","entries":[
			{"data":{"id":"minecraft:gold_block"},"weight":1},{"data":{"id":"minecraft:dirt"},"weight":1}]}`).Place(a, random.NewXoroshiro(seed), 8, 60, 8)
		switch got := columnOf(t, f, a, 8, 59, 8, 3); got {
		case "gss": // twice gold
			gold++
		case "dss", "dgs", "dds": // gold and dirt, or dirt and one more
			dirt++
		default:
			t.Fatalf("seed %d: %s", seed, got)
		}
	}
	if gold < 6 || gold > 28 {
		t.Errorf("gold stayed %d times and gave way %d times, want a quarter", gold, dirt)
	}
}

// TestPool sees water where all four sides and the bottom are closed, and wet plants in it.
func TestPool(t *testing.T) {
	f := realFacts(t)
	a := flatArea(f, 60)
	a.Set(10, 59, 8, f.Air) // a hole in the patch: the four columns around it stay dry, its own is a block lower
	a.Set(6, 59, 6, parse(t, f, "minecraft:oak_slab[type=top,waterlogged=false]"))
	patchOf(t, "waterlogged_vegetation_patch", `"depth":2,"vegetation_chance":1.0`).Place(a, random.NewXoroshiro(1), 8, 60, 8)
	for _, c := range []struct {
		x, z int32
		want string
	}{{8, 8, ".Fgs"}, {9, 8, ".ggs"}, {10, 7, ".ggs"}, {10, 9, ".ggs"}, {10, 8, "..Fg"}, {6, 7, ".ggs"}, {6, 8, ".Fgs"}, {7, 7, ".Fgs"}} {
		if got := columnOf(t, f, a, c.x, 60, c.z, 4); got != c.want {
			t.Errorf("at %d %d: %s, want %s", c.x, c.z, got, c.want)
		}
	}
	a = flatArea(f, 60)
	patchOf(t, "waterlogged_vegetation_patch", ``).Place(a, random.NewXoroshiro(1), 8, 60, 8)
	if got := columnOf(t, f, a, 8, 60, 8, 3); got != ".ws" {
		t.Errorf("without plants: %s, want .ws", got)
	}
}

// TestPatchInPatch lets every plant of a patch be a patch again.
func TestPatchInPatch(t *testing.T) {
	f := realFacts(t)
	inner := `{"type":"vegetation_patch","depth":1,"extra_bottom_block_chance":0.0,"extra_edge_column_chance":0.0,"ground_state":{"id":"minecraft:gold_block"},"replaceable":"stone",
		"surface":"floor","vegetation_chance":1.0,"vegetation_feature":{"feature":{"type":"simple_block","to_place":{"id":"minecraft:oak_fence"}},"placement":[]},"vertical_range":1,"xz_radius":1}`
	a := flatArea(f, 60)
	patchOf(t, "vegetation_patch", fmt.Sprintf(`"vegetation_chance":1.0,"vegetation_feature":{"feature":%s,"placement":[]}`, inner)).Place(a, random.NewXoroshiro(1), 8, 60, 8)
	for _, x := range []int32{5, 8, 11} {
		if got := columnOf(t, f, a, x, 60, 8, 3); got != "fgs" {
			t.Errorf("at %d: %s, want fgs", x, got)
		}
	}
	if len(a.grown.patch) != 0 {
		t.Errorf("%d columns are left", len(a.grown.patch))
	}
}

func BenchmarkPatch(b *testing.B) {
	for _, name := range []string{"moss_patch", "clay_pool_with_dripleaves"} {
		b.Run(name, func(b *testing.B) {
			p, err := realBook(b).Feature(json.RawMessage(`"` + name + `"`))
			if err != nil {
				b.Fatal(err)
			}
			a := flatArea(realFacts(b), 60)
			const low, high = (50 + 64) << 8, (70 + 64) << 8 // the layers that a patch can reach
			var states [9][]State
			var heights [9][maps][256]int32
			for i, c := range a.Chunks {
				states[i], heights[i] = append(states[i], c.States[low:high]...), c.Heights
			}
			r := random.NewXoroshiro(3)
			b.ReportAllocs()
			for b.Loop() {
				p.Place(a, r, 8, 60, 8)
				for i, c := range a.Chunks { // a few microseconds
					copy(c.States[low:high], states[i])
					c.Heights = heights[i]
				}
			}
		})
	}
}
