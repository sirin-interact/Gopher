package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A redstone wire tells everybody up to two blocks away about each new power, and every wire that hears of it looks at all blocks around it again.
// Nearly always these are the ones from the last time. So wires remember them in knots until one of them changes, and so do lamps, pistons and
// all others that hear of a wire. Everything still happens as often as without knots and in the same order, because machines depend on that. Only
// looks that find nothing new are spared.

// lore is what a knot knows of the blocks around it.
type lore uint8

const (
	minded  lore = 1 << iota // the world tells when they change
	outside                  // the power that comes from everything but wires
	inlets                   // the wires that give power to whatever is here
	feeders                  // of a wire: those that it gets its power from, and whether it stands
	form                     // where it should go
	hearers                  // who has to know when its power changes
)

// knot is a place with all that is known of the blocks around it. There is a wire, or something that hears of one.
type knot struct {
	at     pos
	state  state // what the world has here
	power  int8
	knows  lore
	stands bool
	formed bool    // it goes where it should
	goes   sides   // where that is
	leans  bool    // outer comes from block entities too
	outer  [6]int8 // through each side
	most   int8    // of them
	links  uint8
	kept   uint32 // Blocks.kept when outer was found
	busy   int32  // how many of its changes still spread. Until then its hearers stay
	from   [8]int32
	kin    []int32 // the wires that fit their form to it
	slants []slant // those of them that are a step up or down
	calls  []call
	inlets []inlet
}

// inlet is a wire that gives power to a place, maybe through a block.
type inlet struct {
	knot int32
	way  face // where the wire has to go for this
	door face // the side of the place at which the power arrives
}

// slant is a wire a step up or down and the side at which it sees the other.
type slant struct {
	at   pos
	side face
}

// call is somebody who hears of a new power. All others at the steps between do nothing about it.
type call struct {
	at   pos
	knot int32
	wire bool
	step uint8 // when it is his turn: first come the slants, the six sides and the slants again, which fit their shape, then the places of telling
}

const (
	knotReach = 2       // blocks from a wire to all that it depends on
	mostKnots = 1 << 15 // that are kept for the next change
	telling   = 7 * 6   // the neighbours of a wire and of each of its neighbours
)

// nearby are the ways to all places that a knot knows.
var nearby = func() (list [25]pos) {
	n := 0
	for far := int32(0); far <= knotReach; far++ {
		for x := -far; x <= far; x++ {
			for y := -far; y <= far; y++ {
				for z := -far; z <= far; z++ {
					if max(x, -x)+max(y, -y)+max(z, -z) == far {
						list[n] = pos{X: x, Y: y, Z: z}
						n++
					}
				}
			}
		}
	}
	return list
}()

// knots holds the knots of a level.
type knots struct {
	list    []knot
	places  register
	latest  map[geom.ChunkPos]int32 // one more than the number of the newest in each chunk
	before  []int32                 // for each one the same of the one before it in its chunk
	writing bool                    // a wire of them changes
}

// find returns the knot at a place, or -1.
func (z *knots) find(p pos) int32 { return z.places.find(p) }

// clear forgets all knots. None of them may be busy.
func (z *knots) clear() {
	z.places.clear()
	clear(z.latest)
	z.list = z.list[:0]
}

// knotAt returns the knot at a place.
func (l *level) knotAt(p pos) int32 {
	if i := l.knots.find(p); i >= 0 {
		return i
	}
	return l.tie(p, l.get(p))
}

