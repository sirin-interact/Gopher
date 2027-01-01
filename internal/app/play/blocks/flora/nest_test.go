package flora

import (
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// eachFlora runs a test with the version made for tests and with the data of all others.
func eachFlora(t *testing.T, test func(t *testing.T, x *nursery)) {
	t.Run("test", func(t *testing.T) { test(t, &nursery{testFlora(t), t, rand.New(rand.NewPCG(5, 6))}) })
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		return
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
			test(t, &nursery{New(table), t, rand.New(rand.NewPCG(5, 6))})
		})
	}
}

type nursery struct {
	*Flora
	t *testing.T
	r *rand.Rand
}

func (x *nursery) known(name string) bool {
	return x.table.Data.ID("minecraft:block", key.MC(name)) != registry.None
}

// state reads a block with properties, such as "vine" and "east", "true".
func (x *nursery) state(name string, properties ...string) registry.State {
	x.t.Helper()
	s, ok := x.table.Find(key.MC(name))
	for i := 0; i+1 < len(properties) && ok; i += 2 {
		s, ok = x.table.Data.BlockOf(s).With(s, properties[i], properties[i+1])
	}
	if !ok {
		x.t.Fatalf("no %s%v", name, properties)
	}
	return s
}

// always gives a tree a single decorator, which comes with a share.
func (x *nursery) always(feature, decorator string, share float64) {
	x.t.Helper()
	p := x.plant(key.MC(feature))
	if p == nil {
		x.t.Fatalf("no %s", feature)
	}
	p.trim = x.trimmings(node{"decorators": []any{node{"type": "minecraft:" + decorator, "probability": share}}})
}

// garden is ground with some more blocks on it.
type garden struct {
	ground
	more map[geom.BlockPos]registry.State
}

func (g garden) Get(p geom.BlockPos) (registry.State, bool) {
	if s, ok := g.more[p]; ok {
		return s, true
	}
	return g.ground.Get(p)
}

// tree is one that has grown at 0 64 0.
type tree struct {
	logs, crown []geom.BlockPos
	all         map[geom.BlockPos]registry.State
	hangs       []blocks.Change // nests and shelf mushrooms
}

func (x *nursery) grow(feature, soil string, more map[geom.BlockPos]registry.State) (out tree) {
	x.t.Helper()
	l := level(x.state(soil), 0)
	l.Blocks = garden{ground{soil: x.state(soil)}, more}
	changes, ok := x.Grow(l, key.MC(feature), geom.BlockPos{Y: 64}, x.r)
	for range 20 {
		if !ok && feature == "tall_mangrove" { // its roots are too long at times
			changes, ok = x.Grow(l, key.MC(feature), geom.BlockPos{Y: 64}, x.r)
		}
	}
	if !ok {
		x.t.Fatalf("no %s grows on %s", feature, soil)
	}
	p := x.plant(key.MC(feature))
	out.all = map[geom.BlockPos]registry.State{}
	for _, c := range changes {
		if _, twice := out.all[c.Pos]; twice {
			x.t.Fatalf("%s changes %v twice", feature, c.Pos)
		}
		out.all[c.Pos] = c.State
		switch kind := x.table.Data.BlockOf(c.State); {
		case x.table.Block(c.State) == x.table.Block(p.log[0]):
			out.logs = append(out.logs, c.Pos)
		case slices.ContainsFunc(p.leaf, func(s registry.State) bool { return x.table.Block(s) == x.table.Block(c.State) }):
			out.crown = append(out.crown, c.Pos)
		case kind.Key == "minecraft:bee_nest" || kind.Key == "minecraft:shelf_mushroom":
			out.hangs = append(out.hangs, c)
		}
	}
	return out
}

func lowestOf(list []geom.BlockPos) int32 {
	return slices.MinFunc(list, func(a, b geom.BlockPos) int { return int(a.Y - b.Y) }).Y
}

