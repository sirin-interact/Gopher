package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// flow holds what fluids need while they look for their way.
type flow struct {
	search uint64 // counts them, so that nothing has to be cleared
	spots  [searchSize * searchSize]spot
	now    []arrival
	next   []arrival // those after one more step
}

// spot is what is known of a place around, by dx and dz.
type spot struct {
	search uint64 // the last one that came by
	state  state
	loaded bool
	open   bool  // whether a fluid runs there, as far as the walls let it
	hole   bool  // known when something came
	came   uint8 // the ways that have led here, one bit for each entry of flowSides
	step   uint8 // in which the first of them came
	wave   uint8 // most recent step with an arrival
	index  uint8 // in next during that step
}

// arrival tells which ways have led to a place in the last step.
type arrival struct {
	at   pos
	here state
	ways uint8
}

// flowSides is the order in which a fluid flows to the sides. It decides which of two places is the first to change, and so how water dries up.
var flowSides = [4]face{geom.North, geom.South, geom.West, geom.East}

const (
	farthestHole = 4
	searchSize   = 2*farthestHole + 3 // one more than the search on each side
)

// nature is how a fluid moves in one level.
type nature struct {
	liquid block.Liquid
	delay  int32
	thins  int   // by every block
	search uint8 // how far it looks for a hole
	rule   bool
}

func (l *level) nature(kind block.Liquid) nature {
	if kind == block.Water {
		return nature{block.Water, 5, 1, 4, l.flag("minecraft:water_source_conversion")}
	}
	if l.fastLava() {
		return nature{block.Lava, 10, 1, 4, l.flag("minecraft:lava_source_conversion")}
	}
	return nature{block.Lava, 30, 2, 2, l.flag("minecraft:lava_source_conversion")}
}

func (l *level) fluidDelay(kind block.Liquid) int32 {
	switch {
	case kind == block.Water:
		return 5
	case l.fastLava():
		return 10
	}
	return 30
}

// wake makes the fluid in a state look around again soon.
func (l *level) wake(p pos, s state) {
	if f := l.b.table.Fluid(s); f.Amount > 0 {
		kind := l.b.table.Liquid(s)
		l.world.FluidTicks.Schedule(p, f.Fluid, l.slowed(p, kind, l.fluidDelay(kind)), 0)
	}
}

// slowed returns how long a fluid takes at a place that normally takes some ticks.
func (l *level) slowed(p pos, kind block.Liquid, delay int32) int32 {
	if own := l.settings.OverLava; own != delay && kind == block.Water && l.b.table.Liquid(l.get(block.Next(p, geom.Down))) == block.Lava {
		return own
	}
	return delay
}

// flowing returns the state of a fluid that is not a source.
func (l *level) flowing(kind block.Liquid, amount int, falling bool) state {
	level := 8 - amount
	if falling {
		level = 8
	}
	return l.b.table.With(l.source(kind), block.Level, level)
}

func (l *level) source(kind block.Liquid) state {
	if kind == block.Lava {
		return l.b.known.lava
	}
	return l.b.known.water
}

// passes reports whether a fluid gets from one place to the next, as far as their walls are concerned.
func (l *level) passes(from, to state, side face) bool { return !l.b.table.Sealed(from, to, side) }

// admits reports whether a state leaves room for a fluid. Blocks that can be waterlogged take only whole sources.
func (l *level) admits(s state, kind block.Liquid, source bool) bool {
	t := l.b.table
	if t.Has(s, block.Waterlogged) {
		return source && kind == block.Water && !t.Is(s, block.Waterlogged) && !(l.kind(s).is(slab) && t.Get(s, block.Type) == block.SlabDouble)
	}
	return t.In(s, l.b.tags.Washes) && !l.kind(s).is(waterPlant)
}

// takes reports whether a fluid replaces what is at a place.
func (l *level) takes(s state, kind block.Liquid, side face, source bool) bool {
	t := l.b.table
	if !l.admits(s, kind, source) {
		return false
	}
	switch now := t.Liquid(s); {
	case now == block.Dry:
		return true
	case kind == block.Lava:
		return now == block.Water && side == geom.Down
	default:
		return side == geom.Down && now != kind
	}
}

