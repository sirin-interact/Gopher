package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	lavaCushion = 0.5  // share of a fall that lava lets count
	fallAllowed = 1e-6 // rounding that never hurts
	spikeExtra  = 2.5  // blocks a fall on a spike counts more
	spikeDamage = 2
	bigFall     = 4 // damage of falls with the loud sound
)

// fall follows a being that moved up or down, and hurts it when it lands.
func (s *Entities) fall(r *room, e *entity.Entity, l *Living, dy float64) {
	if p, ok := e.Logic.(*Player); ok && (p.Mode == Spectator || p.Abilities.Flying) {
		l.Fallen = 0
		return
	}
	if dy < 0 {
		l.Fallen -= dy
	}
	if l.fluids.Water > 0 {
		l.Fallen = 0
	} else if l.fluids.Lava > 0 {
		l.Fallen *= lavaCushion
	}
	if e.Body.OnGround && l.Fallen > 0 {
		s.land(r, e, l)
	}
	if e.Body.OnGround || dy > 0 {
		l.Fallen = 0
	}
}

func (s *Entities) land(r *room, e *entity.Entity, l *Living) {
	if p, ok := e.Logic.(*Player); ok && p.Abilities.MayFly {
		return
	}
	_, state := r.space.Below(&e.Body, s.feet(e, l))
	b := s.data.BlockOf(state)
	depth, share, damage := l.Fallen*(1-float64(b.FallReduction)), float64(b.FallDamage), Fall
	switch b.Class {
	case "PowderSnowBlock":
		return
	case "PointedDripstoneBlock":
		// The table has what the tip of a spike does to a fall of ten blocks.
		depth, share = l.Fallen, 1
		if s.isSpike(b, state) {
			depth, share, damage = depth+spikeExtra, spikeDamage, stalagmite
		}
	}
	power := (depth + fallAllowed - l.Value(s.known.safeFall)) * share * l.Value(s.known.fallDamage)
	points := math.Floor(power)
	if !(points > 0) || s.data.Tagged("minecraft:entity_type", "minecraft:fall_damage_immune", e.Type) {
		return
	}
	if _, ok := e.Logic.(*Player); ok {
		if points > bigFall {
			s.play(e, "minecraft:entity.player.big_fall", 1, 1, false)
		} else {
			s.play(e, "minecraft:entity.player.small_fall", 1, 1, false)
		}
	}
	s.Hurt(e, s.Damage(damage), float32(points))
}

func (s *Entities) isSpike(b *registry.Block, state registry.State) bool {
	way, _ := b.Value(state, "vertical_direction")
	thickness, _ := b.Value(state, "thickness")
	return way == "up" && thickness == "tip"
}