// TestNestsHangAsMeasured holds the places of nests against what 4000 trees of the official server showed.
func TestNestsHangAsMeasured(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		most := map[string][2]int{"oak": {300, 240}} // of 300 on grass and on dirt
		if x.known("cherry_log") {
			most = map[string][2]int{"oak": {300, 240}, "birch": {300, 300}, "super_birch_bees": {300, 300}, "cherry": {300, 300}, "fancy_oak": {300, 300}, "mangrove": {160, 160}, "tall_mangrove": {160, 160}}
		}
		for feature, limits := range most {
			x.r = rand.New(rand.NewPCG(5, 6)) // the same trees in every run
			x.always(feature, "beehive", 1)
			for i, soil := range []string{"grass_block", "dirt"} {
				nests, sides := 0, map[geom.Face]int{}
				for range 300 {
					tree := x.grow(feature, soil, nil)
					trunk := lowestOf(tree.logs)
					if feature != "mangrove" && feature != "tall_mangrove" && soil == "grass_block" {
						trunk-- // the grass has become dirt
					}
					high := max(lowestOf(tree.crown)-1, trunk+1)
					if len(tree.hangs) == 0 {
						continue
					}
					nest := tree.hangs[0]
					nests++
					if _, taken := tree.all[block.Next(nest.Pos, geom.South)]; taken || len(tree.hangs) > 1 || nest.State != x.state("bee_nest", "facing", "south") || nest.Pos.Y != high {
						t.Fatalf("%s on %s: %v, not one at %d that looks to the south into the air", feature, soil, tree.hangs, high)
					}
					beside := 0
					for _, side := range block.Sides {
						if slices.Contains(tree.logs, block.Next(nest.Pos, block.Opposite(side))) {
							sides[side]++
							beside++
						}
					}
					if beside == 0 {
						t.Fatalf("%s: a nest at %v hangs on nothing", feature, nest.Pos)
					}
				}
				least := limits[i] * 6 / 10
				if strings.HasSuffix(feature, "mangrove") {
					least = 70 // their crowns hang low
				}
				if nests > limits[i] || nests < least || limits[i] == 300 && feature != "cherry" && feature != "fancy_oak" && !strings.HasSuffix(feature, "mangrove") && nests < 300 {
					t.Errorf("%d of 300 %s on %s have a nest", nests, feature, soil)
				}
				if sides[geom.North] > 0 || min(sides[geom.East], sides[geom.South], sides[geom.West])*6 < nests {
					t.Errorf("%s: sides of the log %v", feature, sides)
				}
			}
		}

		if !x.known("cherry_log") {
			return // trees of the test version do not grow through plants
		}
		x.always("oak", "beehive", 1)
		beside, front := []geom.BlockPos{{X: 1}, {X: -1}, {Z: 1}}, []geom.BlockPos{{X: 1, Z: 1}, {X: -1, Z: 1}, {Z: 2}}
		for _, c := range []struct {
			what   string
			places []geom.BlockPos
			nests  bool
		}{{"short_grass", beside, false}, {"short_grass", front, false}, {"vine", front, false}, {"water", beside, false}, {"cave_air", front, true}} {
			more := map[geom.BlockPos]registry.State{}
			for _, p := range c.places {
				for y := int32(64); y < 70; y++ {
					more[geom.BlockPos{X: p.X, Y: y, Z: p.Z}] = x.state(c.what)
				}
			}
			for range 30 {
				if tree := x.grow("oak", "grass_block", more); len(tree.hangs) > 0 != c.nests {
					t.Fatalf("with %s at %v: %v", c.what, c.places, tree.hangs)
				}
			}
		}
	})
}