// spreadFluid lets the fluid at p find its new level and flow on.
func (l *level) spreadFluid(p pos, s state) {
	t := l.b.table
	kind := t.Liquid(s)
	n := l.nature(kind)
	f := t.Fluid(s)
	j := l.surveyed(p, s, checkFluid)
	if j != nil && n != l.liquids[kind] {
		j = nil // a rule changed since the search
	}
	if !f.Source && l.kind(s).is(liquid) {
		var next state
		if j != nil {
			next = state(j.value)
		} else {
			next = l.levelAt(p, s, &n)
		}
		if next != s && l.b.hot&Levels != 0 {
			to := next
			if !l.b.env.Listener.Levelling(l.place(p, s), &to) || l.get(p) != s {
				return
			}
			next = to
		}
		if next == block.Air {
			s = block.Air
			l.set(p, block.Air, notify)
			return
		}
		if next != s {
			j = nil // neighbours may react before this fluid spreads
			delay := l.slowed(p, kind, n.delay)
			// Lava rises slowly.
			if now := t.Fluid(next); kind == block.Lava && !f.Falling && !now.Falling && now.Height > f.Height && !l.oneIn(4) {
				delay *= 4
			}
			l.set(p, next, notify)
			if l.get(p) != next {
				return
			}
			l.world.FluidTicks.Schedule(p, t.Fluid(next).Fluid, delay, 0)
			s = next
		}
	}
	if j != nil {
		l.flowFrom(p, s, &n, j.route)
	} else {
		l.flowFrom(p, s, &n, l.flow.route(l, p, s, &n))
	}
}

// levelAt returns the state a fluid that is fed by its neighbours has at p, or air.
func (l *level) levelAt(p pos, here state, n *nature) state {
	t := l.b.table
	highest, sources := 0, 0
	for _, side := range flowSides {
		beside := l.get(block.Next(p, side))
		if t.Liquid(beside) != n.liquid || !l.passes(here, beside, side) {
			continue
		}
		f := t.Fluid(beside)
		if f.Source {
			sources++
		}
		highest = max(highest, int(f.Amount))
	}
	if sources >= 2 && n.rule {
		under := l.get(block.Next(p, geom.Down))
		if t.Any(under, registry.Solid) || t.Liquid(under) == n.liquid && t.Fluid(under).Source {
			return l.source(n.liquid)
		}
	}
	if up := l.get(block.Next(p, geom.Up)); t.Liquid(up) == n.liquid && l.passes(here, up, geom.Up) {
		return l.flowing(n.liquid, 8, true)
	}
	if left := highest - n.thins; left > 0 {
		return l.flowing(n.liquid, left, false)
	}
	return block.Air
}

type route struct {
	down bool
	ways uint8
}

func (work *flow) route(l *level, p pos, s state, n *nature) route {
	f := l.b.table.Fluid(s)
	if f.Amount == 0 {
		return route{}
	}
	down := block.Next(p, geom.Down)
	under := l.get(down)
	if l.loaded(down) && l.inside(down) && l.takes(under, n.liquid, geom.Down, l.fills(down, under, n)) && l.passes(s, under, geom.Down) {
		return route{down: true}
	}
	if (f.Source || !l.isHole(s, under, n.liquid)) && (f.Falling || int(f.Amount) > n.thins) {
		// A horizontal flow cannot replace another fluid. Running
		// neighbours can still lead to a hole if a dry side exists.
		for _, side := range flowSides {
			if l.b.table.Liquid(l.get(block.Next(p, side))) == block.Dry {
				return route{ways: work.ways(l, p, s, n)}
			}
		}
	}
	return route{}
}

// fills reports whether a fluid that comes from above waterlogs a block. It has to become a source there.
func (l *level) fills(p pos, s state, n *nature) bool {
	return l.b.table.Has(s, block.Waterlogged) && l.b.table.Fluid(l.levelAt(p, s, n)).Source
}

func (l *level) flowFrom(p pos, s state, n *nature, r route) {
	if r.down {
		down := block.Next(p, geom.Down)
		under := l.get(down)
		next := l.levelAt(down, under, n) // a source, when there are two beside
		if !l.b.table.Fluid(next).Source {
			next = l.flowing(n.liquid, 8, true)
		}
		l.flowTo(p, s, down, under, geom.Down, next, n)
		// The first flow and its listeners can change every later read.
		f := l.b.table.Fluid(s)
		if l.sourcesBeside(p, n.liquid) >= 3 && (f.Falling || int(f.Amount) > n.thins) {
			r.ways = l.ways(p, s, n)
		}
	}
	if r.ways != 0 {
		l.flowSideways(p, s, n, r.ways)
	}
}

