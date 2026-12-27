package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Weapons answers what enchantments and durability of a weapon do.
type Weapons interface {
	// Sharpness returns the damage that enchantments add against a type of being.
	Sharpness(weapon item.Stack, victim registry.ID) float32
	// Push returns how many times harder than usual a hit pushes, 0 for no difference.
	Push(weapon item.Stack) float32
	// Flame returns for how many ticks a hit sets on fire.
	Flame(weapon item.Stack) int32
	// Sweep returns the share of the damage that those next to the victim take.
	Sweep(weapon item.Stack) float32
	// Blunt returns what is left of a weapon after it was used.
	Blunt(weapon item.Stack) item.Stack
	// Shot returns what a bow adds to an arrow.
	Shot(bow, arrow item.Stack) Bonus
}

// Bonus is what the enchantments of a bow do.
type Bonus struct {
	Damage  float64
	Push    float32 // levels
	Fire    int32   // ticks
	Endless bool    // the arrow is not used up
}

const (
	mobAttack    key.Key = "minecraft:mob_attack"
	playerAttack key.Key = "minecraft:player_attack"
	cramming     key.Key = "minecraft:cramming"

	pushShare   = 0.5 // of a block per tick, for each point of attack knockback
	critical    = 1.5
	fullForce   = 0.9 // share of the pause between two hits from which on a hit is a strong one
	sweepSide   = 1.0
	sweepUp     = 0.25
	sweepReach  = 9.0 // squared
	attackCost  = 0.1
	lagReach    = 3 // blocks that a client may be ahead
	halfSwing   = 0.5
	mostAttacks = 20 // ticks per second
)

// swing shows others how a being moves its main hand.
func (s *Entities) swing(e *entity.Entity) {
	s.env.Audience.Watchers(e, &out.Animation{ID: int32(e.ID), Code: out.SwingMain})
}

// strikes is a hit with a mob's own hands, or with what it holds.
func strikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	s.swing(e)
	weapon := m.Gear[MainHand]
	damage := float32(m.Value(s.known.attackDamage))
	if s.env.Weapons != nil && weapon.Count > 0 {
		damage += s.env.Weapons.Sharpness(weapon, o.Type)
	}
	if !s.Hurt(o, Source{Type: s.Damage(mobAttack).Type, By: e}, damage) || !alive(o) {
		return
	}
	s.shove(o, e, float32(m.Value(s.known.attackPush)), weapon)
	if m.kind != nil && m.kind.hit != nil {
		m.kind.hit(s, e, m, o)
	}
}

// kindles sets the victim of a burning being on fire.
func kindles(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
	if harm := s.adversity(s.Level(e), blockAt(e.Body.Pos)); m.Fire > 0 && m.Gear[MainHand].Count <= 0 && s.rand.Float32() < harm*0.3 {
		s.Ignite(victim, 2*int32(harm)*perSecond)
	}
}

// shove pushes a being the way its attacker looks.
func (s *Entities) shove(o, by *entity.Entity, points float32, weapon item.Stack) {
	if s.env.Weapons != nil && weapon.Count > 0 {
		points += s.env.Weapons.Push(weapon)
	}
	l := LivingOf(o)
	if points <= 0 || l == nil {
		return
	}
	sin, cos := math.Sincos(float64(by.Body.Rot.Yaw) * math.Pi / 180)
	s.Knock(o, l, float64(points)*pushShare, sin, -cos)
}

// Reaches reports whether a player is close enough to an entity to touch it.
func (s *Entities) Reaches(p *Player, e *entity.Entity) bool {
	eyes := p.Body.Pos
	eyes.Y += float64(s.eye(p.Entity))
	b := e.Body.Box()
	d := geom.Vec3{
		X: max(b.Min.X-eyes.X, 0, eyes.X-b.Max.X), Y: max(b.Min.Y-eyes.Y, 0, eyes.Y-b.Max.Y), Z: max(b.Min.Z-eyes.Z, 0, eyes.Z-b.Max.Z),
	}
	reach := p.Value(s.known.entityReach) + lagReach
	return d.X*d.X+d.Y*d.Y+d.Z*d.Z < reach*reach
}

