package entities

import (
	"math"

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

// touched is a victim that a spear leaves in peace for a moment.
type touched struct {
	id    entity.ID
	until int32 // ticks of use
}

// alongSpear returns everybody whom a weapon reaches in the direction in which its player looks.
func (s *Entities) alongSpear(p *Player, st item.Stack) (list []*entity.Entity) {
	about := s.compoundPart(st, rangePart)
	least, most := decimal(about, "min_reach", 0), decimal(about, "max_reach", 3)
	if p.Abilities.Instabuild {
		least, most = decimal(about, "min_creative_reach", 0), decimal(about, "max_creative_reach", 5)
	}
	margin := decimal(about, "hitbox_margin", 0.3)
	r, eyes, way := s.roomOf(p.Entity), p.Body.Pos, direction(p.Body.Rot)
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
		if o == p.Entity || !hittable(o) || o.ID == p.Vehicle || o.Vehicle != 0 && o.Vehicle == p.Vehicle {
			return true
		}
		if _, _, ok := entity.Clip(entity.Grow(o.Body.Box(), margin, margin, margin), from, to); ok {
			list = append(list, o)
		}
		return true
	})
	return list
}

// Stab lets a player thrust the spear in its hand. It returns false when it holds none, or is not ready yet.
func (s *Entities) Stab(p *Player) bool {
	st, slot := p.equipment(MainHand), p.Held
	about := s.compoundPart(st, piercingPart)
	if !alive(p.Entity) || p.Dead() || p.Mode == Spectator || about == nil || p.using.what != idle || s.cools(p, st) {
		return false
	}
	ready, _ := nbt.AsFloat64(s.part(st, readyPart))
	force := p.force(s)
	if float64(force) < ready {
		return false
	}
	pushes, known := about.Bool("deals_knockback")
	unseats, _ := about.Bool("dismounts")
	base := float32(p.Value(s.known.attackDamage)) * (weakShare + force*force*(1-weakShare))
	hit := false
	for _, o := range s.alongSpear(p, st) {
		hit = s.spears(p, o, st, base, force, pushes || !known, unseats) || hit
	}
	if !alive(p.Entity) {
		return true
	}
	p.swung = 0
	if points := s.attackWear(st); hit && points > 0 {
		s.blunt(p, slot, st, points)
	}
	s.spearSounds(p, about, hit)
	s.Tire(p, attackCost, Hitting)
	s.lunges(p, MainHand, st)
	return true
}

func (s *Entities) spearSounds(p *Player, about *nbt.Compound, hit bool) {
	name, ok := soundOf(first(about.Get("sound")))
	if loud, known := soundOf(first(about.Get("hit_sound"))); hit && known {
		name, ok = loud, true
	}
	if ok {
		s.play(p.Entity, name, 1, 1, true)
	}
}

// spears is one victim of a spear.
func (s *Entities) spears(p *Player, o *entity.Entity, st item.Stack, damage, force float32, pushes, unseats bool) bool {
	r := s.roomOf(p.Entity)
	if !s.in(r, o) || !s.in(r, p.Entity) || p.Dead() {
		return false
	}
	src := Source{Type: s.Damage("minecraft:spear").Type, By: p.Entity}
	if src.Type < 0 {
		src.Type = s.Damage(playerAttack).Type
	}
	damage += (s.sharpened(st, o, src, damage) - damage) * force
	if !(damage > 0) || !s.Hurt(o, src, damage) {
		return false
	}
	if s.in(r, o) && pushes {
		s.shove(o, p.Entity, s.punch(st, o, src, float32(p.Value(s.known.attackPush))))
	}
	if s.in(r, o) && unseats && o.Vehicle != 0 {
		s.Dismount(o)
	}
	if s.in(r, o) {
		s.aftermath(o, src, st)
	}
	return true
}

// charge lets a spear hit that its player holds out. ticks is for how long.
func (s *Entities) charge(p *Player, st item.Stack, ticks int32) {
	about := s.compoundPart(st, kineticPart)
	ticks -= number(about, "delay_ticks", 0)
	if about == nil || ticks < 0 {
		return
	}
	r, way := s.roomOf(p.Entity), direction(p.Body.Rot)
	pace := func(e *entity.Entity) float64 {
		v := e.Body.Vel
		if q, ok := e.Logic.(*Player); ok {
			v = q.pace
		}
		if mount := r.ents.ByID(e.Vehicle); mount != nil {
			v = geom.Vec3{X: mount.Body.Pos.X - vesselWas(mount).X, Y: mount.Body.Pos.Y - vesselWas(mount).Y, Z: mount.Body.Pos.Z - vesselWas(mount).Z}
		}
		return (v.X*way.X + v.Y*way.Y + v.Z*way.Z) * perSecond
	}
	own, hit := pace(p.Entity), false
	for _, o := range s.alongSpear(p, st) {
		if !s.in(r, p.Entity) || !s.in(r, o) || p.spares(o.ID, ticks) {
			continue
		}
		gap := max(own-pace(o), 0)
		meets := func(name string) bool {
			c, ok := about.Compound(name)
			return ok && ticks <= number(c, longestKey, math.MaxInt32) && own >= decimal(c, leastSpeedKey, 0) && gap >= decimal(c, leastGapKey, 0)
		}
		hurts, pushes, unseats := meets("damage_conditions"), meets("knockback_conditions"), meets("dismount_conditions")
		if !hurts && !pushes && !unseats {
			continue
		}
		p.touched = append(p.touched, touched{o.ID, ticks + number(about, "contact_cooldown_ticks", 10)})
		damage := float32(0)
		if hurts {
			damage = float32(p.Value(s.known.attackDamage)) + float32(math.Floor(gap*decimal(about, "damage_multiplier", 1)))
		}
		hit = s.spears(p, o, st, damage, 1, pushes, unseats) || hit
	}
	if hit {
		s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:spear_mobs", Number: feat.Num(float64(len(p.touched)))})
	}
	if hit && alive(p.Entity) {
		s.spearSounds(p, about, true)
		if points := s.attackWear(st); points > 0 {
			s.blunt(p, p.slot(p.using.off), st, points)
		}
	}
}

// spares reports whether a spear has touched somebody a moment ago.
func (p *Player) spares(id entity.ID, ticks int32) bool {
	kept := p.touched[:0]
	found := false
	for _, x := range p.touched {
		if x.until > ticks {
			kept = append(kept, x)
			found = found || x.id == id
		}
	}
	p.touched = kept
	return found
}

// vesselWas returns where a mount was before its last move.
func vesselWas(e *entity.Entity) geom.Vec3 {
	if v, ok := e.Logic.(vessel); ok {
		return v.hull().was.Pos
	}
	return geom.Vec3{X: e.Body.Pos.X - e.Body.Vel.X, Y: e.Body.Pos.Y - e.Body.Vel.Y, Z: e.Body.Pos.Z - e.Body.Vel.Z}
}
