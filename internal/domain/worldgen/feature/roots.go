package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the steps of a root; order, moss and limits were measured.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

// mangroveRoots hold a tree above the ground. Where each root of 475 mangroves went was foretold, and the moss on all of them.
type mangroveRoots struct {
	above         ints // how far the trunk begins above the place of the tree
	root, mud     provider
	moss          provider
	mossChance    float32
	passes, muddy *Set // what roots grow through, and where they are muddy
	length, width int32
	skew          float32
}

func (b *Book) roots(o *object, t *tree) *mangroveRoots {
	m := &mangroveRoots{above: o.ints("trunk_offset_y"), root: b.providerOf(o, "root_provider")}
	if o.kind != "mangrove_root_placer" {
		o.fail(o.unknown("kind of roots"))
	}
	if o.has("above_root_placement") {
		p := open(o.raw("above_root_placement"), "")
		m.moss, m.mossChance = b.providerOf(p, "above_root_provider"), float32(p.number("above_root_placement_chance"))
		o.fail(p.end())
	}
	p := open(o.raw("mangrove_root_placement"), "")
	through, err := b.NamedIn(p.raw("can_grow_through"))
	p.fail(err)
	m.muddy, err = b.NamedIn(p.raw("muddy_roots_in"))
	p.fail(err)
	m.mud, m.length, m.width, m.skew = b.providerOf(p, "muddy_roots_provider"), p.integer("max_root_length"), p.integer("max_root_width"), float32(p.number("random_skew_chance"))
	o.fail(p.end())
	if o.err == nil {
		m.passes = b.merge(t.free, through, func(p, q uint64) uint64 { return p | q })
	}
	o.fail(o.end())
	return m
}

// grow puts the roots of a tree whose trunk begins at a place, or nothing when one of them finds no ground.
func (m *mangroveRoots) grow(t *tree, a *Area, r random.Source, x, y, z, from int32) bool {
	g := &a.grown
	for h := y; h < from; h++ {
		if !m.passes.Has(a.Get(x, h, z)) {
			return false
		}
	}
	g.roots = append(g.roots[:0], [3]int32{x, from - 1, z})
	for _, way := range compass {
		start := [3]int32{x + way[0], from, z + way[1]}
		g.arm = g.arm[:0]
		if !m.follow(a, r, start, way, [3]int32{x, from, z}, 0) {
			return false
		}
		g.roots = append(append(g.roots, g.arm...), start)
	}
	for _, p := range g.roots {
		m.put(t, a, r, p)
	}
	return true
}

// follow finds the way of a root from a block on.
func (m *mangroveRoots) follow(a *Area, r random.Source, p [3]int32, way [2]int32, trunk [3]int32, deep int32) bool {
	g := &a.grown
	if deep == m.length || int32(len(g.arm)) > m.length {
		return false
	}
	down, out, aside := p, p, p
	down[1]--
	out[0], out[2] = out[0]+way[0], out[2]+way[1]
	aside[0], aside[1], aside[2] = out[0], down[1], out[2]
	next := [2][3]int32{down}
	n := 1
	far := max(p[0]-trunk[0], trunk[0]-p[0]) + max(p[1]-trunk[1], trunk[1]-p[1]) + max(p[2]-trunk[2], trunk[2]-p[2])
	switch {
	case far > m.width:
	case far > m.width-3:
		if r.Float() < m.skew {
			next[1], n = aside, 2
		}
	default:
		if r.Float() >= m.skew && r.Bool() {
			next[0] = out
		}
	}
	for _, q := range next[:n] {
		if m.passes.Has(a.Get(q[0], q[1], q[2])) {
			g.arm = append(g.arm, q)
			if !m.follow(a, r, q, way, trunk, deep+1) {
				return false
			}
		}
	}
	return true
}

func (m *mangroveRoots) put(t *tree, a *Area, r random.Source, p [3]int32) {
	b := a.Get(p[0], p[1], p[2])
	of := m.root
	if m.muddy.Has(b) {
		of = m.mud
	} else if !m.passes.Has(b) {
		return
	}
	s, ok := of.at(a, r, p[0], p[1], p[2])
	if !ok {
		return
	}
	wet := 0
	if a.Fluid(b).Source { // roots do not grow through lava, so it is water, also that of a root that is there already
		wet = 1
	}
	if w := t.watered[wet][s]; w != 0 {
		s = w
	}
	a.adorn(p[0], p[1], p[2], s)
	if m.muddy.Has(b) || m.moss == nil {
		return
	}
	if r.Float() < m.mossChance && a.IsAir(a.Get(p[0], p[1]+1, p[2])) {
		if s, ok := m.moss.at(a, r, p[0], p[1]+1, p[2]); ok {
			a.adorn(p[0], p[1]+1, p[2], s)
		}
	}
}