func TestSharesOfNests(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		five, one := [2]int{45, 110}, [2]int{2, 35} // of 1500
		shares := map[string][2]int{"oak": {}, "oak_bees_005": five}
		if x.known("cherry_log") {
			shares = map[string][2]int{"oak": {}, "birch": {}, "cherry": {}, "oak_bees_005": five, "birch_bees_005": five, "cherry_bees_005": five, "fancy_oak_bees_005": {35, 110}, "mangrove": one, "tall_mangrove": one}
		}
		for feature, want := range shares {
			x.r = rand.New(rand.NewPCG(5, 6)) // the same trees in every run
			n := 0
			for range 1500 {
				n += len(x.grow(feature, "grass_block", nil).hangs)
			}
			if n < want[0] || n > want[1] {
				t.Errorf("%d nests on 1500 %s, not %v", n, feature, want)
			}
		}
	})
}

// TestMangrovesStandOnTheirRoots looks for the moss carpets that once took the place of the lowest log.
func TestMangrovesStandOnTheirRoots(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("mangrove_log") {
			t.Skip("not in this version")
		}
		for range 100 {
			tree := x.grow("mangrove", "grass_block", nil)
			foot := geom.BlockPos{Y: 64}
			for !slices.Contains(tree.logs, foot) {
				foot.Y++
			}
			if below := tree.all[block.Next(foot, geom.Down)]; x.table.Block(below) != x.table.Block(x.state("mangrove_roots")) {
				t.Fatalf("the trunk stands on %s", x.table.Data.BlockOf(below).Key)
			}
		}
	})
}

// TestShelfMushroomsAsMeasured holds the mushrooms of poplars against what 9000 of them showed on the official server.
func TestShelfMushroomsAsMeasured(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("shelf_mushroom") {
			t.Skip("not in this version")
		}
		const trees = 2000
		for _, c := range []struct {
			soil   string
			share  float64
			first  int32     // the height of the lowest mushrooms above the ground
			levels []float64 // share of the trees that have one there
			none   float64   // share of the trees without any
		}{
			{"grass_block", 1, 0, []float64{0.435, 0.357, 0.33, 0.24}, 0.15}, {"grass_block", 0.4, 0, []float64{0.174, 0.143, 0.132, 0.1}, 0.66},
			{"dirt", 1, 1, []float64{0.435, 0.32, 0.25, 0.17}, 0.21},
		} {
			x.always("red_poplar", "shelf_mushroom", c.share)
			levels, none, large, turns := map[int32]int{}, 0, 0, [4]int{}
			for range trees {
				tree := x.grow("red_poplar", c.soil, nil)
				if len(tree.hangs) == 0 {
					none++
				}
				at, sides := map[geom.BlockPos]bool{}, map[geom.Face]bool{}
				for _, m := range tree.hangs {
					side := x.table.Facing(m.State)
					if at[m.Pos], sides[side] = true, true; !slices.Contains(tree.logs, block.Next(m.Pos, block.Opposite(side))) {
						t.Fatalf("a mushroom at %v hangs on nothing", m.Pos)
					}
					turns[slices.Index(block.Sides[:], side)]++
					levels[m.Pos.Y-64]++
					large += x.table.Get(m.State, block.Age)
				}
				for p := range at {
					if at[block.Next(p, geom.Up)] {
						t.Fatalf("two mushrooms above each other at %v", p)
					}
				}
				if len(sides) > 2 || sides[geom.North] && sides[geom.South] || sides[geom.East] && sides[geom.West] {
					t.Fatalf("mushrooms at the sides %v of one trunk", sides)
				}
			}
			all := 0
			for y, n := range levels {
				all += n
				if i := int(y - c.first); i < 0 || i >= len(c.levels) || max(float64(n)/trees-c.levels[i], c.levels[i]-float64(n)/trees) > 0.05 {
					t.Errorf("%s, %g: %d of %d trees have a mushroom at %d", c.soil, c.share, n, trees, y)
				}
			}
			if share := float64(none) / trees; share < c.none-0.05 || share > c.none+0.05 {
				t.Errorf("%s, %g: %d of %d trees have none", c.soil, c.share, none, trees)
			}
			if half := float64(large) / float64(all); half < 0.45 || half > 0.55 || slices.Min(turns[:]) < all/5 {
				t.Errorf("%d of %d are large, sides %v", large, all, turns)
			}
		}
	})
}

