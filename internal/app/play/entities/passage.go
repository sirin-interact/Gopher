package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
)

// Passage is where the ways of a being may lead.
type Passage struct {
	Closed bool // through wooden doors that are closed, where Open is true as well. Somebody still has to open them.
	Open   bool // through doors that stand open
	Floats bool // along the surface of water, not along its ground
}

// sinkers are the classes whose ways lead along the ground of water, as on Paper.
var sinkers = [...]string{
	"Zombie", "AbstractSkeleton", "AbstractGolem", "AbstractPiglin", "Hoglin", "Zoglin", "Giant", "SkeletonHorse", "Blaze", "Breeze", "Strider",
	"Axolotl", "Frog", "Turtle", "Bat", "Ghast", "Phantom", "Guardian", "WaterAnimal", "AgeableWaterCreature", "AbstractNautilus",
}

// PassageOf returns where the ways of a being may lead. One that steers a mob goes the ways of that.
func (s *Entities) PassageOf(e *entity.Entity) Passage {
	m := s.guide(e)
	if m == nil {
		return Passage{Open: true, Floats: s.data.Entities[e.Type].Is("WitherBoss")}
	}
	if x := m.mind.passage; x != nil {
		return *x
	}
	return m.usual()
}

// SetPassage lets somebody else decide about that.
func (s *Entities) SetPassage(e *entity.Entity, x Passage) {
	if m := s.guide(e); m != nil {
		m.mind.passage = &x
	}
}

// guide returns the mob whose ways a being goes, or nil.
func (s *Entities) guide(e *entity.Entity) *Mob {
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return nil
	}
	if r := s.roomOf(e); r != nil {
		if v := r.ents.ByID(e.Vehicle); v != nil && len(v.Riders) > 0 && v.Riders[0] == e.ID {
			if x, ok := v.Logic.(*Mob); ok && s.obeysMob(x, e) {
				e, m = v, x
			}
		}
	}
	if may, ok := e.Extra.Bool(mayBreak); ok && may != m.mind.breaks { // it notices only in its next tick
		m.mind.breaks = may
		m.mind.passage.opens(may)
	}
	return m
}

// usual returns where the ways of a being lead while nobody else decides about that.
func (m *Mob) usual() Passage {
	costs := &m.kind.costs
	if f := m.kind.tolls; f != nil {
		costs = f(m)
	}
	return Passage{
		Closed: costs[path.WoodenDoor] >= 0 && costs[path.IronDoor] < 0, // those that look for no ways mind nothing
		Open:   costs[path.OpenDoor] >= 0 || m.kind.roams == wades,
		Floats: !m.kind.sinks,
	}
}

// opens lets the game decide anew about doors that are closed.
func (x *Passage) opens(closed bool) {
	if x != nil {
		x.Closed = closed
	}
}

// decides is opens for a worker.
func (t *thought) decides(closed bool) {
	if x := t.m.mind.passage; x != nil && x.Closed != closed {
		t.plan(deed{do: func(_ *Entities, _ *entity.Entity, m *Mob, d *deed) { m.mind.passage.opens(d.n > 0) }, n: float32(switched(closed))})
	}
}

// changes returns what a being minds on its way, in own if that is not the usual.
func (x *Passage) changes(costs, own *path.Costs) *path.Costs {
	if x == nil {
		return costs
	}
	*own = *costs
	if own[path.WoodenDoor] = -1; !x.Open {
		own[path.OpenDoor] = -1
	} else if x.Closed {
		own[path.WoodenDoor] = max(costs[path.WoodenDoor], 0)
	}
	return own
}
