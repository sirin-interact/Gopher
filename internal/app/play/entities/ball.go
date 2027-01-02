package entities

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Things that fly straight on: fireballs, skulls and wind charges.

const (
	ballPush    = 0.1
	ballDrag    = float64(float32(0.95))
	wetBallDrag = float64(float32(0.8))

	snowOnBlaze = 3
	iceHurts    = 1.3 // for each block per tick
	scorchHurts = 5
	scorchTicks = 100
	blazeHurts  = 6
	mostYield   = 128
	skullHurts  = 8
	orphanHurts = 5 // a skull that nobody has shot
	skullPower  = 1
	skullHeals  = 5
	gustHurts   = 1
	gustPower   = 1.2
	breezePower = 3
	gustPush    = float32(1.22)
	gustOff     = 0.25 // blocks from the block it hits to where it bursts
	ballHighest = 30   // blocks above a level where they burst

	version263 = 5023 // version of the data of 26.3
)

// ownerless is what the shots of nobody deal out instead.
var ownerless = map[key.Key]key.Key{"minecraft:fireball": "minecraft:unattributed_fireball", "minecraft:wither_skull": magic}

func (s *Entities) ballHurts(e *entity.Entity, x *Projectile, victim *entity.Entity, points float32) bool {
	src := Source{Type: s.Damage(x.flight.harm).Type, By: s.shooterOf(e, x), Direct: e}
	if other, ok := ownerless[x.flight.harm]; ok && src.By == nil {
		if src.Type, src.alone = s.Damage(other).Type, true; other == magic {
			src.Direct = nil
		}
	}
	return s.Hurt(victim, src, points)
}

// Griefs reports whether a shot may change blocks. What a mob has shot may only do so under a rule. For all that is no shot, also for
// mobs themselves, it says yes without asking for that rule.
func (s *Entities) Griefs(e *entity.Entity) bool {
	x, ok := e.Logic.(*Projectile)
	if !ok {
		return true
	}
	_, mob := entityLogic[*Mob](s.shooterOf(e, x))
	return !mob || s.rule(s.Level(e), "minecraft:mob_griefing")
}

// Smashes reports whether what somebody shoots may break a pot or another fragile block. may tells whether an item lets adventurers break
// it. Since 26.3 they need an arrow or a trident that does, and shots of nobody break nothing where new players are adventurers. In 26.3
// shots of mobs never break anything.
func (s *Entities) Smashes(e *entity.Entity, may func(item.Stack) bool) bool {
	x, ok := e.Logic.(*Projectile)
	if !ok || s.data.Version.Data < version263 {
		return s.Griefs(e)
	}
	by := s.shooterOf(e, x)
	if by == nil {
		return s.env.NewMode == nil || s.env.NewMode() != Adventure
	}
	switch who := by.Logic.(type) {
	case *Mob:
		return s.data.Version.Data > version263 && s.Griefs(e)
	case *Player:
		return who.Mode != Adventure || x.flight.arrow && may(x.Item)
	}
	return true
}

// tooHigh reports whether a projectile is so far above its level that it bursts. Up to 26.3 only wind charges do.
func (x *Projectile) tooHigh(w *worker, y float64) bool {
	d := w.room.Dim
	return y > float64(d.MinY+d.Height())+ballHighest && (x.flight.gusts || x.flight.push > 0 && w.s.data.Version.Data > version263)
}

// bursts ends a projectile that is too high.
func (s *Entities) bursts(e *entity.Entity, x *Projectile) {
	if s.Types.Info(e.Type).Class != "SmallFireball" {
		x.flight.lands(s, e, x, nil)
	}
	s.Dismiss(e) // unless a plugin has done so during the explosion
}

// Burns reports whether something is on fire. What only looks like that is not.
func Burns(e *entity.Entity) bool { return burningMissile(e) || Fire(e) > 0 }

// scorches is what the fireball of a blaze or a dispenser does.
func scorches(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if victim != nil {
		if s.ballHurts(e, x, victim, scorchHurts) && alive(victim) {
			s.IgniteBy(victim, scorchTicks, Spark{By: e})
		}
		return
	}
	hit := x.deeds[0].hit
	if s.feeling != nil && x.Kindle && s.Griefs(e) {
		s.feeling.Kindle(s.Level(e), beside(hit.Block, hit.Face), e)
	}
}

