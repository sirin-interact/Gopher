package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	lavaCushion = 0.5  // share of a fall that lava lets count
	fallAllowed = 1e-6 // rounding that never hurts
	spikeExtra  = 2.5  // blocks a fall on a spike counts more
	spikeDamage = 2
	bigFall     = 4 // damage of falls with the loud sound

	countedFall = 2 // blocks from which on a fall is one for the statistics

	glideDrop  = 0.5 // blocks per tick, a flight that sinks more slowly is no fall
	glideCount = 1   // blocks that it counts all the same
)

// fall follows a being that has moved by d, and hurts it when it lands.
func (s *Entities) fall(r *room, e *entity.Entity, l *Living, d geom.Vec3) {
	if p, ok := e.Logic.(*Player); ok && (p.Mode == Spectator || p.Abilities.Flying) {
		l.Fallen = 0
		return
	}
	if len(l.ailments) > 0 && (l.Effect(s.known.softFall) > 0 || l.Effect(s.known.lift) > 0) {
		l.Fallen = 0
		return
	}
	wet := l.fluids.Water > 0
	if d.Y < 0 {
		from := geom.Vec3{X: e.Body.Pos.X - d.X, Y: e.Body.Pos.Y - d.Y, Z: e.Body.Pos.Z - d.Z}
		f := s.feel(r.space, newWay(e.Body.Size, from, e.Body.Pos, d), l.Fallen)
		if f.caught {
			l.Fallen = 0
		}
		l.Fallen -= d.Y
		wet = wet || f.wet
	}
	if wet {
		l.Fallen = 0
	} else if l.fluids.Lava > 0 {
		l.Fallen *= lavaCushion
	}
	if p, ok := e.Logic.(*Player); ok && p.cushion != nil && e.Body.OnGround {
		l.Fallen = min(l.Fallen, max(*p.cushion-e.Body.Pos.Y, 0))
		p.cushion, p.Blown = nil, nil
	}
	if e.Body.OnGround && l.Fallen > 0 {
		s.land(r, e, l, d)
	}
	if e.Body.OnGround || d.Y > 0 {
		l.Fallen = 0
	}
}

func (s *Entities) land(r *room, e *entity.Entity, l *Living, d geom.Vec3) {
	if p, ok := e.Logic.(*Player); ok && p.Abilities.MayFly {
		return
	}
	if l.Fallen >= countedFall {
		s.env.Count.Add(e, feat.Custom, "minecraft:fall_one_cm", int64(math.Round(min(l.Fallen, math.MaxInt32)*100)))
	}
	damage, points := s.impact(r.space, e, &e.Body, l, d)
	if points <= 0 {
		return
	}
	if _, ok := e.Logic.(*Player); ok {
		if points > bigFall {
			s.play(e, "minecraft:entity.player.big_fall", 1, 1, false)
		} else {
			s.play(e, "minecraft:entity.player.small_fall", 1, 1, false)
		}
	}
	s.Hurt(e, s.Damage(damage), points)
}

// impact returns the damage that a being takes when it comes to the ground on the way d. Workers use it too.
func (s *Entities) impact(sp *entity.Space, e *entity.Entity, body *entity.Body, l *Living, d geom.Vec3) (damage key.Key, points float32) {
	if s.data.Tagged(entityTypes, "minecraft:fall_damage_immune", e.Type) {
		return "", 0
	}
	_, state := sp.Below(body, d, s.feet(e, l))
	b := s.data.BlockOf(state)
	depth, share, damage := l.Fallen*(1-float64(b.FallReduction)), float64(b.FallDamage), Fall
	switch b.Class {
	case "PowderSnowBlock":
		return "", 0
	case "PointedDripstoneBlock", "IcicleBlock":
		// The table has what the tip of a spike does to a fall of ten blocks.
		depth, share = l.Fallen, 1
		if s.isSpike(b, state) {
			depth, share, damage = depth+spikeExtra, spikeDamage, stalagmite
		}
	}
	power := math.Floor((depth + fallAllowed - l.Value(s.known.safeFall)) * share * l.Value(s.known.fallDamage))
	if !(power > 0) {
		return "", 0
	}
	return damage, float32(power)
}

// glide keeps a flight from counting as a fall and ends it where nobody can glide.
func (s *Entities) glide(p *Player) {
	if !p.Flag(s.known.flags, flagGliding) {
		return
	}
	if p.went.Y > -glideDrop {
		p.Fallen = min(p.Fallen, glideCount)
	}
	if !s.canGlide(p) {
		s.SetGliding(p, false)
	}
}

func (s *Entities) canGlide(p *Player) bool {
	if p.Body.OnGround || p.Vehicle != 0 || p.Abilities.Flying {
		return false
	}
	for _, st := range p.Gear[Feet : Head+1] {
		if s.carries(st, gliderComponent) {
			return true
		}
	}
	return false
}

func (s *Entities) isSpike(b *registry.Block, state registry.State) bool {
	way, _ := b.Value(state, "vertical_direction")
	thickness, _ := b.Value(state, "thickness")
	return way == "up" && thickness == "tip"
}