// tie returns the knot at a place where the world has s now. It is wrong to call it with a state that somebody has read before he changed something.
func (l *level) tie(p pos, s state) int32 {
	z := &l.knots
	i, n := z.find(p), len(z.list)
	if i < 0 {
		i = int32(n)
		z.places.add(p, i)
		if z.latest == nil {
			z.latest = map[geom.ChunkPos]int32{}
		}
		before := z.latest[p.Chunk()]
		z.latest[p.Chunk()], z.before = i+1, append(z.before[:n], before)
		if n < cap(z.list) {
			z.list = z.list[:n+1] // with the slices of an earlier one
			old := &z.list[n]
			*old = knot{at: p, kin: old.kin[:0], slants: old.slants[:0], calls: old.calls[:0], inlets: old.inlets[:0]}
		} else {
			z.list = append(z.list, knot{at: p})
		}
	}
	k := &z.list[i]
	k.state, k.power = s, int8(l.b.table.Get(s, block.Power))
	return i
}

// mindful returns what the world has to tell the knots.
func (l *level) mindful() world.Mindful { return world.Mindful{Changed: l.retie, Lost: l.untie} }

// untie lets the knots in and near a chunk ask anew about everything. It only looks at those of the chunk and the ones next to it, because
// this happens for every chunk of a large machine that is unloaded, and for every section that an editor fills.
func (l *level) untie(c geom.ChunkPos) {
	z := &l.knots
	if len(z.list) == 0 {
		return
	}
	for side := range int32(9) {
		near := geom.ChunkPos{X: c.X + side%3 - 1, Z: c.Z + side/3 - 1}
		for i := z.latest[near]; i > 0; i = z.before[i-1] {
			k := &z.list[i-1]
			low, high := block.Add(k.at, -knotReach, 0, -knotReach).Chunk(), block.Add(k.at, knotReach, 0, knotReach).Chunk()
			if low.X <= c.X && c.X <= high.X && low.Z <= c.Z && c.Z <= high.Z {
				k.knows = 0
			}
		}
	}
}

// retie lets the knots near a changed block forget what is not true any more.
func (l *level) retie(p pos, before, after state) {
	z := &l.knots
	if z.writing || len(z.list) == 0 {
		return
	}
	x, y := &l.b.signals[before], &l.b.signals[after]
	if i := z.find(p); i >= 0 {
		k := &z.list[i]
		if k.state = after; y.about&threads != 0 {
			k.power = int8(l.b.table.Get(after, block.Power))
		}
		if x.frame != y.frame {
			k.knows &= minded
		}
	}
	switch {
	case x.about&y.about&threads != 0: // what it gives and where it goes is only known to itself
	case x.frame == y.frame:
		l.recharge(p, x.weak^y.weak, x.strong^y.strong)
	default:
		for _, d := range nearby {
			z.forget(block.Add(p, d.X, d.Y, d.Z), ^minded)
		}
	}
}

func (z *knots) forget(p pos, what lore) {
	if i := z.find(p); i >= 0 {
		z.list[i].knows &^= what
	}
}

// recharge lets the knots around p look for power again that got some from there, or get some now, at the sides that are not 0.
func (l *level) recharge(p pos, weak, strong uint32) {
	z := &l.knots
	if len(z.list) == 0 {
		return
	}
	for side := geom.Down; (weak|strong)>>(4*side) != 0; side++ {
		at := block.Next(p, side)
		if atSide(weak, side) != 0 {
			z.forget(at, outside)
		}
		if atSide(strong, side) != 0 && l.b.signals[l.get(at)].about&conducts != 0 {
			for way := geom.Down; way <= geom.East; way++ {
				z.forget(block.Next(at, way), outside)
			}
		}
	}
}

// mind makes sure that a knot hears of all changes around it. It is false when it cannot remember anything.
func (l *level) mind(i int32) bool {
	k := &l.knots.list[i]
	if k.knows&minded == 0 && l.world.Mind(k.at, knotReach) {
		k.knows = minded
	}
	return k.knows&minded != 0
}

