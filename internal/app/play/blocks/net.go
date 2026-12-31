package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Wires says how redstone wires tell others about a new power.
type Wires struct {
	Quick    bool // a whole net of them changes at once, and each neighbour hears of it once
	Inward   bool // the wires that are the furthest away speak first
	Vertical bool // each speaks up and down before it speaks to its sides
}

// node is a wire of a net while the net finds its new power.
type node struct {
	at       pos
	state    state
	old, now int8
	way      face // in which the power flows
	outer    int8 // power that does not come from wires, once asked
	asked    bool
	held     bool // it keeps its power, whatever comes
}

// net is what one change of a wire needs. Such changes may cause each other.
type net struct {
	nodes  []node
	losses []int
	gains  []int
	places register // of the nodes
	levels [fullPower + 1][]int
	told   register
}

func (l *level) takeNet() *net {
	if n := len(l.nets); n > 0 {
		x := l.nets[n-1]
		l.nets = l.nets[:n-1]
		return x
	}
	return &net{}
}

const largestNet = 4096 // wires of one that is kept for the next change

func (l *level) returnNet(x *net) {
	if len(x.nodes) > largestNet {
		return
	}
	x.places.clear()
	x.told.clear()
	x.nodes = x.nodes[:0]
	l.nets = append(l.nets, x)
}

func (x *net) add(at pos, s state, power int, way face) int {
	i := len(x.nodes)
	x.places.add(at, int32(i))
	x.nodes = append(x.nodes, node{at: at, state: s, old: int8(power), way: way})
	return i
}

func (x *net) raise(i, power int) {
	x.nodes[i].now = int8(power)
	x.levels[power] = append(x.levels[power], i)
}

// link is a wire next to another one, and the way there.
type link struct {
	at    pos
	state state
	way   face
}

// fedFrom returns the wires that give power to the one at p, and fed those that get some from it.
func (l *level) fedFrom(p pos, dst []link) []link {
	roofed := l.roofed(p)
	for _, side := range block.Sides {
		at := block.Next(p, side)
		beside := l.get(at)
		if l.kind(beside).is(wire) {
			dst = append(dst, link{at, beside, side})
		}
		next := geom.Down
		if l.b.table.Any(beside, registry.Conducts) {
			if roofed {
				continue
			}
			next = geom.Up
		}
		at = block.Next(at, next)
		if s := l.get(at); l.kind(s).is(wire) {
			dst = append(dst, link{at, s, side})
		}
	}
	return dst
}

func (l *level) fed(p pos, dst []link) []link {
	raised, open := l.b.table.Any(l.get(block.Next(p, geom.Down)), registry.Conducts), !l.roofed(p)
	for _, side := range block.Sides {
		at := block.Next(p, side)
		beside := l.get(at)
		if l.kind(beside).is(wire) {
			dst = append(dst, link{at, beside, side})
		}
		if under := block.Next(at, geom.Down); raised && !l.b.table.Any(beside, registry.Conducts) {
			if s := l.get(under); l.kind(s).is(wire) {
				dst = append(dst, link{under, s, side})
			}
		}
		if over := block.Next(at, geom.Up); open {
			if s := l.get(over); l.kind(s).is(wire) {
				dst = append(dst, link{over, s, side})
			}
		}
	}
	return dst
}

// outerPower returns the power that a wire gets from everything outside a net.
func (l *level) outerPower(x *net, p pos) int {
	if i := l.knotAt(p); l.knots.list[i].knows&feeders != 0 || l.greet(i) {
		k := &l.knots.list[i]
		l.lookOutside(k)
		n := k.most
		for _, j := range k.from[:k.links] {
			if wire := &l.knots.list[j]; wire.power > n && x.places.find(wire.at) < 0 {
				n = wire.power - 1
			}
		}
		return int(n)
	}
	l.mute = true
	n := l.supply(p)
	l.mute = false
	if n == fullPower {
		return n
	}
	var room [12]link
	for _, from := range l.fedFrom(p, room[:0]) {
		if x.places.find(from.at) < 0 {
			n = max(n, l.b.table.Get(from.state, block.Power)-1)
		}
	}
	return n
}

// flowsFrom guesses in which way the power of the first wire of a net flows.
func (l *level) flowsFrom(p pos) face {
	l.mute = true
	defer func() { l.mute = false }()
	for _, side := range block.Sides {
		if l.weak(block.Next(p, side), block.Opposite(side)) > 0 {
			return block.Opposite(side)
		}
	}
	return geom.West
}

