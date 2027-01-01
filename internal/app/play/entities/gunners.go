package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// gunners are the beings that shoot something of their own.
func gunners() batch {
	var monsters []registry.ID
	return batch{
		kinds: map[string]*species{"Blaze": blazeKind(), "Ghast": ghastKind(), "Shulker": shulkerKind(&monsters), "Breeze": breezeKind()},
		flights: map[string]*flight{
			"ShulkerBullet":    shulkerBullet(),
			"LargeFireball":    gunnerFlight("LargeFireball", ghastFireballLands),
			"WindCharge":       gunnerFlight("WindCharge", blows),
			"BreezeWindCharge": gunnerFlight("BreezeWindCharge", breezeBlows),
		},
		learns: func(s *Entities) { monsters = s.monstersBut() },
	}
}

// gunnerFlight is a usual flight that shots turn around, with another end.
func gunnerFlight(class string, lands func(*Entities, *entity.Entity, *Projectile, *entity.Entity)) *flight {
	f := *newFlights()[class]
	f.struck, f.lands = gunnerReturns, lands
	return &f
}

// gunnerReturns sends a fireball or a wind charge that a shot has hit the way the shooter looks. It is a struck hook.
func gunnerReturns(s *Entities, e *entity.Entity, x *Projectile, src Source) bool {
	by := src.By
	if s.hurtOf(src.Type).blast {
		x.Push = ballPush
	}
	if src.Direct != nil && s.data.Version.Data >= version263 {
		if shot, ok := src.Direct.Logic.(*Projectile); ok && shot.flight.steers != nil {
			return s.Types.Info(e.Type).Class != "WindCharge" && s.gunnerGoesAlong(e, x, shot, by)
		}
	}
	if by == nil || src.Direct == nil || src.Direct == by || s.hurtOf(src.Type).blast || !s.gunnerStruck(e, src) || !alive(by) {
		return false
	}
	s.SetShooter(e, by)
	x.Push = ballPush
	s.SetVelocity(e, by.Body.Rot.Direction())
	return true
}

// gunnerGoesAlong sends a fireball or a wind charge the way of a bullet that has hit it.
func (s *Entities) gunnerGoesAlong(e *entity.Entity, x, bullet *Projectile, by *entity.Entity) bool {
	n := math.Sqrt(bullet.was.Squared())
	if n < tiny || !s.gunnerStruck(e, Source{Type: s.Damage(bullet.flight.harm).Type, By: by}) {
		return false
	}
	if alive(by) {
		s.SetShooter(e, by)
	}
	x.Push = ballPush
	s.SetVelocity(e, overlay(bullet.was, 1/n, 1/n, 1/n))
	return true
}

// gunnerStruck asks whether somebody may hit a projectile.
func (s *Entities) gunnerStruck(e *entity.Entity, src Source) bool {
	h := Hit{Source: src, Amount: 1}
	return s.permits(e, &h) && alive(e)
}

// gunnerEvent shows an event of the game at a being that is not silent.
func (s *Entities) gunnerEvent(e *entity.Entity, name string) {
	if quiet, _ := e.Meta[s.known.silent].(bool); !quiet {
		s.happen(s.Level(e), blockAt(e.Body.Pos), name, 0)
	}
}

// gunnerWay returns the way from a place to the middle of a body.
func gunnerWay(from geom.Vec3, o *entity.Entity) geom.Vec3 {
	b := &o.Body
	return geom.Vec3{X: b.Pos.X - from.X, Y: b.Pos.Y + float64(b.Size.Height)/2 - from.Y, Z: b.Pos.Z - from.Z}
}
