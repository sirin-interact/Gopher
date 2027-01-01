package flora

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	red, brown, fungus = "huge_red_mushroom", "huge_brown_mushroom", "crimson_fungus_planted"
	grass, nylium      = "grass_block", "crimson_nylium"
)

// TestRoomOfMushroomsAsMeasured puts one block near mushrooms and fungi and plants them on many kinds of soil.
func TestRoomOfMushroomsAsMeasured(t *testing.T) {
	tries := []try{
		{red, grass, "stone", 0, 3, never}, {red, grass, "stone", 1, 3, always}, {red, grass, "stone", 2, 4, always}, {red, grass, "short_grass", 0, 2, never}, {red, grass, "oak_leaves", 0, 2, always},
		{brown, grass, "stone", 3, 3, always}, {brown, grass, "stone", 3, 4, never}, {brown, grass, "stone", 4, 5, always},
		{fungus, nylium, "stone", 0, 1, always}, {fungus, nylium, "oak_log", 0, 3, always}, {fungus, grass, "stone", 9, 0, never},
	}
	for _, mushroom := range []string{red, brown} {
		for soil, want := range map[string]int{
			"stone": never, "sand": never, "clay": never, "farmland": never, "netherrack": never,
			"dirt": always, "mud": always, "moss_block": always, "podzol": always, "mycelium": always, "warped_nylium": always,
		} {
			tries = append(tries, try{mushroom, soil, "stone", 9, 0, want})
		}
	}
	eachFlora(t, func(t *testing.T, x *nursery) { x.hold(tries) })
}

// TestWhatGivesWayToFungi looks at a place after a plant has grown over it.
func TestWhatGivesWayToFungi(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.Knows(key.MC(fungus)) {
			return
		}
		for _, c := range []struct {
			feature, soil, what string
			at                  geom.BlockPos
			stays               bool
		}{
			{red, grass, "stone", geom.BlockPos{X: 2, Y: 67}, true}, {red, grass, "torch", geom.BlockPos{X: 2, Y: 67}, true}, {red, grass, "oak_sapling", geom.BlockPos{X: 2, Y: 67}, true},
			{red, grass, "short_grass", geom.BlockPos{X: 2, Y: 67}, false}, {fungus, nylium, "stone", geom.BlockPos{Y: 66}, true}, {fungus, nylium, "oak_leaves", geom.BlockPos{Y: 66}, true},
			{fungus, nylium, "dandelion", geom.BlockPos{Y: 66}, false}, {fungus, nylium, "lava", geom.BlockPos{Y: 66}, false}, {fungus, nylium, "torch", geom.BlockPos{X: 1, Y: 68}, true},
			{fungus, nylium, "dandelion", geom.BlockPos{X: 1, Y: 68}, true},
		} {
			gone := 0
			for range 40 {
				if _, changed := x.grow(c.feature, c.soil, map[geom.BlockPos]registry.State{c.at: x.state(c.what)}).all[c.at]; changed {
					gone++
				}
			}
			if c.stays != (gone == 0) {
				t.Errorf("%s in %s has gone %d of 40 times", c.what, c.feature, gone)
			}
		}
		l := level(x.state(nylium), 0) // right below the top of the world
		l.Blocks = garden{ground{}, map[geom.BlockPos]registry.State{{Y: 254}: x.state(nylium)}}
		if _, ok := x.Grow(l, key.MC(fungus), geom.BlockPos{Y: 255}, x.r); !ok {
			t.Error("no fungus at the top of the world")
		}
	})
}

// TestHugeFungiCarryVines counts the vines of crimson fungi, which warped ones lack, and holds their size against 4000 of the official server.
func TestHugeFungiCarryVines(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.Knows(key.MC(fungus)) {
			return
		}
		for kind, want := range map[string]bool{"crimson": true, "warped": false} {
			x.r = rand.New(rand.NewPCG(7, 8))
			tips, wide, stems, hats := 0, 0, 0, 0
			for range 200 {
				tree, reach := x.grow(kind+"_fungus_planted", kind+"_nylium", nil), int32(0)
				for _, s := range tree.all {
					if x.table.Block(s) != x.table.Block(x.state("weeping_vines")) {
						continue
					}
					if age := x.table.Get(s, block.Age); age < 23 {
						t.Fatalf("a tip of age %d grows on", age)
					}
					tips++
				}
				stems, hats = stems+len(tree.logs), hats+len(tree.crown)
				for _, p := range tree.crown {
					reach = max(reach, p.X, -p.X, p.Z, -p.Z)
				}
				if reach == 3 {
					wide++
				} else if reach != 2 {
					t.Fatalf("a hat reaches %d blocks far", reach)
				}
			}
			if want != (tips > 250) || !want && tips > 0 {
				t.Errorf("%d vines hang from 200 %s fungi", tips, kind)
			}
			if wide < 3 || wide > 30 { // 6 of 100 on the official server
				t.Errorf("%d of 200 %s fungi are wide", wide, kind)
			}
			if stem, hat := float64(stems)/200, float64(hats)/200; math.Abs(stem-9.15) > 1.2 || math.Abs(hat-62.5) > 8 {
				t.Errorf("%s fungi have %.1f stems and %.1f blocks of their hat", kind, stem, hat)
			}
		}
	})
}