// updateNet gives all wires their power that depend on the one at p, and tells everybody around once.
func (l *level) updateNet(p pos, s state) {
	t := l.b.table
	old := t.Get(s, block.Power)
	if l.strengthOf(p) == old {
		return
	}
	x := l.takeNet()
	defer l.returnNet(x)
	var room [12]link

	// What may live from the power that has gone starts anew.
	x.add(p, s, old, l.flowsFrom(p))
	for i := 0; i < len(x.nodes); i++ {
		n := x.nodes[i]
		for _, to := range l.fed(n.at, room[:0]) {
			if x.places.find(to.at) >= 0 {
				continue
			}
			if power := t.Get(to.state, block.Power); power > 0 && power < int(n.old) {
				x.add(to.at, to.state, power, to.way)
			}
		}
	}
	for i := range x.nodes {
		if power := l.outerPower(x, x.nodes[i].at); power > 0 {
			x.raise(i, power)
		}
	}
	for power := fullPower; power > 0; {
		n := len(x.levels[power])
		if n == 0 {
			power--
			continue
		}
		i := x.levels[power][n-1]
		x.levels[power] = x.levels[power][:n-1]
		if int(x.nodes[i].now) != power {
			continue
		}
		gets := power - 1
		for _, to := range l.fed(x.nodes[i].at, room[:0]) {
			if j := int(x.places.find(to.at)); j >= 0 {
				if int(x.nodes[j].now) < gets {
					x.nodes[j].way = to.way
					x.raise(j, gets)
				}
			} else if now := t.Get(to.state, block.Power); now < gets {
				own := max(l.outerPower(x, to.at), gets)
				x.raise(x.add(to.at, to.state, now, to.way), own)
				power = max(power, own)
			}
		}
	}
	l.electrify(x, t.Block(s))
}

// electrify puts the new power of a net into the world.
func (l *level) electrify(x *net, source registry.ID) {
	bent := false // somebody else decided about a power
	for i := range x.nodes {
		if n := &x.nodes[i]; n.now != n.old && l.charged(n) {
			bent = true
		}
	}
	wires := l.settings.Wires
	for k := range x.nodes {
		if wires.Inward {
			k = len(x.nodes) - 1 - k
		}
		n := x.nodes[k]
		if n.now == n.old {
			continue
		}
		l.reshapeOthers(&n)
		around := l.hearers(n, wires.Vertical)
		for _, at := range around {
			if !x.told.add(at, 0) || x.places.find(at) >= 0 && !bent {
				continue
			}
			if l.kind(l.get(at)).update != nil || l.b.hot&Updates != 0 {
				l.tell(at, source, n.at)
			}
		}
	}
}

// charged gives a wire its new power. It reports whether somebody else decided about that.
func (l *level) charged(n *node) (bent bool) {
	was := l.b.table.Get(n.state, block.Power)
	now := l.current(n.at, n.state, was, int(n.now))
	if l.get(n.at) != n.state {
		n.now = n.old
		return true
	}
	bent = now != int(n.now)
	if n.now = int8(now); now != was {
		n.state = l.fit(n.at, l.b.table.With(n.state, block.Power, now), geom.North, l.get(block.Next(n.at, geom.North)))
		l.set(n.at, n.state, rigid)
	}
	return bent
}

// reshapeOthers fits all neighbours of a wire to it that are none themselves.
func (l *level) reshapeOthers(n *node) {
	for _, side := range shapeOrder {
		if at := block.Next(n.at, side); !l.kind(l.get(at)).is(wire) {
			l.reshapeOne(at, block.Opposite(side), n.state, 0, deepest)
		}
	}
}

// hearers returns the places whose power can depend on a wire, in the order in which they hear of it.
func (l *level) hearers(n node, vertical bool) (list [24]pos) {
	left, right := block.Left(n.way), block.Right(n.way)
	order := [6]face{n.way, block.Opposite(n.way), left, right, geom.Down, geom.Up}
	if vertical {
		order = [6]face{geom.Down, geom.Up, n.way, block.Opposite(n.way), left, right}
	}
	i := 0
	for _, side := range order {
		list[i] = block.Next(n.at, side)
		i++
	}
	for a, first := range order {
		for _, second := range order[a:] {
			if second == block.Opposite(first) {
				continue
			}
			list[i] = block.Next(block.Next(n.at, first), second)
			i++
		}
	}
	return list
}
