package entities

import "github.com/sirin-interact/gopher/internal/app/tick"

// askLures asks around which players beings may appear in this tick, and how far around them.
func (s *Entities) askLures(t *tick.Tick) {
	if len(s.habitats) == 0 {
		return
	}
	for _, r := range s.rooms {
		if r == nil || !r.tries(t.Number) {
			continue
		}
		clear(r.zone.own)
		if s.hears&Arrivals == 0 && r.set.SpawnReach >= 0 || r.set.NoArrivals || !s.rule(r.Level, "minecraft:spawn_mobs") {
			continue // without listeners everybody has the usual reach
		}
		s.asked = append(s.asked[:0], r.players...)
		for _, p := range s.asked {
			if p.Mode == Spectator || p.Unnoticed || !s.in(r, p.Entity) {
				continue
			}
			usual := r.set.SpawnReach
			reach := usual
			if !s.env.Listener.Luring(p, &reach) {
				reach = 0
			}
			// Nothing appears further away than the usual reach of the game, so more would only cost time.
			if reach = max(min(reach, max(usual, spawnReach)), 0); reach == usual {
				continue
			}
			if r.zone.own == nil {
				r.zone.own = map[*Player]int32{}
			}
			r.zone.own[p] = reach
		}
		clear(s.asked)
	}
}

// tries reports whether any beings look for a place in a tick.
func (r *room) tries(now uint64) bool {
	for i := range r.groups {
		if r.groups[i].Cap >= 0 && r.attempts(i, now) > 0 {
			return true
		}
	}
	return false
}
