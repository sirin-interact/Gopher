package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// flow holds what fluids need while they look for their way.
type flow struct {
	spots  [searchSize * searchSize]spot // what is known of the places around, by dx and dz
	marked []int16
	queue  [searchSize * searchSize]wave
}

// spot is what one search for holes has found out about a place.
type spot struct {
	state  state
	read   bool // state and loaded are known
	loaded bool
	hole   uint8 // unseen, seenHole or seenFloor
	asked  bool  // room is known
	room   bool  // the fluid runs into what is here, wherever it comes from
	side   uint8 // the last side of the fluid from which a way led here, counted from 1
}

// wave is a place that a fluid gets to on its way to a hole.
type wave struct {
	at    pos
	spot  int16
	steps int8
}

const (
	farthestHole = 4
	searchSize   = 2*farthestHole + 3 // one more than the search on each side
	noHole       = 1000
)

// nature is how a fluid moves in one level.
type nature struct {
	liquid block.Liquid
	delay  int32
	thins  int // by every block
	search int // how far it looks for a hole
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
	return !t.In(s, l.b.tags.FluidDams) && !l.kind(s).is(portal|waterPlant|cane)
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
	if !f.Source && l.kind(s).is(liquid) {
		next := l.levelAt(p, s, &n)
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
	l.flowFrom(p, s, &n)
}

// levelAt returns the state a fluid that is fed by its neighbours has at p, or air.
func (l *level) levelAt(p pos, here state, n *nature) state {
	t := l.b.table
	highest, sources := 0, 0
	for _, side := range block.Sides {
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

func (l *level) flowFrom(p pos, s state, n *nature) {
	t := l.b.table
	f := t.Fluid(s)
	if f.Amount == 0 {
		return
	}
	down := block.Next(p, geom.Down)
	under := l.get(down)
	if l.loaded(down) && l.inside(down) && l.takes(under, n.liquid, geom.Down, false) && l.passes(s, under, geom.Down) {
		l.flowTo(p, s, down, under, geom.Down, l.flowing(n.liquid, 8, true), n)
		if l.sourcesBeside(p, n.liquid) >= 3 {
			l.flowSideways(p, s, n)
		}
		return
	}
	if f.Source || !l.isHole(s, under, n.liquid) {
		l.flowSideways(p, s, n)
	}
}

func (l *level) sourcesBeside(p pos, kind block.Liquid) (n int) {
	for _, side := range block.Sides {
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

func (l *level) flowSideways(p pos, s state, n *nature) {
	f := l.b.table.Fluid(s)
	amount := int(f.Amount) - n.thins
	if f.Falling {
		amount = 7
	}
	if amount <= 0 {
		return
	}
	ways := l.ways(p, s, n)
	for i, side := range block.Sides {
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

// ways returns the sides to which a fluid flows, one bit for each entry of block.Sides: those with the shortest way to
// a hole, or all of them.
func (l *level) ways(p pos, s state, n *nature) (ways uint8) {
	best := noHole
	for i, side := range block.Sides {
		at := block.Next(p, side)
		here := &l.flow.spots[l.spot(p, at)]
		beside := here.state
		if !here.loaded || !l.runs(s, beside, side, n.liquid) && !l.soaks(s, at, beside, side, n) {
			continue
		}
		distance := 0
		if !l.holeAt(p, at, beside, n.liquid) {
			distance = l.slope(p, at, uint8(i+1), block.Opposite(side), n)
		}
		if distance < best {
			best, ways = distance, 0
		}
		if distance == best {
			ways |= 1 << i
		}
	}
	for _, i := range l.flow.marked {
		l.flow.spots[i] = spot{}
	}
	l.flow.marked = l.flow.marked[:0]
	return ways
}

// runs reports whether a fluid moves sideways into a state while it looks for a hole.
func (l *level) runs(from, to state, side face, kind block.Liquid) bool {
	t := l.b.table
	return !(t.Liquid(to) == kind && t.Fluid(to).Source) && l.admitsRunning(to, kind) && l.passes(from, to, side)
}

func (l *level) admitsRunning(s state, kind block.Liquid) bool {
	return l.b.table.Liquid(s) == kind || l.admits(s, kind, false)
}

// soaks reports whether a block that can be waterlogged stands between sources that fill it.
func (l *level) soaks(from state, p pos, s state, side face, n *nature) bool {
	return n.rule && l.admits(s, n.liquid, true) && l.b.table.Has(s, block.Waterlogged) && l.passes(from, s, side) && l.b.table.Fluid(l.levelAt(p, s, n)).Source
}

const (
	unseen uint8 = iota
	seenHole
	seenFloor
)

// spot returns where the search of the fluid at from keeps what it knows about a place, which it reads from the world
// only once.
func (l *level) spot(from, at pos) int16 {
	i := int16((at.X-from.X+farthestHole+1)*searchSize + at.Z - from.Z + farthestHole + 1)
	if v := &l.flow.spots[i]; !v.read {
		v.state, v.loaded, v.read = l.get(at), l.loaded(at), true
		l.flow.marked = append(l.flow.marked, i)
	}
	return i
}

// holeAt remembers for one search which places have a hole below.
func (l *level) holeAt(from, at pos, s state, kind block.Liquid) bool {
	v := &l.flow.spots[l.spot(from, at)]
	if v.hole == unseen {
		v.hole = seenFloor
		if l.isHole(s, l.get(block.Next(at, geom.Down)), kind) {
			v.hole = seenHole
		}
	}
	return v.hole == seenHole
}

// roomAt is the part of runs that does not depend on where the fluid comes from, remembered for one search.
func (l *level) roomAt(v *spot, kind block.Liquid) bool {
	if !v.asked {
		t := l.b.table
		v.asked, v.room = true, !(t.Liquid(v.state) == kind && t.Fluid(v.state).Source) && l.admitsRunning(v.state, kind)
	}
	return v.room
}

// slope returns how many steps it is from at, which is beside from, to the next hole, without a first step back. It
// goes through the places around in rings, so that each of them is looked at once however many ways lead there. A way
// that turns back is never the shortest one, which is why this finds what trying every way would.
func (l *level) slope(from, at pos, mark uint8, back face, n *nature) int {
	f := &l.flow
	first := l.spot(from, at)
	f.spots[first].side = mark
	f.queue[0] = wave{at: at, spot: first}
	for head, tail := 0, 1; head < tail; head++ {
		w := f.queue[head]
		here := f.spots[w.spot].state
		for _, side := range block.Sides {
			if w.steps == 0 && side == back {
				continue
			}
			next := block.Next(w.at, side)
			i := l.spot(from, next)
			v := &f.spots[i]
			if !v.loaded || !l.roomAt(v, n.liquid) || !l.passes(here, v.state, side) {
				continue
			}
			if l.holeAt(from, next, v.state, n.liquid) {
				return int(w.steps) + 1
			}
			if int(w.steps)+1 < n.search && v.side != mark {
				v.side = mark
				f.queue[tail] = wave{at: next, spot: i, steps: w.steps + 1}
				tail++
			}
		}
	}
	return noHole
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
	if !t.Any(there, registry.Air) {
		if n.liquid == block.Lava {
			l.fizz(to)
		} else {
			l.oust(&Broken{Pos: to, State: there, Entity: l.entity(to)}, from, next, notify)
			return
		}
	}
	if l.get(to) != there {
		return
	}
	l.set(to, next, notify)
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

// randomLava sets things above lava on fire.
func randomLava(l *level, p pos, _ state) {
	if l.b.table.Liquid(l.get(p)) != block.Lava || !l.fireSpreads(p) {
		return
	}
	r := l.b.rand
	ignite := func(at pos) {
		if fire := l.fireAt(at); l.b.env.Listener.Igniting(l.place(at, l.get(at)), ByLava, nil, p) && l.air(at) {
			l.set(at, fire, notify)
		}
	}
	if up := r.IntN(3); up > 0 {
		at := p
		for range up {
			at = block.Add(at, r.Int32N(3)-1, 1, r.Int32N(3)-1)
			s, ok := l.world.Get(at)
			switch {
			case !ok:
				return
			case l.b.table.Any(s, registry.Air):
				if l.lavaIgnites(at) {
					ignite(at)
					return
				}
			case l.b.table.In(s, l.b.tags.StopsLavaFire):
				return
			}
		}
		return
	}
	for range 3 {
		at := block.Add(p, r.Int32N(3)-1, 0, r.Int32N(3)-1)
		if s, ok := l.world.Get(at); !ok {
			return
		} else if above := block.Next(at, geom.Up); l.air(above) && l.b.table.Any(s, registry.IgnitedByLava) {
			ignite(above)
		}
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
		if !l.kind(s).is(bubbles) && !(l.kind(s).is(liquid) && t.Liquid(s) == block.Water && t.Fluid(s).Source) {
			return
		}
		to := k.water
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

func tickBubbles(l *level, p pos, _ state) { l.bubble(p, l.get(block.Next(p, geom.Down))) }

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
	for i := 0; i < len(queue) && len(queue) <= spongeHolds+1; i++ {
		from := queue[i]
		if from.far >= spongeReach {
			continue
		}
		for side := geom.Down; side <= geom.East && len(queue) <= spongeHolds+1; side++ {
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
	// The sponge is wet before the water goes, or the missing water would let it soak again.
	l.set(p, l.b.known.wetSponge, 0)
	for i, c := range changes {
		s := l.get(c.Pos)
		if s != was[i] && t.Liquid(s) != block.Water { // somebody has put something else there
			continue
		}
		if c.State == block.Air && l.kind(s).is(waterPlant) {
			l.spoil(&Broken{Pos: c.Pos, State: s}, c.State, notify)
			continue
		}
		l.swap(c.Pos, s, c.State, notify)
	}
	l.sound(p, l.b.sounds.SpongeAbsorb, 1, 1, 0)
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
