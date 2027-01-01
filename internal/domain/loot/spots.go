package loot

import (
	"math"
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// newTests are the first protocols of the block predicates that came later than the others.
var newTests = map[string]int32{
	"minecraft:matching_biomes": 776, "minecraft:height_range": 777, "minecraft:volume_match": 777, "minecraft:below_heightmap": 779,
}

// fluidStates is the first protocol in which a predicate may ask for more than the kind of a fluid.
const fluidStates = 779

// Fertile is a World that knows which blocks can be where, whatever is there now.
type Fertile interface {
	Stands(at geom.BlockPos, s registry.State) bool
}

// Bounded is a World that knows its heights.
type Bounded interface {
	Inside(y int32) bool            // where blocks can be
	Ends() (bottom, top, sea int32) // what the generator fills, up to the first layer above it, and how high its water stands
	// Surface returns the first free layer over the blocks that count for a kind of height map.
	Surface(kind string, x, z int32) (y int32, ok bool)
}

var heightMaps = [...]string{"WORLD_SURFACE", "MOTION_BLOCKING", "MOTION_BLOCKING_NO_LEAVES", "OCEAN_FLOOR"}

func (p *parser) heightTest(n datafile.Node, kind string) func(w Bounded, at geom.BlockPos) bool {
	switch kind {
	case "minecraft:inside_world_bounds":
		return func(w Bounded, at geom.BlockPos) bool { return w.Inside(at.Y) }
	case "minecraft:below_heightmap":
		name := n.Field("heightmap").Text()
		if !slices.Contains(heightMaps[:], name) {
			n.Failf("unknown height map %q", name)
		}
		return func(w Bounded, at geom.BlockPos) bool { y, ok := w.Surface(name, at.X, at.Z); return ok && at.Y < y }
	}
	low, high := readAnchor(n.Field("min_inclusive")), readAnchor(n.Field("max_inclusive"))
	return func(w Bounded, at geom.BlockPos) bool { return at.Y >= low(w) && at.Y <= high(w) }
}

// readAnchor reads a height that may hang on those of the world.
func readAnchor(n datafile.Node) func(Bounded) int32 {
	for i, name := range [...]string{"absolute", "above_bottom", "below_top", "relative_to_sea_level"} {
		if v := n.Field(name); v.Present() {
			y := v.Int()
			return func(w Bounded) int32 {
				bottom, top, sea := w.Ends()
				return [...]int32{y, bottom + y, top - 1 - y, sea + y}[i]
			}
		}
	}
	n.Failf("want a height")
	return func(Bounded) int32 { return 0 }
}

const volumeReach = 16 // blocks from the middle

func (p *parser) volumeTest(n datafile.Node) groundTest {
	low, high, inner := readSpot(n.Field("min")), readSpot(n.Field("max")), p.groundTest(n.Field("match"))
	for _, v := range [...]int32{low.X, low.Y, low.Z, high.X, high.Y, high.Z} {
		if v < -volumeReach || v > volumeReach {
			n.Failf("more than %d blocks away", volumeReach)
			break
		}
	}
	return func(w World, at geom.BlockPos) bool {
		for x := low.X; x <= high.X; x++ {
			for y := low.Y; y <= high.Y; y++ {
				for z := low.Z; z <= high.Z; z++ {
					if !inner(w, geom.BlockPos{X: at.X + x, Y: at.Y + y, Z: at.Z + z}) {
						return false
					}
				}
			}
		}
		return true
	}
}

// fluidState reads what a fluid has to be like. Nothing fits to a name that fluids do not have.
func (p *parser) fluidState(n datafile.Node) func(*registry.FluidState) bool {
	any := func(*registry.FluidState) bool { return true }
	if !n.Present() || p.items.Data.Version.Protocol < fluidStates {
		return any
	}
	test := any
	names, values := n.Fields()
	for i, name := range names {
		before, v := test, values[i]
		switch name {
		case "level":
			least, most := v, v
			if v.IsObject() {
				least, most = v.Field("min"), v.Field("max")
			}
			low, high := levelOf(least, math.MinInt, math.MaxInt), levelOf(most, math.MaxInt, math.MinInt)
			test = func(f *registry.FluidState) bool {
				level := int(f.Amount)
				return before(f) && level >= low && level <= high
			}
		case "source":
			want := v.Text() == "true"
			test = func(f *registry.FluidState) bool { return before(f) && f.Source == want }
		default:
			test = func(*registry.FluidState) bool { return false }
		}
	}
	return test
}

// levelOf reads a level, which is another number when it is missing, and one that nothing fits to when it is none.
func levelOf(n datafile.Node, missing, broken int) int {
	if !n.Present() {
		return missing
	}
	if level, err := strconv.Atoi(n.Text()); err == nil {
		return level
	}
	return broken
}
