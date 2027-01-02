package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	mobAttack    key.Key = "minecraft:mob_attack"
	playerAttack key.Key = "minecraft:player_attack"
	cramming     key.Key = "minecraft:cramming"

	maceSmash key.Key = "minecraft:mace_smash"

	smashFrom   = 1.5 // blocks of a fall
	weakShare   = 0.2 // of the damage that a hit without any pause does
	pushShare   = 0.5 // of a block per tick, for each point of attack knockback
	critical    = 1.5
	fullForce   = 0.9 // share of the pause between two hits from which on a hit is a strong one
	sweepSide   = 1.0
	sweepUp     = 0.25
	sweepReach  = 9.0 // squared
	sweepPace   = 2.5 // times its speed: who moves faster does not sweep
	attackCost  = 0.1
	early       = 5 // ticks that a hit may come before a weapon is ready for it
	lagReach    = 3 // blocks that a client may be ahead
	halfSwing   = 0.5
	swingAgain  = 4  // ticks after which others see the next swing of a mob
	mostAttacks = 20 // ticks per second
)

// swing shows others how a mob moves its main hand, unless the hand has only begun to move.
func (s *Entities) swing(e *entity.Entity, m *Mob) {
	if s.clock < m.swung {
		return
	}
	m.swung = s.clock + swingAgain
	s.env.Audience.Watchers(e, &out.Animation{ID: int32(e.ID), Code: out.SwingMain})
}

const wavesFor = 4 // ticks of a swing, during which the next one does not show

// waves shows the arm of a player who does something that clients do not foresee. They tell no swing of their own then.
func (s *Entities) waves(p *Player, slot int) {
	if s.clock < p.waving {
		return
	}
	p.waving = s.clock + wavesFor
	m := &out.Animation{ID: int32(p.ID), Code: out.SwingMain}
	if slot == p.slot(true) {
		m.Code = out.SwingOff
	}
	if p.send(m); slices.Contains(s.data.Packets["play.serverbound"], "swing") {
		s.env.Audience.Watchers(p.Entity, m)
	}
}

// strikes is a hit with a mob's own hands, or with what it holds.
func strikes(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if alive(s.roomOf(e).ents.ByID(d.other)) {
		s.swing(e, m)
		hits(s, e, m, d)
	}
}

// hits is strikes of somebody whose arm nobody sees moving, such as those that bite. A mob that has fallen by d.n blocks may smash.
func hits(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if _, cube := m.Nature.(*Slime); cube && s.Mates(o, e) {
		return
	}
	if !s.blows(r, e, m, o, float64(d.n)) && d.n > 0 && s.still(r, e, m) {
		edit(e, func(b *entity.Body) { b.Vel.Y = d.at.Y }) // it falls on
		m.cushion = nil
	}
}

// blows reports whether a mob has smashed somebody with what it holds. It may also hit without that.
func (s *Entities) blows(r *room, e *entity.Entity, m *Mob, o *entity.Entity, fallen float64) (smash bool) {
	if !alive(o) {
		return false
	}
	weapon, usual := m.Gear[MainHand], mobAttack
	if smash = s.smashing(e, o, weapon, fallen); !s.still(r, e, m) || !s.in(r, o) {
		return false
	}
	if smash {
		usual = maceSmash
	}
	src := Source{Type: s.damageOf(weapon, usual), By: e}
	points := s.sharpened(weapon, o, src, s.hitsFor(e, m, o))
	if smash {
		points += s.smashed(fallen, weapon, o, src)
	}
	if !s.Hurt(o, src, points) {
		return false
	}
	if alive(o) && (m.kind == nil || !m.kind.flings) {
		s.shove(o, e, s.punch(weapon, o, src, float32(m.Value(s.known.attackPush))), ShovedByHit)
	}
	if smash && s.in(r, o) && s.still(r, e, m) {
		s.quakes(e, o, fallen > deepSmash)
	}
	s.aftermath(o, src, weapon)
	if alive(o) && alive(e) && m.kind != nil && m.kind.hit != nil {
		m.kind.hit(s, e, m, o)
	}
	return smash
}

