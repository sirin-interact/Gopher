package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// visits lets idle hoppers share a search for items and carts. The beds of
// a hopper include every block in its view. A hit only brings its normal
// overlap check forward, in case the visitor has left by the hopper's turn.
type visits struct {
	sections map[pos]int
	arrived  func(being)
	see      func(being) bool
	watching bool
}

func sectionOf(p pos) pos { return pos{X: p.X >> 4, Y: p.Y >> 4, Z: p.Z >> 4} }

func (v *visits) add(t *ticker) bool {
	if v.arrived == nil {
		return false // no way to learn about arrivals during another block's turn
	}
	if v.sections == nil {
		v.sections = make(map[pos]int)
	}
	v.sections[sectionOf(t.at)]++
	return true
}

func (v *visits) remove(t *ticker) {
	s := sectionOf(t.at)
	if v.sections[s]--; v.sections[s] == 0 {
		delete(v.sections, s)
	}
}

// Search a section once for all its hoppers. The extra block includes
// their mouths, and the block in front even when it is in another chunk.
func middleOfSection(s pos) pos {
	return pos{X: s.X<<4 + 8, Y: s.Y<<4 + 8, Z: s.Z<<4 + 8}
}

const visitorReach = 9

func visitorBox(p pos) geom.AABB {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	return geom.AABB{
		Min: geom.Vec3{X: x - visitorReach, Y: y - visitorReach, Z: z - visitorReach},
		Max: geom.Vec3{X: x + visitorReach, Y: y + visitorReach, Z: z + visitorReach},
	}
}

// A worker can only suggest a wake-up. Both the overlap test and the
// transfer still run at the hopper's own turn.
type encounters struct {
	near []*ticker
	all  bool
}

func (v *encounters) add(t *ticker) { v.near = append(v.near, t) }

func (v *encounters) find(l *level, p pos) {
	// InBox is read-only. Within may rebuild the index for crowded chunks.
	l.space.Beings.InBox(visitorBox(p), func(e being) bool {
		if !l.visitorsOf(e, v.add) || len(v.near) >= 4096 {
			v.all = true
			return false
		}
		return true
	})
}

func (l *level) watchVisitors() {
	v := &l.turns.visits
	if !v.watching {
		l.space.Beings.WatchArrivals(v.arrived)
		v.watching = true
	}
}

func (l *level) stopWatching() {
	if l.turns.visits.watching {
		l.space.Beings.WatchArrivals(nil)
		l.turns.visits.watching = false
	}
}

func (l *level) lookForVisitors() {
	v := &l.turns.visits
	if len(v.sections) == 0 {
		return
	}
	// A piston may move a cart, or a machine may drop an item, before
	// the hopper's turn in this very tick.
	l.watchVisitors()
	if l.space.Beings.Len() == 0 {
		return
	}
	for s := range v.sections {
		p := middleOfSection(s)
		if j := l.result(p, 0, hopperVisitors); j != nil {
			found := &l.b.plan.found[j.value]
			if found.all {
				l.turns.unparkVisitors()
				return
			}
			for _, t := range found.near {
				if t.bucket != 0 { // a hopper can be found in several searches
					l.turns.unpark(t)
				}
			}
		} else {
			l.within(visitorBox(p), v.see)
		}
	}
}

func (l *level) seeVisitor(e being) bool {
	l.arrived(e)
	return len(l.turns.visits.sections) != 0
}

func (l *level) arrived(e being) {
	a := &l.turns
	if len(a.visits.sections) != 0 && !l.visitorsOf(e, a.unpark) {
		a.unparkVisitors()
	}
}

// Do not walk an unbounded box. Recheck just the hoppers with views.
func (a *turns) unparkVisitors() {
	for i := range a.wheel {
		for j := len(a.wheel[i]) - 1; j >= 0; j-- {
			if t := a.wheel[i][j]; t.views != 0 && t.period == 0 {
				a.unpark(t)
			}
		}
	}
}

func (l *level) visitorsOf(e being, visit func(*ticker)) bool {
	box := e.Body.Box()
	low, high := block.At(box.Min), block.At(box.Max)
	dx, dy, dz := high.X-low.X, high.Y-low.Y, high.Z-low.Z
	if uint32(dx) > 8 || uint32(dy) > 8 || uint32(dz) > 8 {
		return false
	}
	for x := range dx + 1 {
		for y := range dy + 1 {
			for z := range dz + 1 {
				p := block.Add(low, x, y, z)
				for _, t := range l.sleepers.at[p] {
					if t.bucket != 0 && t.views != 0 && t.period == 0 {
						visit(t)
					}
				}
			}
		}
	}
	return true
}