// TestWhatShelfMushroomsReplace knows what was seen on the official server around the foot of a trunk.
func TestWhatShelfMushroomsReplace(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("shelf_mushroom") {
			t.Skip("not in this version")
		}
		x.always("red_poplar", "shelf_mushroom", 1)
		for give, names := range map[bool][]string{
			true:  {"snow", "tall_grass", "seagrass", "leaf_litter", "dead_bush", "fire", "short_dry_grass", "structure_void", "hanging_roots", "crimson_roots", "light", "lava", "bush", "fern", "short_grass", "bubble_column", "vine"},
			false: {"poppy", "torch", "moss_carpet", "sunflower", "oak_sapling", "brown_mushroom", "kelp", "cobweb", "stone", "pale_moss_carpet", "water", "red_carpet", "pink_petals", "wither_rose", "shelf_mushroom"},
		} {
			for _, name := range names {
				if !x.known(name) {
					continue
				}
				ring := map[geom.BlockPos]registry.State{}
				for _, side := range block.Sides {
					ring[block.Next(geom.BlockPos{Y: 64}, side)] = x.state(name)
				}
				low, next := 0, 0
				for range 100 {
					for _, m := range x.grow("red_poplar", "grass_block", ring).hangs {
						switch m.Pos.Y {
						case 64:
							low++
						case 65:
							next++
						}
					}
				}
				if low > 0 != give || next > 0 == (name == "shelf_mushroom") {
					t.Errorf("among %s: %d mushrooms at the foot, %d above", name, low, next)
				}
			}
		}
	})
}

// TestSoilBelowTrees knows which soil trunks turn into dirt.
func TestSoilBelowTrees(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		under := geom.BlockPos{Y: 63}
		for soil, turns := range map[string]bool{
			"grass_block": true, "mycelium": true, "farmland": true, "dirt": false, "coarse_dirt": false, "podzol": false, "rooted_dirt": false, "moss_block": false, "pale_moss_block": false, "mud": false,
			"muddy_mangrove_roots": false,
		} {
			if !x.known(soil) {
				continue
			}
			if now, ok := x.grow("oak", soil, nil).all[under]; ok != turns || ok && now != x.state("dirt") {
				t.Errorf("%s below an oak becomes %v, %v", soil, now, ok)
			}
			if soil != "rooted_dirt" && x.known("rooted_dirt") && x.grow("azalea_tree", soil, nil).all[under] != x.state("rooted_dirt") {
				t.Errorf("%s below an azalea tree is no rooted dirt", soil)
			}
		}
	})
}

// TestSoilAroundLargeSpruces knows which soil becomes podzol. The test version has none and takes mycelium.
func TestSoilAroundLargeSpruces(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		feature, litter := "mega_spruce", "podzol"
		if !x.known(litter) {
			feature, litter = "spruce", "mycelium"
			x.plant(key.MC(feature)).trim = x.trimmings(node{"decorators": []any{node{"type": "minecraft:alter_ground", "provider": node{"state": node{"Name": "minecraft:mycelium"}}}}})
		}
		under := map[geom.BlockPos]registry.State{}
		for _, p := range []geom.BlockPos{{Y: 63}, {X: 1, Y: 63}, {Y: 63, Z: 1}, {X: 1, Y: 63, Z: 1}} {
			under[p] = x.state("grass_block")
		}
		for soil, turns := range map[string]bool{"grass_block": true, "coarse_dirt": true, "rooted_dirt": true, "moss_block": true, "mud": true, "farmland": false, "sand": false} {
			if !x.known(soil) {
				continue
			}
			n := 0
			for p, s := range x.grow(feature, soil, under).all {
				if _, trunk := under[p]; p.Y == 63 && !trunk && x.table.Block(s) == x.table.Block(x.state(litter)) {
					n++
				}
			}
			if turns && n < 30 || !turns && n > 0 {
				t.Errorf("%d blocks of %s around a %s become %s", n, soil, feature, litter)
			}
		}
	})
}
