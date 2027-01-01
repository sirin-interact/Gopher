package feature

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["tree"] = (*Book).tree }

// tree grows a trunk with leaves at its ends. Everything about numbers and shapes was read from trees of the game that stood alone on a flat
// meadow, 400 of each kind.
type tree struct {
	old        bool // the version is one before 26.4, which counts the steps of leaves otherwise
	angles     angle.Way
	trunk      trunkShape
	leaves     leafShape
	wood, leaf provider
	soil       provider
	size       treeSize
	vinesStop  bool // vines are in the way
	logs, free *Set // what a trunk goes through, and what gives way to it
	passes     *Set // what the trunk takes the place of
	vine, wet  *Set
	lying      [3][]State // wood by the axis along which it lies and by state, or 0 for what has no axis
	watered    [2][]State // leaves by state, dry and in water, or 0 for the same
	dressing   []decorator
	under      *mangroveRoots // or nil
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
	least                int32 // the lowest that a tree may become when something is above it, or -1 when it does not grow then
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
	table        hashTable
	ordered      [][3]int32
	trunk        [][3]int32 // the logs without the ground below them
	sides        [][3]int32 // where a nest could hang
	crown, wide  int32      // height and radius of the leaves
	old          bool       // as before 26.4
	roots, arm   [][3]int32
	patch        [][3]int32
	mossy        [][3]int32  // the logs in the order in which moss gets to them
	dressed      [][3]int32  // what came besides wood and leaves
	own          []uint64    // a bit for each place in the box around the tree, for those that are part of it
	seen         []uint64    // the same for the leaves that were counted
	corner, size [3]int32    // of that box
	lists        [7]placeSet // of recount, by steps
}

func (g *grown) clear() {
	g.ends, g.logs, g.leaves, g.trunk, g.dressed = g.ends[:0], g.logs[:0], g.leaves[:0], g.trunk[:0], g.dressed[:0]
}

func (b *Book) tree(o *object) (Feature, error) {
	t := &tree{old: b.old, angles: b.angles, wood: b.providerOf(o, "trunk_provider"), leaf: b.providerOf(o, "foliage_provider"), vinesStop: !o.flag("ignore_vines", false)}
	if o.has("below_trunk_provider") {
		t.soil = b.providerOf(o, "below_trunk_provider")
	}
	t.trunk, t.leaves = b.trunk(open(o.raw("trunk_placer"), "type"), o), b.foliage(open(o.raw("foliage_placer"), "type"), o)
	s := open(o.raw("minimum_size"), "type")
	t.size = treeSize{limit: s.integer("limit", 1), lower: s.integer("lower_size", 0), upper: s.integer("upper_size", 1), least: -1}
	if s.has("min_clipped_height") {
		t.size.least = s.integer("min_clipped_height")
	}
	if s.kind == "three_layers_feature_size" {
		t.size.middle, t.size.upperLimit = s.integer("middle_size", 1), s.integer("upper_limit", 1)
	} else if s.kind != "two_layers_feature_size" {
		o.fail(s.unknown("size"))
	}
	o.fail(s.end())
	for _, raw := range o.list("decorators") {
		t.dressing = append(t.dressing, b.decorator(raw, o))
	}
	b.trunkRoom(t, o)
	if m, ok := t.trunk.(*mangroveTrunk); ok && o.err == nil {
		t.passes = b.merge(t.free, m.through, func(p, q uint64) uint64 { return p | q })
	}
	var err error
	t.vine, err = b.Named("vine")
	o.fail(err)
	t.wet = b.springs()
	if o.err == nil {
		t.watered = b.waterlogged()
		if o.has("root_placer") {
			p := open(o.raw("root_placer"), "type")
			t.under = b.roots(p, t)
			o.fail(p.err)
		}
	}
	return t, o.end()
}

