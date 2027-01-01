package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// dipped lets an arrow also give an effect for some ticks. Those that glow take none.
func (s *Entities) dipped(arrow item.Stack, effect key.Key, ticks int32) item.Stack {
	if s.arrowKind(arrow) != s.known.arrow {
		return arrow
	}
	saved := nbt.NewCompound()
	switch had := s.part(arrow, potionPart).(type) {
	case *nbt.Compound:
		saved = had.Clone()
	case string:
		saved.Put("potion", had)
	}
	list := nbt.NewList(nbt.CompoundKind)
	if had, ok := saved.List("custom_effects"); ok {
		list.Items = append(list.Items, had.Items...)
	}
	list.Append(nbt.NewCompound().Put("id", string(effect)).Put("duration", ticks).Put("amplifier", int8(0)))
	return s.with(arrow, "minecraft:potion_contents", saved.Put("custom_effects", list))
}

// comesBack sends a projectile back to where it came from, half as fast. It still belongs to who shot it, and flies through e when it
// meets it again. It is a dodges hook.
func comesBack(s *Entities, e *entity.Entity, _ *Mob, shot *entity.Entity, x *Projectile) bool {
	x.struck, x.sent = x.struck[:0], e.ID
	v := overlay(shot.Body.Vel, -0.5, -0.5, -0.5)
	if weightless, _ := shot.Meta[s.known.noGravity].(bool); x.flight.arrow && !weightless {
		v.Y -= 1.5 * x.flight.gravity // that has already pulled it down in this tick
	}
	s.SetVelocity(shot, v)
	return true
}

// Collide lets a projectile hit an entity at once, from where it is. It returns false when they are not in the same level.
func (s *Entities) Collide(e, o *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || e == o || r.ents.ByID(e.ID) != e || r.ents.ByID(o.ID) != o {
		return false
	}
	switch x := e.Logic.(type) {
	case *Projectile:
		if x.start == (geom.Vec3{}) { // it has not flown yet, and a pearl takes its owner there
			x.start = e.Body.Pos
		}
		if hit := x.strikes(o.ID, e.Body.Pos, e.Body.Vel); x.rocket != nil {
			s.rocketMeets(r, e, x, hit)
		} else {
			s.strikesAt(e, x, hit)
		}
	case *Bobber:
		was := x.met
		x.met = impact{other: o.ID, hit: entity.Strike{At: e.Body.Pos}, speed: e.Body.Vel}
		s.hook(r, e, x)
		x.met = was
	default:
		return false
	}
	return true
}

// CanHit reports whether a projectile hits an entity that is in its way. It hits nobody before it has left whoever shot it, or after it has done
// its work.
func (s *Entities) CanHit(e, o *entity.Entity) bool {
	r := s.roomOf(e)
	if r == nil || e == o || r.ents.ByID(e.ID) != e || r.ents.ByID(o.ID) != o {
		return false
	}
	switch x := e.Logic.(type) {
	case *Projectile:
		return !x.dealt && (x.away || x.shooterIn(r) == nil) && x.stopsAt(s, o)
	case *Bobber:
		by := r.ents.ByID(x.owner)
		return by != nil && x.catches(s, by, o)
	}
	return false
}

// GoOff lets a thrown potion or a wind charge do its work where it is. It returns false for everything else, and for one that does so already.
func (s *Entities) GoOff(e *entity.Entity) bool {
	x, ok := e.Logic.(*Projectile)
	if r := s.roomOf(e); !ok || x.dealt || !x.flight.breaks && !x.flight.gusts || r == nil || r.ents.ByID(e.ID) != e {
		return false
	}
	x.dealt, x.deeds = true, x.deeds[:0]
	if x.flight.lands(s, e, x, nil); alive(e) {
		s.exitAs(e, entity.Discarded, HitTarget)
	}
	return true
}

// TridentDamage is what a trident does to whom it hits, before armor. ok is false for everything else.
func TridentDamage(e *entity.Entity) (points float64, ok bool) {
	x, ok := e.Logic.(*Projectile)
	if !ok || !x.flight.kept {
		return 0, false
	}
	return x.Damage, true
}

// SetTridentDamage changes that for good. Files of the game have no place for it.
func SetTridentDamage(e *entity.Entity, points float64) bool {
	x, ok := e.Logic.(*Projectile)
	if !ok || !x.flight.kept || !drawable(points) {
		return false
	}
	x.Damage = points
	return true
}
