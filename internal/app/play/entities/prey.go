package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// typesOf returns the types that fit, sorted. It is for the start, not for a tick.
func (s *Entities) typesOf(fits func(kind registry.ID, x *registry.EntityType) bool) (list []registry.ID) {
	for i := range s.data.Entities {
		if fits(registry.ID(i), &s.data.Entities[i]) {
			list = append(list, registry.ID(i))
		}
	}
	return list
}

// huntsAny makes a being hunt the closest one of some types, with one try in so many. kinds is filled at the start, fits may be nil.
func huntsAny(rank int8, odds int32, kinds *[]registry.ID, fits func(t *thought, o *entity.Entity, m *Mob) bool) goal {
	return huntsUp(rank, odds, math.Inf(1), kinds, fits)
}

// huntsUp is huntsAny for those that look only so many blocks up and down.
func huntsUp(rank int8, odds int32, up float64, kinds *[]registry.ID, fits func(t *thought, o *entity.Entity, m *Mob) bool) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		if t.m.mind.dice.below(odds) != 0 || !t.w.room.has(*kinds) {
			return false
		}
		reach := t.sight()
		o := t.closestOf(*kinds, reach, min(up, reach), func(o *entity.Entity, m *Mob) bool {
			return between(o.Body.Pos, t.b.Pos) <= reach*reach && t.fair(o) != nil && (fits == nil || fits(t, o, m)) && t.sees(o)
		})
		if o == nil {
			return false
		}
		t.aim(o, AtPrey)
		return true
	}, stay: keeps, end: gives}
}

// shunsPlayers keeps a being away from players in survival and adventure mode. who may be nil.
func shunsPlayers(rank int8, reach, slow, fast float64, who func(t *thought, p *Player) bool) goal {
	return goal{name: "avoid_entity", rank: rank, uses: walks, begin: func(t *thought) bool {
		if _, far := t.nearest(); far > reach*reach {
			return false
		}
		var feared *Player
		most := math.Inf(1)
		for _, g := range t.w.humans(reach) {
			d := between(g.at, t.b.Pos)
			if d > reach*reach || d >= most {
				continue
			}
			if p := t.w.room.players[g.who]; p.Mode != Creative && (who == nil || who(t, p)) && t.sees(p.Entity) {
				feared, most = p, d
			}
		}
		if feared == nil || !t.mayLook() {
			return false
		}
		from := feared.Body.Pos
		to, ok := t.place(16, 7, &from)
		if !ok || between(to, from) < between(t.b.Pos, from) {
			return false
		}
		t.m.mind.feared = feared.ID
		return t.leave(to, slow)
	}, stay: walking, run: func(t *thought) {
		t.m.mind.pace = slow
		if o := t.w.room.ents.ByID(t.m.mind.feared); o != nil && between(o.Body.Pos, t.b.Pos) < 49 {
			t.m.mind.pace = fast
		}
	}, end: halts}
}
