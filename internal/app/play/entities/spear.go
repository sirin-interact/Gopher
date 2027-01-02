package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Spears go through everybody in a line. They stab, or hit with the speed of who holds them out.

const (
	leastSpeedKey = "min_speed"
	leastGapKey   = "min_relative_speed"
	longestKey    = "max_duration_ticks"
)

// touched are those whom a spear has reached since it was raised.
type touched map[entity.ID]contact

type contact struct {
	until int32 // tick of its use until which it leaves them in peace
	hit   bool
}

// alongSpear returns everybody whom a weapon reaches in the direction in which its player looks, and more blocks beyond.
func (s *Entities) alongSpear(p *Player, st item.Stack, more float64) (list []*entity.Entity) {
	least, most, margin := rangeOf(p, s.compoundPart(st, rangePart))
	most += more
	r, eyes, way := s.roomOf(p.Entity), p.Body.Pos, p.Body.Rot.Direction()
	eyes.Y += float64(s.eye(p.Entity))
	at := func(far float64) geom.Vec3 { return plus(eyes, overlay(way, far, far, far)) }
	from, to := at(least), at(most)
	if hit, blocked := r.space.Trace(eyes, to); blocked {
		if to = hit.At; between(eyes, to) < least*least {
			return nil
		}
	}
	box := entity.Grow(geom.AABB{Min: from, Max: from}, margin, margin, margin)
	r.ents.InBox(sweptBox(box, geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}), func(o *entity.Entity) bool {
		if o == p.Entity || !hittable(o) && !s.reacts(o) || o.ID == p.Vehicle || o.Vehicle != 0 && o.Vehicle == p.Vehicle {
			return true
		}
		if pierces(o.Body.Box(), margin, from, to) {
			list = append(list, o)
		}
		return true
	})
	return list
}

// pierces reports whether a spear between two points hits a body with some margin around it. Closer by than the margin, the body itself has to
// be in the way.
func pierces(body geom.AABB, margin float64, from, to geom.Vec3) bool {
	_, _, ok := entity.Clip(entity.Grow(body, margin, margin, margin), from, to)
	if !ok {
		_, _, ok = entity.Clip(body, from, to)
	}
	return ok || entity.Overlap(body, geom.AABB{Min: from, Max: from})
}

// Stab lets a player thrust the spear in its hand. It returns false when it holds none, or is not ready yet.
func (s *Entities) Stab(p *Player) bool {
	st, slot := p.equipment(MainHand), p.Held
	about := s.compoundPart(st, piercingPart)
	if !alive(p.Entity) || p.Dead() || p.Mode == Spectator || about == nil || p.using.what != idle || s.cools(p, st) || !s.charged(p, st) {
		return false
	}
	force := s.Force(p)
	pushes, known := about.Bool("deals_knockback")
	unseats, _ := about.Bool("dismounts")
	base := float32(p.Value(s.known.attackDamage)) * (weakShare + force*force*(1-weakShare))
	hit, wears := false, false
	for _, o := range s.alongSpear(p, st, 0) {
		if s.reacts(o) {
			hit = s.pokes(p, o, unseats) || hit
		} else if s.spears(p, o, st, base, force, pushes || !known, unseats) {
			hit, wears = true, true
		}
	}
	if !alive(p.Entity) {
		return true
	}
	p.swung = 0
	if points := s.attackWear(st); wears && points > 0 {
		s.blunt(p, slot, st, points)
	}
	s.spearSounds(p, about, hit)
	s.Tire(p, attackCost, Hitting)
	s.lunges(p, MainHand, st)
	return true
}

func (s *Entities) spearSounds(p *Player, about *nbt.Compound, hit bool) {
	if name, ok := soundOf(first(about.Get("sound"))); ok {
		s.play(p.Entity, name, 1, 1, false) // whose client plays it by itself
	}
	if name, ok := soundOf(first(about.Get("hit_sound"))); hit && ok {
		s.play(p.Entity, name, 1, 1, true)
	}
}

// spears is one victim of a spear.
func (s *Entities) spears(p *Player, o *entity.Entity, st item.Stack, damage, force float32, pushes, unseats bool) bool {
	r := s.roomOf(p.Entity)
	if !s.in(r, o) || !s.in(r, p.Entity) || p.Dead() || !s.env.Listener.Attacking(p, o, true) || !s.in(r, o) || !s.in(r, p.Entity) || p.Dead() {
		return false
	}
	src := Source{Type: s.damageOf(st, playerAttack), By: p.Entity}
	damage += (s.sharpened(st, o, src, damage) - damage) * force
	if !(damage > 0) || !s.Hurt(o, src, damage) {
		return false
	}
	if s.in(r, o) && pushes { // the harm of spears itself pushes nobody
		s.shove(o, p.Entity, float32(hitPush/pushShare)+s.punch(st, o, src, float32(p.Value(s.known.attackPush))), ShovedByHit)
	}
	if s.in(r, o) && unseats {
		s.unseats(o)
	}
	if s.in(r, o) {
		s.aftermath(o, src, st)
	}
	return true
}

