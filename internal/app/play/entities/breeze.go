package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	breezeReach    = 16.0 // blocks from which on it shoots
	breezeCycle    = 32   // ticks between two shots
	breezeInhales  = 17   // ticks before a shot, and one more
	breezeRecovers = 5    // ticks after it
	breezeAbove    = 0.3  // blocks above its middle where its shots start
	breezeLow      = 0.3  // share of the height of its target at which it aims
	breezeForce    = 0.7
	breezeLeast    = 4.0 // blocks around its target where it goes
	breezeMost     = 8.0
	breezePace     = 0.6
	breezeIdles    = 38 // one more than the goes, two ticks each, that it stays in its place on average
	breezeTires    = 20 // ticks that it slides at most, and up to so many more
	breezeWarns    = 12 // ticks before a leap, and one more
	breezeRests    = 9  // ticks from one leap to the next when it does not shoot
	breezeRoom     = 4  // free blocks above the one it stands in that it wants for a leap
	breezeFar      = 15.0
	breezeHigh     = 5
	breezeFast     = 1.33 // blocks per tick that it leaps at most
	breezeFalls    = 3    // blocks that it falls before one hears it land
	breezeRise     = 0.3  // speed upwards that it gains in a tick in a fluid

	breezeFriends key.Key = "minecraft:no_anger_from_wind_charge"
	breezeWary    key.Key = "minecraft:deflects_projectiles"
)

func breezeKind() *species {
	k := monster("breeze", []goal{strikesBack(1, false), huntsPlayers(2, nil), hunts(3, "IronGolem", nil)}, []goal{breezeRises(0), breezeShoots(1), breezeSlides(2), breezeLeaps(3)})
	k.act, k.moves, k.worth, k.nature = breezeCools, breezeFlies, 10, func() nature { return &Breeze{leaps: true} }
	k.dodges, k.spares, k.falls = breezeDeflects, breezeSpares, breezeLands
	k.calls = 0 // the game never sends those of idle ones
	inside := k.costs
	inside[path.Lava] = inside[path.Water]
	k.tolls = func(m *Mob) *path.Costs {
		if m.fluids.Lava > 0 {
			return &inside
		}
		return &k.costs
	}
	return k
}

// Breeze is what only breezes have.
type Breeze struct {
	cool  int32     // ticks until it shoots again
	wait  int32     // ticks until the next part of what it does
	shot  bool      // it has shot and recovers from that
	tires int32     // ticks until it stops sliding
	rests int32     // ticks until it leaps again
	leaps bool      // before anything else, if it finds a way
	slid  bool      // or leapt, so that it may shoot
	busy  bool      // with a leap
	flies bool      // in one
	speed geom.Vec3 // of the leap that it gets ready for
}

func (*Breeze) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Breeze) save(*Entities, *nbt.Compound)                 {}
func (*Breeze) show(*Entities, *entity.Entity)                {}

func breezeCools(t *thought) {
	x := t.m.Nature.(*Breeze)
	x.cool, x.rests = max(x.cool-1, 0), max(x.rests-1, 0)
	if t.m.mind.target == 0 {
		x.leaps, x.slid = true, false
	}
}

// breezeLands lets everybody hear a breeze that falls. After a high leap one hears that twice.
func breezeLands(t *thought) {
	if t.m.Fallen > breezeFalls {
		t.plan(deed{do: ravagerCries, name: "minecraft:entity.breeze.land"})
	}
}

// breezeFlies moves a breeze, which the air does not slow down in a leap. It is a moves hook.
func breezeFlies(t *thought, g gait) bool {
	if !t.m.Nature.(*Breeze).flies {
		return t.stride(g, &t.drift)
	}
	if !t.stride(gait{}, &t.drift) {
		return false
	}
	if im := &t.m.fluids; im.Water <= 0 && im.Lava <= 0 {
		t.b.Vel = overlay(t.b.Vel, 1/float64(legDrag), 1/airDrag, 1/float64(legDrag))
	}
	return true
}

// breezeRises is staysAfloat with much more force. In water a breeze rises only until its eyes are out of it.
func breezeRises(rank int8) goal {
	g := staysAfloat(rank)
	g.run = func(t *thought) {
		if im := &t.m.fluids; (im.EyesWet || im.Lava > 0) && t.m.mind.dice.share() < 0.8 {
			t.b.Vel.Y += breezeRise
		}
	}
	return g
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

// breezeCharges is heard where the breeze is, also when it moves.
func breezeCharges(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	const name key.Key = "minecraft:entity.breeze.charge"
	if breezePoses(s, e, m, d); e.Meta[s.known.silent] != true {
		s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach, nil, &out.Sound{
			ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: s.sourceOf(e), At: e.Body.Pos, Entity: int32(e.ID), Volume: 1, Pitch: 1, Seed: s.rand.Int64(),
		})
	}
}

// breezeShoots makes a breeze stand still and shoot a wind charge. In boats and carts it does nothing else.
func breezeShoots(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o == nil || x.cool > 0 || x.busy || !x.slid && t.e.Vehicle == 0 || !t.breezeReaches(o) {
			return false
		}
		x.cool, x.wait, x.shot = breezeCycle, breezeInhales, false
		t.halt()
		t.breezeActs("shooting", "minecraft:entity.breeze.inhale")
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
			t.plan(deed{do: breezeFires, other: o.ID})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		x.wait, x.leaps, x.slid = 0, true, false
		t.breezeActs("standing", "")
	}}
}

func (t *thought) breezeReaches(o *entity.Entity) bool {
	return between(o.Body.Pos, t.b.Pos) <= breezeReach*breezeReach && t.sees(o)
}

