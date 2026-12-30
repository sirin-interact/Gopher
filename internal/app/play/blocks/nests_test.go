package blocks

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// nesting grows a log with a nest on it, and takes down which tree it was.
type nesting struct {
	bush
	asked *[]key.Key
	nest  state
}

func (n nesting) Grow(_ *tick.Level, feature key.Key, at geom.BlockPos, _ *rand.Rand) ([]Change, bool) {
	*n.asked = append(*n.asked, feature)
	return []Change{{Pos: block.Next(at, geom.Up), State: n.nest}}, true
}

func TestTreesNearFlowersHaveNests(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		table, err := block.New(d)
		if err != nil {
			t.Fatal(err)
		}
		nest, ok := table.Find("minecraft:bee_nest")
		if !ok {
			t.Skip("no nests")
		}
		var asked []key.Key
		s, at := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Flora = nesting{asked: &asked, nest: nest} }).floor(), p3(0, 1, 0)
		for _, c := range []struct {
			sapling, flower string
			where           pos
			nests           bool
		}{
			{"oak_sapling", "poppy", p3(2, 1, 2), true}, {"oak_sapling", "poppy", p3(3, 1, 0), false}, {"oak_sapling", "poppy", p3(-1, 2, 0), true}, {"oak_sapling", "poppy", p3(-1, 3, 0), false},
			{"oak_sapling", "poppy", p3(1, 0, 1), true}, {"oak_sapling", "closed_eyeblossom", p3(0, 1, 2), true}, {"oak_sapling", "short_grass", p3(0, 1, 2), false},
			{"birch_sapling", "poppy", p3(0, 1, -2), true}, {"cherry_sapling", "poppy", p3(0, 1, -2), true}, {"jungle_sapling", "poppy", p3(0, 1, -2), false},
		} {
			was := s.l.get(c.where)
			s.l.set(at, s.state(c.sapling+"[stage=1]"), rigid)
			s.l.set(c.where, s.state(c.flower), rigid)
			asked = nil
			s.l.growAnyTree(at, s.l.get(at), nil)
			if len(asked) != 1 || strings.HasSuffix(string(asked[0]), "_bees_005") != c.nests {
				t.Errorf("%s with %s at %v becomes %v", c.sapling, c.flower, c.where, asked)
			}
			bees, _ := s.l.entity(block.Next(at, geom.Up)).Extra.List("bees")
			if bees == nil || len(bees.Items) < 2 || len(bees.Items) > 3 {
				t.Fatalf("the bees of the nest are %v", bees)
			}
			for _, x := range bees.Items {
				inside := x.(*nbt.Compound)
				bee, _ := inside.Compound("entity_data")
				kind, _ := bee.String("id")
				stays, _ := inside.Int32("min_ticks_in_hive")
				if since, _ := inside.Int32("ticks_in_hive"); kind != "minecraft:bee" || stays != 600 || since < 0 || since >= stays {
					t.Errorf("%v is in the nest", inside)
				}
			}
			s.l.set(c.where, was, rigid)
			s.put(block.Next(at, geom.Up), "air")
		}
	})
}