// LetHit lets a mob hit somebody at any distance with what it holds.
func (s *Entities) LetHit(e, o *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		s.blows(s.roomOf(e), e, m, o, 0)
	}
}

// kindles sets the victim of a burning being on fire.
func kindles(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
	if harm := s.adversity(s.Level(e), blockAt(e.Body.Pos)); m.Fire > 0 && m.Gear[MainHand].Count <= 0 && s.rand.Float32() < harm*0.3 {
		s.IgniteBy(victim, 2*int32(harm)*perSecond, Spark{By: e})
	}
}

// shove pushes a being the way its attacker looks.
func (s *Entities) shove(o, by *entity.Entity, points float32, why Shove) {
	l := LivingOf(o)
	if points <= 0 || l == nil {
		return
	}
	sin, cos := math.Sincos(float64(by.Body.Rot.Yaw) * math.Pi / 180)
	s.Knock(o, l, by, why, float64(points)*pushShare, sin, -cos)
}

// Reaches reports whether a player is close enough to an entity to touch it.
func (s *Entities) Reaches(p *Player, e *entity.Entity) bool {
	return s.gapTo(p, e) < p.Value(s.known.entityReach)+s.roomOf(p.Entity).set.Leniency
}

// Hits reports whether an entity is where a player hits it with what it holds.
func (s *Entities) Hits(p *Player, e *entity.Entity) bool {
	least, most := s.hitsFrom(p)
	gap := s.gapTo(p, e)
	return gap >= least && gap < most
}

// Strikes reports whether the present hit is the blow of a player at an entity, and not damage that a plugin does in its name.
func (s *Entities) Strikes(p *Player, e *entity.Entity) bool { return s.striking && s.Hits(p, e) }

// gapTo returns the distance between the eyes of a player and the box of an entity.
func (s *Entities) gapTo(p *Player, e *entity.Entity) float64 {
	eyes := p.Body.Pos
	eyes.Y += float64(s.eye(p.Entity))
	b := e.Body.Box()
	d := geom.Vec3{
		X: max(b.Min.X-eyes.X, 0, eyes.X-b.Max.X), Y: max(b.Min.Y-eyes.Y, 0, eyes.Y-b.Max.Y), Z: max(b.Min.Z-eyes.Z, 0, eyes.Z-b.Max.Z),
	}
	return math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z)
}

// Force returns how much of the pause since the last hit of a player is over, from 0 to 1.
func (s *Entities) Force(p *Player) float32 {
	return float32(min(max((float64(p.swung)+halfSwing)/s.SwingPause(p), 0), 1))
}

// SwingPause is how many ticks a player has to wait for its next strong hit, and SinceSwing how many it did.
func (s *Entities) SwingPause(p *Player) float64 { return mostAttacks / p.Value(s.known.attackSpeed) }
func (p *Player) SinceSwing() int32              { return p.swung }
func (p *Player) SetSinceSwing(ticks int32)      { p.swung = max(ticks, 0) }

// charged reports whether the pause since the last hit was long enough for a weapon that has to be ready for the next one.
func (s *Entities) charged(p *Player, st item.Stack) bool {
	least, ok := nbt.AsFloat64(s.part(st, readyPart))
	return !ok || min((float64(p.swung)+early)/s.SwingPause(p), 1) >= least
}

// blow is one hit of a player with what it holds.
type blow struct {
	weapon item.Stack
	slot   int
	force  float32
	src    Source
	damage float32
	bare   float32 // damage without what enchantments and a fall add
	push   float32
	strong bool // the pause since the last hit was long enough
	runs   bool
	crit   bool
	smash  bool // a mace after a fall
	magic  bool // an enchantment adds to the damage
	lent   bool // nobody holds the weapon
}