// blazes is what the fireball of a ghast does.
func blazes(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if victim != nil {
		s.ballHurts(e, x, victim, blazeHurts)
	}
	s.blast(e, s.shooterOf(e, x), x.Power, x.Kindle && s.rule(s.Level(e), "minecraft:mob_griefing"))
}

// blast lets a projectile explode unless somebody objects.
func (s *Entities) blast(e, by *entity.Entity, power float32, fire bool) {
	if !alive(e) || !s.env.Listener.Priming(e, &power, &fire) || !alive(e) || s.env.Blasts == nil {
		return
	}
	l := s.Level(e)
	s.env.Blasts.Explode(l, Blast{At: e.Body.Pos, Power: power, Fire: fire, Spares: !s.rule(l, "minecraft:mob_griefing"), Source: e, By: by})
}

func shatters(s *Entities, e *entity.Entity, _ *Projectile, _ *entity.Entity) {
	s.play(e, "minecraft:entity.ice_ball.break", 0.5, 0.4/(s.rand.Float32()*0.4+0.8), true)
}

func withers(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	by := s.shooterOf(e, x)
	hurts := func() bool {
		if by == nil {
			return s.Hurt(victim, s.Damage(magic), orphanHurts)
		}
		return s.ballHurts(e, x, victim, skullHurts)
	}
	if victim != nil && hurts() {
		if l := LivingOf(victim); l != nil && l.Dead() && by != nil {
			s.Heal(by, skullHeals, ByMagic)
		} else if id := s.data.ID(effectTypes, "minecraft:wither"); alive(victim) && id != registry.None {
			if seconds := [...]int32{0, 0, 10, 40}[min(s.env.Rules.Difficulty(s.Level(victim)), hard)]; seconds > 0 {
				s.AddEffect(victim, Effect{ID: id, Level: 1, Ticks: seconds * perSecond, Flags: Visible | Icon}, ByHit, cmp.Or(by, e))
			}
		}
	}
	s.blast(e, by, skullPower, false)
}

const breezeBurst key.Key = "minecraft:entity.breeze.wind_burst"

// blows is what a wind charge does: it hurts little, and pushes everybody away.
func blows(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	if victim != nil {
		s.ballHurts(e, x, victim, gustHurts)
	}
	if !alive(e) || s.env.Blasts == nil {
		return
	}
	by, at := s.shooterOf(e, x), e.Body.Pos
	if n := len(x.deeds); victim == nil && n > 0 && !x.deeds[n-1].high {
		at = plus(at, overlay(facing(x.deeds[n-1].hit.Face), gustOff, gustOff, gustOff))
	}
	blast := Blast{At: at, Power: gustPower, Spares: true, Works: true, Walls: s.windproof(), Push: gustPush, Source: e, By: by}
	if s.Types.Info(e.Type).Class == "BreezeWindCharge" {
		blast.Power, blast.Push = breezePower, 1
		blast.Works, blast.Sound = s.rule(s.Level(e), "minecraft:mob_griefing"), &out.Tone{Name: breezeBurst}
	}
	if !s.env.Listener.Priming(e, &blast.Power, &blast.Fire) || !alive(e) {
		return
	}
	s.env.Blasts.Explode(s.Level(e), blast)
}

// windproof are the blocks that hold up the gust of a wind charge. It is never nil, which would mean the usual ones.
func (s *Entities) windproof() []registry.ID {
	return append([]registry.ID{}, s.data.TagsOf("minecraft:block")["minecraft:blocks_wind_charge_explosions"]...)
}

// deflect sends a fireball or a wind charge back the way its attacker looks.
func (s *Entities) deflect(p *Player, e *entity.Entity, x *Projectile) bool {
	if !s.data.Tagged(entityTypes, "minecraft:redirectable_projectile", e.Type) {
		return false
	}
	h := Hit{Source: Source{Type: s.Damage(playerAttack).Type, By: p.Entity}, Amount: float32(p.Value(s.known.attackDamage))}
	if !s.env.Listener.Hurting(e, &h) || h.Refused || !alive(e) || !alive(p.Entity) {
		return false
	}
	x.shooter, x.Owner, x.away, x.Push = p.ID, p.UUID, false, ballPush
	s.SetVelocity(e, p.Body.Rot.Direction())
	s.play(p.Entity, "minecraft:entity.player.attack.nodamage", 1, 1, true)
	return true
}