func (l *level) sourcesBeside(p pos, kind block.Liquid) (n int) {
	for _, side := range flowSides {
		if s := l.get(block.Next(p, side)); l.b.table.Liquid(s) == kind && l.b.table.Fluid(s).Source {
			n++
		}
	}
	return n
}

// isHole reports whether a fluid could fall out of a place.
func (l *level) isHole(here, under state, kind block.Liquid) bool {
	return l.passes(here, under, geom.Down) && (l.b.table.Liquid(under) == kind || l.admits(under, kind, false))
}

func (l *level) flowSideways(p pos, s state, n *nature, ways uint8) {
	for i, side := range flowSides {
		if ways>>i&1 == 0 {
			continue
		}
		at := block.Next(p, side)
		beside := l.get(at)
		if next := l.levelAt(at, beside, n); next != block.Air && l.takes(beside, n.liquid, side, l.b.table.Fluid(next).Source) {
			l.flowTo(p, l.get(p), at, beside, side, next, n)
		}
	}
}

// ways returns the sides to which a fluid flows, one bit for each entry of flowSides: those with the shortest way to
// a hole, or all of them. The search goes on in all directions at once, step by step, until it finds one.
func (l *level) ways(p pos, s state, n *nature) uint8 {
	return l.flow.ways(l, p, s, n)
}

func (f *flow) ways(l *level, p pos, s state, n *nature) uint8 {
	f.search++
	f.next = f.next[:0]
	var all, best uint8
	for i, side := range flowSides {
		at := block.Next(p, side)
		x := f.placeAt(l, p, at, n.liquid)
		if x.open && l.passes(s, x.state, side) || x.loaded && l.soaks(s, at, x.state, side, n) {
			all |= 1 << i
			best |= f.arrive(l, at, x, 0, 1<<i, n.liquid)
		}
	}
	if best != 0 {
		return best
	}
	if all&(all-1) == 0 {
		return all
	}
	if direct := f.acrossFloor(l, p, n, all); direct != 0 {
		return direct
	}
	for step := uint8(1); best == 0 && step <= n.search; step++ {
		f.now, f.next = f.next, f.now[:0]
		for _, a := range f.now {
			here := a.here
			for _, side := range flowSides {
				to := block.Next(a.at, side)
				if step == 1 && to == p { // where it came from
					continue
				}
				if x := f.placeAt(l, p, to, n.liquid); x.open && x.matters(step, a.ways) && l.passes(here, x.state, side) {
					best |= f.arrive(l, to, x, step, a.ways, n.liquid)
				}
			}
		}
	}
	if best == 0 {
		return all
	}
	return best
}

// A dry dam cannot receive either liquid. A continuous floor makes
// all first steps tie. With a single possible drain we can also prove
// which directions tie, if each has an unobstructed shortest path.
// Return zero to let the full search decide in every other case.
func (f *flow) acrossFloor(l *level, p pos, n *nature, all uint8) uint8 {
	reach := int32(n.search) + 1
	gap := p
	for x := -reach; x <= reach; x++ {
		width := reach - max(x, -x)
		for z := -width; z <= width; z++ {
			if !l.b.rates[l.get(block.Add(p, x, -1, z))].dam {
				if gap != p || x == 0 && z == 0 {
					return 0 // more than one, or a path back through the centre
				}
				gap = block.Add(p, x, 0, z)
			}
		}
	}
	if gap == p {
		return all
	}
	var best uint8
	for i, side := range flowSides {
		at := block.Next(p, side)
		// Only a step towards the gap can start a shortest path.
		if all>>i&1 == 0 || (at.X-p.X)*(gap.X-p.X)+(at.Z-p.Z)*(gap.Z-p.Z) <= 0 {
			continue
		}
		here := f.placeAt(l, p, at, n.liquid).state
		for at != gap {
			switch {
			case gap.X-at.X > 0:
				side = geom.East
			case gap.X-at.X < 0:
				side = geom.West
			case gap.Z-at.Z > 0:
				side = geom.South
			default:
				side = geom.North
			}
			at = block.Next(at, side)
			x := f.placeAt(l, p, at, n.liquid)
			if !x.open || !l.passes(here, x.state, side) {
				return 0
			}
			here = x.state
		}
		if !l.isHole(here, l.get(block.Next(gap, geom.Down)), n.liquid) {
			return 0
		}
		best |= 1 << i
	}
	return best
}

