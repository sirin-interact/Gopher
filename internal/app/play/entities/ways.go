package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Way is where a being is about to walk.
type Way struct {
	Places  []geom.BlockPos
	Next    int  // the place it goes to now
	Reaches bool // it ends where the being wanted to go
}

const wayClose = 1.5 // blocks from the end of a way to its goal

// scouts returns a thought about a being outside of its turn. It is nil for one that cannot look for ways.
func (s *Entities) scouts(e *entity.Entity) *thought {
	r := s.roomOf(e)
	m, ok := e.Logic.(*Mob)
	if !ok || r == nil || r.ents.ByID(e.ID) != e || m.kind == nil || m.Dead() || m.Still {
		return nil
	}
	w := &s.scout
	w.enter(s, r)
	w.now = thought{w: w, e: e, m: m, b: &e.Body}
	w.now.bridles()
	return &w.now
}

// Send lets a being walk to a place, or as close as it gets. So many blocks away from there are close enough. It returns false when there is no way
// at all. Its own wishes may take it elsewhere later.
func (s *Entities) Send(e *entity.Entity, to geom.Vec3, pace float64, reach int32) bool {
	t := s.scouts(e)
	if t == nil {
		return false
	}
	t.walk(to, pace, reach)
	return t.looked && t.walking()
}

// Stay ends the way of a being.
func (s *Entities) Stay(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.way, m.mind.at, m.mind.since = m.mind.way[:0], 0, s.clock
	}
}

// WayOf returns the way of a being that walks.
func (s *Entities) WayOf(e *entity.Entity) (x Way, ok bool) {
	m, isMob := e.Logic.(*Mob)
	if !isMob || m.mind.at >= len(m.mind.way) {
		return x, false
	}
	return Way{Places: slices.Clone(m.mind.way), Next: m.mind.at, Reaches: m.mind.arrives()}, true
}

func (m *mind) arrives() bool {
	end := m.way[len(m.way)-1]
	return math.Abs(float64(end.X)+0.5-m.goal.X) < wayClose && math.Abs(float64(end.Z)+0.5-m.goal.Z) < wayClose && math.Abs(float64(end.Y)-m.goal.Y) < wayClose
}

// FindWay looks for a way without going it.
func (s *Entities) FindWay(e *entity.Entity, to geom.Vec3, reach int32) (x Way, ok bool) {
	t := s.scouts(e)
	if t == nil {
		return x, false
	}
	before := t.m.mind
	t.m.mind.way = nil
	if t.walk(to, 1, reach); t.looked && t.walking() {
		x, ok = Way{Places: t.m.mind.way, Reaches: t.m.mind.arrives()}, true
	}
	t.m.mind = before
	return x, ok
}

// --- goals of plugins ---------------------------------------------------------------------------------------------------

// Limbs are the parts of the body that a goal can need, one bit each, in the order of the plugin API.
type Limbs uint8

const (
	Walks = Limbs(walks)
	Looks = Limbs(looks)
	Jumps = Limbs(jumps)
	Aims  = Limbs(aims)

	// Unruled is the rank of a limb that no plugin needs.
	Unruled int8 = math.MaxInt8
)

// rule is what plugins have decided about the goals of a being.
type rule struct {
	ranks [parts]int8 // of the goals of plugins that use a limb now
	muted Limbs       // own goals with one of these never begin
	dull  bool        // no own goal ever does
}

// Rule tells a being which of its limbs goals of plugins use now, and how important those are. Its own goals leave them alone unless they are more important.
func (s *Entities) Rule(e *entity.Entity, ranks [parts]int8) {
	if m, ok := e.Logic.(*Mob); ok {
		m.ruled().ranks = ranks
	}
}

// Mute takes goals away from a being: those that need one of these limbs, or all of them.
func (s *Entities) Mute(e *entity.Entity, which Limbs, all bool) {
	if m, ok := e.Logic.(*Mob); ok {
		x := m.ruled()
		x.muted, x.dull = x.muted|which, x.dull || all
	}
}

func (m *Mob) ruled() *rule {
	if m.mind.rule == nil {
		m.mind.rule = &rule{ranks: [parts]int8{Unruled, Unruled, Unruled, Unruled}}
	}
	return m.mind.rule
}

// allows reports whether plugins leave a goal to a being.
func (x *rule) allows(g *goal) bool {
	if x == nil {
		return true
	}
	if x.dull || Limbs(g.uses)&x.muted != 0 {
		return false
	}
	for part, rank := range x.ranks {
		if g.uses>>part&1 != 0 && rank <= g.rank {
			return false
		}
	}
	return true
}

// Ranks returns how important the goals are that use each limb of a being now, Unruled for a limb that is free.
func (s *Entities) Ranks(e *entity.Entity) (ranks [parts]int8) {
	ranks = [parts]int8{Unruled, Unruled, Unruled, Unruled}
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return ranks
	}
	for _, x := range [...]struct {
		list    []goal
		running uint32
	}{{m.kind.goals, m.mind.goals}, {m.kind.hunts, m.mind.hunts}} {
		for i := range x.list {
			for part := range parts {
				if x.running>>i&1 != 0 && x.list[i].uses>>part&1 != 0 {
					ranks[part] = min(ranks[part], x.list[i].rank)
				}
			}
		}
	}
	return ranks
}
