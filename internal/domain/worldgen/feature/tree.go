package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["tree"] = (*Book).tree }

// tree grows a trunk with leaves at its ends. Everything about numbers and shapes was read from trees of the game that stood alone on a flat
// meadow, 400 of each kind.
type tree struct {
	trunk      trunkShape
	leaves     leafShape
	wood, leaf provider
	soil       provider
	size       treeSize
	vinesStop  bool // vines are in the way
	logs, free *Set // what a trunk goes through, and what gives way to it
	vine, wet  *Set
	turned     []State
	watered    [2][]State // leaves by state, dry and in water, or 0 for the same
	dressing   []decorator
}

// trunkShape grows the trunk from the ground and says where leaves belong.
type trunkShape interface {
	height(r random.Source) int32
	grow(t *tree, a *Area, r random.Source, height, x, y, z int32)
}

// leafShape puts leaves around one end of a trunk.
type leafShape interface {
	height(r random.Source, tall int32) int32
	radius(r random.Source, bare int32) int32
	grow(t *tree, a *Area, r random.Source, tall int32, e treeEnd, height, radius int32)
}

// treeEnd is a place at which leaves begin. A wide one belongs to a trunk of four blocks.
type treeEnd struct {
	x, y, z int32
	more    int32 // radius
	wide    bool
}

type decorator interface {
	dress(t *tree, a *Area, r random.Source)
}

// treeSize says how far around the trunk has to be free at each height.
type treeSize struct {
	limit, upperLimit    int32
	lower, middle, upper int32
}

func (s *treeSize) at(tall, h int32) int32 {
	switch {
	case h < s.limit:
		return s.lower
	case s.upperLimit > 0 && h >= tall-s.upperLimit:
		return s.upper
	case s.upperLimit > 0:
		return s.middle
	}
	return s.upper
}

// grown is what a tree has put so far. It lies in the area and is used again.
type grown struct {
	ends         []treeEnd
	logs, leaves [][3]int32
	step         [][3]int32 // the edge of what was counted
	sorting      []sortedPlace
	ordered      [][3]int32
	trunk        [][3]int32 // the logs without the ground below them
}

func (b *Book) tree(o *object) (Feature, error) {
	t := &tree{wood: b.providerOf(o, "trunk_provider"), leaf: b.providerOf(o, "foliage_provider"), vinesStop: !o.flag("ignore_vines", false)}
	if o.has("below_trunk_provider") {
		t.soil = b.providerOf(o, "below_trunk_provider")
	}
	t.trunk, t.leaves = b.trunk(open(o.raw("trunk_placer"), "type"), o), b.foliage(open(o.raw("foliage_placer"), "type"), o)
	s := open(o.raw("minimum_size"), "type")
	t.size = treeSize{limit: s.integer("limit", 1), lower: s.integer("lower_size", 0), upper: s.integer("upper_size", 1)} // trees that may be cut off are not known yet
	if s.kind == "three_layers_feature_size" {
		t.size.middle, t.size.upperLimit = s.integer("middle_size", 1), s.integer("upper_limit", 1)
	} else if s.kind != "two_layers_feature_size" {
		o.fail(s.unknown("size"))
	}
	o.fail(s.end())
	for _, raw := range o.list("decorators") {
		t.dressing = append(t.dressing, b.decorator(raw, o))
	}
	var err error
	t.logs = b.Tag("minecraft:logs")
	if t.free, err = b.Named("air", "cave_air", "void_air"); err == nil {
		t.free = b.merge(t.free, b.Tag("minecraft:replaceable_by_trees"), func(p, q uint64) uint64 { return p | q })
	}
	o.fail(err)
	t.vine, err = b.Named("vine")
	o.fail(err)
	t.wet, err = b.Named("water")
	o.fail(err)
	if o.err == nil {
		t.watered = b.waterlogged()
	}
	return t, o.end()
}

// waterlogged says for each state what it is without water and with it.
func (b *Book) waterlogged() (l [2][]State) {
	for i, v := range [2]string{"false", "true"} {
		l[i] = make([]State, len(b.Data.States))
		for s := range l[i] {
			if b.Value(State(s), "waterlogged") != "" {
				l[i][s] = b.With(State(s), "waterlogged", v)
			}
		}
	}
	return l
}

