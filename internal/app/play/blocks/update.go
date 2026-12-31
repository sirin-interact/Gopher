package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const noFace = geom.Face(6)

// Neighbours hear about a change in these orders. Machines depend on them.
var (
	updateOrder = [6]face{geom.West, geom.East, geom.Down, geom.Up, geom.North, geom.South}
	shapeOrder  = [6]face{geom.West, geom.East, geom.North, geom.South, geom.Down, geom.Up}
)

type updateKind uint8

const (
	updateOne updateKind = iota
	updateAround
	updateShape
)

// update is a piece of work that a change left for the neighbours.
type update struct {
	kind   updateKind
	side   face  // around: left out. shape: where the change is, seen from at
	next   uint8 // around: place in updateOrder
	lean   face  // for wires above and below, see wayTo
	how    change
	depth  int16
	barren bool // see Blocks
	at     pos
	from   pos
	beside state       // shape: the changed block
	block  registry.ID // the block that caused it
}

// updates works off chains of updates, the latest cause first. A chain never recurses, however long it is.
type updates struct {
	stack, fresh []update
	count        int
	silent       int64 // no warnings until this tick, because a machine can start such a chain again and again
}

const warnEvery = 1200 // ticks

func (l *level) enqueue(u update) {
	q := &l.updates
	u.barren = l.b.barren
	running := q.count > 0
	limit := l.b.env.Chained
	q.count++
	if limit >= 0 && q.count > limit {
		if now := l.world.Time; now >= q.silent {
			q.silent = now + warnEvery
			l.b.env.Log.Warnf("More than %d chained neighbour updates at %d, %d, %d in %s, skipping the rest", limit, u.at.X, u.at.Y, u.at.Z, l.Dim.Key)
		}
		if !running {
			q.count = 0
		}
		return
	}
	if running {
		q.fresh = append(q.fresh, u)
		return
	}
	q.stack = append(q.stack, u)
	for len(q.stack) > 0 || len(q.fresh) > 0 {
		for i := len(q.fresh) - 1; i >= 0; i-- {
			q.stack = append(q.stack, q.fresh[i])
		}
		q.fresh = q.fresh[:0]
		for len(q.fresh) == 0 && len(q.stack) > 0 {
			l.advance(len(q.stack) - 1)
		}
	}
	q.count = 0
	l.b.barren = u.barren
}

// advance does the next step of the update at place i, the last one of the stack.
func (l *level) advance(i int) {
	q := &l.updates
	u := q.stack[i]
	if q.stack[i].next++; u.kind != updateAround || int(q.stack[i].next) == len(updateOrder) {
		q.stack = q.stack[:i]
	}
	l.b.barren = u.barren
	switch u.kind {
	case updateAround:
		if side := updateOrder[u.next]; side != u.side {
			l.react(block.Next(u.at, side), &u, u.at)
		}
	case updateShape:
		l.reshape(&u)
	default:
		l.react(u.at, &u, u.from)
	}
}

// react lets the block at p answer to a change of a neighbour.
func (l *level) react(p pos, u *update, from pos) {
	s, ok := l.world.Get(p)
	if !ok {
		return
	}
	k := l.kind(s)
	if l.b.hot&Updates != 0 {
		if !l.b.env.Listener.Updating(l.place(p, s), from) {
			return
		}
		if s = l.get(p); l.kind(s) != k {
			return
		}
	}
	if l.b.directed && k.is(wire) {
		if u.how&byWire != 0 {
			return
		}
		l.way = l.wayTo(p, from, u.lean)
	}
	if k.update != nil {
		k.update(l, p, s, u.block, u.how&moved != 0)
	}
}

func (l *level) reshape(u *update) {
	s, ok := l.world.Get(u.at)
	if !ok || u.how&offWire != 0 && l.kind(s).is(wire) {
		return
	}
	l.become(u.at, s, l.fit(u.at, s, u.side, u.beside), u.how, int(u.depth))
}

// fit returns what the block at p turns into after its neighbour at a side became beside. A block stays as it is when that
// depends on a place that is not loaded.
func (l *level) fit(p pos, s state, side face, beside state) state {
	k := l.kind(s)
	if l.b.table.Liquid(s) == block.Water && !k.is(liquid) {
		l.wake(p, s)
	}
	l.fits, l.blind = true, false
	next := l.fitted(k, p, s, side, beside)
	if l.fits = false; l.blind {
		return s
	}
	return next
}

func (l *level) fitted(k *kind, p pos, s state, side face, beside state) state {
	if k.stands != nil && k.needs.has(side) && !k.stands(l, p, s) {
		if !k.slow {
			return block.Air
		}
		l.schedule(p, s, 1)
	}
	if k.shape != nil {
		return k.shape(l, p, s, side, beside)
	}
	return s
}

// settle fits a block to all its neighbours, as if they had just changed.
func (l *level) settle(p pos, s state) state {
	for _, side := range shapeOrder {
		if l.b.table.Any(s, registry.Air) {
			break
		}
		at := block.Next(p, side)
		if beside, ok := l.world.Get(at); ok {
			s = l.fit(p, s, side, beside)
		}
	}
	return s
}

// around tells all neighbours of p but the one at skip that a block changed.
func (l *level) around(p pos, source registry.ID, skip face) {
	l.aroundLeaning(p, source, skip, noFace)
}

// aroundLeaning is around for a source that faces some way, which wires above and below follow.
func (l *level) aroundLeaning(p pos, source registry.ID, skip, lean face) {
	l.enqueue(update{kind: updateAround, side: skip, lean: lean, at: p, block: source})
}

// tell lets one block react to a change at from.
func (l *level) tell(p pos, source registry.ID, from pos) {
	l.enqueue(update{kind: updateOne, lean: noFace, at: p, from: from, block: source})
}

func (l *level) reshapeAround(p pos, s state, how change, depth int) {
	for _, side := range shapeOrder {
		l.reshapeOne(block.Next(p, side), block.Opposite(side), s, how, depth)
	}
}

// reshapeOne fits the block at p to its neighbour at a side.
func (l *level) reshapeOne(p pos, side face, beside state, how change, depth int) {
	l.enqueue(update{kind: updateShape, side: side, at: p, beside: beside, how: how, depth: int16(depth)})
}

// measured tells comparators that a container or another block they read has changed.
func (l *level) measured(p pos, source registry.ID) {
	for _, side := range block.Sides {
		at := block.Next(p, side)
		s := l.get(at)
		if l.b.table.Any(s, registry.Conducts) {
			at = block.Next(at, side)
			s = l.get(at)
		}
		if l.kind(s).is(comparator) {
			l.tell(at, source, p)
		}
	}
}