// greet finds the wires that give power to the one of a knot. It is false when that cannot be remembered.
func (l *level) greet(i int32) bool {
	if !l.mind(i) {
		return false
	}
	z := &l.knots
	p, s := z.list[i].at, l.get(z.list[i].at)
	if !l.kind(s).is(wire) {
		return false
	}
	var room [12]link
	var from [8]int32
	links := l.fedFrom(p, room[:0])
	for n, x := range links {
		from[n] = l.tie(x.at, x.state)
	}
	k := &z.list[l.tie(p, s)]
	k.from, k.links, k.stands = from, uint8(len(links)), wireStands(l, p, s)
	k.knows |= feeders
	return true
}

// tension returns the power that the wire of a knot should have, like wireStrength. ok is false when nobody knows.
func (l *level) tension(i int32) (power int8, ok bool) {
	if l.knots.list[i].knows&feeders == 0 && !l.greet(i) {
		return 0, false
	}
	k := &l.knots.list[i]
	if !k.stands {
		return 0, false
	}
	l.lookOutside(k)
	power = k.most
	for _, j := range k.from[:k.links] {
		power = max(power, l.knots.list[j].power-1)
	}
	return power, true
}

// lookOutside finds the power that arrives at each side of a knot from everything but wires.
func (l *level) lookOutside(k *knot) {
	if k.knows&outside != 0 && (!k.leans || k.kept == l.b.kept) {
		return
	}
	mute := l.mute
	l.mute, l.leans, k.most = true, 0, 0
	for side := range k.outer {
		k.outer[side] = int8(l.weak(block.Next(k.at, face(side)), block.Opposite(face(side))))
		k.most = max(k.most, k.outer[side])
	}
	l.mute = mute
	k.leans, k.kept = l.leans&keeps != 0, l.b.kept
	if l.leans&restless == 0 {
		k.knows |= outside
	}
}

// connect finds the wires that give power to a place, whichever way they go now. It is false when they cannot be remembered.
func (l *level) connect(i int32) bool {
	if !l.mind(i) {
		return false
	}
	p, list := l.knots.list[i].at, l.knots.list[i].inlets[:0]
	for door := geom.Down; door <= geom.East; door++ {
		at := block.Next(p, door)
		beside := l.get(at)
		about := l.b.signals[beside].about
		if about&threads != 0 && door != geom.Down {
			list = append(list, inlet{l.tie(at, beside), block.Opposite(door), door})
		}
		if about&conducts == 0 {
			continue
		}
		for side := geom.Up; side <= geom.East; side++ { // a wire gives nothing to the block above it
			other := block.Next(at, side)
			if s := l.get(other); l.b.signals[s].about&threads != 0 {
				list = append(list, inlet{l.tie(other, s), block.Opposite(side), door})
			}
		}
	}
	k := &l.knots.list[i]
	k.inlets = list
	k.knows |= inlets
	return true
}

// arrives returns the strongest power that comes to p through some of its sides.
func (l *level) arrives(p pos, doors sides) int {
	if i := l.knots.find(p); i >= 0 && !l.mute && (l.knots.list[i].knows&inlets != 0 || l.connect(i)) {
		k := &l.knots.list[i]
		l.lookOutside(k)
		n := int8(0)
		for side, power := range k.outer {
			if doors.has(face(side)) {
				n = max(n, power)
			}
		}
		for x := range k.inlets {
			x := l.knots.list[i].inlets[x] // finding a form may move the list
			if wire := &l.knots.list[x.knot]; wire.power > n && doors.has(x.door) && (x.way == geom.Down || l.leads(x.knot, x.way)) {
				n = l.knots.list[x.knot].power
			}
		}
		return int(n)
	}
	n := 0
	for side := geom.Down; side <= geom.East && n < fullPower; side++ {
		if doors.has(side) {
			n = max(n, l.weak(block.Next(p, side), block.Opposite(side)))
		}
	}
	return n
}

// heeds reports whether a new power of a wire at a side may do something to the shape of a block.
func (l *level) heeds(s state, side face) bool {
	k := l.kind(s)
	switch {
	case l.b.table.Liquid(s) != block.Dry, k.stands != nil && k.needs.has(side):
		return true
	case k.is(observer):
		return side == l.b.table.Facing(s)
	case k.is(diode) && !k.is(comparator):
		return block.Horizontal(side) && block.AxisOf(side) != block.AxisOf(l.b.table.Facing(s))
	}
	return k.shape != nil
}