// placeAt looks at a place once in every search.
func (f *flow) placeAt(l *level, from, at pos, kind block.Liquid) *spot {
	x := &f.spots[(at.X-from.X+farthestHole+1)*searchSize+at.Z-from.Z+farthestHole+1]
	if x.search != f.search {
		x.inspect(l, at, kind, f.search)
	}
	return x
}

func (x *spot) inspect(l *level, at pos, kind block.Liquid, search uint64) {
	s, ok := l.world.Get(at)
	t := l.b.table
	*x = spot{search: search, state: s, loaded: ok, open: ok && !(t.Liquid(s) == kind && t.Fluid(s).Source) && l.admitsRunning(s, kind)}
}

// matters reports whether ways that lead to a place in a step can be the shortest. One that comes later than another cannot, except at the
// first places, from where only the later ones can go through the middle.
func (x *spot) matters(step, ways uint8) bool {
	return ways&^x.came != 0 && (x.step == 0 || x.step == step)
}

// arrive goes on from a place with the new ways that lead there. It returns them when there is a hole, where they end.
func (f *flow) arrive(l *level, at pos, x *spot, step, ways uint8, kind block.Liquid) uint8 {
	if ways &^= x.came; x.came == 0 {
		x.step, x.hole = step, l.isHole(x.state, l.get(block.Next(at, geom.Down)), kind)
	} else if !x.hole && x.wave == step {
		// Paths reaching the same cell at the same distance continue
		// together. Nearby cells can be reached again in a later wave.
		f.next[x.index].ways |= ways
		x.came |= ways
		return 0
	}
	if x.came |= ways; x.hole {
		return ways
	}
	x.wave, x.index = step, uint8(len(f.next))
	f.next = append(f.next, arrival{at, x.state, ways})
	return 0
}

func (l *level) admitsRunning(s state, kind block.Liquid) bool {
	return l.b.table.Liquid(s) == kind || l.admits(s, kind, false)
}

// soaks reports whether a block that can be waterlogged stands between sources that fill it.
func (l *level) soaks(from state, p pos, s state, side face, n *nature) bool {
	return n.rule && l.admits(s, n.liquid, true) && l.b.table.Has(s, block.Waterlogged) && l.passes(from, s, side) && l.b.table.Fluid(l.levelAt(p, s, n)).Source
}

// flowTo moves a fluid into the next place.
func (l *level) flowTo(from pos, s state, to pos, there state, side face, next state, n *nature) {
	t := l.b.table
	if !l.b.env.Listener.Flowing(l.place(from, s), to, side) || l.get(to) != there {
		return
	}
	if n.liquid == block.Lava && side == geom.Down && t.Liquid(there) == block.Water {
		if l.kind(there).is(liquid) {
			l.turn(to, there, l.b.known.stone, Forms, from)
		}
		l.fizz(to)
		return
	}
	if t.Has(there, block.Waterlogged) {
		l.set(to, l.flooded(to, there), notify)
		l.wake(to, l.get(to))
		return
	}
	shows := l.b.data.Version.Protocol >= showsAll && !t.Any(there, registry.Air|registry.Liquid)
	if !t.Any(there, registry.Air) {
		if n.liquid == block.Lava {
			l.fizz(to)
		} else {
			l.oust(&Broken{Pos: to, State: there, Entity: l.entity(to)}, from, next, notify)
			if shows && l.get(to) == next {
				l.carriedOff(to, there)
			}
			return
		}
	}
	if l.get(to) != there {
		return
	}
	if l.set(to, next, notify) && shows {
		l.carriedOff(to, there)
	}
}

// carriedOff lets everybody see and hear that a fluid has broken a block.
func (l *level) carriedOff(p pos, s state) {
	l.b.showBreak(l, p, s, 0)
	l.noiseAt(noise.BlockDestroy, p, nil, s)
}

func (l *level) fizz(p pos) { l.happen(p, "LAVA_FIZZ", 0, 0) }

// turn changes a block that turns into another one by itself, when the listener lets it.
func (l *level) turn(p pos, s, to state, why Reason, from pos) bool {
	if !l.b.env.Listener.Becoming(l.place(p, s), to, why, from) || l.get(p) != s {
		return false
	}
	return l.set(p, to, notify)
}

