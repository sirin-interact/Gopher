package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	breezeReach    = 16.0 // blocks from which on it shoots
	breezeCycle    = 32   // ticks between two shots
	breezeInhales  = 15   // ticks before a shot
	breezeRecovers = 4    // ticks after it
	breezeAbove    = 0.3  // blocks above its middle where its shots start
	breezeForce    = 0.7
	breezeLeast    = 4.0 // blocks around its target where it goes
	breezeMost     = 8.0
	breezeLeapOdds = 3  // after one of so many shots it leaps
	breezeCharges  = 10 // ticks before a leap
	breezeFar      = 15.0
	breezeHigh     = 5
	breezeLavaHigh = 1
	breezeLavaLift = 0.5 // blocks per tick, which is a block in lava
	breezeLavaTime = 10  // ticks
	breezeWeak     = 0.7 // blocks per tick upwards
	breezeStrong   = 1.3
	breezeFast     = 1.6 // blocks per tick sideways
	breezeOver     = 0.5 // blocks above its goal that it gets
	breezeLongest  = 60  // ticks in the air

	breezeFriends key.Key = "minecraft:no_anger_from_wind_charge"
	breezeWary    key.Key = "minecraft:deflects_projectiles"
)

func breezeKind() *species {
	k := monster("breeze", []goal{strikesBack(1, false), huntsPlayers(2, nil), hunts(3, "IronGolem", nil)}, []goal{staysAfloat(0), breezeShoots(1), breezeSlides(2), breezeLeaps(3)})
	k.act, k.worth, k.nature = breezeCools, 10, func() nature { return &Breeze{} }
	k.dodges, k.spares, k.sound = breezeDeflects, breezeSpares, breezeVoice
	return k
}

// Breeze is what only breezes have.
type Breeze struct {
	cool  int32     // ticks until it shoots again
	wait  int32     // ticks until the next part of what it does
	shot  bool      // it has shot and recovers from that
	leaps bool      // rather than to slide
	busy  bool      // with a leap
	flies bool      // in one
	speed geom.Vec3 // of the leap that it gets ready for
}

func (*Breeze) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Breeze) save(*Entities, *nbt.Compound)                 {}
func (*Breeze) show(*Entities, *entity.Entity)                {}

func breezeCools(t *thought) {
	if x := t.m.Nature.(*Breeze); x.cool > 0 {
		x.cool--
	}
}

// breezeActs plans a pose and a sound, which may be "".
func (t *thought) breezeActs(pose string, sound key.Key) {
	t.plan(deed{do: breezePoses, n: float32(t.w.s.Types.Pose(pose)), name: sound})
}

func breezePoses(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.setPose(e, uint8(d.n))
	if d.name != "" {
		s.play(e, d.name, 1, 1, true)
	}
}

// breezeShoots makes a breeze stand still and shoot a wind charge.
func breezeShoots(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o == nil || x.cool > 0 || x.busy || between(o.Body.Pos, t.b.Pos) > breezeReach*breezeReach || !t.sees(o) {
			return false
		}
		x.cool, x.wait, x.shot = breezeCycle, breezeInhales, false
		t.halt()
		t.breezeActs("inhaling", "minecraft:entity.breeze.inhale")
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).wait > 0 }, run: func(t *thought) {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o != nil {
			t.lookAtEntity(o, 90)
			t.face(o)
		}
		if x.wait--; x.wait > 0 || x.shot {
			return
		}
		x.wait, x.shot = breezeRecovers, true
		if o != nil {
			t.breezeActs("shooting", "")
			t.plan(deed{do: breezeFires, other: o.ID})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		x.wait, x.leaps = 0, t.m.mind.dice.below(breezeLeapOdds) == 0
		t.breezeActs("standing", "")
	}}
}

func breezeFires(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height)/2 + breezeAbove
	shot := Shot{Kind: s.Types.ID("minecraft:breeze_wind_charge"), By: e, At: at, Way: gunnerWay(at, o), Force: breezeForce}
	shot.Spread = 5 - 4*float32(s.env.Rules.Difficulty(s.Level(e)))
	if s.Shoot(s.Level(e), shot) != nil && alive(e) {
		s.play(e, "minecraft:entity.breeze.shoot", 1.5, 1, true)
	}
}

// breezePlace picks a spot around the target of a breeze where it can stand, looking so many blocks up and down.
func (t *thought) breezePlace(o *entity.Entity, deep int32) (geom.Vec3, bool) {
	m, f := &t.m.mind, t.w.paths
	sin, cos := math.Sincos(2 * math.Pi * m.dice.share())
	far := breezeLeast + (breezeMost-breezeLeast)*m.dice.share()
	d := geom.Vec3{X: o.Body.Pos.X + cos*far - t.b.Pos.X, Y: o.Body.Pos.Y - t.b.Pos.Y, Z: o.Body.Pos.Z + sin*far - t.b.Pos.Z}
	if n := math.Hypot(d.X, d.Z); n > breezeFar-1 {
		d.X, d.Z = d.X/n*(breezeFar-1), d.Z/n*(breezeFar-1)
	}
	p := f.Ground(blockAt(plus(t.b.Pos, d)), deep)
	at := middle(p)
	at.Y = f.Floor(p)
	return at, f.Stands(p) && t.m.kind.costs[f.Kind(p)] == 0
}

