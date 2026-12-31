package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	sonicCharge = 35 // ticks
	sonicRest   = 25 // ticks after it
	sonicWait   = 10*perSecond + 1
	sonicEvery  = 102  // ticks from one to the next
	sonicPause  = 40   // ticks after a blow
	sonicSide   = 15.0 // blocks
	sonicUp     = 20.0 // blocks
	sonicDamage = float32(10)
	sonicPush   = 2.5 // blocks per tick
	sonicLift   = 0.5 // the same upwards
	sonicChest  = 1.6 // blocks above the feet
	sonicBeyond = 6   // blocks that one sees it behind the target
	sonicVolume = float32(3)
	sonicSight  = 32.0 // blocks from which one sees it

	sonicBoom key.Key = "minecraft:sonic_boom"
)

func sonicReaches(from, to geom.Vec3) bool {
	return math.Hypot(from.X-to.X, from.Z-to.Z) <= sonicSide && math.Abs(from.Y-to.Y) <= sonicUp
}

// wardenBooms makes a warden shout at a target that it cannot get at.
func wardenBooms(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Warden), t.prey()
		if o == nil || x.booms > 0 || !sonicReaches(t.b.Pos, o.Body.Pos) {
			return false
		}
		x.charged, x.booms = t.e.Age, sonicEvery
		t.halt()
		t.plan(deed{do: sonicCharges})
		return true
	}, stay: func(t *thought) bool { return t.e.Age-t.m.Nature.(*Warden).charged < sonicCharge+sonicRest }, run: func(t *thought) {
		x, o := t.m.Nature.(*Warden), t.prey()
		if o == nil {
			return
		}
		t.lookAtEntity(o, headTurn)
		if t.e.Age-x.charged == sonicCharge {
			t.plan(deed{do: sonicBooms, other: o.ID})
		}
	}}
}

func sonicCharges(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.emit(e, "SONIC_CHARGE")
	s.play(e, "minecraft:entity.warden.sonic_charge", sonicVolume, 1, true)
}

// sonicBooms hits the target wherever it is by now, unless it has got out of reach.
func sonicBooms(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r := s.roomOf(e)
	o := r.ents.ByID(d.other)
	if !alive(o) || !sonicReaches(e.Body.Pos, o.Body.Pos) {
		return
	}
	from, to := e.Body.Pos, o.Body.Pos
	from.Y += sonicChest
	to.Y += float64(s.eye(o))
	way := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	far := math.Sqrt(between(from, to))
	for i := 1.0; i <= math.Floor(far)+sonicBeyond; i++ {
		at := geom.Vec3{X: from.X + way.X*i/far, Y: from.Y + way.Y*i/far, Z: from.Z + way.Z*i/far}
		s.env.Audience.Near(r.Level, at, sonicSight, nil, &out.Particles{Type: s.data.ID(particleTypes, sonicBoom), At: at, Count: 1})
	}
	s.play(e, "minecraft:entity.warden.sonic_boom", sonicVolume, 1, true)
	if s.Hurt(o, Source{Type: s.Damage(sonicBoom).Type, By: e}, sonicDamage) && alive(o) {
		s.sonicPushes(o, e, way)
	}
}

func (s *Entities) sonicPushes(o, by *entity.Entity, way geom.Vec3) {
	share := 1 - LivingOf(o).Value(s.known.steadiness)
	if share <= 0 {
		return
	}
	if n := math.Sqrt(between(way, geom.Vec3{})); n > boxMargin {
		way = geom.Vec3{X: way.X / n * sonicPush * share, Y: way.Y / n * sonicLift * share, Z: way.Z / n * sonicPush * share}
	}
	s.Fling(o, by, ShovedByHit, sonicPush*share, way)
}
