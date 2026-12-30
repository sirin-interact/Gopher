package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	pufferSees   = 2.0 // blocks around its box
	pufferTouch  = 0.3 // blocks around its box in which its spines sting
	pufferLooks  = 4   // ticks between two looks of a small one
	pufferSwells = 40  // ticks of fear until it is as big as it gets
	pufferSinks  = 60  // ticks of quiet until it is smaller
	pufferFlat   = 100 // and until it is small
	pufferFull   = 2
	pufferHarm   = 1  // damage at any size, one more for each step
	pufferPoison = 60 // ticks for each step
	pufferStung  = 9  // event of the game that the client of a player hears
)

var pufferSizes = [...]float32{1, 1.4, 2} // times that of a small one

// Pufferfish is what only pufferfish have. It never has a school.
type Pufferfish struct {
	School
	Puff int32 // 0 to pufferFull

	fear, quiet int32 // ticks
}

func (x *Pufferfish) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Puff = min(max(number(c, "PuffState", 0), 0), pufferFull)
}

func (x *Pufferfish) save(_ *Entities, c *nbt.Compound) {
	note(c, "PuffState", x.Puff, x.Puff == 0)
}

func (x *Pufferfish) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Pufferfish", "PUFF_STATE", x.Puff)
}

func puffers() *species {
	k := schoolFish("puffer_fish", func() nature { return &Pufferfish{} })
	k.calls = 0
	k.act = pufferActs
	k.scale = func(m *Mob) float32 { return pufferSizes[m.Nature.(*Pufferfish).Puff] }
	k.born = func(s *Entities, e *entity.Entity, m *Mob, _ *birth) { s.resize(e, m) }
	moves := k.moves
	k.moves = func(t *thought, g gait) bool {
		if t.m.Dead() {
			t.pufferSenses()
		}
		return moves(t, g)
	}
	k.sound = pufferSound
	return k
}

func pufferSound(_ *Mob, sound string) (key.Key, float32, float32) {
	volume := float32(1)
	switch sound {
	case "blow_up":
		volume = 0.45
	case "blow_out":
		volume = 0.7
	case "flop":
		volume = 0.3
	}
	return key.Key("minecraft:entity.puffer_fish." + sound), volume, 1
}

func pufferActs(t *thought) {
	x := t.m.Nature.(*Pufferfish)
	t.seaFlops(schoolHop)
	x.swims(t, "minecraft:entity.fish.swim")
	if x.Puff == 0 && (t.e.Age+int32(t.e.ID))%pufferLooks != 0 {
		return
	}
	size := x.Puff
	if t.pufferSenses() {
		if x.fear, x.quiet = x.fear+1, 0; x.Puff == 0 {
			size, x.fear = 1, 0
		} else if x.fear >= pufferSwells {
			size = pufferFull
		}
	} else if x.Puff > 0 {
		x.fear = 0
		if x.quiet++; x.quiet >= pufferFlat {
			size, x.quiet = 0, 0
		} else if x.quiet >= pufferSinks {
			size = 1
		}
	}
	if size != x.Puff {
		t.plan(deed{do: pufferPuffs, n: float32(size)})
	}
}

// pufferSenses reports whether somebody is around whom it fears, and stings those that touch its spines.
func (t *thought) pufferSenses() (scared bool) {
	stings, dead := t.m.Nature.(*Pufferfish).Puff > 0, t.m.Dead()
	spines := entity.Grow(t.b.Box(), pufferTouch, pufferTouch, pufferTouch)
	t.w.room.ents.Around(entity.Grow(t.b.Box(), pufferSees, pufferSees, pufferSees), func(o *entity.Entity) bool {
		if o == t.e {
			return true
		}
		switch l := o.Logic.(type) {
		case *Player:
			if l.Dead() || l.Mode != Survival && l.Mode != Adventure {
				return true
			}
		case *Mob:
			if dead || l.Dead() || t.w.s.data.Tagged(entityTypes, "minecraft:not_scary_for_pufferfish", o.Type) {
				return true
			}
		default:
			return true
		}
		scared = true
		if stings && entity.Overlap(spines, o.Body.Box()) {
			t.plan(deed{do: pufferStings, other: o.ID})
		}
		return true
	})
	return scared
}

func pufferPuffs(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Pufferfish)
	sound := "blow_up"
	if int32(d.n) < x.Puff {
		sound = "blow_out"
	}
	x.Puff = int32(d.n)
	s.mark(e, "Pufferfish", "PUFF_STATE", x.Puff)
	s.resize(e, m)
	s.call(e, sound)
}

func pufferStings(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o, puff := s.roomOf(e).ents.ByID(d.other), m.Nature.(*Pufferfish).Puff
	if !alive(o) || !s.Hurt(o, Source{Type: s.Damage(mobAttack).Type, By: e}, float32(pufferHarm+puff)) || !alive(o) {
		return
	}
	s.AddEffect(o, Effect{ID: s.known.poison, Ticks: pufferPoison * puff, Flags: Visible | Icon}, ByHit, e)
	if p, ok := o.Logic.(*Player); ok {
		p.send(&out.Event{Code: pufferStung})
	}
}