// breezeSlides makes a breeze slide to another place around its target.
func breezeSlides(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o == nil || x.leaps || x.busy || t.e.Vehicle != 0 || !t.b.OnGround || !t.mayLook() {
			return false
		}
		at, ok := t.breezePlace(o, breezeHigh)
		if !ok || !t.leave(at, 1) {
			return false
		}
		t.breezeActs("sliding", "minecraft:entity.breeze.slide")
		return true
	}, stay: walking, run: func(t *thought) {
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, 30)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		x.leaps = true
		if x.wait <= 0 { // a shot does not begin yet
			t.halt()
			t.breezeActs("standing", "")
		}
	}}
}

// breezeLeaps makes a breeze jump over to another place around its target.
func breezeLeaps(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o == nil || !x.leaps || t.e.Vehicle != 0 || !t.b.OnGround && t.m.fluids.Lava <= 0 {
			return false
		}
		if x.speed, x.leaps = t.breezeAims(o); !x.leaps {
			return false
		}
		x.busy, x.wait = true, breezeCharges
		t.halt()
		t.breezeActs("inhaling", "minecraft:entity.breeze.charge")
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).busy }, run: func(t *thought) {
		x, b := t.m.Nature.(*Breeze), t.b
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, 90)
		}
		x.wait--
		switch {
		case x.flies && (b.OnGround || t.m.fluids.Water > 0 || x.wait <= 0):
			x.busy, x.flies = false, false
			t.breezeActs("standing", "minecraft:entity.breeze.land")
		case !x.flies && x.wait <= 0:
			b.Vel, b.OnGround = x.speed, false
			if x.flies, x.wait = true, breezeLongest; t.m.fluids.Lava > 0 {
				x.wait = breezeLavaTime
			}
			t.breezeActs("long_jumping", "minecraft:entity.breeze.jump")
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		if x.busy {
			t.breezeActs("standing", "")
		}
		x.busy, x.flies, x.leaps, x.wait = false, false, false, 0
	}}
}

// breezeAims returns the speed of a leap to some place around a target.
func (t *thought) breezeAims(o *entity.Entity) (geom.Vec3, bool) {
	high, lava := int32(breezeHigh), t.m.fluids.Lava > 0
	if lava {
		high = breezeLavaHigh
	}
	for range placeTries {
		at, ok := t.breezePlace(o, high)
		d := geom.Vec3{X: at.X - t.b.Pos.X, Y: at.Y - t.b.Pos.Y, Z: at.Z - t.b.Pos.Z}
		if !ok || d.Y > float64(high) || math.Hypot(d.X, d.Z) > breezeFar {
			continue
		}
		if lava {
			return geom.Vec3{X: d.X / breezeFar, Y: breezeLavaLift, Z: d.Z / breezeFar}, true
		}
		if speed, top, ok := breezeThrow(d, t.m.power(&t.w.s.known).gravity); ok && t.breezeMay(d, top) {
			return speed, true
		}
	}
	return geom.Vec3{}, false
}

// breezeThrow finds the speed that carries a body by d, and the height that it gets to.
func breezeThrow(d geom.Vec3, gravity float64) (speed geom.Vec3, top float64, ok bool) {
	for up := breezeWeak; up <= breezeStrong; up += 0.1 {
		v, y, side, keeps := up, 0.0, 0.0, 1.0
		top = 0
		for range breezeLongest {
			y, side = y+v, side+keeps
			v, keeps, top = (v-gravity)*airDrag, keeps*float64(legDrag), max(top, y)
			if v < 0 && y <= d.Y {
				break
			}
		}
		if top >= d.Y+breezeOver && math.Hypot(d.X, d.Z)/side <= breezeFast {
			return geom.Vec3{X: d.X / side, Y: up, Z: d.Z / side}, top, true
		}
	}
	return geom.Vec3{}, 0, false
}

// breezeMay reports whether nothing is in the way of a leap by d that gets to a height.
func (t *thought) breezeMay(d geom.Vec3, top float64) bool {
	from := plus(t.b.Pos, geom.Vec3{Y: float64(t.b.Size.Height)})
	over := plus(from, geom.Vec3{X: d.X / 2, Y: top, Z: d.Z / 2})
	return t.w.space.Clear(from, over) && t.w.space.Clear(over, plus(from, d))
}

// breezeDeflects sends all shots back but wind charges. It is a dodges hook.
func breezeDeflects(s *Entities, e *entity.Entity, m *Mob, shot *entity.Entity, x *Projectile) bool {
	if class := s.Types.Info(shot.Type).Class; class == "WindCharge" || class == "BreezeWindCharge" || !s.data.Tagged(entityTypes, breezeWary, e.Type) {
		return false
	}
	if x.prey == e.ID {
		shulkerBulletAims(shot, x, x.shooter, x.Owner)
	}
	s.play(e, "minecraft:entity.breeze.deflect", 1, 1, true)
	return comesBack(s, e, m, shot, x)
}

func breezeSpares(t *thought, o *entity.Entity) bool {
	return t.w.s.data.Tagged(entityTypes, breezeFriends, o.Type)
}

func breezeVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" {
		if sound = "idle_air"; m.ground.Supported {
			sound = "idle_ground"
		}
	}
	return key.Key("minecraft:entity.breeze." + sound), 1, 1
}

// breezeBlows lets a wind charge burst, which does not make some beings angry.
func breezeBlows(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
	blows(s, e, x, victim)
	if victim == nil || !s.data.Tagged(entityTypes, breezeFriends, victim.Type) {
		return
	}
	if m, ok := victim.Logic.(*Mob); ok {
		m.mind.noted = m.blamedAt
	}
}