// trunkRoom learns what gives way to the trunk of a tree, and how its wood lies.
func (b *Book) trunkRoom(t *tree, o *object) {
	var err error
	t.logs = b.Tag("minecraft:logs")
	if t.free, err = b.Named("air", "cave_air", "void_air"); err != nil {
		o.fail(err)
		return
	}
	t.free = b.merge(t.free, b.Tag("minecraft:replaceable_by_trees"), func(p, q uint64) uint64 { return p | q })
	t.passes = t.free
	for i, axis := range [3]string{"x", "y", "z"} {
		t.lying[i] = b.along(axis)
	}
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

// along says for each state what it is when it lies along an axis.
func (b *Book) along(axis string) []State {
	l := make([]State, len(b.Data.States))
	for s := range l {
		if b.Value(State(s), "axis") != "" {
			l[s] = b.With(State(s), "axis", axis)
		}
	}
	return l
}

func (t *tree) local() {}

func (t *tree) Place(a *Area, r random.Source, x, y, z int32) bool {
	tall := t.trunk.height(r)
	crown := t.leaves.height(r, tall)
	radius := t.leaves.radius(r, tall-crown)
	place := y
	if t.under != nil {
		y += t.under.above.draw(r)
	}
	if place < a.Bottom+1 || y+tall+1 > a.Top {
		a.Beyond = true
		return false
	}
	if room := t.room(a, tall, x, y, z); room < tall {
		if t.size.least < 0 || room < t.size.least {
			return false
		}
		tall = room
	}
	g := &a.grown
	g.clear()
	g.crown, g.wide = crown, radius
	if t.under != nil && !t.under.grow(t, a, r, x, place, z, y) {
		return false
	}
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
	g.old = t.old
	g.mark()
	if t.old {
		a.recount()
	} else {
		a.countLeaves()
	}
	a.settle()
	return true
}

// room says how high the tree can get. What the trunk grows through is no obstacle either: mangroves stand where others hang. At each height a square around the trunk, as wide as its size says, has to be free, and something in the
// way takes the block below it too.
func (t *tree) room(a *Area, tall, x, y, z int32) int32 {
	for h := int32(0); h <= tall+1; h++ {
		s := t.size.at(tall, h)
		for dx := -s; dx <= s; dx++ {
			for dz := -s; dz <= s; dz++ {
				b := a.Get(x+dx, y+h, z+dz)
				if !t.passes.Has(b) && !t.logs.Has(b) || t.vinesStop && t.vine.Has(b) {
					return h - 2
				}
			}
		}
	}
	return tall
}

// log puts a piece of the trunk where something gives way.
func (t *tree) log(a *Area, r random.Source, x, y, z int32) bool {
	if !t.passes.Has(a.Get(x, y, z)) {
		return false
	}
	if s, ok := t.wood.at(a, r, x, y, z); ok {
		a.Set(x, y, z, s)
		a.grown.logs = append(a.grown.logs, [3]int32{x, y, z})
		a.grown.trunk = append(a.grown.trunk, [3]int32{x, y, z})
	}
	return true
}

// logAlong is log for a piece that lies along x, stands along y or lies along z.
func (t *tree) logAlong(a *Area, r random.Source, axis uint8, x, y, z int32) {
	if !t.passes.Has(a.Get(x, y, z)) {
		return
	}
	if s, ok := t.wood.at(a, r, x, y, z); ok {
		if w := t.lying[axis][s]; w != 0 {
			s = w
		}
		a.Set(x, y, z, s)
		a.grown.logs = append(a.grown.logs, [3]int32{x, y, z})
		a.grown.trunk = append(a.grown.trunk, [3]int32{x, y, z})
	}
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

// leave puts leaves where something gives way.
func (t *tree) leave(a *Area, r random.Source, x, y, z int32) bool {
	b := a.Get(x, y, z)
	if !t.free.Has(b) {
		return false
	}
	if s, ok := t.leaf.at(a, r, x, y, z); ok {
		wet := 0
		if t.wet.Has(b) { // water, or other leaves in it
			wet = 1
		}
		if w := t.watered[wet][s]; w != 0 {
			s = w
		}
		a.Set(x, y, z, s)
		a.grown.leaves = append(a.grown.leaves, [3]int32{x, y, z})
	}
	return true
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
	of   []uint8 // 0 for a block that has none
	to   [8][]State
	logs *Set // what the steps are counted from
}

func (f *Facts) learnLeaves() *leafSteps {
	l := &leafSteps{of: make([]uint8, len(f.Data.States)), logs: f.Tag("minecraft:logs")}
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

// countLeaves writes into the leaves how many steps the next log is away. Those further away than 6 stay as they are. The count also goes
// through leaves of other trees in the box that the tree fills, unless another log is nearer to them: the crowns that grow into each other
// in the sample overworld-tree of the oracle show both.
func (a *Area) countLeaves() {
	g := &a.grown
	g.seen = slices.Grow(g.seen[:0], len(g.own))[:len(g.own)]
	clear(g.seen)
	next := append(g.step[:0], g.logs...)
	for d := uint8(1); d < 7 && len(next) > 0; d++ {
		from := len(next)
		for _, p := range next[:from] {
			for _, q := range allSides {
				x, y, z := p[0]+q[0], p[1]+q[1], p[2]+q[2]
				if !g.boxed(x, y, z) {
					continue
				}
				i := g.at(x, y, z)
				if g.seen[i>>6]>>(i&63)&1 != 0 {
					continue
				}
				s := a.Get(x, y, z)
				if a.steps.of[s] < d { // no leaves, or some that are nearer to another log
					continue
				}
				g.seen[i>>6] |= 1 << (i & 63)
				if a.steps.of[s] > d {
					a.Set(x, y, z, a.steps.to[d][s])
				}
				next = append(next, [3]int32{x, y, z})
			}
		}
		next = next[:copy(next, next[from:])]
	}
	g.step = next
}