// enlist finds everybody who hears of a new power of a wire. It is false while those of an earlier change are still needed.
func (l *level) enlist(i int32) bool {
	k := &l.knots.list[i]
	if k.busy > 0 {
		return false
	}
	p, s, t := k.at, k.state, l.b.table
	kin, slants, calls := k.kin[:0], k.slants[:0], k.calls[:0]
	for _, side := range block.Sides {
		at := block.Next(p, side)
		if !t.Is(s, block.SideProperty(side)) || l.kind(l.get(at)).is(wire) {
			continue
		}
		for _, way := range [2]face{geom.Down, geom.Up} {
			other := block.Next(at, way)
			if there := l.get(other); l.kind(there).is(wire) {
				kin, slants = append(kin, l.tie(other, there)), append(slants, slant{other, block.Opposite(side)})
			}
		}
	}
	step, heeded := uint8(len(slants)), false
	for _, side := range shapeOrder {
		at := block.Next(p, side)
		there := l.get(at)
		if l.kind(there).is(wire) && block.Horizontal(side) {
			j := l.tie(at, there)
			if kin = append(kin, j); heeded {
				calls = append(calls, call{at, j, true, step})
			}
		} else if l.heeds(there, block.Opposite(side)) {
			calls, heeded = append(calls, call{at, -1, false, step}), true
		}
		step++
	}
	for n, x := range slants {
		if heeded { // he may have changed something for them
			calls = append(calls, call{x.at, kin[n], true, step})
		}
		step++
	}
	for _, centre := range scattered(p) {
		for _, side := range updateOrder {
			at := block.Next(centre, side)
			if there := l.get(at); l.kind(there).update != nil {
				calls = append(calls, call{at, l.tie(at, there), l.kind(there).is(wire), step})
			}
			step++
		}
	}
	k = &l.knots.list[i]
	k.kin, k.slants, k.calls = kin, slants, calls
	k.knows |= hearers
	return true
}

// inForm reports whether a wire goes where it should.
func (l *level) inForm(i int32) bool {
	if l.knots.list[i].knows&form != 0 {
		return l.knots.list[i].formed
	}
	if l.knots.list[i].knows&feeders == 0 && !l.greet(i) {
		return false
	}
	k := &l.knots.list[i]
	right := l.wireForm(k.at, k.state)
	k.formed, k.goes = right == k.state, 0
	for _, side := range block.Sides {
		if l.b.table.Is(right, block.SideProperty(side)) {
			k.goes |= 1 << side
		}
	}
	k.knows |= form
	return k.formed
}

// leads reports whether the wire of a knot should go to a side.
func (l *level) leads(i int32, side face) bool {
	l.inForm(i)
	if k := &l.knots.list[i]; k.knows&form != 0 {
		return k.goes>>side&1 != 0
	}
	at := l.knots.list[i].at
	return l.b.table.Is(l.wireForm(at, l.get(at)), block.SideProperty(side))
}

// formOf is wireForm for a wire that may have a knot.
func (l *level) formOf(p pos, s state) state {
	if i := l.knots.find(p); i >= 0 && l.knots.list[i].state == s && l.inForm(i) {
		return s
	}
	return l.wireForm(p, s)
}

