package flora

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// spread is a mean and how far single plants are from it.
type spread struct{ mean, off float64 }

// TestPlantsAreShapedAsMeasured holds what grows against 2000 to 4000 plants of each kind on the official server: logs, leaves, how far the
// leaves reach and the height of the topmost one.
func TestPlantsAreShapedAsMeasured(t *testing.T) {
	shapes := map[string][4]spread{
		"oak":              {{5, 0.8}, {55, 1.7}, {2, 0}, {4.99, 0.8}},
		"birch":            {{6, 0.8}, {55, 1.7}, {2, 0}, {6.02, 0.8}},
		"spruce":           {{6.5, 1}, {66.2, 27.6}, {2.25, 0.44}, {7.51, 1.3}},
		"pine":             {{8, 1.4}, {45.2, 29.7}, {2.08, 0.69}, {9.01, 1.4}},
		"jungle_tree":      {{8, 2.6}, {55, 1.7}, {2, 0}, {8.01, 2.6}},
		"acacia":           {{8.4, 1.6}, {74.8, 11.9}, {4.75, 0.73}, {7.02, 1.1}},
		"azalea_tree":      {{7.5, 1}, {89.6, 17.6}, {4.99, 0.71}, {6.02, 0.8}},
		"mega_spruce":      {{80.8, 17.6}, {314.9, 40.9}, {4.85, 0.36}, {21.07, 4.7}},
		"mega_pine":        {{81.3, 17.7}, {108.7, 38.6}, {4.1, 0.3}, {21.07, 4.4}},
		"mega_jungle_tree": {{86.5, 25.8}, {272.1, 35.1}, {7.01, 0.8}, {20.5, 5.8}},
		"swamp_oak":        {{6.5, 1.1}, {135, 1.7}, {3, 0}, {6.51, 1.1}},
		"jungle_bush":      {{1, 0}, {29.5, 1.5}, {2, 0}, {1.51, 0.5}},
	}
	eachFlora(t, func(t *testing.T, x *nursery) {
		for feature, want := range shapes {
			if !x.known("cherry_log") && feature != "oak" || !x.Knows(key.MC(feature)) {
				continue // the version made for tests knows only some
			}
			const trees = 400
			x.r = rand.New(rand.NewPCG(7, 8))
			p, n, sums := x.plant(key.MC(feature)), 0.0, [4]float64{}
			for n < trees {
				changes, ok := x.Grow(level(x.state("grass_block"), 0), key.MC(feature), geom.BlockPos{Y: 64}, x.r)
				if !ok {
					continue
				}
				n++
				reach, top := int32(0), int32(0)
				for _, c := range changes {
					at := block.Add(c.Pos, 0, -64, 0)
					switch kind := x.table.Block(c.State); {
					case kind == x.table.Block(p.log[0]):
						sums[0]++
					case slices.ContainsFunc(p.leaf, func(s registry.State) bool { return x.table.Block(s) == kind }):
						sums[1]++
						reach, top = max(reach, at.X, -at.X, at.Z, -at.Z), max(top, at.Y)
					}
				}
				sums[2] += float64(reach)
				sums[3] += float64(top)
			}
			for i, what := range []string{"logs", "leaves", "blocks to the farthest leaf", "blocks to the highest leaf"} {
				if got := sums[i] / n; math.Abs(got-want[i].mean) > 4.5*want[i].off/math.Sqrt(trees)+0.06 {
					t.Errorf("%s has %.2f %s, not %.2f", feature, got, what, want[i].mean)
				}
			}
		}
	})
}

// TestEndlessTrees grows a tree of a data pack with the largest numbers that there are.
func TestEndlessTrees(t *testing.T) {
	f, grown := testFlora(t), 0
	soil, _ := f.table.Find("minecraft:grass_block")
	r := rand.New(rand.NewPCG(1, 2))
	for range 20 {
		if _, ok := f.Grow(level(soil, 0), "minecraft:endless", geom.BlockPos{Y: 64}, r); ok {
			grown++
		}
	}
	if grown == 0 {
		t.Error("no tree")
	}
}
