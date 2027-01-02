package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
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
	spinsFlag  = 4 // bit of the flags of all beings, next to usesItem

	// ShovedAside is why a shock wave pushes somebody.
	ShovedAside Shove = "PUSH"
)

// twirl is what somebody hits with while a trident pulls it along.
type twirl struct {
	left  int32 // ticks
	with  item.Stack
	hurts float32
	lent  bool // a plugin has given the item, which nobody holds
}

// smashes ends the fall of a player who hits a being with a mace. Its client hears of that at once, and Paper asks nobody.
func (s *Entities) smashes(p *Player, e *entity.Entity) {
	v := s.flow(p.Entity)
	v.Y = smashStops
	p.restY, p.coasting, p.sway.vel = 0, false, v
	edit(p.Entity, func(b *entity.Body) { b.Vel = v })
	p.send(&out.EntityVelocity{ID: int32(p.ID), Vel: v})
	height := p.Body.Pos.Y
	if p.cushion != nil {
		height = min(height, p.cushion.height)
	}
	p.cushion = &cushion{height: height, until: p.Age + blastLasts}
	s.quakes(p.Entity, e, p.Fallen > deepSmash)
}

// swoops ends the fall of a mob that is about to hit with a mace. The blow knows how deep that was, and how fast it goes on should the blow fail.
func (t *thought) swoops(d deed) deed {
	if t.m.Fallen > smashFrom && t.holds("minecraft:mace") {
		d.n, d.at.Y = float32(t.m.Fallen), t.b.Vel.Y
		t.b.Vel.Y = smashStops
		if t.w.s.data.Version.Protocol >= windOnly { // before that it is hurt when it lands
			t.m.cushion = &cushion{height: t.b.Pos.Y}
		}
	}
	return d
}

// quakes is heard of a mace that smashes somebody, and pushes everybody around away.
func (s *Entities) quakes(by, e *entity.Entity, deep bool) {
	r, sound := s.roomOf(by), key.Key("minecraft:item.mace.smash_air")
	if e.Body.OnGround {
		if sound = "minecraft:item.mace.smash_ground"; deep {
			sound = "minecraft:item.mace.smash_ground_heavy"
		}
	}
	if s.data.Version.Data > version263 {
		s.play(by, sound, 1, 1, true)
	} else { // also of those who are silent
		s.sound(r.Level, by.Body.Pos, sound, s.sourceOf(by), 1, 1)
	}
	below := e.Body.Pos
	below.Y -= sole
	s.happen(r.Level, blockAt(below), "PARTICLES_SMASH_ATTACK", waveDust)
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), waveReach, waveReach, waveReach), func(o *entity.Entity) bool {
		if p, ok := o.Logic.(*Player); ok && p.Abilities.Flying {
			return true
		}
		if o != e && o != by && LivingOf(o) != nil && hittable(o) && between(o.Body.Pos, e.Body.Pos) <= waveReach*waveReach && !s.tamedBy(o, by.UUID) {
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
		if push, ok := s.env.Listener.Shoving(o, by, ShovedAside, force, push); ok && alive(o) {
			s.SetVelocity(o, plus(s.paceOf(o), push))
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

// spinsSeated is the last version of data in which Riptide does something for a rider.
const spinsSeated = 4671

// whirl pulls a player along with its trident, in water and rain.
func (s *Entities) whirl(p *Player, slot int, st item.Stack, force float64) {
	r := s.roomOf(p.Entity)
	if p.fluids.Water <= 0 && !s.soaked(r, &p.Body) || p.Entity.Vehicle != 0 && s.data.Version.Data > spinsSeated {
		return
	}
	way := p.Body.Rot.Direction()
	push := geom.Vec3{X: way.X * force, Y: way.Y * force, Z: way.Z * force}
	if !s.env.Listener.Whirling(p, st, push) || !s.in(r, p.Entity) || p.Dead() || p.Inventory.Get(slot) != st {
		return
	}
	s.tally(p, st)
	if v, ok := limited(plus(s.flow(p.Entity), push)); ok { // the client launches itself and is told nothing
		p.restY, p.sway.vel = 0, v
		edit(p.Entity, func(b *entity.Body) { b.Vel = v })
	}
	s.spin(p, twirl{left: spinLasts, with: st, hurts: spinHurts})
	if sound := s.ownVoice(loot.SpinSound, st, "minecraft:item.trident.throw"); sound.Name != "" && !s.isSilent(p.Entity) {
		s.soundAlong(p.Entity, sound, sourcePlayers, 1, 1, nil)
	}
	s.blunt(p, slot, st, 1)
}

// Spin lets a player spin for some ticks and hit the first being in its way with an item that it does not have to hold. Without one only the
// strength counts.
func (s *Entities) Spin(p *Player, ticks int32, hurts float32, with item.Stack) {
	s.spin(p, twirl{left: ticks, with: with, hurts: hurts, lent: true})
}

func (s *Entities) spin(p *Player, x twirl) {
	p.spin = x
	if !slices.ContainsFunc(s.whirling, func(w whirling) bool { return w.p == p }) {
		s.whirling = append(s.whirling, whirling{p: p})
	}
	p.SetFlag(s.known.living, spinsFlag, true)
}

// whirls reports whether a player hits with its spin, and not only as it always does. Others can end that alone.
func (s *Entities) whirls(p *Player) bool {
	return p.spin.left > 0 && p.Flag(s.known.living, spinsFlag)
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
				v := scaled(p.pace, geom.Vec3{X: 1, Y: 1, Z: 1}, spinBounce) // the client bounces by itself and is told nothing
				p.restY, p.sway.vel = 0, v
				edit(p.Entity, func(b *entity.Body) { b.Vel = v })
			}
		}
	}
	p.spin = twirl{}
	p.SetFlag(s.known.living, spinsFlag, false)
}
