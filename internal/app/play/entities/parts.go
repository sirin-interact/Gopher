package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// clears reports whether a projectile flies through an end crystal, as fireballs and wind charges do, or bullets through each other.
func (f *flight) clears(o *entity.Entity) bool {
	if x, ok := o.Logic.(*Projectile); ok {
		return f.steers != nil && x.flight.steers != nil
	}
	_, ok := o.Logic.(*Crystal)
	return ok && (f.burns || f.harm == "minecraft:wind_charge")
}

// ReachOf returns how far away from the eyes of a player something may be that it hits, with what its client may be ahead.
func (s *Entities) ReachOf(p *Player) float64 {
	_, most := s.hitsFrom(p)
	return most
}

// hitsFrom returns the distances between which a player hits with what it holds. The range of a weapon replaces its own.
func (s *Entities) hitsFrom(p *Player) (least, most float64) {
	slack := s.roomOf(p.Entity).set.Leniency
	about := s.compoundPart(p.equipment(MainHand), rangePart)
	if about == nil {
		return 0, p.Value(s.known.entityReach) + slack
	}
	least, most, margin := rangeOf(p, about)
	return least - margin - slack, most + margin + slack
}

// rangeOf reads the range of a weapon in the hands of a player.
func rangeOf(p *Player, about *nbt.Compound) (least, most, margin float64) {
	margin = decimal(about, "hitbox_margin", 0.3)
	if p.Abilities.Instabuild {
		return decimal(about, "min_creative_reach", 0), decimal(about, "max_creative_reach", 5), margin
	}
	return decimal(about, "min_reach", 0), decimal(about, "max_reach", 3), margin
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

// limbsHang is how far the head of a dragon can be below its feet, where a search with the box of the whole body would miss it.
const limbsHang = 3

// reachable returns where the boxes of all may begin that something meets on its way.
func reachable(b geom.AABB, way geom.Vec3) geom.AABB {
	b = entity.Grow(sweptBox(b, way), 1, 1, 1)
	b.Max.Y += limbsHang
	return b
}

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