func (s *Entities) blowOf(p *Player, e *entity.Entity) blow {
	x := blow{weapon: p.equipment(MainHand), slot: p.Held, force: s.Force(p), src: Source{By: p.Entity}}
	x.strong, x.runs = x.force > fullForce, p.Flag(s.known.flags, flagSprinting)
	usual := float32(p.Value(s.known.attackDamage))
	if s.whirls(p) {
		x.weapon, usual, x.lent = p.spin.with, p.spin.hurts, p.spin.lent
	}
	usualType := playerAttack
	if x.smash = s.smashing(p.Entity, e, x.weapon, p.Fallen); x.smash {
		usualType = maceSmash
	}
	x.src.Type = s.damageOf(x.weapon, usualType)
	extra := s.sharpened(x.weapon, e, x.src, usual) - usual
	x.damage = usual * (weakShare + x.force*x.force*(1-weakShare))
	x.bare = x.damage
	if x.smash {
		x.damage += s.smashed(p.Fallen, x.weapon, e, x.src)
	}
	x.push = s.punch(x.weapon, e, x.src, float32(p.Value(s.known.attackPush)))
	if x.runs && x.strong {
		x.push++
	}
	x.crit = x.strong && s.CanCrit(p, e)
	if x.src.Critical = x.crit; x.crit {
		x.damage *= critical
	}
	x.damage += extra * x.force
	x.magic = extra*x.force > 0
	return x
}

// CanCrit reports whether a blow on somebody would be a critical one, if it is strong enough.
func (s *Entities) CanCrit(p *Player, e *entity.Entity) bool {
	set := &s.roomOf(p.Entity).set
	return !set.NoCrits && !p.Flag(s.known.flags, flagSprinting) && p.Fallen > 0 && !p.Body.OnGround && p.Vehicle == 0 && p.fluids.Water <= 0 &&
		!p.Abilities.Flying && p.Effect(s.known.blindness) == 0 && LivingOf(e) != nil
}

// smashing reports whether somebody hits with a mace who has fallen far enough for a smash.
func (s *Entities) smashing(by, e *entity.Entity, weapon item.Stack, fallen float64) bool {
	if !s.isItem(weapon, "minecraft:mace") {
		return false
	}
	is := fallen > smashFrom && !by.Flag(s.known.flags, flagGliding)
	return is && LivingOf(e) == nil || LivingOf(e) != nil && s.env.Listener.Smashing(by, e, weapon, is)
}

// smashed is what a fall adds to the damage of a mace: much for the first blocks, less for the others.
func (s *Entities) smashed(fallen float64, weapon item.Stack, e *entity.Entity, src Source) float32 {
	depth := float32(fallen)
	bonus := 4*min(depth, 3) + 2*min(max(depth-3, 0), 5) + max(depth-8, 0)
	if weapon.Patch != nil {
		bonus += s.env.Spells.Change(loot.SmashDamage, gearNames[MainHand], weapon, 0, s.hitContext(e, src)) * depth
	}
	return bonus
}

// Attack lets a player hit an entity. It returns false when that is not possible.
func (s *Entities) Attack(p *Player, e *entity.Entity) bool {
	if !alive(p.Entity) || !alive(e) || s.roomOf(e) != s.roomOf(p.Entity) || !s.charged(p, p.equipment(MainHand)) {
		return false
	}
	return s.Hits(p, e) && s.Strike(p, e)
}

// Unstrikable reports whether p attacks something in its reach that no client lets it attack: an item or an arrow.
func (s *Entities) Unstrikable(p *Player, e *entity.Entity) bool {
	if !alive(p.Entity) || !alive(e) || s.roomOf(e) != s.roomOf(p.Entity) || !s.Hits(p, e) {
		return false
	}
	switch x := e.Logic.(type) {
	case *Item:
		return true
	case *Projectile:
		return x.flight.arrow
	}
	return false
}

