package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// ironGolemPatrols takes an iron golem through its village, or to one from outside, even when no player is close by.
func ironGolemPatrols(rank int8, pace float64) goal {
	return goal{name: "golem_random_stroll_in_village", rank: rank, uses: walks, begin: func(t *thought) bool {
		if len(t.e.Riders) > 0 || t.m.mind.dice.below(ironGolemRests) != 0 || !t.mayLook() {
			return false
		}
		to, ok := t.place(10, 7, nil)
		if home, in := t.village(blockAt(to)); home != nil && !in {
			to, ok = t.place(10, 7, &geom.Vec3{X: 2*t.b.Pos.X - home.X, Z: 2*t.b.Pos.Z - home.Z}) // not to the other side
		}
		return ok && t.leave(to, pace)
	}, stay: walking, end: halts}
}

// village returns the place closest to an iron golem that a villager has claimed, and whether another place is in a village:
// in a section with such a claim or next to one.
func (t *thought) village(at geom.BlockPos) (home *geom.Vec3, in bool) {
	near := func(a, b int32) bool { return max(a>>4-b>>4, b>>4-a>>4) <= 1 }
	closest := ironGolemSenses * ironGolemSenses
	t.w.room.ents.InBox(entity.Grow(t.b.Box(), ironGolemSenses, ironGolemSenses, ironGolemSenses), func(o *entity.Entity) bool {
		for _, claim := range ClaimsOf(o) {
			p := claim.Pos
			if claim.Dim != t.w.room.Dim.Key || LivingOf(o).Dead() {
				continue
			}
			in = in || near(p.X, at.X) && near(p.Y, at.Y) && near(p.Z, at.Z)
			if m := middle(p); between(m, t.b.Pos) < closest {
				home, closest = &m, between(m, t.b.Pos)
			}
		}
		return !in
	})
	return home, in
}
