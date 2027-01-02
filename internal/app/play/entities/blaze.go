package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	blazeCharges = 60 // ticks before the first shot of a volley
	blazeGap     = 6  // ticks between its shots, and after the last one
	blazeVolley  = 3
	blazePause   = 100
	blazeNear    = 2.0 // blocks, closer it hits with its body
	blazeFollows = 4   // ticks that it goes on towards whom it does not see any more
	blazeMoods   = 100 // ticks that it keeps a height
	blazeOver    = 0.5 // blocks above its eyes that its target may be, on average
	blazeVary    = 6.891
	blazeLift    = 0.3 // blocks per tick that it would like to rise with
	blazeHaste   = 0.3 // share of that which it gets closer to in a tick
	blazeSpread  = 1.1485
	blazeAbove   = 0.5 // blocks above its middle where its shots start
	blazeForce   = 0.1

	blazeBurns uint8 = 1 // bit of its flags
)

func blazeKind() *species {
	k := monster("blaze", []goal{strikesBack(1, true), huntsPlayers(2, nil)}, []goal{blazeFires(4), returnsHome(5, 1), stroll(7, 1)})
	k.costs[path.Water], k.costs[path.Lava] = -1, 8
	k.costs[path.Fire], k.costs[path.NearFire] = 0, 0
	k.act, k.flutters, k.worth = blazeRises, true, 10
	k.spawns = func(w *worker, _ dice, at geom.BlockPos) bool { return w.room.brightness(at) <= pestLight }
	k.nature = func() nature { return &Blaze{} }
	return k
}

// Blaze is what only blazes have.
type Blaze struct {
	over  float64 // how far above its eyes its target may be before it rises
	mood  int32   // ticks until that changes
	shots int32   // one more than it has shot in this volley, 0 between two of them
	wait  int32   // ticks until its next shot or volley
	blind int32   // ticks since it saw its target
}

func (*Blaze) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Blaze) save(*Entities, *nbt.Compound)                 {}
func (*Blaze) show(*Entities, *entity.Entity)                {}
func (*Blaze) rereads(*Entities, nature)                     {}

// blazeRises lifts a blaze when its target is above it. Water hurts it.
func blazeRises(t *thought) {
	x, m, b := t.m.Nature.(*Blaze), &t.m.mind, t.b
	if t.m.fluids.Water > 0 || t.w.s.rained(t.w.room, blockAt(b.Pos)) {
		t.hurt(drowning, waterDamage)
	}
	if x.mood--; x.mood <= 0 {
		x.mood, x.over = blazeMoods, blazeOver+blazeVary*(m.dice.share()-m.dice.share())
	}
	if o := t.prey(); o != nil && o.Body.Pos.Y+float64(t.w.s.eye(o)) > b.Pos.Y+float64(t.m.eyes)+x.over {
		b.Vel.Y += (blazeLift - b.Vel.Y) * blazeHaste
	}
}

// blazeFires makes a blaze shoot three fireballs at a time, or hit who is close.
func blazeFires(rank int8) goal {
	hunting := func(t *thought) bool { return t.prey() != nil }
	return goal{name: "blaze_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if t.prey() == nil {
			return false
		}
		t.m.Nature.(*Blaze).blind = 0
		return true
	}, stay: hunting, run: func(t *thought) {
		x, m, o := t.m.Nature.(*Blaze), &t.m.mind, t.prey()
		x.wait, m.rest = max(x.wait-1, 0), max(m.rest-1, 0)
		if o == nil {
			return
		}
		if !t.sees(o) {
			if x.blind++; x.blind <= blazeFollows {
				m.want = steering{to: o.Body.Pos, pace: 1, on: true}
			}
			return
		}
		x.blind = 0
		t.halt()
		t.lookAtEntity(o, 30)
		if between(o.Body.Pos, t.b.Pos) >= blazeNear*blazeNear {
			x.fires(t, o)
		} else if m.rest == 0 {
			m.rest = strikePause
			t.plan(deed{do: strikes, other: o.ID})
		}
	}, end: func(t *thought) {
		t.m.Nature.(*Blaze).shots = 0
		t.plan(deed{do: blazeGlows})
		t.halt()
	}}
}

func (x *Blaze) fires(t *thought, o *entity.Entity) {
	switch {
	case x.wait > 0:
	case x.shots == 0:
		x.shots, x.wait = 1, blazeCharges
		t.plan(deed{do: blazeGlows})
	case x.shots <= blazeVolley:
		x.shots, x.wait = x.shots+1, blazeGap
		t.plan(deed{do: blazeShoots, other: o.ID, at: t.b.Pos})
	default:
		x.shots, x.wait = 0, blazePause
		t.plan(deed{do: blazeGlows})
	}
}

func blazeGlows(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	e.SetFlag(s.Types.Of(e.Type, "Blaze", "DATA_FLAGS_ID"), blazeBurns, m.Nature.(*Blaze).shots > 0)
}

// blazeShoots lets a fireball begin where the blaze was before it moved in this tick.
func blazeShoots(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := d.at
	miss := blazeSpread * math.Sqrt(math.Sqrt(between(o.Body.Pos, at)))
	at.Y += float64(e.Body.Size.Height) / 2
	way := plus(gunnerWay(at, o), geom.Vec3{X: miss * (s.rand.Float64() - s.rand.Float64()), Z: miss * (s.rand.Float64() - s.rand.Float64())})
	at.Y += blazeAbove // so they fly over the middle of their target
	if s.Shoot(s.Level(e), Shot{Kind: s.Types.ID("minecraft:small_fireball"), By: e, At: at, Way: way, Force: blazeForce}) != nil && alive(e) {
		s.gunnerEvent(e, "SOUND_BLAZE_FIREBALL")
	}
}
