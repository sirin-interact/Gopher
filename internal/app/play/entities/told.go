package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// What plugins tell single kinds of mobs to do.

const caravanLinks = 1000 // llamas in a row in which somebody is looked for

// llamaIn returns nil for what is no llama.
func llamaIn(e *entity.Entity) *Llama {
	if m, ok := entityLogic[*Mob](e); ok {
		if x, ok := m.Nature.(caravaner); ok {
			return x.llama()
		}
	}
	return nil
}

// JoinCaravan makes a llama walk behind another one, also without a lead, for as long as both live and are close. With nil it leaves its caravan. It
// returns false when they cannot walk together.
func (s *Entities) JoinCaravan(e, o *entity.Entity) bool {
	x, r := llamaIn(e), s.roomOf(e)
	if x == nil || r == nil || o == e || o != nil && (llamaIn(o) == nil || s.roomOf(o) != r) {
		return false
	}
	if y := llamaIn(r.ents.ByID(x.ahead)); y != nil && y.behind == e.ID {
		y.behind = 0
	}
	if x.ahead, x.bidden = 0, o != nil; o == nil {
		return true
	}
	// Whoever leads does not walk behind its own caravan.
	for z, n := llamaIn(o), 0; z != nil && n < caravanLinks; z, n = llamaIn(r.ents.ByID(z.ahead)), n+1 {
		if z.ahead == e.ID {
			z.ahead, z.bidden = 0, false
		}
	}
	if x.ahead, llamaIn(o).behind = o.ID, e.ID; r.follower(e, x) == nil {
		x.behind = 0
	}
	return true
}

// takesOver keeps the place in a caravan when something else of a llama changes.
func (x *Llama) takesOver(_ *Entities, was nature) {
	if old, ok := was.(caravaner); ok {
		y := old.llama()
		x.ahead, x.behind, x.bidden = y.ahead, y.behind, y.bidden
	}
}

// takesOver is the same for a fish and its school.
func (x *School) takesOver(_ *Entities, was nature) {
	if old, ok := was.(schooling); ok {
		*x = *old.school() // no file has any of it
	}
}

func (x *Bat) takesOver(_ *Entities, was nature) {
	if old, ok := was.(*Bat); ok {
		x.flies, x.to = old.flies, old.to
	}
}

// Roll rolls an idle armadillo up, or opens one that is not. It returns false when that does not go now.
func (s *Entities) Roll(e *entity.Entity, up bool) bool {
	m, ok := e.Logic.(*Mob)
	if !ok || m.Dead() || s.roomOf(e) == nil {
		return false
	}
	x, ok := m.Nature.(*Armadillo)
	willing := !m.Still && !m.Dull
	switch {
	case !ok || up == x.rolled():
		return false
	case up:
		if !willing || s.armadilloBalks(e, m) { // or it would never open again, or at once
			return false
		}
		s.armadilloShuts(e, m, x)
	case !willing:
		s.armadilloBecomes(e, m, x, armadilloIdle)
	case x.State != armadilloUnrolling:
		x.alarm = 0
		s.armadilloBecomes(e, m, x, armadilloUnrolling)
	}
	return true
}

// Dash returns for how many ticks an animal that its rider steers with a rod runs faster, and how many of them are over. Both are 0 when it does not.
// ok is false for what no rod steers.
func (s *Entities) Dash(e *entity.Entity) (lasts, over int32, ok bool) {
	m, ok := e.Logic.(*Mob)
	if !ok || s.rodFor(e) == "" {
		return 0, 0, false
	}
	if m.dash.over >= m.dash.lasts {
		return 0, 0, true
	}
	return m.dash.lasts, m.dash.over, true
}

// SetDash lets such an animal run faster for some ticks from now on.
func (s *Entities) SetDash(e *entity.Entity, lasts int32) bool {
	_, _, ok := s.Dash(e)
	if ok {
		s.dashes(e, e.Logic.(*Mob), max(lasts, 0))
	}
	return ok
}

// SetDashed changes how many of these ticks are over. Clients count by themselves and do not hear of it.
func (s *Entities) SetDashed(e *entity.Entity, over int32) bool {
	lasts, _, ok := s.Dash(e)
	if ok = ok && over >= 0 && over <= lasts; ok && lasts > 0 {
		e.Logic.(*Mob).dash.over = over
	}
	return ok
}

// fishIn returns nil for what swims in no school.
func fishIn(e *entity.Entity) *School {
	if m, ok := entityLogic[*Mob](e); ok {
		return schoolIn(m)
	}
	return nil
}

// SchoolOf returns whom a fish follows, 0 for nobody, how many follow it, and how many would at most by themselves.
func SchoolOf(e *entity.Entity) (leader entity.ID, mates, most int32, ok bool) {
	x := fishIn(e)
	if x == nil {
		return 0, 0, 0, false
	}
	if k := e.Logic.(*Mob).kind; k != nil {
		most = max(k.school-1, 0)
	}
	return x.Leader, x.Mates, most, true
}

// JoinSchool makes a fish follow another one for as long as that is close. With nil it follows nobody. It returns false when they cannot swim together.
func (s *Entities) JoinSchool(e, o *entity.Entity) bool {
	x, r := fishIn(e), s.roomOf(e)
	if x == nil || r == nil || o == e || o != nil && (fishIn(o) == nil || s.roomOf(o) != r) {
		return false
	}
	if y := fishIn(r.ents.ByID(x.Leader)); y != nil {
		y.Mates = max(y.Mates-1, 0)
	}
	if x.Leader = 0; o == nil {
		return true
	}
	y := fishIn(o)
	if y.Leader == e.ID {
		y.Leader, x.Mates = 0, max(x.Mates-1, 0)
	}
	x.Leader, x.renews = o.ID, 0
	y.Mates++
	return true
}

// FlightOf returns the block that a bat flies to, or nil while it looks for another one. ok is false for what is no bat.
func FlightOf(e *entity.Entity) (at *geom.BlockPos, ok bool) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return nil, false
	}
	x, ok := m.Nature.(*Bat)
	if !ok || !x.flies {
		return nil, ok
	}
	to := x.to
	return &to, true
}

// SetFlight sends a bat to a block. With nil it chooses one itself.
func SetFlight(e *entity.Entity, at *geom.BlockPos) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	x, ok := m.Nature.(*Bat)
	if ok {
		if x.flies = at != nil; x.flies {
			x.to = *at
		}
	}
	return ok
}

// TraderIn returns nil for what is no wandering trader.
func TraderIn(e *entity.Entity) *Trader {
	if m, ok := entityLogic[*Mob](e); ok {
		x, _ := m.Nature.(*Trader)
		return x
	}
	return nil
}

// SendTrader gives a wandering trader another place to walk to, nil for none.
func (s *Entities) SendTrader(e *entity.Entity, at *geom.BlockPos) bool {
	x := TraderIn(e)
	if x == nil {
		return false
	}
	x.Goal, e.Logic.(*Mob).mind.retry = at, 0
	s.Stay(e)
	return true
}