func breezeFires(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height)/2 + breezeAbove
	shot := Shot{Kind: s.Types.ID("minecraft:breeze_wind_charge"), By: e, At: at, Way: gunnerWay(at, o), Force: breezeForce}
	shot.Way.Y = o.Body.Pos.Y + breezeLow*float64(o.Body.Size.Height) - at.Y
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

// breezeSlides makes a breeze slide to another place around its target, or anywhere now and then. In boats and carts it only looks like that.
func breezeSlides(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o, rides := t.m.Nature.(*Breeze), t.prey(), t.e.Vehicle != 0
		switch {
		case x.busy:
			return false
		case o == nil:
			if !rides && !t.b.OnGround && t.m.fluids.Water <= 0 || t.m.mind.dice.below(breezeIdles) != 0 {
				return false
			}
		case x.leaps || x.slid || rides || !t.b.OnGround:
			return false
		}
		if !t.mayLook() {
			return false
		}
		var at geom.Vec3
		var ok bool
		if o == nil {
			at, ok = t.place(10, 7, nil)
		} else {
			at, ok = t.breezePlace(o, breezeHigh)
		}
		if !ok || !rides && !t.leave(at, breezePace) {
			x.slid = true
			return false
		}
		x.tires = breezeTires + t.m.mind.dice.below(breezeTires+1)
		t.breezeActs("sliding", "minecraft:entity.breeze.slide")
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).tires > 0 && (t.walking() || t.e.Vehicle != 0) }, run: func(t *thought) {
		t.m.Nature.(*Breeze).tires--
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, 30)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		if x.slid = true; x.wait <= 0 { // a shot does not begin yet
			t.halt()
			t.breezeActs("standing", "")
		}
	}}
}

// breezeLeaps makes a breeze jump over to another place around its target, also out of water, but never out of lava. It ends where it lands.
func breezeLeaps(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o, im := t.m.Nature.(*Breeze), t.prey(), &t.m.fluids
		if o == nil || t.e.Vehicle != 0 || !t.b.OnGround && im.Water <= 0 && im.Lava <= 0 || !x.leaps && (!x.slid || x.rests > 0 || t.breezeReaches(o)) {
			return false
		}
		if x.leaps = im.Lava <= 0; x.leaps {
			x.speed, x.leaps = t.breezeAims(o)
		}
		if !x.leaps {
			x.slid, x.rests = !t.b.OnGround && im.Water > 0, breezeRests // it slides first, but not where it swims
			return false
		}
		x.busy, x.wait = true, breezeWarns
		t.halt()
		t.plan(deed{do: breezeCharges, n: float32(t.w.s.Types.Pose("inhaling"))})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).busy && t.e.Vehicle == 0 }, run: func(t *thought) {
		x, b, im := t.m.Nature.(*Breeze), t.b, &t.m.fluids
		if o := t.prey(); o != nil {
			t.lookAtEntity(o, 90)
		}
		x.wait--
		switch {
		case x.flies && (b.OnGround || (im.Water > 0 || im.Lava > 0) && b.Vel.Y <= 0):
			x.busy, x.flies = false, false
			t.breezeActs("standing", "minecraft:entity.breeze.land")
		case x.busy && !x.flies && x.wait <= 0:
			b.Vel, b.OnGround = x.speed, false
			x.flies = true
			t.breezeActs("long_jumping", "minecraft:entity.breeze.jump")
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		if x.busy {
			t.breezeActs("standing", "")
		}
		x.busy, x.flies, x.leaps, x.slid, x.wait, x.rests = false, false, false, true, 0, breezeRests
	}}
}

// breezeAngles are the slopes of its leaps, in degrees.
var breezeAngles = [...]float64{40, 55, 60, 75, 80}

// breezeAims returns the speed of a leap to some place around a target.
func (t *thought) breezeAims(o *entity.Entity) (geom.Vec3, bool) {
	if !t.breezeMay() {
		return geom.Vec3{}, false
	}
	eyes := plus(t.b.Pos, geom.Vec3{Y: float64(t.m.eyes)})
	for range placeTries {
		at, ok := t.breezePlace(o, breezeHigh)
		d := geom.Vec3{X: at.X - t.b.Pos.X, Y: at.Y - t.b.Pos.Y, Z: at.Z - t.b.Pos.Z}
		if !ok || d.Y > breezeHigh || math.Hypot(d.X, d.Z) > breezeFar || !t.w.space.Clear(eyes, plus(at, geom.Vec3{Y: 0.5})) {
			continue
		}
		first := t.m.mind.dice.below(int32(len(breezeAngles)))
		for i := range breezeAngles {
			angle := breezeAngles[(int(first)+i)%len(breezeAngles)]
			if speed, ok := breezeThrow(d, t.m.power(&t.w.s.known).gravity, angle); ok {
				return speed, true
			}
		}
	}
	return geom.Vec3{}, false
}

// breezeThrow finds the speed at some angle that carries a body by d.
func breezeThrow(d geom.Vec3, gravity, angle float64) (speed geom.Vec3, ok bool) {
	far := math.Hypot(d.X, d.Z)
	sin, cos := math.Sincos(angle * math.Pi / 180)
	falls := far*sin/cos - d.Y // below the straight line in which it sets out
	if far < tiny || falls <= 0 {
		return geom.Vec3{}, false
	}
	v := far / cos * math.Sqrt(gravity/2/falls)
	return geom.Vec3{X: d.X / far * v * cos, Y: v * sin, Z: d.Z / far * v * cos}, v <= breezeFast
}

// breezeMay reports whether a breeze has room above it to leap.
func (t *thought) breezeMay() bool {
	p := blockAt(t.b.Pos)
	low := geom.Vec3{X: float64(p.X), Y: float64(p.Y) + 1, Z: float64(p.Z)}
	return t.w.space.Free(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: breezeRoom, Z: 1})}, entity.Stance{})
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