// reacts reports whether something is an interaction, which spears reach although they do not hurt it.
func (s *Entities) reacts(o *entity.Entity) bool { return s.Types.Info(o.Type).Class == "Interaction" }

// pokes lets a player reach an interaction with a spear, which notes that. It feels it, and may lose its seat, only when it responds.
func (s *Entities) pokes(p *Player, o *entity.Entity, unseats bool) bool {
	r := s.roomOf(p.Entity)
	if !s.in(r, o) || !s.in(r, p.Entity) || p.Dead() || !s.env.Listener.Attacking(p, o, true) || !s.in(r, o) || !s.in(r, p.Entity) {
		return false
	}
	if s.noteClick(p, o, "attack"); s.silent(o) {
		return false
	}
	if unseats {
		s.unseats(o)
	}
	return true
}

// unseats throws a rider off with a spear.
func (s *Entities) unseats(o *entity.Entity) {
	if o.Vehicle != 0 && !s.rules(entityTypes, "minecraft:cannot_be_dismounted_by_item_usage", o.Type) {
		s.Dismount(o)
	}
}

// charge lets a spear hit that its player holds out. ticks is for how long.
func (s *Entities) charge(p *Player, st item.Stack, ticks int32) {
	about := s.compoundPart(st, kineticPart)
	ticks -= number(about, "delay_ticks", 0)
	if about == nil || ticks <= 0 {
		return
	}
	r, way := s.roomOf(p.Entity), p.Body.Rot.Direction()
	pace := func(e *entity.Entity) float64 {
		v := paceOf(e)
		if mount := r.ents.ByID(e.Vehicle); mount != nil {
			v = geom.Vec3{X: mount.Body.Pos.X - vesselWas(mount).X, Y: mount.Body.Pos.Y - vesselWas(mount).Y, Z: mount.Body.Pos.Z - vesselWas(mount).Z}
		}
		return (v.X*way.X + v.Y*way.Y + v.Z*way.Z) * perSecond
	}
	own, hit, poked := pace(p.Entity), false, false
	for _, o := range s.alongSpear(p, st, max(own, 0)/perSecond) { // as far as it will be in a tick
		if !s.in(r, p.Entity) || !s.in(r, o) || p.touched[o.ID].until > ticks {
			continue
		}
		gap := max(own-pace(o), 0)
		meets := func(name string) bool {
			c, ok := about.Compound(name)
			return ok && ticks <= number(c, longestKey, math.MaxInt32) && own >= decimal(c, leastSpeedKey, 0) && gap >= decimal(c, leastGapKey, 0)
		}
		hurts, pushes, unseats := meets("damage_conditions"), meets("knockback_conditions"), meets("dismount_conditions")
		hits := hurts || pushes || unseats
		if p.touched[o.ID] = (contact{ticks + number(about, "contact_cooldown_ticks", 10), hits && !s.reacts(o) || p.touched[o.ID].hit}); !hits { // too slow a touch counts, too
			continue
		}
		if s.reacts(o) {
			poked = s.pokes(p, o, unseats) || poked
			continue
		}
		damage := float32(0)
		if hurts { // effects and what the spear adds to a thrust do not count
			damage = float32(p.Base(s.known.attackDamage)) + float32(math.Floor(gap*decimal(about, "damage_multiplier", 1)))
		}
		hit = s.spears(p, o, st, damage, 1, pushes, unseats) || hit
	}
	if hit || poked {
		s.show(p.Entity, &out.EntityStatus{ID: int32(p.ID), Code: s.known.speared}) // clients play the sound
	}
	if hit {
		n := 0
		for _, c := range p.touched {
			if c.hit {
				n++
			}
		}
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:spear_mobs", Number: feat.Num(float64(n))})
	}
	if hit && alive(p.Entity) {
		if points := s.attackWear(st); points > 0 {
			s.blunt(p, p.slot(p.using.off), st, points)
		}
	}
}

// paceOf is how fast a being gets on. Who stands on something does not fall, although it is always pulled down.
func paceOf(e *entity.Entity) geom.Vec3 {
	if p, ok := e.Logic.(*Player); ok {
		return p.pace
	}
	if m, ok := e.Logic.(*Mob); ok && m.Still { // pushes stay in its speed, but it does not move
		return geom.Vec3{}
	}
	v := e.Body.Vel
	if e.Body.OnGround {
		v.Y = max(v.Y, 0)
	}
	return v
}

// vesselWas returns where a mount was before its last move.
func vesselWas(e *entity.Entity) geom.Vec3 {
	if v, ok := e.Logic.(vessel); ok {
		return v.hull().was.Pos
	}
	return geom.Vec3{X: e.Body.Pos.X - e.Body.Vel.X, Y: e.Body.Pos.Y - e.Body.Vel.Y, Z: e.Body.Pos.Z - e.Body.Vel.Z}
}
