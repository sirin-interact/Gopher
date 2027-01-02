package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	huskHunger = 140 // ticks for each full point of the difficulty of a place
	huskCamels = 0.1 // share that comes on a camel husk
)

// Husk is what only husks know.
type Husk struct {
	*Turning
	brings bool // a camel husk to ride on
}

func husk(zombie *species) *species {
	k := zombie.like("husk")
	k.burns, k.hit, k.born, k.spawns = false, huskStarves, huskBorn, underTheSky
	k.lands = func(s *Entities, e *entity.Entity, m *Mob) {
		huskBringsCamel(s, e, m)
		zombieRides(s, e, m)
	}
	turning := k.nature
	k.nature = func() nature { return &Husk{Turning: turning().(*Turning)} }
	return k
}

func huskBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	zombieGains(s, e, m, b)
	kind := s.Types.ID("minecraft:camel_husk")
	if b.why != Naturally || kind == registry.None || s.rand.Float64() >= huskCamels {
		return
	}
	if box := entity.Grow(s.sizeOf(kind).At(e.Body.Pos), -boxMargin, -boxMargin, -boxMargin); s.rooms[b.level.Index].space.Free(box, entity.Stance{}) {
		m.Nature.(*Husk).brings, m.Gear[MainHand] = true, s.one(ironSpear)
	}
}

// huskBringsCamel puts a husk on a new camel husk, and a parched behind it.
func huskBringsCamel(s *Entities, e *entity.Entity, m *Mob) {
	r, x := s.roomOf(e), m.Nature.(*Husk)
	if !x.brings || !s.still(r, e, m) {
		return
	}
	x.brings = false
	mount := s.newMob(s.Types.ID("minecraft:camel_husk"), e.Body.Pos)
	s.finish(mount, r.Level, Mounted)
	if !s.appear(mount, r.Level, Mounted) || !s.still(r, e, m) || !s.in(r, mount) {
		return
	}
	s.Seat(e, mount)
	s.bringRider(mount, "minecraft:parched", item.Stack{})
}

// huskStarves makes the victim of an empty hand hungry.
func huskStarves(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
	kindles(s, e, m, victim)
	if m.Gear[MainHand].Count <= 0 {
		s.undeadHurts(e, victim, "minecraft:hunger", huskHunger*int32(s.adversity(s.Level(e), blockAt(e.Body.Pos))))
	}
}
