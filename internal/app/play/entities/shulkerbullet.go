package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	shulkerBulletSpeed = 0.15 // blocks per tick
	shulkerBulletStep  = 10   // ticks
	shulkerBulletSteps = 5    // most of them in one direction
	shulkerBulletClose = 2.0  // blocks from its target from which on it flies straight there
	shulkerBulletFalls = 0.04 // speed that it gains in a tick without a target
	shulkerBulletHurts = 4
	shulkerBulletLifts = 200 // ticks
)

func shulkerBullet() *flight {
	return &flight{drag: 1, wetDrag: 1, harm: "minecraft:mob_projectile", lands: shulkerBulletLands, course: course{steers: shulkerBulletSteers, struck: shulkerBulletBreaks, warlike: true, melts: true}}
}

// shulkerFires lets a bullet out.
func shulkerFires(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := plus(e.Body.Pos, geom.Vec3{Y: 0.5})
	way := facing(block.Opposite(m.Nature.(*Shulker).Face))
	shot := s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:shulker_bullet"), By: e, At: at, Way: way, Force: shulkerBulletSpeed})
	if shot == nil {
		return
	}
	shulkerBulletAims(shot, shot.Logic.(*Projectile), o.ID, o.UUID)
	if alive(e) {
		s.play(e, "minecraft:entity.shulker.shoot", 2, s.voice(), true)
	}
}

// shulkerBulletAims gives a bullet a target that it still knows after it was saved.
func shulkerBulletAims(e *entity.Entity, x *Projectile, id entity.ID, uuid entity.UUID) {
	x.prey = id
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.Put("Target", uuidInts(uuid)).Put("Steps", int32(shulkerBulletStep))
}

// shulkerBulletPrey returns whom a bullet flies to, or nil when it falls.
func (w *worker) shulkerBulletPrey(e *entity.Entity, x *Projectile) *entity.Entity {
	var id entity.UUID
	if w.room.ents.ByID(x.prey) == nil {
		saved, _ := e.Extra.Get("Target")
		id, _ = entity.ReadUUID(saved)
	}
	o := w.room.owner(&x.prey, id)
	if o == nil {
		return nil
	}
	if l := LivingOf(o); l == nil || l.Dead() {
		return nil
	}
	if p, ok := o.Logic.(*Player); ok && p.Mode == Spectator {
		return nil
	}
	return o
}

// shulkerBulletSteers lets a bullet fly along one axis at a time.
func shulkerBulletSteers(w *worker, e *entity.Entity, x *Projectile) {
	b, o := &e.Next, w.shulkerBulletPrey(e, x)
	if o == nil {
		b.Vel.Y -= shulkerBulletFalls
		return
	}
	// A shot only hits a body that it gets into, so one that started inside flies through first.
	if at := (geom.AABB{Min: b.Pos, Max: b.Pos}); entity.Overlap(entity.Grow(o.Body.Box(), widestHit, widestHit, widestHit), at) && b.Vel != (geom.Vec3{}) {
		return
	}
	way := gunnerWay(b.Pos, o)
	if n := math.Sqrt(way.Squared()); n < shulkerBulletClose {
		f := shulkerBulletSpeed / max(n, tiny)
		b.Vel = overlay(way, f, f, f)
		return
	}
	here, there, side := blockAt(b.Pos), blockAt(plus(b.Pos, way)), shulkerBulletSide(b.Vel)
	if x.turns--; x.turns <= 0 || !w.shulkerBulletMay(beside(here, side)) || shulkerBulletLevel(side, here, there) {
		side = x.shulkerBulletTurns(w, here, there, side)
		x.turns = shulkerBulletStep * (1 + x.dice.below(shulkerBulletSteps))
	}
	b.Vel = overlay(facing(side), shulkerBulletSpeed, shulkerBulletSpeed, shulkerBulletSpeed)
}

// shulkerBulletTurns chooses another direction: towards the target if there is one, along another axis if possible.
func (x *Projectile) shulkerBulletTurns(w *worker, here, there geom.BlockPos, last geom.Face) geom.Face {
	var best [geom.East + 1]geom.Face
	n, most := int32(0), 0
	for side := geom.Down; side <= geom.East; side++ {
		if !w.shulkerBulletMay(beside(here, side)) {
			continue
		}
		value := 1
		if d := beside(geom.BlockPos{}, side); d.X*(there.X-here.X)+d.Y*(there.Y-here.Y)+d.Z*(there.Z-here.Z) > 0 {
			if value = 2; side>>1 != last>>1 {
				value = 3
			}
		}
		if value > most {
			n, most = 0, value
		}
		if value == most {
			best[n] = side
			n++
		}
	}
	if n == 0 {
		return last
	}
	return best[x.dice.below(n)]
}

// shulkerBulletMay reports whether nothing solid is in a block.
func (w *worker) shulkerBulletMay(p geom.BlockPos) bool {
	state, ok := w.room.Blocks.Get(p)
	return ok && w.s.terrain.Top(state) <= 0
}

// shulkerBulletSide returns the direction that a speed comes closest to.
func shulkerBulletSide(v geom.Vec3) geom.Face {
	x, y, z := math.Abs(v.X), math.Abs(v.Y), math.Abs(v.Z)
	switch {
	case y >= x && y >= z && v.Y > 0:
		return geom.Up
	case y >= x && y >= z:
		return geom.Down
	case x >= z && v.X > 0:
		return geom.East
	case x >= z:
		return geom.West
	case v.Z > 0:
		return geom.South
	}
	return geom.North
}

// shulkerBulletLevel reports whether two places are the same on the axis of a side.
func shulkerBulletLevel(side geom.Face, a, b geom.BlockPos) bool {
	switch side {
	case geom.Down, geom.Up:
		return a.Y == b.Y
	case geom.North, geom.South:
		return a.Z == b.Z
	}
	return a.X == b.X
}

func shulkerBulletLands(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	s.play(e, "minecraft:entity.shulker_bullet.hit", 2, s.voice(), true)
	if victim == nil || !s.ballHurts(e, x, victim, shulkerBulletHurts) || !alive(victim) || isShulker(victim) {
		return
	}
	s.AddEffect(victim, Effect{ID: s.known.lift, Ticks: shulkerBulletLifts, Flags: Visible | Icon}, ByHit, s.shooterOf(e, x))
}

// shulkerBulletBreaks destroys a bullet that somebody hits. It is a struck hook.
func shulkerBulletBreaks(s *Entities, e *entity.Entity, _ *Projectile, src Source) bool {
	if !s.gunnerStruck(e, src) {
		return false
	}
	s.play(e, "minecraft:entity.shulker_bullet.hurt", 2, s.voice(), true)
	s.exit(e, entity.Killed)
	return true
}
