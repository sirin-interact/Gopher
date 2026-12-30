package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

const huskHunger = 140 // ticks for each full point of the difficulty of a place

func husk(zombie *species) *species {
	k := zombie.like("husk")
	k.burns, k.hit, k.spawns = false, huskStarves, underTheSky
	return k
}

// huskStarves makes the victim of an empty hand hungry.
func huskStarves(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
	kindles(s, e, m, victim)
	if m.Gear[MainHand].Count <= 0 {
		s.undeadHurts(e, victim, "minecraft:hunger", huskHunger*int32(s.adversity(s.Level(e), blockAt(e.Body.Pos))))
	}
}
