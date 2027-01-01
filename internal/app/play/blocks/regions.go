package blocks

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Run each calculation at the last barrier before its effects are due.
// Moving all of them into PhaseCompute would let fluids see old blocks,
// pistons see old crops, and hoppers see entities before they have moved.
type regional struct {
	system
	b       *Blocks
	prepare func(*Blocks)
}

var _ tick.Ahead = regional{}

func (s regional) Items(t *tick.Tick) int {
	if t.Still || len(s.b.plan.readers) < 2 {
		return 0
	}
	s.prepare(s.b)
	return s.b.plan.components()
}

func (s regional) Ahead(_ *tick.Tick, worker, item int) {
	p := &s.b.plan
	for i := p.roots[item]; i >= 0; i = p.areas[i].next {
		p.compute(&p.areas[i], &p.readers[worker])
	}
}

func (s regional) Run(t *tick.Tick) {
	if !t.Still {
		s.run(t)
	}
	s.b.plan.clear()
}

// A plan lives for one barrier only. Workers read a frozen world. They
// own their level scratch (notably fluid paths and redstone queries) and
// the results of their component. Only Run can use RNG, change the world,
// send messages or call a listener.
type regionPlan struct {
	readers  []level
	byKey    map[tick.RegionKey]int
	recent   int
	areas    []area
	roots    []int
	byPlace  []int32
	jobs     []calculation
	paths    []route
	strokes  []stroke
	trips    []travel
	heat     []container.Heat
	found    []encounters
	watching []*level
	live     bool
}

type area struct {
	key          tick.RegionKey
	l            *level
	parent, next int
	first, last  int32
	used         uint16 // one bit per chunk, four rows from north to south
	cols         [16]*world.Column
	revs         [16]uint32
	edits        uint64
}

const regionSize = 16 << tick.RegionShift

// add refuses a calculation whose reads could cross the region boundary.
// The usual serial path always remains available, also for new work that
// appears after this point.
func (p *regionPlan) add(l *level, at pos, s state, op operation) *calculation {
	spec := operations[op]
	if op == 0 || l.b.hot&spec.listeners != 0 {
		return nil
	}
	r := spec.reach
	x, z := at.X&(regionSize-1), at.Z&(regionSize-1)
	if min(x, z, regionSize-1-x, regionSize-1-z) < r {
		return nil
	}
	key := tick.RegionKey{Dim: l.Index, X: at.X >> (tick.RegionShift + 4), Z: at.Z >> (tick.RegionShift + 4)}
	low := geom.ChunkPos{X: (at.X - r) >> 4, Z: (at.Z - r) >> 4}
	high := geom.ChunkPos{X: (at.X + r) >> 4, Z: (at.Z + r) >> 4}
	i := p.recent
	if len(p.areas) == 0 || p.areas[i].key != key {
		var ok bool
		i, ok = p.byKey[key]
		if !ok {
			i = len(p.areas)
			p.byKey[key] = i
			p.areas = append(p.areas, area{key: key, l: l, parent: i, next: -1, first: -1})
		}
		p.recent = i
	}
	a := &p.areas[i]
	row := uint16(1<<(high.X-low.X+1) - 1)
	rows := [...]uint16{1, 0x11, 0x111, 0x1111}[high.Z-low.Z]
	mask := row * rows << ((low.Z&3)*4 + (low.X & 3))
	a.used |= mask
	n := int32(len(p.jobs))
	if a.first < 0 {
		a.first = n
	} else {
		p.jobs[a.last].next = n
	}
	a.last = n
	p.jobs = append(p.jobs, calculation{at: at, state: s, op: op, area: int32(i), next: -1, mask: mask})
	return &p.jobs[n]
}

func (p *regionPlan) root(i int) int {
	for p.areas[i].parent != i {
		p.areas[i].parent = p.areas[p.areas[i].parent].parent
		i = p.areas[i].parent
	}
	return i
}

// Two sparse regions need not meet even if their bounding rectangles
// touch. Line up their facing edges, allowing one chunk either way.
func touching(a, b uint16, d geom.ChunkPos) bool {
	switch {
	case d.Z == 0: // west
		x, y := a&0x1111, (b&0x8888)>>3
		return x&(y|y<<4|y>>4) != 0
	case d.X == 0: // north
		x, y := a&0xf, b>>12
		return x&(y|y<<1|y>>1) != 0
	case d.X < 0: // north-west
		return a&1 != 0 && b&0x8000 != 0
	default: // north-east
		return a&8 != 0 && b&0x1000 != 0
	}
}

