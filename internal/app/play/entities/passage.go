package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
)

// Passage is where the ways of a being may lead. Going through a door that is closed takes more than that: somebody has to open it.
type Passage struct {
	Closed bool // through wooden doors that are closed
	Open   bool // through doors that stand open
	Floats bool // along the surface of water
}

// PassageOf returns where the ways of a being may lead.
func (s *Entities) PassageOf(e *entity.Entity) Passage {
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return Passage{}
	}
	if x := m.mind.passage; x != nil {
		return *x
	}
	costs := &m.kind.costs
	if m.kind.tolls != nil {
		costs = m.kind.tolls(m)
	}
	return Passage{Closed: costs[path.WoodenDoor] >= 0, Open: costs[path.OpenDoor] >= 0, Floats: true}
}

// SetPassage lets somebody else decide about that.
func (s *Entities) SetPassage(e *entity.Entity, x Passage) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.passage = &x
	}
}

// changes makes a walker follow what somebody else has decided. costs is where its own costs go.
func (x *Passage) changes(w *path.Walker, costs *path.Costs) {
	*costs = *w.Costs
	costs[path.WoodenDoor], costs[path.OpenDoor] = tollFor(costs[path.WoodenDoor], x.Closed), tollFor(costs[path.OpenDoor], x.Open)
	w.Costs, w.Swims = costs, x.Floats
}

func tollFor(cost float32, may bool) float32 {
	if may {
		return max(cost, 0)
	}
	return -1
}
