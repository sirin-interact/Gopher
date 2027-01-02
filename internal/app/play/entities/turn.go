package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// inheritor is a Nature that takes something over from what the being was before.
type inheritor interface {
	inherits(s *Entities, from *Mob)
}

var kept = [...]string{"LeftHanded", savedChances, "Silent", "CustomNameVisible", "CanPickUpLoot"}

// turnInto replaces a being by one of another type with full health. It returns nil when somebody objects, so wait before the next try.
func (s *Entities) turnInto(e *entity.Entity, m *Mob, kind registry.ID, why Reason) *entity.Entity {
	if kind == registry.None {
		return nil
	}
	r, to, gear := s.roomOf(e), s.newMob(kind, e.Body.Pos), m.Gear
	x := to.Logic.(*Mob)
	x.Gear, x.Stays, x.Still, x.Invulnerable, x.Fire = gear, m.Stays, m.Still, m.Invulnerable, m.Fire
	for _, name := range kept {
		if v, ok := e.Extra.Get(name); ok {
			to.Extra.Put(name, v)
		}
	}
	for _, f := range s.switches() {
		to.Set(f.slot, e.Meta[f.slot])
	}
	to.Replace(s.known.customName, e.Meta[s.known.customName])
	to.Tags = slices.Clone(e.Tags)
	if m.Growth < 0 {
		s.SetGrowth(to, m.Growth)
	}
	if h, ok := x.Nature.(inheritor); ok {
		h.inherits(s, m)
	}
	if v, ok := x.Nature.(*Villager); ok {
		s.folkBorn(to, v, &birth{level: r.Level, biome: registry.None, why: why, lot: alone})
	}
	edit(to, func(b *entity.Body) {
		b.Rot, b.HeadYaw, b.Vel, b.OnGround = e.Body.Rot, e.Body.HeadYaw, e.Body.Vel, e.Body.OnGround
	})
	s.present(to, x)
	lives := func() bool { return s.in(r, e) && !LivingOf(e).Dead() }
	to.Dim = r.Dim.Key
	if !s.env.Listener.Transforming(e, []*entity.Entity{to}, string(why)) || !alive(to) || !lives() || !s.welcome(to, r.Level, why) || !lives() {
		return nil
	}
	m = e.Logic.(*Mob)             // which may have been rewritten
	for slot, st := range m.Gear { // what it has taken off or put on since then is there only once
		if had := gear[slot]; st != had && LivingOf(to).Gear[slot] == had {
			SetDropChance(to, uint8(slot), DropChance(e, uint8(slot)))
			s.Wear(to, uint8(slot), st)
		}
	}
	vehicle, riders, held := r.ents.ByID(e.Vehicle), e.Riders, s.holdings(e, m)
	s.unpacks(e)
	clear(m.Gear[:]) // or somebody who hears that it goes takes off what the other one wears already
	tied := r.takeLead(e)
	s.exitAs(e, entity.Discarded, Transformed)
	s.moveIn(to)
	s.enter(to, r.Level)
	s.giveLead(r, tied, to)
	for _, st := range held {
		s.shedAfter(to, r.Level, to.Body.Pos, s.hopping(), st, throwDelay)
	}
	for _, a := range m.Effects() {
		s.AddEffect(to, a, ByUnknown, nil)
	}
	s.seatsAgain(r, to, vehicle, riders)
	return to
}

// seatsAgain puts a being in the place of the one that it was before.
func (s *Entities) seatsAgain(r *room, to, vehicle *entity.Entity, riders []entity.ID) {
	for _, id := range riders {
		if o := r.ents.ByID(id); o != nil {
			s.Seat(o, to)
		}
	}
	if vehicle != nil {
		s.Seat(to, vehicle)
	}
}