// components joins touching areas, including corners. Visit only the four
// earlier directions of the eight, never joining different dimensions.
func (p *regionPlan) components() int {
	if len(p.areas) < 2 {
		return 0
	}
	for i := range p.areas {
		a := &p.areas[i]
		for _, d := range [...]geom.ChunkPos{{X: -1}, {X: -1, Z: -1}, {Z: -1}, {X: 1, Z: -1}} {
			k := tick.RegionKey{Dim: a.key.Dim, X: a.key.X + d.X, Z: a.key.Z + d.Z}
			j, ok := p.byKey[k]
			if !ok {
				continue
			}
			if touching(a.used, p.areas[j].used, d) {
				u, v := p.root(i), p.root(j)
				p.areas[max(u, v)].parent = min(u, v)
			}
		}
	}
	for i := len(p.areas) - 1; i >= 0; i-- {
		if root := p.root(i); root == i {
			p.roots = append(p.roots, i)
		} else {
			p.areas[i].next, p.areas[root].next = p.areas[root].next, i
		}
	}
	if len(p.roots) < 2 {
		return 0
	}
	p.index()
	if len(p.found) != 0 {
		// A block entity in one dimension may drop or move an item in
		// another before we reach that dimension's first hopper.
		for i := range p.areas {
			l := p.areas[i].l
			if v := &l.turns.visits; len(v.sections) > 0 && !v.watching {
				l.watchVisitors()
				p.watching = append(p.watching, l)
			}
		}
	}
	p.live = true
	return len(p.roots)
}

// One short chain per slot. No allocations per result, and neither a
// collision nor an unusually long chain can cost a tick its turn.
func placeHash(at pos, dim int16) uint32 {
	return (uint32(at.X)*0x9E3779B1 ^ uint32(at.Y)*0xC2B2AE35 ^ uint32(at.Z)*0x85EBCA6B ^ uint32(dim)*0x27D4EB2D) >> 6
}

func (p *regionPlan) index() {
	size := 1 << bits.Len(uint(len(p.jobs)))
	if cap(p.byPlace) < size {
		p.byPlace = make([]int32, size)
	} else {
		p.byPlace = p.byPlace[:size]
		clear(p.byPlace)
	}
	for i := range p.jobs {
		j := &p.jobs[i]
		h := int(placeHash(j.at, p.areas[j.area].key.Dim)) & (size - 1)
		j.link, p.byPlace[h] = p.byPlace[h], int32(i+1)
	}
}

func (a *area) chunk(i int) geom.ChunkPos {
	return geom.ChunkPos{X: a.key.X<<tick.RegionShift + int32(i%4), Z: a.key.Z<<tick.RegionShift + int32(i/4)}
}

func (p *regionPlan) compute(a *area, view *level) {
	l := a.l
	view.b, view.Level, view.world, view.ends = l.b, l.Level, l.world, l.ends
	view.settings, view.reading = l.settings, true
	a.edits = l.world.Edits()
	for m := a.used; m != 0; m &= m - 1 {
		i := bits.TrailingZeros16(m)
		if c := l.world.Column(a.chunk(i)); c != nil {
			a.cols[i], a.revs[i] = c, c.Rev
		}
	}
	for i := a.first; i >= 0; i = p.jobs[i].next {
		p.jobs[i].compute(view)
	}
	view.Level, view.world = nil, nil
}

// Earlier effects (including arbitrary plugin changes) can invalidate a
// result. Recheck only the columns this particular calculation could read.
func (l *level) result(at pos, s state, op operation) *calculation {
	p := &l.b.plan
	if !p.live || l.reading {
		return nil
	}
	h := int(placeHash(at, l.Index)) & (len(p.byPlace) - 1)
	// Bound the lookup even for many picks of the same block.
	i := p.byPlace[h]
	for range 8 {
		if i == 0 {
			break
		}
		j := &p.jobs[i-1]
		if j.at == at && j.op == op && j.state == s && p.areas[j.area].l == l {
			return j.valid(l, &p.areas[j.area])
		}
		i = j.link
	}
	return nil
}

func (j *calculation) valid(l *level, a *area) *calculation {
	if a.edits != l.world.Edits() {
		for m := j.mask; m != 0; m &= m - 1 {
			c := bits.TrailingZeros16(m)
			if col := l.world.Column(a.chunk(c)); col != a.cols[c] || col != nil && col.Rev != a.revs[c] {
				return nil
			}
		}
	}
	return j
}

func (p *regionPlan) clear() {
	p.live = false
	for _, l := range p.watching {
		l.stopWatching() // also for a level removed by a listener
	}
	clear(p.watching)
	p.watching = p.watching[:0]
	for i := range p.found {
		f := &p.found[i]
		clear(f.near)
		f.near, f.all = f.near[:0], false
	}
	p.found = p.found[:0]
	clear(p.byKey)
	clear(p.areas)
	clear(p.strokes)
	clear(p.trips)
	clear(p.heat)
	p.heat = p.heat[:0]
	p.paths, p.strokes, p.trips = p.paths[:0], p.strokes[:0], p.trips[:0]
	p.areas, p.roots, p.jobs = p.areas[:0], p.roots[:0], p.jobs[:0]
}
