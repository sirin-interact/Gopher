package feature

// Measured with src/measure/n_bas3.py to n_bas9.py of the oracle (the whole rule is in n_bas7.py): 3801 clusters of 1 to 30 groups on flat ground, in holes, and in
// lumps of three kinds of rock with lava, also just above the bottom of the world. All are the same block by block and take as many numbers; each of 17
// other readings of a single step of the rule misses some.
// not measured: a block that is drawn, and predicates that ask about other places than the one that is to be taken.

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["stepped_column_cluster"] = (*Book).columns }

// columns are groups of pillars like those of basalt: each group is highest around its middle and lower the farther it is from there. The
// middle itself stays open, as a cell looks for the ground only as many steps up or down as it is away from the middle.
type columns struct {
	block         State
	free, through heightSets // what a pillar takes the place of, and what it goes through
	shaky         *Set       // what nothing stands on
	air           *Set
	count, far    int32
	wide, tall    ints
}

func (b *Book) columns(o *object) (Feature, error) {
	c := &columns{block: b.stateOf(o, "block"), free: b.heightSetsOf(o, "can_replace"), through: b.heightSetsOf(o, "continue_through"),
		shaky: b.named(o, "cannot_place_on"), count: o.integer("column_count"), far: o.integer("cluster_reach"), wide: o.ints("column_reach"), tall: o.ints("height")}
	c.air = b.airs()
	return c, o.end()
}

// heightSets is a predicate that asks for the block at the place itself, and for some blocks for the height too: within is what it holds for
// between the heights, beyond for all others.
type heightSets struct {
	within, beyond *Set
	heights        *heightRange // or nil, and then the two are the same
}

// heightLimits is one in an area.
type heightLimits struct {
	within, beyond *Set
	low, high      int32
}

func (h *heightSets) in(a *Area) heightLimits {
	l := heightLimits{within: h.within, beyond: h.beyond}
	if h.heights != nil {
		l.low, l.high = h.heights.low.in(a), h.heights.high.in(a)
	}
	return l
}

func (l *heightLimits) has(s State, y int32) bool {
	if y >= l.low && y <= l.high {
		return l.within.Has(s)
	}
	return l.beyond.Has(s)
}

// heightSetsOf takes a field with a predicate of this kind.
func (b *Book) heightSetsOf(o *object, name string) heightSets {
	p := b.predicateOf(o, name, nil)
	if o.err != nil {
		return heightSets{}
	}
	var h heightSets
	h.within = b.statesWhere(p, true, &h.heights)
	h.beyond = b.statesWhere(p, false, &h.heights)
	if h.within == nil || h.beyond == nil {
		o.fail(fmt.Errorf("%s: %s with this predicate: %w", o.kind, name, ErrUnsupported))
	}
	return h
}

// statesWhere returns the states that a predicate holds for inside of its heights or outside of them, or nil when it asks for anything else.
func (b *Book) statesWhere(p predicate, within bool, heights **heightRange) *Set {
	all := func(yes bool) *Set { return b.Where(func(*registry.StateInfo) bool { return yes }) }
	join := func(l []predicate, s *Set, how func(p, q uint64) uint64) *Set {
		for _, p := range l {
			one := b.statesWhere(p, within, heights)
			if one == nil {
				return nil
			}
			s = b.merge(s, one, how)
		}
		return s
	}
	switch p := p.(type) {
	case always:
		return all(bool(p))
	case *is:
		if p.dx|p.dy|p.dz == 0 {
			return p.in
		}
	case allOf:
		return join(p, all(true), func(p, q uint64) uint64 { return p & q })
	case anyOf:
		return join(p, all(false), func(p, q uint64) uint64 { return p | q })
	case *heightRange:
		if *heights == nil || *heights == p {
			*heights = p
			return all(within)
		}
	}
	return nil
}

func (c *columns) Place(a *Area, r random.Source, x, y, z int32) bool {
	free, through, ok := c.starts(a, x, y, z)
	return ok && c.groups(a, r, x, y, z, c.tall.draw(r), c.far, c.count, &free, &through)
}

// starts reports whether there is room and ground at the place itself, with what the predicates are in this area.
func (c *columns) starts(a *Area, x, y, z int32) (free, through heightLimits, ok bool) {
	if y <= a.Bottom || y >= a.Top {
		return free, through, false
	}
	free, through = c.free.in(a), c.through.in(a)
	below := a.Get(x, y-1, z)
	return free, through, free.has(a.Get(x, y, z), y) && !c.air.Has(below) && !c.shaky.Has(below)
}

// groups makes as many groups as count around a place, no farther from it than far.
func (c *columns) groups(a *Area, r random.Source, x, y, z, tall, far, count int32, free, through *heightLimits) bool {
	far = min(far, tall)
	any := false
	for range count {
		dx := random.Between(r, -far, far)
		r.IntN(1) // the middle is as high as the start, but a number is drawn for that too
		dz := random.Between(r, -far, far)
		top := tall - max(dx, -dx) - max(dz, -dz)
		if top < 0 {
			continue
		}
		wide := c.wide.draw(r)
		for pz := z + dz - wide; pz <= z+dz+wide; pz++ {
			for px := x + dx - wide; px <= x+dx+wide; px++ {
				away := max(px-x-dx, x+dx-px) + max(pz-z-dz, z+dz-pz)
				if blocks := top + 1 - away/2; away > 0 && blocks > 0 {
					any = c.pillar(a, free, through, px, y, pz, away, blocks) || any
				}
			}
		}
	}
	return any
}

// pillar looks for the ground in a column, as many steps as it is away from the middle, and puts blocks from there on until something is in the way.
func (c *columns) pillar(a *Area, free, through *heightLimits, x, y, z, steps, blocks int32) bool {
	chunk := a.chunk(x, z)
	if chunk == nil {
		return false
	}
	column := chunk.States[z&15<<4|x&15:]                        // each 256th is one block higher
	at := func(y int32) State { return column[(y-a.Bottom)<<8] } // only between the bottom and the top
	if free.has(at(y), y) {                                      // down to a block that carries
		for end := max(y-steps, a.Bottom+1); ; y-- {
			if y <= end {
				return false
			}
			if below := at(y - 1); !c.air.Has(below) && !c.shaky.Has(below) && free.has(at(y), y) {
				break
			}
		}
	} else { // up to the first air
		for end := min(y+steps, a.Top); ; y++ {
			if y >= end || c.shaky.Has(at(y)) {
				return false
			}
			if c.air.Has(at(y)) {
				break
			}
		}
	}
	any := false
	for end := min(y+blocks, a.Top); y < end; y++ {
		if s := at(y); free.has(s, y) {
			a.Set(x, y, z, c.block)
			any = true
		} else if !through.has(s, y) {
			break
		}
	}
	return any
}
