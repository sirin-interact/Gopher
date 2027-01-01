package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

const seatHolds = 20 // ticks until others are asked again who want a being to stay down

// seat is whether a being sits that does so by itself. Others are asked once whenever it changes its mind.
type seat struct{ wants, sits bool }

func (x *seat) place() *seat { return x }

// refused reports whether it sits although it wants to get up.
func (x *seat) refused() bool { return x.sits && !x.wants }

// settles asks others when a being that sits by itself changes its mind, and shows what comes of it.
func (s *Entities) settles(e *entity.Entity, m *Mob, sits bool) {
	of := func(m *Mob) *seat { return m.Nature.(interface{ place() *seat }).place() }
	if x := of(m); sits != x.wants {
		x.wants = sits
		if sits != x.sits {
			may := s.env.Listener.Sitting(e, sits)
			if m = e.Logic.(*Mob); may { // which may have been rewritten
				of(m).sits = sits
			} else if !sits {
				m.seated = e.Age + seatHolds
			}
		}
	}
	if alive(e) {
		m.Nature.show(s, e)
	}
}

// sitter is the Nature of a being that may have to stay down although it wants to get up.
type sitter interface {
	barred(t *thought) bool // it has to
	rises()
	stays() // somebody does not let it get up
}

// keepsSeat holds a being down that may not get up, and asks again from time to time unless it has calmed down meanwhile.
func keepsSeat(calm func(*thought) bool) goal {
	held := func(t *thought) bool { return t.e.Age < t.m.seated && t.m.Nature.(sitter).barred(t) }
	return goal{uses: walks | looks, begin: held, stay: held, run: func(t *thought) {
		if t.halt(); t.m.seated-t.e.Age <= 2 && !calm(t) {
			t.plan(deed{do: asksToRise})
		}
	}}
}

func neverCalm(*thought) bool { return false }

func asksToRise(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	may := s.env.Listener.Sitting(e, false)
	if !alive(e) {
		return
	}
	m := e.Logic.(*Mob) // which may have been rewritten
	if x := m.Nature.(sitter); may {
		m.seated = 0
		x.rises()
	} else {
		m.seated = e.Age + seatHolds
		x.stays()
	}
	m.Nature.show(s, e)
}

// takes changes whose a pet is and what it is told. While both are as before it goes on waiting for its owner, and nobody is asked again.
func (x *Tame) takes(fresh *Tame) (same bool) {
	if same = x.Owner == fresh.Owner && x.Sits == fresh.Sits; !same {
		x.alone = false
	}
	x.Owner, x.Sits, x.tamed = fresh.Owner, fresh.Sits, fresh.tamed
	return same
}

// remembers keeps what has killed a pet.
func (x *Tame) remembers(m *Mob, h *Hit) {
	if x.end = nil; m.Dead() {
		src := h.Source
		x.end = &src
	}
}

// mourned tells the owner of a pet how it has died.
func (x *Tame) mourned(s *Entities, e *entity.Entity) {
	l, src := LivingOf(e), s.Damage(anything)
	if x.end != nil {
		src, x.end = *x.end, nil
	}
	if !l.Dead() || !x.owned() || !s.rule(s.Level(e), "minecraft:show_death_messages") {
		return
	}
	for _, p := range s.players {
		if p.UUID != x.Owner {
			continue
		}
		if why := s.deathMessage(e, l, src); s.env.Listener.Mourning(e, &why) && !p.gone() {
			p.Tell(why, false)
		}
		return
	}
}