func (t *tree) Place(a *Area, r random.Source, x, y, z int32) bool {
	tall := t.trunk.height(r)
	crown := t.leaves.height(r, tall)
	radius := t.leaves.radius(r, tall-crown)
	if y < a.Bottom+1 || y+tall+1 > a.Top {
		return false
	}
	if !t.fits(a, tall, x, y, z) {
		return false
	}
	g := &a.grown
	g.ends, g.logs, g.leaves = g.ends[:0], g.logs[:0], g.leaves[:0]
	g.trunk = g.trunk[:0]
	t.trunk.grow(t, a, r, tall, x, y, z)
	for _, e := range g.ends {
		t.leaves.grow(t, a, r, tall, e, crown, radius)
	}
	if len(g.logs) == 0 && len(g.leaves) == 0 {
		return false
	}
	for _, d := range t.dressing {
		d.dress(t, a, r)
	}
	a.countLeaves()
	return true
}

// fits reports whether there is room for the tree: a square around the trunk at each height, as wide as its size says.
func (t *tree) fits(a *Area, tall, x, y, z int32) bool {
	for h := int32(0); h <= tall+1; h++ {
		s := t.size.at(tall, h)
		for dx := -s; dx <= s; dx++ {
			for dz := -s; dz <= s; dz++ {
				b := a.Get(x+dx, y+h, z+dz)
				if !t.free.Has(b) && !t.logs.Has(b) || t.vinesStop && t.vine.Has(b) {
					return false
				}
			}
		}
	}
	return true
}

// log puts a piece of the trunk where something gives way.
func (t *tree) log(a *Area, r random.Source, x, y, z int32) bool {
	if !t.free.Has(a.Get(x, y, z)) {
		return false
	}
	if s, ok := t.wood.at(a, r, x, y, z); ok {
		a.Set(x, y, z, s)
		a.grown.logs = append(a.grown.logs, [3]int32{x, y, z})
		a.grown.trunk = append(a.grown.trunk, [3]int32{x, y, z})
	}
	return true
}

// dirt makes the ground below the trunk fit for it.
func (t *tree) dirt(a *Area, r random.Source, x, y, z int32) {
	if t.soil != nil {
		if s, ok := t.soil.at(a, r, x, y, z); ok {
			a.Set(x, y, z, s)
			a.grown.logs = append(a.grown.logs, [3]int32{x, y, z}) // what goes through the trunk later begins with it
		}
	}
}

func (t *tree) leave(a *Area, r random.Source, x, y, z int32) {
	b := a.Get(x, y, z)
	if !t.free.Has(b) {
		return
	}
	if s, ok := t.leaf.at(a, r, x, y, z); ok {
		wet := 0
		if t.wet.Has(b) && a.Fluid(b).Source {
			wet = 1
		}
		if w := t.watered[wet][s]; w != 0 {
			s = w
		}
		a.Set(x, y, z, s)
		a.grown.leaves = append(a.grown.leaves, [3]int32{x, y, z})
	}
}

// straightTrunk is one block thick and has leaves at its top.
type straightTrunk struct{ base, a, b int32 }

func (s *straightTrunk) height(r random.Source) int32 { return s.base + r.IntN(s.a+1) + r.IntN(s.b+1) }

func (s *straightTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	t.dirt(a, r, x, y-1, z)
	for h := range height {
		t.log(a, r, x, y+h, z)
	}
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + height, z: z})
}

// leafSteps is what the property distance of leaves is, by state, and the states with each other distance.
type leafSteps struct {
	of []uint8 // 0 for a block that has none
	to [8][]State
}

func (f *Facts) learnLeaves() *leafSteps {
	l := &leafSteps{of: make([]uint8, len(f.Data.States))}
	leaves := f.Tag("minecraft:leaves")
	for d := 1; d < len(l.to); d++ {
		l.to[d] = make([]State, len(f.Data.States))
	}
	for s := range l.of {
		if v := f.Value(State(s), "distance"); v != "" && leaves.Has(State(s)) {
			l.of[s] = v[0] - '0'
			for d := 1; d < len(l.to); d++ {
				l.to[d][s] = f.With(State(s), "distance", string(rune('0'+d)))
			}
		}
	}
	return l
}

// countLeaves writes into the leaves how many steps the next log is away. Those further away than 6 stay as they are.
func (a *Area) countLeaves() {
	g := &a.grown
	next := append(g.step[:0], g.logs...)
	for d := uint8(1); d < 7 && len(next) > 0; d++ {
		from := len(next)
		for _, p := range next[:from] {
			for _, q := range [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}} {
				x, y, z := p[0]+q[0], p[1]+q[1], p[2]+q[2]
				if s := a.Get(x, y, z); a.steps.of[s] > d {
					a.Set(x, y, z, a.steps.to[d][s])
					next = append(next, [3]int32{x, y, z})
				}
			}
		}
		next = next[:copy(next, next[from:])]
	}
	g.step = next
}
