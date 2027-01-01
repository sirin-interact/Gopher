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

func (l *level) lookForVisitors() {
	v := &l.turns.visits
	if len(v.sections) == 0 {
		return
	}
	// A piston may move a cart, or a machine may drop an item, before
	// the hopper's turn in this very tick.
	l.space.Beings.WatchArrivals(v.arrived)
	v.watching = true
	for s := range v.sections {
		x, y, z := float64(s.X)*16, float64(s.Y)*16, float64(s.Z)*16
		l.within(geom.AABB{
			Min: geom.Vec3{X: x - 1, Y: y - 1, Z: z - 1},
			Max: geom.Vec3{X: x + 17, Y: y + 17, Z: z + 17},
		}, v.see)
	}
}

func (l *level) seeVisitor(e being) bool {
	l.arrived(e)
	return len(l.turns.visits.sections) != 0
}

func (l *level) arrived(e being) {
	a := &l.turns
	if len(a.visits.sections) == 0 {
		return
	}
	box := e.Body.Box()
	low, high := block.At(box.Min), block.At(box.Max)
	dx, dy, dz := high.X-low.X, high.Y-low.Y, high.Z-low.Z
	if uint32(dx) > 8 || uint32(dy) > 8 || uint32(dz) > 8 {
		// Do not walk an unbounded box. Recheck the sleepers individually.
		for i := range a.wheel {
			a.due(i)
		}
		return
	}
	for x := range dx + 1 {
		for y := range dy + 1 {
			for z := range dz + 1 {
				p := block.Add(low, x, y, z)
				for _, t := range l.sleepers.at[p] {
					if t.bucket != 0 && t.views != 0 {
						a.unpark(t)
					}
				}
			}
		}
	}
}
