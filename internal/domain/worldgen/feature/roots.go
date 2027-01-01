package feature

// Measured with src/measure/sto_rt1.py to sto_rt4.py of the oracle: 2,048 trees high above bare floors with 36 sets of widths, lengths and chances of a skew, and 2,728 among 30 kinds of
// blocks with two seeds. What each root does, the muddy and the wet ones, the moss, and after how many numbers a tree is given up are all the same; each of 36 other readings of a
// single step misses some. not measured: providers that draw numbers of their own for roots and moss, and a block beside the trunk that would be muddy but stops roots.

import (
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// mangroveRoots hold a tree above the ground.
type mangroveRoots struct {
	above         ints // how far the trunk begins above the place of the tree
	root, mud     provider
	moss          provider // or nil
	mossChance    float32
	passes, muddy *Set // what roots grow through, and where they are muddy
	wet           *Set // where there is water, be it still or not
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
	water, err := b.Parse("minecraft:water")
	o.fail(err)
	if o.err == nil {
		m.passes = b.merge(t.free, through, func(p, q uint64) uint64 { return p | q })
		m.wet = b.Where(func(s *registry.StateInfo) bool { return b.Data.Fluids[s.Fluid].Fluid == b.Fluid(water).Fluid })
	}
	o.fail(o.end())
	return m
}

// grow puts the roots of a tree whose trunk begins at the height from, or nothing when something is below the trunk or a root gets too long before it finds ground.
func (m *mangroveRoots) grow(t *tree, a *Area, r random.Source, x, y, z, from int32) bool {
	for h := y; h < from; h++ {
		if !m.passes.Has(a.Get(x, h, z)) {
			return false
		}
	}
	g := &a.grown
	g.roots = append(g.roots[:0], [3]int32{x, from - 1, z})
	for _, way := range compass {
		g.arm = g.arm[:0]
		arm := rootArm{m: m, a: a, r: r, x: x, y: from, z: z, way: way}
		if !arm.reach(1, 0, 0) {
			return false
		}
		g.roots = append(append(g.roots, g.arm...), arm.at(1, 0)) // the block beside the trunk comes last, and is not asked before
	}
	for _, p := range g.roots {
		m.put(t, a, r, p[0], p[1], p[2])
	}
	return true
}

// rootArm is the root at one side of a trunk, which begins at x, y, z. All its blocks lie in one plane, some steps out from the trunk and some down.
type rootArm struct {
	m       *mangroveRoots
	a       *Area
	r       random.Source
	x, y, z int32
	way     [2]int32
}

func (l *rootArm) at(out, down int32) [3]int32 {
	return [3]int32{l.x + out*l.way[0], l.y - down, l.z + out*l.way[1]}
}

// reach goes on from a block of a root, to which it took some steps. It reports whether the root ends well.
func (l *rootArm) reach(out, down, steps int32) bool {
	m := l.m
	if steps == m.length || int32(len(l.a.grown.arm)) > m.length {
		return false
	}
	// Near the trunk a root goes out or down, in the last three steps of its width down and now and then askew too, and farther away only down.
	far, outwards, askew := out+down, false, false
	switch {
	case far > m.width:
	case l.r.Float() < m.skew:
		askew = far > m.width-3
	case far <= m.width-3:
		outwards = l.r.Bool()
	}
	if outwards {
		return l.grow(out+1, down, steps+1)
	}
	return l.grow(out, down+1, steps+1) && (!askew || l.grow(out+1, down+1, steps+1))
}

// grow takes a block into the root if something gives way there, and goes on from it.
func (l *rootArm) grow(out, down, steps int32) bool {
	p := l.at(out, down)
	if !l.m.passes.Has(l.a.Get(p[0], p[1], p[2])) {
		return true
	}
	l.a.grown.arm = append(l.a.grown.arm, p)
	return l.reach(out, down, steps)
}

// put puts a block of a root, and now and then moss on it. Another root or moss may be there by now.
func (m *mangroveRoots) put(t *tree, a *Area, r random.Source, x, y, z int32) {
	b := a.Get(x, y, z)
	muddy := m.muddy.Has(b)
	of := m.root
	if muddy {
		of = m.mud
	} else if !m.passes.Has(b) {
		return
	}
	s, ok := of.at(a, r, x, y, z)
	if !ok {
		return
	}
	wet := 0
	if m.wet.Has(b) {
		wet = 1
	}
	if w := t.watered[wet][s]; w != 0 {
		s = w
	}
	a.adorn(x, y, z, s)
	if muddy || m.moss == nil {
		return
	}
	if r.Float() < m.mossChance && a.IsAir(a.Get(x, y+1, z)) {
		if s, ok := m.moss.at(a, r, x, y+1, z); ok {
			a.adorn(x, y+1, z, s)
		}
	}
}