// Strike is Attack for an entity that may be out of reach.
func (s *Entities) Strike(p *Player, e *entity.Entity) bool {
	if !alive(p.Entity) || !alive(e) || e == p.Entity || p.Dead() || p.Mode == Spectator || s.roomOf(e) != s.roomOf(p.Entity) {
		return false
	}
	_, unhittable := e.Logic.(thing)
	if !s.env.Listener.Attacking(p, e, !unhittable) || !alive(p.Entity) || !alive(e) || p.Dead() || s.roomOf(e) != s.roomOf(p.Entity) {
		return false
	}
	if s.noteClick(p, e, "attack"); s.silent(e) {
		return true
	}
	if p.ready(s); !alive(p.Entity) || !alive(e) || p.Dead() {
		return false
	}
	switch x := e.Logic.(type) {
	case thing:
		return false
	case *Hanging, *Knot, *Cushion:
		return s.Hurt(e, Source{Type: s.Damage(playerAttack).Type, By: p.Entity}, 0)
	case *Projectile:
		if s.deflect(p, e, x) {
			return true
		}
		sound, hit := key.Key("minecraft:entity.player.attack.nodamage"), s.hitBack(e, x, Source{Type: s.Damage(playerAttack).Type, By: p.Entity})
		if hit {
			sound = "minecraft:entity.player.attack.weak"
			if s.Force(p) > fullForce {
				sound = "minecraft:entity.player.attack.strong"
			}
		}
		s.play(p.Entity, sound, 1, 1, true)
		return hit
	}
	r, x := s.roomOf(p.Entity), s.blowOf(p, e)
	if !s.in(r, p.Entity) || !s.in(r, e) || p.Dead() {
		return false
	}
	hurt, struck := false, s.struck(e)
	s.striking = true
	defer func() {
		s.striking = false
		struck(hurt)
	}()
	if x.damage <= 0 {
		s.exhaust(p, e, x.force)
		return false
	}
	if x.runs && x.strong {
		s.play(p.Entity, "minecraft:entity.player.attack.knockback", 1, 1, true)
	}
	victim, before := LivingOf(e), float32(0)
	if victim != nil {
		before = victim.Health
	}
	hurt = s.Hurt(e, x.src, x.damage)
	if s.exhaust(p, e, x.force); !s.in(r, p.Entity) {
		return hurt
	}
	if !hurt {
		s.play(p.Entity, "minecraft:entity.player.attack.nodamage", 1, 1, true)
		return true
	}
	if victim != nil {
		s.env.Count.Add(p.Entity, feat.Custom, "minecraft:damage_dealt", tenths(before-victim.Health))
		if s.part(x.weapon, weaponPart) != nil {
			s.tally(p, x.weapon)
		}
	}
	if alive(e) {
		s.shove(e, p.Entity, x.push, ShovedByHit)
	}
	if x.push > 0 && !s.roomOf(p.Entity).set.KeepSprint {
		s.SetSprinting(p, false)
	}
	held := p.equipment(MainHand)
	sweeps := x.strong && !x.crit && !x.runs && p.Body.OnGround && p.stride < sweepPace*p.Value(s.known.speed) && held.Count > 0 && s.data.Tagged(itemTypes, "minecraft:swords", held.Item)
	switch {
	case sweeps:
		s.sweepAside(p, e, &x)
	case x.crit:
		s.play(p.Entity, "minecraft:entity.player.attack.crit", 1, 1, true)
		s.show(e, &out.Animation{ID: int32(e.ID), Code: out.CriticalHit})
	case x.strong:
		s.play(p.Entity, "minecraft:entity.player.attack.strong", 1, 1, true)
	default:
		s.play(p.Entity, "minecraft:entity.player.attack.weak", 1, 1, true)
	}
	if x.smash {
		s.smashes(p, e)
	}
	if x.magic {
		s.show(e, &out.Animation{ID: int32(e.ID), Code: out.MagicCriticalHit})
	}
	if s.aftermath(e, x.src, x.weapon); x.smash {
		p.Fallen = 0
	}
	if LivingOf(e) != nil && alive(p.Entity) {
		switch points := s.attackWear(x.weapon); {
		case points <= 0:
		case !x.lent:
			s.blunt(p, x.slot, x.weapon, points)
		case !p.Abilities.Instabuild:
			if lost := s.wearOf(x.weapon, points); lost > 0 {
				s.env.Listener.Wearing(p, x.weapon, MainHand, points, lost)
			}
		}
	}
	s.Tire(p, s.hunger(p).Hit, Hitting)
	return true
}

