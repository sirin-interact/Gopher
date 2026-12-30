package blocks

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// grove grows trees of one log with a nest beside it, and knows which ones were asked for.
type grove struct {
	bush
	log, nest registry.State
	grown     map[key.Key]int
}

func (g *grove) Grow(_ *tick.Level, feature key.Key, at geom.BlockPos, _ *rand.Rand) ([]Change, bool) {
	g.grown[feature]++
	return []Change{{at, g.log}, {block.Next(at, geom.South), g.nest}}, true
}

func groveScene(t *testing.T, d *registry.Data) (*scene, *grove) {
	g := &grove{grown: map[key.Key]int{}}
	s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Flora = g })
	g.log, g.nest = s.state("oak_log"), s.state("bee_nest[facing=south]")
	s.fill(p3(-8, 0, -8), p3(8, 0, 8), "dirt")
	return s, g
}

// TestSaplingsNearFlowers knows the places that were seen to count on the official server: 2 blocks to each side, 1 up and 1 down.
func TestSaplingsNearFlowers(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, g := groveScene(t, d)
		at := p3(0, 1, 0)
		grow := func(sapling string) key.Key {
			t.Helper()
			clear(g.grown)
			s.l.world.Set(at, s.state(sapling+"[stage=1]"))
			s.l.growSapling(at, s.l.get(at), nil)
			s.l.world.Set(at, block.Air)
			s.l.world.Set(block.Next(at, geom.South), block.Air)
			for feature := range g.grown {
				return feature
			}
			t.Fatalf("%s did not grow", sapling)
			return ""
		}
		plain := func(f key.Key) bool { return f == "minecraft:oak" || f == "minecraft:fancy_oak" }
		buzzing := func(f key.Key) bool { return f == "minecraft:oak_bees_005" || f == "minecraft:fancy_oak_bees_005" }
		for x := int32(-3); x <= 3; x++ {
			for y := int32(-2); y <= 2; y++ {
				for z := int32(-3); z <= 3; z++ {
					p := block.Add(at, x, y, z)
					if x == 0 && z == 0 && y <= 0 {
						continue
					}
					was := s.l.get(p)
					s.l.world.Set(p, s.state("poppy"))
					want := max(x, -x, z, -z) <= 2 && max(y, -y) <= 1
					if f := grow("oak_sapling"); buzzing(f) != want || plain(f) == want {
						t.Errorf("a flower at %d %d %d brings %s", x, y, z, f)
					}
					s.l.world.Set(p, was)
				}
			}
		}
		if d.ID("minecraft:block", "minecraft:cherry_sapling") == registry.None {
			return
		}
		s.l.world.Set(p3(1, 1, 0), s.state("flowering_azalea"))
		for sapling, want := range map[string]key.Key{
			"birch_sapling": "minecraft:birch_bees_005", "cherry_sapling": "minecraft:cherry_bees_005", "spruce_sapling": "minecraft:spruce", "jungle_sapling": "minecraft:jungle_tree_no_vine",
			"acacia_sapling": "minecraft:acacia",
		} {
			if f := grow(sapling); f != want {
				t.Errorf("beside a flower a %s becomes %s", sapling, f)
			}
		}
		s.l.world.Set(p3(1, 1, 0), s.state("azalea"))
		if f := grow("birch_sapling"); f != "minecraft:birch" {
			t.Errorf("beside an azalea without flowers a birch sapling becomes %s", f)
		}
	})
}

func TestMostMangrovesAreTall(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:mangrove_propagule") == registry.None {
			t.Skip("not in this version")
		}
		s, g := groveScene(t, d)
		at := p3(0, 1, 0)
		for range 2000 {
			s.l.world.Set(at, s.state("mangrove_propagule[stage=1]"))
			s.l.growSapling(at, s.l.get(at), nil)
		}
		if tall := g.grown["minecraft:tall_mangrove"]; tall < 1620 || tall > 1780 || tall+g.grown["minecraft:mangrove"] != 2000 {
			t.Errorf("trees %v", g.grown)
		}
	})
}

// robber is a plugin that takes the nest out of a tree, or puts a hive of its own there.
type robber struct {
	Quiet
	change func([]Change) []Change
}

func (r robber) Growing(_ Place, changes *[]Change, _ Player) bool {
	*changes = r.change(*changes)
	return true
}

func TestNestsOfGrownTreesHaveBees(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := groveScene(t, d)
		at := p3(0, 1, 0)
		nest := block.Next(at, geom.South)
		grow := func() []any {
			s.put(at, "oak_sapling[stage=1]")
			s.put(nest, "air")
			s.l.growSapling(at, s.l.get(at), nil)
			return beesIn(s.l.entity(nest))
		}
		count, longest := map[int]int{}, int32(0)
		for range 200 {
			bees := grow()
			count[len(bees)]++
			for _, x := range bees {
				inside := x.(*nbt.Compound)
				bee, _ := inside.Compound("entity_data")
				id, _ := bee.String("id")
				stays, _ := inside.Int32("min_ticks_in_hive")
				since, ok := inside.Int32("ticks_in_hive")
				if id != "minecraft:bee" || stays != 600 || !ok || since < 0 || since >= 600 {
					t.Fatalf("a bee %v", inside)
				}
				longest = max(longest, since)
			}
		}
		if count[2] < 60 || count[3] < 60 || count[2]+count[3] != 200 || longest < 500 {
			t.Errorf("bees in 200 nests: %v, the longest for %d ticks", count, longest)
		}
		s.run(620)
		if known := d.ID("minecraft:entity_type", "minecraft:bee") != registry.None; known && (len(s.crowd.flown) < 2 || len(beesIn(s.l.entity(nest))) != 0) {
			t.Errorf("%d bees flew out", len(s.crowd.flown))
		}

		s.b.env.Listener = robber{change: func(list []Change) []Change { return list[:1] }}
		if grow(); s.name(nest) != "air" {
			t.Errorf("a nest that a plugin took out: %s", s.name(nest))
		}
		other := block.Next(at, geom.East)
		s.b.env.Listener = robber{change: func(list []Change) []Change { return append(list, Change{other, list[1].State}) }}
		if bees := grow(); len(bees) < 2 || s.name(other) != "bee_nest" || len(beesIn(s.l.entity(other))) != 0 {
			t.Errorf("%d bees in the nest, %d in the one that a plugin added", len(bees), len(beesIn(s.l.entity(other))))
		}
	})
}
