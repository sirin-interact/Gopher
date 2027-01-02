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
	breezeLeast    = 4.0 // blocks behind its target where it goes, and the closest target that it leaps at
	breezeMost     = 8.0
	breezeStrays   = 45.0 // degrees from straight behind it, as a standard deviation
	breezeGives    = 24.0 // blocks from which on it does not leap at anybody
	breezePace     = 0.6
	breezeIdles    = 78 // ticks that it stays in its place on average
	breezeSettles  = 3  // one of so many new ones does not slide at once
	breezeTires    = 20 // ticks that it slides at most, and up to so many more
	breezeStuck    = 3  // the same for one that cannot get closer to where it wants to slide
	breezeTries    = 2  // ticks from one look for a place to the next
	breezeWarns    = 12 // ticks before a leap, and one more
	breezeRests    = 9  // ticks from one leap to the next when it does not shoot
	breezeBreathes = 2  // ticks between its landing and its breath, at least
	breezeRoom     = 4  // free blocks above the one it stands in that it wants for a leap
	breezeHigh     = 5
	breezeDeep     = 10   // blocks below its target where it still finds the ground for a leap
	breezeDeeper   = 32   // the same for a slide
	breezeFast     = 1.4  // blocks per tick that a leap may take at most
	breezeShort    = 0.5  // blocks that it aims before its place
	breezeSlack    = 0.95 // share of the speed with which it would get there
	breezeRecalls  = 60   // half ticks that it hunts whom it does not see
	breezeNeck     = 30   // degrees that its head may be away from its body
	breezeFalls    = 3    // blocks that it falls before one hears it land
	breezeRise     = 0.3  // speed upwards that it gains in a tick in a fluid

	breezeFriends key.Key = "minecraft:no_anger_from_wind_charge"
	breezeWary    key.Key = "minecraft:deflects_projectiles"
)

func breezeKind() *species {
	k := monster("breeze", []goal{strikesBack(1, false), huntsPlayers(2, nil), hunts(3, "IronGolem", nil)}, nil)
	k.goals = []goal{breezeRises(0), breezeShoots(1), breezeSlides(2), breezeLeaps(3)} // it never looks around
	k.alert, k.neck, k.recalls = true, breezeNeck, breezeRecalls
	k.act, k.moves, k.worth, k.nature = breezeCools, breezeFlies, 10, func() nature { return &Breeze{leaps: true, fresh: true} }
	k.dodges, k.spares, k.falls = breezeDeflects, breezeSpares, breezeLands
	k.calls = 0 // the game never sends those of idle ones
	k.costs[path.Fire] = -1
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
	tries int32     // ticks until it looks again for a place to slide to
	stuck bool      // at the place closest to where it cannot slide to
	sets  bool      // out to slide in the next tick
	goes  bool      // to where it slides
	rests int32     // ticks until it leaps again
	leaps bool      // before anything else, if it finds a way
	fresh bool      // has not stood anywhere yet
	slid  bool      // or leapt, so that it may shoot
	busy  bool      // with a leap
	flies bool      // in one
	spot  geom.Vec3 // to which it gets ready to leap
}

func (*Breeze) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Breeze) save(*Entities, *nbt.Compound)                 {}
func (*Breeze) show(*Entities, *entity.Entity)                {}
func (*Breeze) rereads(*Entities, nature)                     {}

// breezeCools counts for a breeze. A slide begins one tick after it is heard, and pushes it once more in the tick in which it ends.
func breezeCools(t *thought) {
	x := t.m.Nature.(*Breeze)
	x.cool, x.rests, x.tries = max(x.cool-1, 0), max(x.rests-1, 0), max(x.tries-1, 0)
	if t.m.mind.target == 0 {
		x.leaps, x.slid = true, false
	}
	switch w := &t.m.mind.want; {
	case x.sets:
		x.sets, w.on = false, false
	case x.goes && !t.walking(): // it is there, but does not stop at once
		x.goes, w.on = false, true
		t.breezeActs("standing", "")
	}
}

