package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// clears reports whether a projectile flies through an end crystal, as fireballs and wind charges do.
func (f *flight) clears(o *entity.Entity) bool {
	_, ok := o.Logic.(*Crystal)
	return ok && (f.burns || f.harm == "minecraft:wind_charge")
}

// ReachOf returns how far away from the eyes of a player something may be that it hits, with what its client may be ahead.
func (s *Entities) ReachOf(p *Player) float64 {
	return p.Value(s.known.entityReach) + s.roomOf(p.Entity).set.Leniency
}

// Limbs returns the parts of a being, each of which explosions hurt.
func (m *Mob) Limbs() []geom.AABB { return m.Parts }

// HurtLimb says for as long as hurt runs that it means one of the parts.
func (m *Mob) HurtLimb(i int, hurt func()) {
	was := m.limb
	m.limb = i + 1
	hurt()
	m.limb = was
}

// Limb returns the part that is hurt right now, or -1.
func (m *Mob) Limb() int { return m.limb - 1 }

// Meets returns which share of a way lies in front of an entity, or of the closest of its parts.
func Meets(o *entity.Entity, from, to geom.Vec3, margin float64) (share float64, ok bool) {
	m, _ := o.Logic.(*Mob)
	if m == nil || m.Parts == nil {
		share, _, ok = entity.Clip(entity.Grow(o.Body.Box(), margin, margin, margin), from, to)
		return share, ok
	}
	share = math.Inf(1)
	for _, b := range m.Parts {
		b = entity.Grow(b, margin, margin, margin)
		if entity.Overlap(b, geom.AABB{Min: from, Max: from}) { // it moved over the projectile
			return 0, true
		}
		if t, _, hit := entity.Clip(b, from, to); hit && t < share {
			share, ok = t, true
		}
	}
	return share, ok
}
