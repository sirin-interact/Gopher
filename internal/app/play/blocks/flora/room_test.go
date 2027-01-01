package flora

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	never = iota
	sometimes
	always
)

// try is a plant with one more block near its foot, and how often it grows then.
type try struct {
	feature, soil, what string
	x, y                int32
	want                int
}

// hold grows each plant 60 times.
func (x *nursery) hold(tries []try) {
	x.t.Helper()
	for _, c := range tries {
		if !x.Knows(key.MC(c.feature)) || !x.known(c.what) {
			continue // not in this version
		}
		l := level(x.state(c.soil), 0)
		l.Blocks = garden{ground{soil: x.state(c.soil)}, map[geom.BlockPos]registry.State{{X: c.x, Y: 64 + c.y}: x.state(c.what)}}
		if got := x.often(func() bool { _, ok := x.Grow(l, key.MC(c.feature), geom.BlockPos{Y: 64}, x.r); return ok }); got != c.want {
			x.t.Errorf("%s on %s with %s at %d %d: %d, not %d (never, sometimes, always)", c.feature, c.soil, c.what, c.x, c.y, got, c.want)
		}
	}
}

func (x *nursery) often(grows func() bool) int {
	n := 0
	for range 60 {
		if grows() {
			n++
		}
	}
	switch n {
	case 0:
		return never
	case 60:
		return always
	}
	return sometimes
}

// TestRoomAsMeasured puts one block near trees, as it was done on the official server.
func TestRoomAsMeasured(t *testing.T) {
	const grass = "grass_block"
	tries := []try{
		{"oak", grass, "stone", 0, 2, never}, {"oak", grass, "stone", 1, 0, always}, {"oak", grass, "stone", 1, 1, never}, {"oak", grass, "stone", 1, 5, never}, {"oak", grass, "stone", 1, 6, sometimes},
		{"oak", grass, "stone", 2, 3, always}, {"oak", grass, "oak_log", 0, 2, always}, {"oak", grass, "oak_log", 1, 2, always}, {"oak", "stone", "stone", 9, 0, always},
		{"fancy_oak", grass, "stone", 0, 4, never}, {"fancy_oak", grass, "stone", 0, 5, sometimes}, {"fancy_oak", grass, "stone", 0, 6, always}, {"fancy_oak", grass, "stone", 1, 3, always},
		{"dark_oak", grass, "stone", 1, 0, always}, {"dark_oak", grass, "stone", -1, 1, never}, {"dark_oak", grass, "stone", 2, 4, always}, {"dark_oak", grass, "stone", 2, 5, sometimes},
		{"dark_oak", grass, "stone", -2, 7, sometimes}, {"dark_oak", grass, "stone", 3, 7, always},
	}
	more := []try{
		{"oak", grass, "oak_wood", 0, 1, always}, {"oak", grass, "stripped_birch_log", 0, 3, always}, {"oak", grass, "oak_leaves", 0, 2, always}, {"oak", grass, "water", 0, 2, always},
		{"oak", grass, "vine", 0, 2, always}, {"oak", grass, "birch_sapling", 1, 1, never}, {"oak", grass, "snow", 0, 2, never}, {"oak", grass, "torch", 1, 2, never}, {"oak", grass, "mangrove_roots", 0, 2, never},
		{"swamp_oak", grass, "vine", 1, 2, never}, {"azalea_tree", grass, "vine", 0, 2, never}, {"azalea_tree", "clay", "clay", 9, 0, always}, {"mangrove", "clay", "clay", 9, 0, always},
		{"spruce", grass, "stone", 2, 1, always}, {"spruce", grass, "stone", 2, 2, never}, {"spruce", grass, "stone", 3, 4, always}, {"acacia", grass, "stone", 2, 1, never},
		{"cherry", grass, "stone", 2, 8, never}, {"cherry", grass, "stone", 3, 8, always}, {"jungle_bush", grass, "stone", 1, 1, always}, {"jungle_bush", grass, "stone", 0, 2, never},
		{"mega_spruce", grass, "stone", 1, 0, never}, {"mega_spruce", grass, "stone", 2, 0, always}, {"mega_spruce", grass, "stone", -2, 1, never}, {"mega_jungle_tree", grass, "stone", 3, 9, always},
		{"mangrove", grass, "stone", 0, 0, never}, {"mangrove", grass, "oak_log", 0, 0, never}, {"mangrove", grass, "mud", 0, 3, always}, {"mangrove", grass, "stone", 2, 3, sometimes},
		{"red_poplar", grass, "stone", 2, 1, never}, {"red_poplar", grass, "stone", 3, 5, always},
	}
	eachFlora(t, func(t *testing.T, x *nursery) {
		if x.hold(tries); x.known("cherry_log") {
			x.hold(more)
		}
	})
}

// TestTreesBelowTheTop grows trees right below the top of the world, which is at 256 here.
func TestTreesBelowTheTop(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		for feature, limits := range map[string][2]int32{"oak": {249, 251}, "birch": {248, 250}, "cherry": {247, 248}} { // it always grows up to the first one and never above the last one
			if !x.Knows(key.MC(feature)) {
				continue
			}
			for foot, want := range map[int32]int{limits[0]: always, limits[1]: sometimes, limits[1] + 1: never} {
				l := level(x.state("grass_block"), 0)
				l.Blocks = garden{ground{}, map[geom.BlockPos]registry.State{{Y: foot - 1}: x.state("grass_block")}}
				if got := x.often(func() bool { _, ok := x.Grow(l, key.MC(feature), geom.BlockPos{Y: foot}, x.r); return ok }); got != want {
					t.Errorf("%s at %d: %d, not %d (never, sometimes, always)", feature, foot, got, want)
				}
			}
		}
	})
}

// TestTreesAtTheBottom grows trees on the lowest blocks of the world, where nothing is below them.
func TestTreesAtTheBottom(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		for _, feature := range []string{"oak", "dark_oak"} {
			l := level(x.state("grass_block"), 0)
			l.Blocks = ground{}
			changes, ok := x.Grow(l, key.MC(feature), geom.BlockPos{}, x.r)
			if !ok {
				t.Errorf("no %s", feature)
			}
			for _, c := range changes {
				if c.Pos.Y < 0 {
					t.Errorf("%s changes %v", feature, c.Pos)
				}
			}
		}
	})
}

// TestLogsStayInTrees looks at a log and at leaves in the way of a trunk.
func TestLogsStayInTrees(t *testing.T) {
	eachFlora(t, func(t *testing.T, x *nursery) {
		at := geom.BlockPos{Y: 66}
		if s, changed := x.grow("oak", "grass_block", map[geom.BlockPos]registry.State{at: x.table.With(x.state("oak_log"), block.Axis, block.AxisX)}).all[at]; changed {
			t.Errorf("a log became %d", s)
		}
		if tree := x.grow("oak", "grass_block", map[geom.BlockPos]registry.State{at: x.state("oak_leaves")}); x.table.Block(tree.all[at]) != x.table.Block(x.state("oak_log")) {
			t.Error("leaves stay in the trunk")
		}
	})
}