// force returns how much of the pause since the last hit is over, from 0 to 1.
func (p *Player) force(s *Entities) float32 {
	pause := mostAttacks / p.Value(s.known.attackSpeed)
	return float32(min(max((float64(p.swung)+halfSwing)/pause, 0), 1))
}

// Attack lets a player hit an entity. It returns false when that is not possible.
func (s *Entities) Attack(p *Player, e *entity.Entity) bool {
	if !alive(p.Entity) || !alive(e) || e == p.Entity || p.Dead() || p.Mode == Spectator || s.roomOf(e) != s.roomOf(p.Entity) || !s.Reaches(p, e) {
		return false
	}
	weapon, force := p.Gear[MainHand], p.force(s)
	p.swung = 0
	damage := float32(p.Value(s.known.attackDamage)) * (0.2 + force*force*0.8)
	var extra float32
	if s.env.Weapons != nil && weapon.Count > 0 {
		extra = s.env.Weapons.Sharpness(weapon, e.Type) * force
	}
	if damage <= 0 && extra <= 0 {
		return false
	}
	strong, runs := force > fullForce, p.Flag(s.known.flags, flagSprinting)
	push := float32(p.Value(s.known.attackPush))
	if runs && strong {
		push++
		s.play(p.Entity, "minecraft:entity.player.attack.knockback", 1, 1, true)
	}
	crit := strong && !runs && p.Fallen > 0 && !p.Body.OnGround && p.Vehicle == 0 && p.fluids.Water <= 0 && !p.Abilities.Flying && LivingOf(e) != nil
	if crit {
		damage *= critical
	}
	victim := LivingOf(e)
	if s.env.Weapons != nil && weapon.Count > 0 && victim != nil {
		if flame := s.env.Weapons.Flame(weapon); flame > 0 {
			s.Ignite(e, flame)
		}
	}
	src := Source{Type: s.Damage(playerAttack).Type, By: p.Entity}
	if !s.Hurt(e, src, damage+extra) {
		s.play(p.Entity, "minecraft:entity.player.attack.nodamage", 1, 1, true)
		return true
	}
	if alive(e) {
		s.shove(e, p.Entity, push, weapon)
	}
	if push > 0 {
		s.SetSprinting(p, false)
	}
	sweeps := strong && !crit && !runs && p.Body.OnGround && weapon.Count > 0 && s.data.Tagged(itemTypes, "minecraft:swords", weapon.Item)
	switch {
	case sweeps:
		s.sweepAside(p, e, src, damage, weapon)
	case crit:
		s.play(p.Entity, "minecraft:entity.player.attack.crit", 1, 1, true)
		s.show(e, &out.Animation{ID: int32(e.ID), Code: out.CriticalHit})
	case strong:
		s.play(p.Entity, "minecraft:entity.player.attack.strong", 1, 1, true)
	default:
		s.play(p.Entity, "minecraft:entity.player.attack.weak", 1, 1, true)
	}
	if s.env.Weapons != nil && weapon.Count > 0 && victim != nil && !p.Abilities.Instabuild {
		p.Inventory.Set(p.Held, s.env.Weapons.Blunt(p.Inventory.Get(p.Held)))
	}
	p.Tire(attackCost)
	return true
}

// sweepAside hits everybody next to a victim.
func (s *Entities) sweepAside(p *Player, e *entity.Entity, src Source, damage float32, weapon item.Stack) {
	hit := float32(1)
	if s.env.Weapons != nil {
		hit += s.env.Weapons.Sweep(weapon) * damage
	}
	r := s.roomOf(p.Entity)
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), sweepSide, sweepUp, sweepSide), func(o *entity.Entity) bool {
		if o != e && o != p.Entity && LivingOf(o) != nil && between(o.Body.Pos, p.Body.Pos) < sweepReach {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		if s.in(r, o) && s.in(r, p.Entity) && s.Hurt(o, src, hit) && s.in(r, o) {
			s.shove(o, p.Entity, 0.8, item.Stack{})
		}
	}
	s.play(p.Entity, "minecraft:entity.player.attack.sweep", 1, 1, true)
}
