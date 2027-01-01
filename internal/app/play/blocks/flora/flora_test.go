package flora

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ground is a plain with nothing above it.
type ground struct {
	soil    registry.State
	ceiling int32
}

func (g ground) Get(p geom.BlockPos) (registry.State, bool) {
	if p.Y < 64 || g.ceiling > 0 && p.Y >= g.ceiling {
		return g.soil, true
	}
	return block.Air, true
}
func (ground) Set(geom.BlockPos, registry.State) (registry.State, bool) { return 0, false }
func (ground) Column(geom.ChunkPos) *world.Column                       { return nil }

func level(soil registry.State, ceiling int32) *tick.Level {
	return &tick.Level{Dim: &world.Dimension{MinY: 0, Sections: 16}, Blocks: ground{soil, ceiling}}
}

var made = map[string]string{
	"data/minecraft/worldgen/feature/oak.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log","properties":{"axis":"y"}},
		"foliage_provider":{"id":"minecraft:oak_leaves"},"trunk_placer":{"type":"minecraft:straight_trunk_placer","base_height":4,"height_rand_a":2},
		"foliage_placer":{"type":"minecraft:blob_foliage_placer","height":3,"offset":0,"radius":2}}`,
	"data/minecraft/worldgen/configured_feature/spruce.json": `{"type":"minecraft:tree","config":{"trunk_provider":{"type":"x","state":{"Name":"minecraft:oak_log"}},
		"foliage_provider":{"type":"x","state":{"Name":"minecraft:oak_leaves"}},"trunk_placer":{"type":"minecraft:giant_trunk_placer","base_height":13,"height_rand_b":14},
		"foliage_placer":{"type":"minecraft:mega_pine_foliage_placer","crown_height":{"min_inclusive":3,"max_inclusive":7},"radius":0,"offset":0}}}`,
	"data/minecraft/worldgen/feature/fancy_oak.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log"},"foliage_provider":{"id":"minecraft:oak_leaves"},
		"trunk_placer":{"type":"minecraft:fancy_trunk_placer","base_height":3,"height_rand_a":11},"ignore_vines":true,
		"foliage_placer":{"type":"minecraft:fancy_foliage_placer","height":4,"offset":4,"radius":2},
		"minimum_size":{"type":"minecraft:two_layers_feature_size","limit":0,"upper_size":0,"min_clipped_height":4}}`,
	"data/minecraft/worldgen/feature/dark_oak.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log"},"foliage_provider":{"id":"minecraft:oak_leaves"},
		"trunk_placer":{"type":"minecraft:dark_oak_trunk_placer","base_height":6,"height_rand_a":2,"height_rand_b":1},"ignore_vines":true,
		"foliage_placer":{"type":"minecraft:dark_oak_foliage_placer","offset":0,"radius":0},
		"minimum_size":{"type":"minecraft:three_layers_feature_size","upper_size":2}}`,
	"data/minecraft/worldgen/feature/broken.json": `{"type":`,
	"data/minecraft/worldgen/feature/endless.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log"},"foliage_provider":{"id":"minecraft:oak_leaves"},
		"trunk_placer":{"type":"minecraft:straight_trunk_placer","base_height":1,"height_rand_a":2147483647},
		"foliage_placer":{"type":"minecraft:blob_foliage_placer","height":2147483647,"radius":{"min_inclusive":0,"max_inclusive":2147483647}}}`,
	"data/minecraft/worldgen/feature/oak_bees_005.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log"},"foliage_provider":{"id":"minecraft:oak_leaves"},
		"trunk_placer":{"type":"minecraft:straight_trunk_placer","base_height":4,"height_rand_a":2},"foliage_placer":{"type":"minecraft:blob_foliage_placer","height":3,"offset":0,"radius":2},
		"decorators":[{"type":"minecraft:beehive","probability":0.05}]}`,
	"data/minecraft/worldgen/feature/red_poplar.json": `{"type":"minecraft:tree","trunk_provider":{"id":"minecraft:oak_log"},"foliage_provider":{"id":"minecraft:oak_leaves"},
		"trunk_placer":{"type":"minecraft:poplar_trunk_placer","base_height":7,"height_rand_a":4},
		"foliage_placer":{"type":"minecraft:poplar_foliage_placer","height":{"min_inclusive":5,"max_inclusive":6},"offset":0,"radius":5},
		"decorators":[{"type":"minecraft:shelf_mushroom","probability":0.4}]}`,
}

func check(t *testing.T, f *Flora, feature key.Key, soil registry.State) {
	t.Helper()
	at := geom.BlockPos{X: 100, Y: 64, Z: -30}
	r := rand.New(rand.NewPCG(1, 2))
	grown := 0
	for range 50 {
		changes, ok := f.Grow(level(soil, 0), feature, at, r)
		if !ok {
			continue
		}
		grown++
		logs, leaves, seen := 0, 0, map[geom.BlockPos]bool{}
		p := f.plants[feature]
		for _, c := range changes {
			if seen[c.Pos] {
				t.Fatalf("%s changes %v twice", feature, c.Pos)
			}
			seen[c.Pos] = true
			if dx, dz := c.Pos.X-at.X, c.Pos.Z-at.Z; max(dx, -dx, dz, -dz) > 15 || c.Pos.Y < at.Y-1 || c.Pos.Y > at.Y+60 {
				t.Fatalf("%s reaches %v", feature, c.Pos)
			}
			switch {
			case f.table.Block(c.State) == f.table.Block(p.log[0]):
				logs++
			case c.Pos.Y >= at.Y:
				leaves++
			}
		}
		if logs < 2 || leaves < 8 {
			t.Fatalf("%s has %d logs and %d leaves", feature, logs, leaves)
		}
	}
	if grown < 40 { // one of ten tall mangroves finds its roots too long
		t.Errorf("%s grew %d of 50 times", feature, grown)
	}
	if _, ok := f.Grow(level(soil, 66), feature, at, r); ok && f.plants[feature].needs == registry.None {
		t.Errorf("%s grows through the ceiling", feature)
	}
}

func testFlora(t *testing.T) *Flora {
	d := blocktest.New()
	d.Files = func(path string) ([]byte, bool) {
		doc, ok := made[path]
		return []byte(doc), ok
	}
	table, err := block.New(d)
	if err != nil {
		t.Fatal(err)
	}
	return New(table)
}

func TestTreesOfTheTestVersion(t *testing.T) {
	f := testFlora(t)
	table := f.table
	soil, _ := table.Find("minecraft:grass_block")
	check(t, f, "minecraft:oak", soil)
	check(t, f, "minecraft:spruce", soil)
	// New land grows its trees next to the game.
	fresh := New(table)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, ok := fresh.Grow(level(soil, 0), "minecraft:oak", geom.BlockPos{Y: 64}, rand.New(rand.NewPCG(1, 1))); !ok {
				t.Error("no tree")
			}
		})
	}
	wg.Wait()
	for _, name := range []key.Key{"minecraft:broken", "minecraft:missing"} {
		if _, ok := f.Grow(level(soil, 0), name, geom.BlockPos{Y: 64}, rand.New(rand.NewPCG(1, 1))); ok {
			t.Errorf("%s grows", name)
		}
	}
}

func TestPlantsOfEveryVersion(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(v, func(t *testing.T) {
			path := filepath.Join(dir, v)
			d, err := versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
			if err != nil {
				t.Fatal(err)
			}
			table, err := block.New(d)
			if err != nil {
				t.Fatal(err)
			}
			f := New(table)
			for _, feature := range blocks.Plants(d) {
				soil := key.Key("minecraft:grass_block")
				switch feature {
				case "minecraft:crimson_fungus_planted":
					soil = "minecraft:crimson_nylium"
				case "minecraft:warped_fungus_planted":
					soil = "minecraft:warped_nylium"
				}
				s, _ := table.Find(soil)
				check(t, f, feature, s)
			}
			var none []key.Key
			soil, _ := table.Find("minecraft:grass_block")
			for _, names := range blocks.Species {
				i := slices.IndexFunc(names, func(name key.Key) bool { return f.Knows(key.MC(string(name))) })
				if i < 0 {
					none = append(none, names[0])
				} else if p := f.plant(key.MC(string(names[i]))); p.needs == registry.None {
					if _, ok := f.Grow(level(soil, 0), key.MC(string(names[i])), geom.BlockPos{Y: 64}, rand.New(rand.NewPCG(1, 2))); !ok {
						t.Errorf("%s does not grow", names[i])
					}
				}
			}
			want := []key.Key{"chorus_plant"}
			if v < "26.3" {
				want = append(want, "red_poplar", "orange_poplar", "yellow_poplar")
			}
			if !slices.Equal(none, want) {
				t.Errorf("%v cannot grow, not only %v", none, want)
			}
		})
	}
}

// TestTrimmingsOfEveryVersion looks for what trees bring along: podzol, vines, propagules and roots.
func TestTrimmingsOfEveryVersion(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(v, func(t *testing.T) {
			path := filepath.Join(dir, v)
			d, err := versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
			if err != nil {
				t.Fatal(err)
			}
			table, err := block.New(d)
			if err != nil {
				t.Fatal(err)
			}
			f, r := New(table), rand.New(rand.NewPCG(3, 4))
			for feature, want := range map[key.Key]map[string]int{
				"minecraft:mega_spruce": {"podzol": 300}, "minecraft:mega_jungle_tree": {"vine": 200}, "minecraft:jungle_tree": {"vine": 50, "cocoa": 1},
				"minecraft:mangrove": {"mangrove_roots": 60, "mangrove_propagule": 5, "vine": 10}, "minecraft:tall_mangrove": {"mangrove_roots": 60, "moss_carpet": 5},
			} {
				soil, _ := table.Find("minecraft:grass_block")
				n, grown := map[string]int{}, 0
				for range 20 {
					changes, ok := f.Grow(level(soil, 0), feature, geom.BlockPos{Y: 64}, r)
					if !ok {
						continue
					}
					grown++
					for _, c := range changes {
						n[plain(string(d.BlockOf(c.State).Key))]++
					}
				}
				for what, least := range want {
					if n[what] < least {
						t.Errorf("%d of %s have %d %s: %v", grown, feature, n[what], what, n)
					}
				}
			}
		})
	}
}
