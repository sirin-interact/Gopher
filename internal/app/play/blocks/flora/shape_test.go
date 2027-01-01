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
		"fancy_oak":        {{12.6, 8.1}, {182.5, 112}, {3.97, 1.61}, {9.5, 3.4}},
		"birch":            {{6, 0.8}, {55, 1.7}, {2, 0}, {6.02, 0.8}},
		"spruce":           {{6.5, 1}, {66.2, 27.6}, {2.25, 0.44}, {7.51, 1.3}},
		"pine":             {{8, 1.4}, {45.2, 29.7}, {2.08, 0.69}, {9.01, 1.4}},
		"jungle_tree":      {{8, 2.6}, {55, 1.7}, {2, 0}, {8.01, 2.6}},
		"acacia":           {{8.4, 1.6}, {74.8, 11.9}, {4.75, 0.73}, {7.02, 1.1}},
		"cherry":           {{16.3, 5}, {256.6, 89.4}, {6.86, 0.98}, {9.24, 0.7}},
		"azalea_tree":      {{7.5, 1}, {89.6, 17.6}, {4.99, 0.71}, {6.02, 0.8}},
		"mangrove":         {{7, 3.4}, {125.7, 69.2}, {3.63, 1.16}, {7.85, 1.9}},
		"tall_mangrove":    {{18.9, 8.1}, {330.2, 156.2}, {5.91, 1.31}, {16.11, 3.5}},
		"dark_oak":         {{41.7, 6.4}, {120.8, 6.6}, {4.42, 0.65}, {8.01, 1.1}},
		"mega_spruce":      {{80.8, 17.6}, {314.9, 40.9}, {4.85, 0.36}, {21.07, 4.7}},
		"mega_pine":        {{81.3, 17.7}, {108.7, 38.6}, {4.1, 0.3}, {21.07, 4.4}},
		"mega_jungle_tree": {{86.5, 25.8}, {272.1, 35.1}, {7.01, 0.8}, {20.5, 5.8}},
		"swamp_oak":        {{6.5, 1.1}, {135, 1.7}, {3, 0}, {6.51, 1.1}},
		"jungle_bush":      {{1, 0}, {29.5, 1.5}, {2, 0}, {1.51, 0.5}},
		"red_poplar":       {{14.8, 4.1}, {242.4, 104.6}, {4.84, 0.91}, {9.45, 1.5}},
	}
	eachFlora(t, func(t *testing.T, x *nursery) {
		for feature, want := range shapes {
			if !x.known("cherry_log") && feature != "oak" && feature != "fancy_oak" && feature != "dark_oak" || !x.Knows(key.MC(feature)) {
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

// TestCeilingCutsFancyOaks looks for leaves above a stone in the way.
func TestCeilingCutsFancyOaks(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		l := level(x.state("grass_block"), 0)
		l.Blocks = garden{ground{soil: x.state("grass_block")}, map[geom.BlockPos]registry.State{{Y: 72}: x.state("stone")}}
		for range 60 {
			changes, _ := x.Grow(l, "minecraft:fancy_oak", geom.BlockPos{Y: 64}, x.r)
			for _, c := range changes {
				if c.Pos.Y > 71 {
					t.Fatalf("%v grows above a stone", c.Pos)
				}
			}
		}
	})
}

// TestWallsStopBranches grows large oaks in a narrow shaft. Only the leaves around the trunk reach past its walls.
func TestWallsStopBranches(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		walls, widest := map[geom.BlockPos]registry.State{}, [2]int32{}
		for y := int32(64); y < 90; y++ {
			for i := range int32(3) {
				for _, p := range []geom.BlockPos{{X: i - 1, Y: y, Z: -1}, {X: i - 1, Y: y, Z: 1}, {X: -1, Y: y, Z: i - 1}, {X: 1, Y: y, Z: i - 1}} {
					walls[p] = x.state("stone")
				}
			}
		}
		for i, more := range []map[geom.BlockPos]registry.State{nil, walls} {
			for range 60 {
				for p := range x.grow("fancy_oak", "grass_block", more).all {
					widest[i] = max(widest[i], p.X, -p.X, p.Z, -p.Z)
				}
			}
		}
		if widest[0] < 5 || widest[1] != 2 {
			t.Errorf("large oaks are %d blocks wide in the open and %d between walls", widest[0], widest[1])
		}
	})
}

// TestCornersOfCherriesHangShort looks below the corners of a crown, where leaves hang only one block deep.
func TestCornersOfCherriesHangShort(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		p := x.plant("minecraft:cherry")
		if p == nil {
			return
		}
		edges := 0
		for range 300 {
			g := &growth{Flora: x.Flora, plant: p, level: level(x.state("grass_block"), 0), rand: x.r, planned: map[geom.BlockPos]registry.State{}}
			g.cherryCrown(end{at: geom.BlockPos{Y: 100}}, 4, 0)
			for at := range g.planned {
				a, b := max(at.X, -at.X), max(at.Z, -at.Z)
				if far := max(a, b); at.Y == 97 && far == 3 && min(a, b) == 2 || at.Y == 96 && a == b {
					t.Fatalf("leaves hang down to %v", at)
				} else if at.Y == 96 {
					edges++
				}
			}
		}
		if edges == 0 {
			t.Error("no leaves hang two blocks deep")
		}
	})
}

// TestCrownsWithoutRadius grows the trees of a data pack whose crowns are as narrow as the trunk.
func TestCrownsWithoutRadius(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		for _, feature := range []string{"oak", "fancy_oak", "azalea_tree", "cherry", "dark_oak", "acacia", "mega_pine"} {
			if p := x.plant(key.MC(feature)); p != nil && p.crown.more != nil {
				p.crown.more["radius"] = 0.0
				x.grow(feature, "grass_block", nil)
			}
		}
	})
}
