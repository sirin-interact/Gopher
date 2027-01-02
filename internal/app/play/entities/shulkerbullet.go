package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	shulkerBulletSpeed = 0.15  // blocks per tick that it would like to fly with at first
	shulkerBulletGrows = 1.025 // times as fast in every tick
	shulkerBulletHaste = 0.2   // share of that which it gets closer to in a tick
	shulkerBulletStep  = 10    // ticks
	shulkerBulletSteps = 5     // most of them in one direction
	shulkerBulletClose = 2.0   // blocks from the middle of the block of its target from which on it flies straight there
	shulkerBulletFalls = 0.04  // speed that it gains in a tick without a target
	shulkerBulletTurns = 0.5   // share of the way to its direction that it turns
	shulkerBulletHurts = 4
	shulkerBulletLifts = 200 // ticks

	savedAim = "Target"
)

func shulkerBullet() *flight {
	return &flight{drag: 1, wetDrag: 1, harm: "minecraft:mob_projectile", lands: shulkerBulletLands, course: course{steers: shulkerBulletSteers, struck: shulkerBulletBreaks, warlike: true, melts: shulkerBulletMelts}}
}

// shulkerFires lets a bullet out.
func shulkerFires(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	face := m.Nature.(*Shulker).Face
	way := facing(block.Opposite(face))
	at := plus(e.Body.Pos, geom.Vec3{X: way.X / 2, Y: 0.5 + way.Y/2, Z: way.Z / 2})
	shot := s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:shulker_bullet"), By: e, At: at, Way: way})
	if shot == nil {
		return
	}
	x := shot.Logic.(*Projectile)
	x.side, x.sided = face, true // it leaves along another axis
	shulkerBulletAims(shot, x, o.ID, o.UUID)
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
	e.Extra.Put(savedAim, uuidInts(uuid))
}

func (x *Projectile) saveWay(c *nbt.Compound) {
	c.Put("Steps", x.turns).Put("TXD", x.wish.X).Put("TYD", x.wish.Y).Put("TZD", x.wish.Z)
	if c.Delete("Dir"); x.sided {
		c.Put("Dir", int32(x.side))
	}
}

func (x *Projectile) loadWay(c *nbt.Compound) {
	x.turns, x.wish = number(c, "Steps", 0), geom.Vec3{X: decimal(c, "TXD", 0), Y: decimal(c, "TYD", 0), Z: decimal(c, "TZD", 0)}
	if side := number(c, "Dir", -1); side >= int32(geom.Down) && side <= int32(geom.East) {
		x.side, x.sided = geom.Face(side), true
	}
}

