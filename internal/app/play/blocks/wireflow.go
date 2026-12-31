package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// With the redstone experiment, power flows through wires from the one that heard of a change outwards. Each tells its neighbours
// once, in an order that follows the flow and not the coordinates.

// flowFeature turns this on.
const flowFeature = "minecraft:redstone_experiments"

func (l *level) anyWay(p pos) face {
	return block.Sides[l.b.rand.IntN(len(block.Sides))]
}

// around returns all sides in the order in which power that flows in some way reaches them.
func around(way face) *[6]face {
	return &[6]face{block.Opposite(way), way, block.Left(way), block.Right(way), geom.Down, geom.Up}
}

// wayTo returns in which way the power enters the wire at p after a change at from: away from there, or, for one above or
// below, the way that the source faces.
func (l *level) wayTo(p, from pos, lean face) face {
	for _, side := range block.Sides {
		if block.Next(from, side) == p {
			return side
		}
	}
	if lean < noFace && block.Horizontal(lean) {
		return lean
	}
	return l.anyWay(p)
}

// flowOn gives the wire at p its power, and all wires that depend on it.
func (l *level) flowOn(p pos, s state) {
	if old := l.b.table.Get(s, block.Power); l.wireStrength(p) != old {
		l.course(p, s, old, l.way, false)
	}
}

// flowOff lets the wires know that the one at p has gone.
func (l *level) flowOff(p pos, s state) {
	if old := l.b.table.Get(s, block.Power); old > 0 {
		l.course(p, s, old, l.anyWay(p), true)
	}
}

func (l *level) course(p pos, s state, old int, way face, gone bool) {
	x := l.takeNet()
	defer l.returnNet(x)
	x.add(p, s, old, way)
	x.nodes[0].now, x.nodes[0].held = int8(old), gone
	power := int8(0)
	if !gone {
		power = l.powerNow(x, 0)
	}
	l.trail(x, 0, power)

	how, source := byWire, l.b.table.Block(s)
	for again := true; again; {
		again = false
		for i := 0; i < len(x.nodes); i++ {
			n := &x.nodes[i]
			if n.held || int(n.now) == l.b.table.Get(n.state, block.Power) {
				continue
			}
			if plan := n.now; l.charged(n) {
				// Somebody else decided about its power. It keeps that, and those that depend on it follow.
				again, power, n.now, n.held = true, n.now, plan, true
				if now := l.get(n.at); now != n.state {
					how, power, n.state = 0, 0, now
					if l.kind(now).is(wire) {
						power = int8(l.b.table.Get(now, block.Power))
					}
					n.old = power
				}
				l.trail(x, i, power)
				n = &x.nodes[i]
			}
			if n.now != n.old {
				l.reshapeOthers(n)
			}
		}
	}
	for i := range x.nodes {
		n := &x.nodes[i]
		if n.now == n.old || gone && i == 0 {
			continue
		}
		for _, side := range around(n.way)[:5] {
			way := n.way
			if side != geom.Down {
				if way = side; !l.b.table.Is(n.state, block.SideProperty(side)) {
					continue
				}
			}
			at := block.Next(n.at, side)
			l.inform(at, source, n.at, how)
			if !l.b.table.Any(l.get(at), registry.Conducts) {
				continue
			}
			for _, next := range around(way) {
				if next != block.Opposite(side) {
					l.inform(block.Next(at, next), source, at, how)
				}
			}
		}
	}
}

// trail gives a wire of a net some power. It finds that of all wires that depend on it, the order in which the news reaches them, and
// the way in which it enters each. First all that hang on less power lose theirs, then what is left spreads anew.
func (l *level) trail(x *net, first int, power int8) {
	x.losses, x.gains = x.losses[:0], x.gains[:0]
	n := &x.nodes[first]
	if power < n.now {
		n.now = 0
		x.losses = append(x.losses, first)
	}
	if power > 0 {
		x.gains = append(x.gains, first)
	}
	if n.held {
		n.now = power
	}
	for i := 0; i < len(x.losses); i++ {
		l.pass(x, x.losses[i], func(j int) {
			power := l.powerNow(x, j)
			if power >= x.nodes[j].now {
				return
			}
			x.nodes[j].now = 0
			x.losses = append(x.losses, j)
			if power > 0 {
				x.gains = append(x.gains, j)
			}
		})
	}
	for i := 0; i < len(x.gains); i++ {
		j := x.gains[i]
		if n := &x.nodes[j]; !n.held {
			n.now = max(n.now, l.powerNow(x, j))
		}
		l.pass(x, j, func(j int) {
			if power := l.powerNow(x, j); power > x.nodes[j].now {
				x.nodes[j].now = power
				x.gains = append(x.gains, j)
			}
		})
	}
}

// pass visits the wires around one of a net that may change, in the order in which its power reaches them.
func (l *level) pass(x *net, i int, visit func(j int)) {
	n, open := x.nodes[i], !l.roofed(x.nodes[i].at)
	for _, rise := range [...]face{noFace, geom.Down, geom.Up} {
		for _, side := range around(n.way)[:4] {
			at := block.Next(n.at, side)
			if rise == geom.Up && !open || rise == geom.Down && l.b.table.Any(l.get(at), registry.Conducts) {
				continue
			}
			if rise != noFace {
				at = block.Next(at, rise)
			}
			s := l.get(at)
			if !l.kind(s).is(wire) {
				continue
			}
			j, known := x.places[at]
			if !known {
				power := l.b.table.Get(s, block.Power)
				j = x.add(at, s, power, side)
				x.nodes[j].now = int8(power)
			}
			if !x.nodes[j].held {
				visit(j)
			}
		}
	}
}

// powerNow returns what a wire of a net gets while the news still travels.
func (l *level) powerNow(x *net, i int) int8 {
	n := &x.nodes[i]
	if !n.asked {
		l.mute = true
		n.asked, n.outer = true, int8(l.supply(n.at))
		l.mute = false
	}
	power := int(n.outer)
	var room [12]link
	for _, from := range l.fedFrom(n.at, room[:0]) {
		if j, known := x.places[from.at]; known {
			power = max(power, int(x.nodes[j].now)-1)
		} else {
			power = max(power, l.b.table.Get(from.state, block.Power)-1)
		}
	}
	return int8(power)
}

// inform is tell for the news of a flow.
func (l *level) inform(p pos, source registry.ID, from pos, how change) {
	if k := l.kind(l.get(p)); k.update != nil && !(k.is(wire) && how&byWire != 0) || l.b.hot&Updates != 0 {
		l.enqueue(update{kind: updateOne, lean: noFace, how: how, at: p, from: from, block: source})
	}
}