// exhaust begins the pause after a hit. That is after listeners were asked about the damage, who can still see how strong the hit is.
func (s *Entities) exhaust(p *Player, e *entity.Entity, force float32) {
	if s.env.Listener.Resetting(p, e, force) {
		p.swung = 0
	}
}

// tenths is damage as statistics count it.
func tenths(damage float32) int64 {
	if !(damage > 0 && damage < math.MaxFloat32/10) {
		return 0
	}
	return int64(math.Round(float64(damage) * 10))
}

// struck returns what ends the strike of a player. The client of another one that was hit hears of its speed at once, and the server forgets that
// again. Listeners are told of the speed before the strike, as on Paper.
func (s *Entities) struck(e *entity.Entity) (end func(hurt bool)) {
	p, ok := e.Logic.(*Player)
	if !ok {
		return func(bool) {}
	}
	was, shown, coasts, rest, sway := e.Body.Vel, s.paceOf(e), p.coasting, p.restY, p.sway
	return func(hurt bool) {
		if hurt && p.velocityDue && alive(e) && s.tellSpeed(p, s.paceOf(e), shown) {
			p.coasting, p.restY, p.sway = coasts, rest, sway
			edit(e, func(b *entity.Body) { b.Vel = was })
		}
	}
}

// attackWear returns how much a hit wears off a weapon. What is none does not suffer.
func (s *Entities) attackWear(weapon item.Stack) int32 {
	if c := s.compoundPart(weapon, weaponPart); c != nil {
		return number(c, "item_damage_per_attack", 1)
	}
	return 0
}

// sweepAside hits everybody next to a victim.
func (s *Entities) sweepAside(p *Player, e *entity.Entity, x *blow) {
	hit := float32(1)
	if s.known.sweeping != registry.None {
		hit += float32(p.Value(s.known.sweeping)) * x.bare
	}
	r, src := s.roomOf(p.Entity), x.src
	src.Manner = Swept
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), sweepSide, sweepUp, sweepSide), func(o *entity.Entity) bool {
		if o != e && o != p.Entity && LivingOf(o) != nil && hittable(o) && between(o.Body.Pos, p.Body.Pos) < sweepReach {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		if s.in(r, o) && s.in(r, p.Entity) && s.Hurt(o, src, s.sharpened(x.weapon, o, src, hit)*x.force) && s.in(r, o) {
			s.shove(o, p.Entity, 0.8, ShovedBySweep)
			s.aftermath(o, src, x.weapon)
		}
	}
	s.play(p.Entity, "minecraft:entity.player.attack.sweep", 1, 1, true)
	sin, cos := math.Sincos(float64(p.Body.Rot.Yaw) * math.Pi / 180)
	if kind := s.data.ID(particleTypes, "minecraft:sweep_attack"); kind != registry.None {
		at := geom.Vec3{X: p.Body.Pos.X - sin, Y: p.Body.Pos.Y + float64(p.Body.Size.Height)/2, Z: p.Body.Pos.Z + cos}
		s.env.Audience.Near(r.Level, at, particleReach, nil, &out.Particles{Type: kind, At: at, Spread: [3]float32{float32(-sin), 0, float32(cos)}})
	}
}

const (
	particleTypes = "minecraft:particle_type"
	particleReach = 32
)

// spray lets particles fly around the middle of a being.
func (s *Entities) spray(by, e *entity.Entity, name key.Key, count int32, spread [3]float32, speed float32) {
	kind := s.data.ID(particleTypes, name)
	if kind == registry.None || count <= 0 {
		return
	}
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	s.env.Audience.Near(s.Level(e), at, particleReach, nil, &out.Particles{Type: kind, At: at, Spread: spread, Speed: speed, Count: count})
}