// breezeLands lets everybody hear a breeze that falls. After a high leap one hears that twice.
func breezeLands(t *thought) {
	if t.m.Fallen > breezeFalls {
		t.plan(deed{do: makesSound, name: "minecraft:entity.breeze.land"})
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
	if im := &t.m.fluids; im.Water <= 0 && im.Lava <= 0 && t.e.Friction == entity.Unsaid {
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

func breezeCharges(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	breezePoses(s, e, m, d)
	s.breezeSings(e, "minecraft:entity.breeze.charge")
}

// breezeSings plays a sound that follows a breeze.
func (s *Entities) breezeSings(e *entity.Entity, name key.Key) {
	if e.Meta[s.known.silent] != true {
		s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach, nil, &out.Sound{
			ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: s.sourceOf(e), At: e.Body.Pos, Entity: int32(e.ID), Volume: 1, Pitch: 1, Seed: s.rand.Int64(),
		})
	}
}

// breezeStands reports whether a breeze may begin something, which it does not while a plugin has put it into another pose.
func (t *thought) breezeStands() bool {
	pose, types := t.e.Body.Pose, t.w.s.Types
	return pose == t.w.s.known.standing || !t.e.Posed && (pose == types.Pose("sliding") || pose == types.Pose("shooting") || pose == types.Pose("inhaling") || pose == types.Pose("long_jumping"))
}

// breezeShoots makes a breeze stand still and shoot a wind charge. In boats and carts it does nothing else.
func breezeShoots(rank int8) goal {
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o == nil || x.cool > 0 || x.busy || !x.slid && t.e.Vehicle == 0 || !t.breezeReaches(o) || !t.breezeStands() {
			return false
		}
		x.cool, x.wait, x.shot = breezeCycle, breezeInhales, false
		t.halt()
		t.breezeActs("shooting", "minecraft:entity.breeze.inhale")
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).wait > 0 }, run: func(t *thought) {
		x, o := t.m.Nature.(*Breeze), t.prey()
		if o != nil {
			t.breezeFaces(o.Body.Pos)
		}
		if x.wait--; x.wait > 0 {
			return
		}
		if x.shot {
			t.breezeActs("standing", "")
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

// breezeReaches reports whether a breeze shoots at its target, also at one that it does not see.
func (t *thought) breezeReaches(o *entity.Entity) bool {
	return between(o.Body.Pos, t.b.Pos) <= breezeReach*breezeReach
}

// breezeFaces turns a breeze at once. It never looks up or down.
func (t *thought) breezeFaces(at geom.Vec3) {
	t.b.Rot = turned(geom.Rot{Yaw: yawTo(geom.Vec3{X: at.X - t.b.Pos.X, Z: at.Z - t.b.Pos.Z})})
	t.b.HeadYaw = t.b.Rot.Yaw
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

// breezePlace picks a spot behind the target of a breeze where it can stand, looking so many blocks up and down.
func (t *thought) breezePlace(o *entity.Entity, deep int32) (geom.Vec3, bool) {
	sin, cos := math.Sincos((float64(o.Body.Rot.Yaw) - 90 + breezeStrays*t.m.mind.dice.normal()) * math.Pi / 180)
	return t.breezeStop(o, geom.Vec3{X: cos, Z: sin}, deep)
}

// breezeStop picks a spot above or below a point in some direction from the target of a breeze.
func (t *thought) breezeStop(o *entity.Entity, way geom.Vec3, deep int32) (geom.Vec3, bool) {
	m, f := &t.m.mind, t.w.paths
	far := breezeLeast + (breezeMost-breezeLeast)*m.dice.share()
	p := f.Ground(blockAt(geom.Vec3{X: o.Body.Pos.X + way.X*far, Y: o.Body.Pos.Y + way.Y*far, Z: o.Body.Pos.Z + way.Z*far}), deep)
	at := middle(p)
	at.Y = f.Floor(p)
	return at, f.Stands(p) && t.m.kind.costs[f.Kind(p)] == 0
}

// breezeSlides makes a breeze slide to another place around its target, or anywhere now and then. In boats and carts it only looks like that.
func breezeSlides(rank int8) goal {
	slides := func(t *thought) bool {
		return t.m.Nature.(*Breeze).tires > 0 && (t.walking() || t.m.Nature.(*Breeze).stuck || t.e.Vehicle != 0)
	}
	return goal{rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		x, o, rides := t.m.Nature.(*Breeze), t.prey(), t.e.Vehicle != 0
		switch {
		case x.busy || x.tries > 0 || !t.breezeStands():
			return false
		case o == nil:
			if !rides && !t.b.OnGround && t.m.fluids.Water <= 0 {
				return false
			}
			stays := t.m.mind.dice.below(breezeIdles) != 0
			if x.fresh {
				stays = t.m.mind.dice.below(breezeSettles) == 0
			}
			if x.fresh = false; stays {
				return false
			}
		case x.leaps || x.slid || rides || !t.b.OnGround:
			return false
		}
		if !t.mayLook() {
			return false
		}
		x.tries = breezeTries
		var at geom.Vec3
		var ok bool
		switch {
		case o == nil:
			at, ok = t.place(10, 7, nil)
		case t.m.mind.dice.below(2) == 0: // closer or farther away on the straight line, so that it comes to the foot of a tower
			way, far := minus(t.b.Pos, o.Body.Pos), math.Sqrt(between(t.b.Pos, o.Body.Pos))
			if ok = far > 0; ok {
				at, ok = t.breezeStop(o, geom.Vec3{X: way.X / far, Y: way.Y / far, Z: way.Z / far}, breezeDeeper)
			}
		default:
			at, ok = t.breezePlace(o, breezeDeeper)
		}
		if !ok {
			return false // it does not shoot before it has slid
		}
		x.tires, x.stuck = breezeTires+t.m.mind.dice.below(breezeTires+1), false
		if there := t.walk(at, breezePace, 1); !rides {
			if !t.looked || there && !t.walking() {
				return false
			}
			if x.stuck = !t.walking(); x.stuck {
				x.tires = breezeStuck
			}
		}
		x.sets, x.goes = !rides && !x.stuck, !rides && !x.stuck
		t.breezeActs("sliding", "minecraft:entity.breeze.slide")
		return true
	}, stay: slides, run: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		if x.tires--; !slides(t) {
			t.halt()
			if !x.goes {
				t.breezeActs("standing", "")
			}
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Breeze)
		x.sets, x.goes = false, false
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
		if o == nil || t.e.Vehicle != 0 || !t.b.OnGround && im.Water <= 0 && im.Lava <= 0 || !x.leaps && (!x.slid || x.rests > 0 || t.breezeReaches(o)) || !t.breezeStands() {
			return false
		}
		far := between(o.Body.Pos, t.b.Pos)
		if x.leaps = im.Lava <= 0 && far >= breezeLeast*breezeLeast && far < breezeGives*breezeGives; x.leaps {
			x.leaps = t.breezeAims(x, o)
		}
		if !x.leaps {
			x.slid, x.rests = !t.b.OnGround && im.Water > 0, breezeRests // it slides first, but not where it swims
			return false
		}
		x.busy, x.wait = true, breezeWarns
		t.halt()
		t.breezeFaces(x.spot)
		t.plan(deed{do: breezeCharges, n: float32(t.w.s.Types.Pose("inhaling"))})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Breeze).busy && t.e.Vehicle == 0 }, run: func(t *thought) {
		x, b, im := t.m.Nature.(*Breeze), t.b, &t.m.fluids
		x.wait--
		switch {
		case x.flies && (b.OnGround || (im.Water > 0 || im.Lava > 0) && b.Vel.Y <= 0):
			x.busy, x.flies = false, false
			x.cool = max(x.cool, breezeBreathes)
			t.breezeActs("standing", "minecraft:entity.breeze.land")
		case x.busy && !x.flies && x.wait <= 0:
			v, ok := t.breezeThrows(x)
			if x.busy = ok; !ok { // it is not where it was when it chose its place
				t.breezeActs("standing", "")
				return
			}
			b.Vel, b.OnGround, x.flies = v, false, true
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

// breezeAims chooses a place behind a target and how to leap there.
func (t *thought) breezeAims(x *Breeze, o *entity.Entity) bool {
	if !t.breezeMay() {
		return false
	}
	eyes := plus(t.b.Pos, geom.Vec3{Y: float64(t.m.eyes)})
	for range placeTries {
		at, ok := t.breezePlace(o, breezeDeep)
		if !ok || at.Y > t.b.Pos.Y+breezeHigh || !t.w.space.Clear(eyes, plus(at, geom.Vec3{Y: 0.5})) {
			continue
		}
		if at.Y < math.Floor(o.Body.Pos.Y) {
			at.Y++ // it leaps too high when it finds the ground below its target
		}
		x.spot = at
		if _, ok := t.breezeThrows(x); ok {
			return true
		}
	}
	return false
}

// breezeThrows returns the speed of a leap to the place that a breeze has chosen, which ends a little before it.
func (t *thought) breezeThrows(x *Breeze) (geom.Vec3, bool) {
	d := geom.Vec3{X: x.spot.X - t.b.Pos.X, Y: x.spot.Y - t.b.Pos.Y, Z: x.spot.Z - t.b.Pos.Z}
	far := math.Hypot(d.X, d.Z)
	f := max(far-breezeShort, 0) / max(far, tiny)
	d.X, d.Z = d.X*f, d.Z*f
	first := int(t.m.mind.dice.below(int32(len(breezeAngles))))
	for i := range breezeAngles {
		if speed, ok := breezeThrow(d, t.m.power(&t.w.s.known).gravity, breezeAngles[(first+i)%len(breezeAngles)]); ok {
			return overlay(speed, breezeSlack, breezeSlack, breezeSlack), true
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
	s.breezeSings(e, "minecraft:entity.breeze.deflect")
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