// shulkerBulletPrey returns whom a bullet flies to, or nil when it falls.
func (w *worker) shulkerBulletPrey(e *entity.Entity, x *Projectile) *entity.Entity {
	var id entity.UUID
	if w.room.ents.ByID(x.prey) == nil {
		saved, _ := e.Extra.Get(savedAim)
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
	if x.was = b.Vel; o == nil {
		if !w.weightless(e) {
			b.Vel.Y -= shulkerBulletFalls
		}
		return
	}
	// A shot only hits a body that it gets into, so one that started inside flies through first.
	if at := (geom.AABB{Min: b.Pos, Max: b.Pos}); o.ID != x.sent && entity.Overlap(entity.Grow(o.Body.Box(), widestHit, widestHit, widestHit), at) && b.Vel != (geom.Vec3{}) {
		return
	}
	way := gunnerWay(b.Pos, o)
	here, there := blockAt(b.Pos), blockAt(plus(b.Pos, way))
	if x.turns--; x.turns <= 0 {
		x.shulkerBulletTurns(w, b.Pos, here, there, way)
	}
	if x.sided && (!w.shulkerBulletMay(beside(here, x.side)) || shulkerBulletLevel(x.side, here, there)) {
		x.shulkerBulletTurns(w, b.Pos, here, there, way)
	}
	grown := func(v float64) float64 { return min(max(v*shulkerBulletGrows, -1), 1) }
	x.wish = geom.Vec3{X: grown(x.wish.X), Y: grown(x.wish.Y), Z: grown(x.wish.Z)}
	b.Vel = plus(b.Vel, overlay(plus(x.wish, overlay(b.Vel, -1, -1, -1)), shulkerBulletHaste, shulkerBulletHaste, shulkerBulletHaste))
}

// shulkerBulletTurns chooses how a bullet flies on: straight to a target close by, or else closer to it along another axis than before. If
// there is none, any side is as good.
func (x *Projectile) shulkerBulletTurns(w *worker, at geom.Vec3, here, there geom.BlockPos, way geom.Vec3) {
	x.turns = shulkerBulletStep * (1 + x.dice.below(shulkerBulletSteps))
	if center := plus(middle(there), geom.Vec3{Y: 0.5}); between(center, at) < shulkerBulletClose*shulkerBulletClose {
		f := shulkerBulletSpeed / max(math.Sqrt(way.Squared()), tiny)
		x.sided, x.wish = false, overlay(way, f, f, f)
		return
	}
	var closer, free []geom.Face
	for side := geom.Down; side <= geom.East; side++ {
		if !w.shulkerBulletMay(beside(here, side)) {
			continue
		}
		free = append(free, side)
		if d := beside(geom.BlockPos{}, side); d.X*(there.X-here.X)+d.Y*(there.Y-here.Y)+d.Z*(there.Z-here.Z) > 0 && !(x.sided && side>>1 == x.side>>1) {
			closer = append(closer, side)
		}
	}
	switch {
	case len(closer) > 0:
		x.side = closer[x.dice.below(int32(len(closer)))]
	case len(free) > 0:
		x.side = free[x.dice.below(int32(len(free)))]
	case !x.sided:
		x.side = geom.Up
	}
	x.sided, x.wish = true, overlay(facing(x.side), shulkerBulletSpeed, shulkerBulletSpeed, shulkerBulletSpeed)
}

// shulkerBulletMay reports whether nothing solid is in a block.
func (w *worker) shulkerBulletMay(p geom.BlockPos) bool {
	state, ok := w.room.Blocks.Get(p)
	return ok && w.s.terrain.Top(state) <= 0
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
	if victim == nil {
		s.sprinkle(s.roomOf(e), "minecraft:explosion", e.Body.Pos, [3]float32{0.2, 0.2, 0.2}, 0, 2)
		s.play(e, "minecraft:entity.shulker_bullet.hit", 1, 1, true)
		return
	}
	if s.ballHurts(e, x, victim, shulkerBulletHurts) && alive(victim) {
		s.AddEffect(victim, Effect{ID: s.known.lift, Ticks: shulkerBulletLifts, Flags: Visible | Icon}, ByHit, s.shooterOf(e, x))
	}
}

// shulkerBulletBreaks destroys a bullet that somebody hits. It is a struck hook.
func shulkerBulletBreaks(s *Entities, e *entity.Entity, _ *Projectile, src Source) bool {
	if !s.gunnerStruck(e, src) {
		return false
	}
	s.play(e, "minecraft:entity.shulker_bullet.hurt", 1, 1, true)
	s.sprinkle(s.roomOf(e), "minecraft:crit", e.Body.Pos, [3]float32{0.2, 0.2, 0.2}, 0, 15)
	s.exit(e, entity.Killed)
	return true
}

// shulkerBulletMelts is the end of a bullet in lava or fire. It is a melts hook.
func shulkerBulletMelts(s *Entities, e *entity.Entity, x *Projectile, damage key.Key) {
	if shulkerBulletBreaks(s, e, x, Source{Type: s.Damage(damage).Type}) && damage == inLava {
		s.play(e, "minecraft:entity.generic.burn", 0.4, 2+s.rand.Float32()*0.4, true)
	}
}