// adjust gives the wire of a knot the power that it should have, and tells everybody around when that is another one. It is false when the wire has
// to do that without its knot. Only a wire that reacts to a neighbour may use it.
func (l *level) adjust(i int32) bool {
	now, ok := l.tension(i)
	z := &l.knots
	if !ok || now == z.list[i].power {
		return ok
	}
	if z.list[i].knows&hearers == 0 && !l.enlist(i) {
		return false
	}
	for n := range z.list[i].kin {
		if !l.inForm(z.list[i].kin[n]) {
			return false
		}
	}
	k, q := &z.list[i], &l.updates
	each := 2*len(k.slants) + len(shapeOrder) + telling/len(updateOrder)
	if limit := l.b.env.Chained; limit >= 0 && q.count+each > limit {
		return false
	}
	was, next := k.state, l.b.table.With(k.state, block.Power, int(now))
	z.writing = true
	_, ok = l.world.Set(k.at, next)
	if z.writing = false; !ok {
		return false
	}
	k.state, k.power = next, now
	k.busy++
	p := k.at
	l.wakeAt(p)
	if d := &l.b.deed; d.by != nil && d.at == p && l.noises() {
		l.tellChange(p, was, next, l.kind(was), l.kind(next))
	}
	q.count += each
	q.fresh = append(q.fresh, update{kind: updateHearers, knot: i, at: p, beside: next, block: l.b.table.Block(next), barren: l.b.barren})
	return true
}

// rumour lets those who hear of a new power react one by one, until one of them causes something that comes first. The update at place i is the
// last one of the stack.
func (l *level) rumour(i int) {
	q := &l.updates
	u := &q.stack[i]
	for len(q.fresh) == 0 {
		k := &l.knots.list[u.knot]
		if k.knows&hearers == 0 {
			l.unravel(i)
			return
		}
		if int(u.next) == len(k.calls) {
			k.busy--
			q.stack = q.stack[:i]
			return
		}
		c := k.calls[u.next]
		u.next++
		l.b.barren = u.barren
		shapes := 2*len(k.slants) + len(shapeOrder)
		switch {
		case int(c.step) < shapes && (!c.wire || !l.inForm(c.knot)):
			shape := l.fold(u, int(c.step))
			l.reshape(&shape)
		case int(c.step) < shapes:
		case c.wire && l.adjust(c.knot):
		default:
			s := l.knots.list[c.knot].state
			if k := l.kind(s); k.update != nil {
				k.update(l, c.at, s, u.block, false)
			}
		}
	}
}

// fold returns the update of a shape that a new power causes at a step.
func (l *level) fold(u *update, step int) update {
	k := &l.knots.list[u.knot]
	x := update{kind: updateShape, barren: u.barren, depth: deepest - 1}
	if n := len(k.slants); step < n || step >= n+len(shapeOrder) {
		slant := k.slants[step%(n+len(shapeOrder))]
		x.at, x.side = slant.at, slant.side
		x.beside = l.get(block.Next(x.at, x.side))
	} else {
		side := shapeOrder[step-n]
		x.at, x.side, x.beside = block.Next(k.at, side), block.Opposite(side), u.beside
	}
	return x
}

// unravel goes on with the news of a wire without its knot, because the blocks around it are not those any more that the knot knows.
func (l *level) unravel(i int) {
	q := &l.updates
	u := q.stack[i]
	k := &l.knots.list[u.knot]
	step, shapes := 0, 2*len(k.slants)+len(shapeOrder)
	if u.next > 0 {
		step = int(k.calls[u.next-1].step) + 1
	}
	q.stack = q.stack[:i]
	centres := scattered(k.at)
	for n := len(centres) - 1; n >= 0; n-- {
		if first := step - shapes - n*len(updateOrder); first < len(updateOrder) {
			q.stack = append(q.stack, update{kind: updateAround, side: noFace, lean: noFace, next: uint8(max(first, 0)), barren: u.barren, at: centres[n], block: u.block})
		}
	}
	for n := shapes - 1; n >= step; n-- {
		q.stack = append(q.stack, l.fold(&u, n))
	}
	k.busy--
}

// knotted reports whether wires may use their knots. Listeners who are asked about every single update change too much for that, and other kinds of
// wires have their own ways.
func (l *level) knotted() bool {
	return l.b.hot&(Updates|Currents) == 0 && !l.b.directed && !l.settings.Wires.Quick
}
