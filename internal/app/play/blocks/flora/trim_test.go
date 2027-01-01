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

// TestTrimmingsAsMeasured counts vines, podzol and roots against the means of 2000 to 4000 trees of each kind on the official server.
func TestTrimmingsAsMeasured(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("cherry_log") {
			return
		}
		for _, c := range []struct {
			feature, what string
			mean, off     float64 // of single trees
		}{
			{"swamp_oak", "vine", 66.6, 14.3}, {"jungle_tree", "vine", 58.5, 17.2},
			{"mega_spruce", "podzol", 118.1, 10.1}, {"mega_pine", "podzol", 118, 9.9}, {"mangrove", "mangrove_roots", 19.7, 5.3}, {"tall_mangrove", "mangrove_roots", 34.7, 7.7},
			{"mangrove", "moss_carpet", 5.2, 2.2},
		} {
			const trees = 400
			x.r = rand.New(rand.NewPCG(7, 8))
			n := 0.0
			for range trees {
				for _, s := range x.grow(c.feature, "grass_block", nil).all {
					if x.table.Block(s) == x.table.Block(x.state(c.what)) {
						n++
					}
				}
			}
			if n /= trees; math.Abs(n-c.mean) > 4.5*c.off/math.Sqrt(trees)+0.06 {
				t.Errorf("%s has %.2f %s, not %.2f", c.feature, n, c.what, c.mean)
			}
		}
	})
}

// TestRootsOfMangroves looks for roots that leave the plane of their side, and for trees that grow although their roots are too long.
func TestRootsOfMangroves(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.Knows(key.MC("mangrove")) {
			return
		}
		roots, far := x.table.Block(x.state("mangrove_roots")), int32(0)
		for range 300 {
			for p, s := range x.grow("mangrove", "grass_block", nil).all {
				if x.table.Block(s) != roots {
					continue
				}
				if far = max(far, p.X, -p.X, p.Z, -p.Z); p.X != 0 && p.Z != 0 {
					t.Fatalf("a root at %v", p)
				}
			}
		}
		if far < 3 || far > 8 {
			t.Errorf("roots reach %d blocks far", far)
		}
		l := level(x.state("mud"), 0)
		l.Blocks = garden{ground{}, map[geom.BlockPos]registry.State{}} // nothing below
		if _, ok := x.Grow(l, key.MC("mangrove"), geom.BlockPos{Y: 128}, x.r); ok {
			t.Error("roots reach through the air for ever")
		}
	})
}

// TestPodzolByHeight digs holes beside large spruces and puts blocks there.
func TestPodzolByHeight(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("cherry_log") {
			return
		}
		air, dirt := block.Air, x.state("dirt")
		column := func(y int32, states ...registry.State) map[geom.BlockPos]registry.State { // from y down
			more := map[geom.BlockPos]registry.State{}
			for i, s := range states {
				more[geom.BlockPos{X: -3, Y: 64 + y - int32(i)}] = s
			}
			return more
		}
		for _, c := range []struct {
			name string
			more map[geom.BlockPos]registry.State
			at   int32 // where podzol is then, or 9 for nowhere
		}{
			{"flat", nil, -1}, {"dirt above", column(1, dirt), 1}, {"dirt higher up", column(2, dirt), -1}, {"stone above", column(0, x.state("stone")), -1}, {"stone", column(-1, x.state("stone"), dirt), -2},
			{"hole", column(-1, air, air, air, dirt), -4}, {"deep hole", column(-1, air, air, air, air, dirt), 9}, {"stone in a hole", column(-1, air, x.state("stone"), dirt), 9},
		} {
			tree := x.grow("mega_spruce", "grass_block", c.more)
			for y := int32(-6); y <= 3; y++ {
				s, changed := tree.all[geom.BlockPos{X: -3, Y: 64 + y}]
				if podzol := changed && x.table.Block(s) == x.table.Block(x.state("podzol")); podzol != (y == c.at) {
					t.Errorf("%s: podzol at %d: %v", c.name, y, podzol)
				}
			}
		}
		if s := x.grow("oak", "grass_block", map[geom.BlockPos]registry.State{{X: 1, Y: 66}: x.state("water"), {X: 1, Y: 67}: x.state("water")}).all; s[geom.BlockPos{X: 1, Y: 67}] != 0 && !x.table.Is(s[geom.BlockPos{X: 1, Y: 67}], block.Waterlogged) {
			t.Error("leaves push water away")
		}
	})
}

// TestPodzolBelowSnow grows a large spruce in snow that leaves room for the trunk.
func TestPodzolBelowSnow(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.known("cherry_log") {
			return
		}
		for _, soil := range []string{"grass_block", "dirt"} {
			snow := map[geom.BlockPos]registry.State{}
			for a := int32(-8); a <= 9; a++ {
				for b := int32(-8); b <= 9; b++ {
					if min(a, b) < -2 || max(a, b) > 3 {
						snow[geom.BlockPos{X: a, Y: 64, Z: b}] = x.state("snow")
					}
				}
			}
			bare, covered := 0, 0
			for p, s := range x.grow("mega_spruce", soil, snow).all {
				if x.table.Block(s) != x.table.Block(x.state("podzol")) {
					continue
				}
				_, below := snow[block.Next(p, geom.Up)]
				if x.table.Is(s, block.Snowy) != below {
					t.Fatalf("podzol at %v in %s is not as snowy as it should be", p, soil)
				}
				if below {
					covered++
				} else {
					bare++
				}
			}
			if bare != 36 || covered < 41 {
				t.Errorf("%s: %d blocks of podzol without snow, %d below it", soil, bare, covered)
			}
		}
	})
}

// TestStoneBesideMangroves puts a stone where the roots of one side begin, and then one below the trunk.
func TestStoneBesideMangroves(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		if !x.Knows(key.MC("mangrove")) {
			return
		}
		x.plant("minecraft:mangrove").stilts.lift = func(*rand.Rand) int32 { return 3 } // higher trunks fail more often
		roots, beside := x.table.Block(x.state("mangrove_roots")), 0
		grow := func(stone geom.BlockPos) (map[geom.BlockPos]registry.State, bool) {
			l := level(x.state("dirt"), 0)
			l.Blocks = garden{ground{soil: x.state("dirt")}, map[geom.BlockPos]registry.State{stone: x.state("stone")}}
			changes, ok := x.Grow(l, key.MC("mangrove"), geom.BlockPos{Y: 64}, x.r)
			all := map[geom.BlockPos]registry.State{}
			for _, c := range changes {
				all[c.Pos] = c.State
			}
			return all, ok
		}
		for range 60 {
			all, ok := grow(geom.BlockPos{X: 1, Y: 66})
			if _, taken := all[geom.BlockPos{X: 1, Y: 66}]; !ok || taken {
				t.Fatalf("with a stone beside the trunk a mangrove grows: %v, and takes its place: %v", ok, taken)
			}
			for p, s := range all {
				if p.X > 0 && x.table.Block(s) == roots {
					beside++
				}
			}
			if _, ok := grow(geom.BlockPos{Y: 65}); ok {
				t.Fatal("a mangrove grows above a stone")
			}
		}
		if beside < 60 {
			t.Errorf("%d roots behind the stones of 60 trees", beside)
		}
	})
}
