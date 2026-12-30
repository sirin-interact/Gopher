package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// beacons are the beings of a level that can be on locator bars. Players are not among them.
type beacons struct {
	reach registry.ID // the attribute that says how far a being is seen
	list  []*entity.Entity
	stale bool // there may be new ones
}

// welcome notices a being that comes into the level.
func (b *beacons) welcome(e *entity.Entity) {
	if l := LivingOf(e); l != nil && l.Attributes.data != nil && !isPlayer(e) && b.reach != registry.None {
		l.beacons = b
		b.stale = b.stale || b.has(e)
	}
}

func (b *beacons) has(e *entity.Entity) bool {
	l := LivingOf(e)
	return l != nil && l.beacons == b && (l.marked || l.Value(b.reach) > 0)
}

// Mark makes a being one of the Beacons although it is not seen from afar. That ends when it is unloaded or its range changes.
func (s *Entities) Mark(e *entity.Entity) {
	if l := LivingOf(e); l != nil && l.beacons != nil {
		l.marked, l.beacons.stale = true, true
	}
}

// Beacons returns the beings of a level that can be on locator bars, except for players, in the order in which they became such.
func (s *Entities) Beacons(l *tick.Level) []*entity.Entity {
	r := s.rooms[l.Index]
	b := &r.beacons
	b.list = slices.DeleteFunc(b.list, func(e *entity.Entity) bool { return r.ents.ByID(e.ID) != e || !b.has(e) })
	if b.stale {
		b.stale = false
		known := len(b.list)
		for e := range r.ents.All() {
			if b.has(e) && !slices.Contains(b.list[:known], e) {
				b.list = append(b.list, e)
			}
		}
		slices.SortFunc(b.list[known:], func(a, b *entity.Entity) int { return int(a.ID) - int(b.ID) })
	}
	return b.list
}
