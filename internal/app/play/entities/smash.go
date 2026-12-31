package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// The shock wave of a mace, and the spin that a trident gives its owner in water.

const (
	waveReach  = 3.5 // blocks
	waveUp     = float64(float32(0.7))
	waveShare  = float64(float32(0.7)) // of a block per tick, for each block that somebody is closer than the reach
	deepSmash  = 5                     // blocks of a fall from which on a smash is a heavy one
	waveDust   = 750                   // particles
	smashStops = 0.01                  // blocks per tick that whoever smashes still goes up

	spinLasts  = 20 // ticks
	spinHurts  = 8
	spinBounce = -0.2
	spinsFlag  = 4                  // bit of the flags of all beings, next to usesItem
	spinLift   = float64(1.1999999) // blocks that a spin from the ground begins with

	// ShovedAside is why a shock wave pushes somebody.
	ShovedAside Shove = "PUSH"
)

// twirl is what somebody hits with while a trident pulls it along.
type twirl struct {
	left int32 // ticks
	with item.Stack
}

// smashes ends the fall of a player who hits a being with a mace, and pushes everybody around away.
func (s *Entities) smashes(p *Player, e *entity.Entity) {
	r, deep := s.roomOf(p.Entity), p.Fallen > deepSmash
	v := s.flow(p.Entity)
	s.SetVelocity(p.Entity, geom.Vec3{X: v.X, Y: smashStops, Z: v.Z})
	if height := p.Body.Pos.Y; p.cushion == nil || p.cushion.height > height {
		p.cushion = &cushion{height: height}
	}
	sound := key.Key("minecraft:item.mace.smash_air")
	if e.Body.OnGround {
		if sound = "minecraft:item.mace.smash_ground"; deep {
			sound = "minecraft:item.mace.smash_ground_heavy"
		}
	}
	s.play(p.Entity, sound, 1, 1, true)
	below := e.Body.Pos
	below.Y -= sole
	s.happen(r.Level, blockAt(below), "PARTICLES_SMASH_ATTACK", waveDust)
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), waveReach, waveReach, waveReach), func(o *entity.Entity) bool {
		if o != e && o != p.Entity && LivingOf(o) != nil && hittable(o) && between(o.Body.Pos, e.Body.Pos) <= waveReach*waveReach && !s.tamedBy(o, p.UUID) {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		l := LivingOf(o)
		if l == nil || !s.in(r, o) || !alive(e) {
			continue
		}
		way := geom.Vec3{X: o.Body.Pos.X - e.Body.Pos.X, Y: o.Body.Pos.Y - e.Body.Pos.Y, Z: o.Body.Pos.Z - e.Body.Pos.Z}
		far := math.Sqrt(way.Squared())
		force := (waveReach - far) * waveShare * (1 - l.Value(s.known.steadiness))
		if deep {
			force *= 2
		}
		if force <= 0 || s.Rooted(o) {
			continue
		}
		push := geom.Vec3{X: way.X / max(far, tiny) * force, Y: waveUp, Z: way.Z / max(far, tiny) * force}
		if push, ok := s.env.Listener.Shoving(o, p.Entity, ShovedAside, force, push); ok && alive(o) {
			s.hurl(o, plus(s.paceOf(o), push))
		}
	}
}

func (s *Entities) tamedBy(e *entity.Entity, owner entity.UUID) bool {
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(pet); ok {
			return x.pet().Owner == owner
		}
	}
	id, ok := e.Extra.Get("Owner")
	if !ok {
		return false
	}
	of, _ := entity.ReadUUID(id)
	return of == owner
}

// whirl pulls a player along with its trident, in water and rain.
func (s *Entities) whirl(p *Player, slot int, st item.Stack, force float64) {
	r := s.roomOf(p.Entity)
	if p.fluids.Water <= 0 && !s.soaked(r, &p.Body) {
		return
	}
	way := p.Body.Rot.Direction()
	push := geom.Vec3{X: way.X * force, Y: way.Y * force, Z: way.Z * force}
	if !s.env.Listener.Whirling(p, st, push) || !s.in(r, p.Entity) || p.Dead() || p.Inventory.Get(slot) != st {
		return
	}
	v := plus(s.flow(p.Entity), push)
	if p.Body.OnGround {
		v.Y += spinLift
	}
	s.tally(p, st)
	s.SetVelocity(p.Entity, v)
	p.spin = twirl{spinLasts, st}
	p.SetFlag(s.known.living, spinsFlag, true)
	sound := key.Key("minecraft:item.trident.throw")
	if own, ok := s.env.Spells.Voice(loot.SpinSound, st); ok {
		sound = s.data.Reg[sounds].Key(own)
	}
	s.play(p.Entity, sound, 1, 1, true)
	s.blunt(p, slot, st, 1)
}

// spins hits whom a player runs into while it spins.
func (s *Entities) spins(r *room, p *Player) {
	if p.spin.left <= 0 {
		return
	}
	if p.spin.left--; p.spin.left > 0 {
		back := geom.Vec3{X: -p.pace.X, Y: -p.pace.Y, Z: -p.pace.Z}
		var victim *entity.Entity
		r.ents.InBox(sweptBox(p.Body.Box(), back), func(o *entity.Entity) bool {
			if o != p.Entity && LivingOf(o) != nil && hittable(o) {
				victim = o
			}
			return victim == nil
		})
		if victim == nil {
			return
		}
		if s.env.Listener.Spinning(p.Entity, victim) && s.in(r, victim) && s.in(r, p.Entity) {
			s.Strike(p, victim) // whatever the main hand holds, they touch
			if s.in(r, p.Entity) {
				s.SetVelocity(p.Entity, scaled(p.pace, geom.Vec3{X: 1, Y: 1, Z: 1}, spinBounce))
			}
		}
	}
	p.spin = twirl{}
	p.SetFlag(s.known.living, spinsFlag, false)
}