func placedFluid(l *level, p pos, s, _ state, _ bool) {
	if !l.hardens(p, s) {
		l.wake(p, s)
	}
}

func updateFluid(l *level, p pos, s state, _ registry.ID, _ bool) {
	if !l.hardens(p, s) {
		l.wake(p, s)
	}
}

func shapeFluid(l *level, p pos, s state, _ face, beside state) state {
	if t := l.b.table; t.Fluid(s).Source || t.Fluid(beside).Source {
		l.wake(p, s)
	}
	return s
}

// hardens turns lava beside water into stone, and beside blue ice on soul soil into basalt. Blue ice also freezes water.
func (l *level) hardens(p pos, s state) bool {
	t, k := l.b.table, &l.b.known
	if t.Liquid(s) != block.Lava {
		return l.freezesBeside(p, s)
	}
	soul := l.b.is(l.get(block.Next(p, geom.Down)), k.soulSoil)
	for side := geom.Up; side <= geom.East; side++ {
		beside := l.get(block.Next(p, side))
		to := block.Air
		switch {
		case t.Liquid(beside) == block.Water:
			to = k.cobblestone
			if t.Fluid(s).Source {
				to = k.obsidian
			}
		case soul && l.b.is(beside, k.blueIce):
			to = k.basalt
		default:
			continue
		}
		if l.turn(p, s, to, Forms, p) {
			l.fizz(p)
		}
		return true
	}
	return false
}

// scoutLava finds what lava sets on fire.
func (l *level) scoutLava(p pos, s state, n uint64, list []pick) []pick {
	if up := lot(&n, 3); up > 0 {
		x, z := int32(0), int32(0)
		for y := range up {
			x, z = x+lot(&n, 3)-1, z+lot(&n, 3)-1
			at := block.Add(p, x, y+1, z)
			there, ok := l.world.Get(at)
			switch {
			case !ok:
				return list
			case l.b.table.Any(there, registry.Air):
				if l.lavaIgnites(at) {
					return append(list, pick{pickFire, strideTo(x, y+1, z), p, s})
				}
			case l.b.table.In(there, l.b.tags.StopsLavaFire):
				return list
			}
		}
		return list
	}
	for range 3 {
		x, z := lot(&n, 3)-1, lot(&n, 3)-1
		there, ok := l.world.Get(block.Add(p, x, 0, z))
		if !ok {
			return list
		}
		if l.b.table.Any(there, registry.IgnitedByLava) && l.air(block.Add(p, x, 1, z)) {
			list = append(list, pick{pickFire, strideTo(x, 1, z), p, s})
		}
	}
	return list
}

// scorch lets lava at p set a place on fire.
func (l *level) scorch(p, at pos) {
	if !l.air(at) || !l.lavaIgnites(at) || !l.fireSpreads(p) {
		return
	}
	if fire := l.fireAt(at); l.b.env.Listener.Igniting(l.place(at, l.get(at)), ByLava, nil, p) && l.air(at) {
		l.set(at, fire, notify)
	}
}

func (l *level) lavaIgnites(p pos) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if l.b.table.Any(l.get(block.Next(p, side)), registry.IgnitedByLava) {
			return true
		}
	}
	return false
}

// shapeBubbler lets bubbles rise above soul sand and magma.
func shapeBubbler(l *level, p pos, s state, side face, beside state) state {
	if side == geom.Up && l.b.is(beside, l.b.known.water) {
		l.schedule(p, s, 20)
	}
	return s
}

func placedBubbler(l *level, p pos, s, _ state, _ bool) { l.schedule(p, s, 20) }

func tickBubbler(l *level, p pos, s state) { l.bubble(block.Next(p, geom.Up), s) }

// bubble fills the sources from p on upwards with bubbles, or with plain water, as the block below says.
func (l *level) bubble(p pos, under state) {
	k, t := &l.b.known, l.b.table
	if k.bubbles == block.Air {
		return
	}
	for ; ; p = block.Next(p, geom.Up) {
		s := l.get(p)
		if !l.kind(s).is(bubbles) && !(l.kind(s).is(liquid) && l.inFluid(s, l.b.bubbleFluids) && t.Fluid(s).Source) {
			return
		}
		to := s
		if l.kind(s).is(bubbles) {
			to = k.water
		}
		switch {
		case l.kind(under).is(bubbles):
			to = under
		case t.In(under, l.b.tags.BubblesUp):
			to = t.Put(k.bubbles, block.Drag, false)
		case t.In(under, l.b.tags.BubblesDown):
			to = t.Put(k.bubbles, block.Drag, true)
		}
		if to == s || !l.set(p, to, 0) {
			return
		}
		under = to
	}
}

