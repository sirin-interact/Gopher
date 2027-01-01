package feature

// Measured with src/measure/root.py, root2.py, root3.py and rootlevel.py of the oracle: 400 trees over caves, 400 below puddles, 400 below
// roofs, 900 on hills and 324 with water in the rock. old_stack.py and old_stacl.py have 1,442 below caves on top of each other, some with water on the floor: a place
// whose sides fit ends the search when it stands on air or a fluid. Going on from there is wrong in 29 of them, and stopping where a side does not fit in 50.
// Not measured: whether something hangs from a block that is neither whole nor air.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["root_system"] = (*Book).rootSystem }

// rootSystem looks up from the ceiling of a cave for a place where its tree can stand, and fills the rock between both with roots.
type rootSystem struct {
	tree                     *Placed
	may                      predicate
	space, water             int32 // blocks above the foot of the tree that are free, and how high water may stand there
	tall                     int32 // how far up it looks
	root, hanging            provider
	radius, tries            int32
	wide, span, hangingTries int32
	gives, wet               *Set
	level, deviation         int32
}

func (b *Book) rootSystem(o *object) (Feature, error) {
	s := &rootSystem{
		may:   b.predicateOf(o, "allowed_tree_position", nil),
		space: o.integer("required_vertical_space_for_tree"), water: o.integer("allowed_vertical_water_for_tree"), tall: o.integer("root_column_max_height"),
		root: b.providerOf(o, "root_state_provider"), hanging: b.providerOf(o, "hanging_root_state_provider"),
		radius: o.integer("root_radius"), tries: o.integer("root_placement_attempts"),
		wide: o.integer("hanging_root_radius"), span: o.integer("hanging_roots_vertical_span"), hangingTries: o.integer("hanging_root_placement_attempts"),
		gives: b.named(o, "root_replaceable"),
		level: o.integer("level_test_distance"), deviation: o.integer("max_level_deviation"),
	}
	s.wet = b.springs()
	var err error
	s.tree, err = b.Placed(o.raw("feature"))
	o.fail(err)
	return s, o.end()
}

func (s *rootSystem) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) {
		return false
	}
	for h := range s.tall {
		if !s.may.test(a, x, y+h, z) || !s.free(a, x, y+h, z) || !s.flat(a, x, y+h, z) {
			continue
		}
		if s.level > 0 && !a.stands(x, y+h, z) {
			return false // the search ends here, though there may be good places higher up
		}
		if s.tree.Place(a, r, x, y+h, z) {
			s.column(a, r, x, y, z, h)
			s.hang(a, r, x, y, z)
			return true
		}
	}
	return false
}

// free says whether there is room above the foot of a tree. Water may stand as high as the data says, counted from the foot.
func (s *rootSystem) free(a *Area, x, y, z int32) bool {
	for h := int32(1); h <= s.space; h++ {
		if b := a.Get(x, y+h, z); !a.IsAir(b) && (h >= s.water || !s.wet.Has(b)) {
			return false
		}
	}
	return true
}

// flat says whether the land is level enough, for trees that care: on all four sides it has to lie within some blocks of the foot.
func (s *rootSystem) flat(a *Area, x, y, z int32) bool {
	if s.level == 0 {
		return true
	}
	for _, d := range compass {
		px, pz := x+d[0]*s.level, z+d[1]*s.level
		if !a.IsAir(a.Get(px, y+s.deviation, pz)) || a.IsAir(a.Get(px, y-s.deviation, pz)) {
			return false
		}
	}
	return true
}

// stands says whether there is something else than air and fluids below a place.
func (a *Area) stands(x, y, z int32) bool {
	b := a.Get(x, y-1, z)
	return !a.IsAir(b) && a.Fluid(b).Amount == 0
}

// column fills the rock below the tree, layer by layer from below. The block that the tree stands on stays.
func (s *rootSystem) column(a *Area, r random.Source, x, y, z, height int32) {
	for h := range height - 1 {
		for range s.tries {
			px := x + r.IntN(s.radius) - r.IntN(s.radius)
			pz := z + r.IntN(s.radius) - r.IntN(s.radius)
			if !s.gives.Has(a.Get(px, y+h, pz)) {
				continue
			}
			if b, ok := s.root.at(a, r, px, y+h, pz); ok {
				a.Set(px, y+h, pz, b)
			}
		}
	}
}

// hang puts roots below the ceiling around the place that it began from.
func (s *rootSystem) hang(a *Area, r random.Source, x, y, z int32) {
	for range s.hangingTries {
		px := x + r.IntN(s.wide) - r.IntN(s.wide)
		py := y + r.IntN(s.span) - r.IntN(s.span)
		pz := z + r.IntN(s.wide) - r.IntN(s.wide)
		if !a.IsAir(a.Get(px, py, pz)) || !a.holds(px, py, pz, geom.Up, block.Full) {
			continue
		}
		if b, ok := s.hanging.at(a, r, px, py, pz); ok && a.survives(b, px, py, pz) {
			a.Set(px, py, pz, b)
		}
	}
}