func bubblesStand(l *level, p pos, _ state) bool {
	t, under := l.b.table, l.get(block.Next(p, geom.Down))
	return l.kind(under).is(bubbles) || t.In(under, l.b.tags.BubblesUp) || t.In(under, l.b.tags.BubblesDown)
}

func shapeBubbles(l *level, p pos, s state, side face, beside state) state {
	if !bubblesStand(l, p, s) || side == geom.Down || side == geom.Up && !l.kind(beside).is(bubbles) && l.b.is(beside, l.b.known.water) {
		l.schedule(p, s, 5)
	}
	return s
}

// tickBubbles corrects a block of a column. When it is right already, water has come to lie above it, and the bubbles go on into that.
func tickBubbles(l *level, p pos, _ state) {
	l.bubble(p, l.get(block.Next(p, geom.Down)))
	if s := l.get(p); l.kind(s).is(bubbles) {
		l.bubble(block.Next(p, geom.Up), s)
	}
}

const (
	spongeReach = 6
	spongeHolds = 64
)

// placedSponge soaks up the water around.
func placedSponge(l *level, p pos, _, _ state, _ bool) { l.absorb(p) }

func updateSponge(l *level, p pos, _ state, _ registry.ID, _ bool) { l.absorb(p) }

func (l *level) absorb(p pos) {
	type step struct {
		at  pos
		far int
	}
	t := l.b.table
	queue, seen := []step{{p, 0}}, map[pos]bool{p: true}
	for i := 0; i < len(queue) && len(queue) <= spongeHolds; i++ {
		from := queue[i]
		if from.far >= spongeReach {
			continue
		}
		for side := geom.Down; side <= geom.East && len(queue) <= spongeHolds; side++ {
			at := block.Next(from.at, side)
			if seen[at] {
				continue
			}
			seen[at] = true
			if s := l.get(at); t.Liquid(s) == block.Water && (t.Is(s, block.Waterlogged) || l.kind(s).is(liquid|bubbles|waterPlant)) {
				queue = append(queue, step{at, from.far + 1})
			}
		}
	}
	if len(queue) == 1 {
		return
	}
	changes := make([]Change, 0, len(queue)-1)
	for _, q := range queue[1:] {
		dry := block.Air
		if s := l.get(q.at); t.Is(s, block.Waterlogged) {
			dry = t.Put(s, block.Waterlogged, false)
		}
		changes = append(changes, Change{q.at, dry})
	}
	here := l.get(p)
	if !l.b.env.Listener.Soaking(l.place(p, here), &changes) || l.get(p) != here {
		return
	}
	was := make([]state, len(changes))
	for i, c := range changes {
		was[i] = l.get(c.Pos)
	}
	for i, c := range changes {
		s := l.get(c.Pos)
		if s != was[i] && t.Liquid(s) != block.Water { // somebody has put something else there
			continue
		}
		if c.State == block.Air && l.kind(s).is(waterPlant) {
			l.spoil(&Broken{Pos: c.Pos, State: s}, c.State, notify)
			continue
		}
		l.swap(c.Pos, s, c.State, notify) // a sponge that was just placed hears of the first one while it is dry, and soaks once more, as on Paper
	}
	if l.get(p) == here {
		l.set(p, l.b.known.wetSponge, 0)
		l.sound(p, l.b.sounds.SpongeAbsorb, 1, 1, 0)
	}
}

func placedWetSponge(l *level, p pos, _, _ state, _ bool) {
	if l.hot(p) {
		l.set(p, l.b.known.sponge, notify)
		l.happen(p, "PARTICLES_WATER_EVAPORATING", 0, 0)
		l.sound(p, l.b.sounds.SpongeDry, 1, (1+l.b.rand.Float32()*0.2)*0.7, 0)
	}
}

func (l *level) runFluid(t world.ScheduledTick) {
	s := l.get(t.Pos)
	if f := l.b.table.Fluid(s); f.Fluid == t.Target && f.Amount > 0 {
		l.spreadFluid(t.Pos, s)
	}
}
