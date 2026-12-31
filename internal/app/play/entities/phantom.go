package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	phantomBase  = 6 // damage of larger ones besides their size
	phantomMost  = 64
	phantomGrows = 0.2 // of the smallest for each point of its size

	phantomSight = 64.0
	phantomCats  = 16.0 // blocks that it keeps away from them
	phantomLoud  = 10
	phantomFirst = 19 // ticks until it looks for prey
	phantomLooks = 60 // ticks between two looks for prey
	phantomWaits = 10 // ticks until it swoops at prey that it has found
	phantomShies = 22 // ticks between two looks for cats
	phantomTouch = 0.2

	phantomLow   = 20 // blocks above its prey, the least
	phantomBack  = 10 // blocks above the ground after an attack, the least
	phantomRange = 20 // it is less than so many blocks higher than that

	phantomNear   = 5.0 // blocks from the middle of its circle
	phantomFar    = 15.0
	phantomSinks  = -8.0 // blocks from the height of the middle
	phantomSpan   = 9.0  // how much higher than that it can be
	phantomLifts  = -3.0 // the least of it close above the ground
	phantomDips   = -5.0 // the most of it close below a ceiling
	phantomArc    = 15.0 // degrees of its circle to the next place
	phantomThere  = 2.0  // blocks from it
	phantomWidens = 125  // one of so many times it flies a wider circle
	phantomShifts = 175  // one of so many times it changes its height
	phantomStrays = 225  // one of so many times it goes to another place of its circle

	phantomTurn   = 4.0   // degrees per tick at most
	phantomAims   = 3.0   // degrees per tick below which it gets faster
	phantomSlow   = 0.1   // blocks per tick, at first
	phantomCurve  = 0.2   // blocks per tick, in curves
	phantomBrake  = 0.025 // of its speed in every tick of a curve
	phantomSpeeds = 0.009 // that it gets faster in a tick, divided by its speed
	phantomLevel  = 0.7   // share of the height that it is short of its aim to the side
	phantomEager  = 0.2   // share of the way to its new speed in a tick
	phantomKeeps  = 0.91  // of its speed from tick to tick
	phantomWalls  = 5023  // the last version of data in which it bites through corners
	phantomAbove  = 5     // blocks from where one appears that has no prey
)

// Phantom is what only phantoms have.
type Phantom struct {
	Size   int32
	Anchor geom.BlockPos // the middle of its circle

	anchored, swoops, left bool
	spent, sinks           bool  // its attack has just ended, and its circle comes down after that
	rest, looks            int32 // ticks until it swoops, and looks for prey
	shies                  int32 // its age when it looks for cats again

	to               geom.Vec3
	pace             float64 // blocks per tick
	turn, wide, high float64 // the next place of its circle: degrees, blocks from the middle and above it
}

func phantomKind() *species {
	k := monster("phantom", []goal{phantomHunts(1)}, nil)
	k.goals, k.costs, k.act = nil, path.Airy, phantomActs
	k.gills, k.burns = true, true
	k.nature = func() nature { return &Phantom{pace: phantomSlow} }
	k.roams, k.moves, k.born, k.wounded, k.blow = flies, phantomGlides, phantomBorn, phantomFlees, phantomBlow
	k.scale = func(m *Mob) float32 { return 1 + phantomGrows*float32(m.Nature.(*Phantom).Size) }
	return k
}

// load also reads the names of older versions.
func (x *Phantom) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Size = min(max(number(c, "size", number(c, "Size", 0)), 0), phantomMost)
	if x.Anchor, x.anchored = skySpot(c, "anchor_pos"); !x.anchored && c.Has("AX") {
		x.Anchor, x.anchored = geom.BlockPos{X: number(c, "AX", 0), Y: number(c, "AY", 0), Z: number(c, "AZ", 0)}, true
	}
}

func (x *Phantom) save(_ *Entities, c *nbt.Compound) {
	note(c, "size", x.Size, x.Size == 0)
	skyNote(c, "anchor_pos", x.Anchor, x.anchored)
}

func (x *Phantom) show(s *Entities, e *entity.Entity) {
	s.hint(e, "Phantom", "ID_SIZE", x.Size, int32(0))
}

// phantomBlow goes by the size but for the smallest, unless a file or somebody else says how strong it is.
func phantomBlow(s *Entities, _ *entity.Entity, m *Mob, _ *entity.Entity) float32 {
	id, size := s.known.attackDamage, m.Nature.(*Phantom).Size
	points, usual := m.Value(id), m.plain(id)
	if size > 0 && m.Base(id) == usual {
		points += float64(phantomBase+size) - usual
	}
	return float32(points)
}

func phantomBorn(_ *Entities, e *entity.Entity, m *Mob, _ *birth) {
	x := m.Nature.(*Phantom)
	x.Anchor, x.anchored = blockAt(e.Body.Pos), true
	x.Anchor.Y += phantomAbove
}

// phantomHunts looks for the player that is highest up.
func phantomHunts(rank int8) goal {
	return goal{name: "phantom_attack_player", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := t.m.Nature.(*Phantom)
		if x.looks > 0 || t.e.Age < phantomFirst {
			x.looks = max(x.looks-2, 0)
			return false
		}
		x.looks = phantomLooks
		var best *entity.Entity
		for _, p := range t.w.room.players {
			if t.w.room.set.Phantoms.Fair && !p.weary {
				continue
			}
			reach := phantomSight * t.visible(p)
			if (best == nil || p.Body.Pos.Y > best.Body.Pos.Y) && between(p.Body.Pos, t.b.Pos) <= reach*reach && t.fair(p.Entity) != nil && t.sees(p.Entity) {
				best = p.Entity
			}
		}
		if best == nil {
			return false
		}
		t.aim(best, AtPlayer)
		x.rest = phantomWaits
		t.phantomRises(best)
		return true
	}, stay: func(t *thought) bool {
		o := t.prey()
		return o != nil && between(o.Body.Pos, t.b.Pos) <= phantomSight*phantomSight
	}, end: gives}
}

// phantomRises puts the middle of its circle above somebody.
func (t *thought) phantomRises(o *entity.Entity) {
	x := t.m.Nature.(*Phantom)
	x.anchored, x.Anchor = true, blockAt(o.Body.Pos)
	x.Anchor.Y += phantomLow + t.m.mind.dice.below(phantomRange)
}

func phantomActs(t *thought) {
	x := t.m.Nature.(*Phantom)
	if t.e.Vehicle != 0 || t.odd() && (x.wide != 0 || x.spent) {
		return
	}
	if x.sinks {
		x.sinks = false
		x.Anchor.Y = t.phantomGround(x.Anchor) + phantomBack + t.m.mind.dice.below(phantomRange)
	}
	o := t.prey()
	if x.spent { // it rises to its old circle first
		x.spent, x.sinks = false, true
		if o != nil {
			gives(t)
			o = nil
		}
	}
	switch {
	case !x.swoops && o != nil:
		if x.rest -= 2; x.rest <= 0 {
			x.swoops = true
			t.phantomRises(o)
			t.plan(deed{do: phantomCries})
		}
	case x.swoops && (o == nil || t.phantomHits(o)):
		x.ends()
		return
	}
	if x.swoops {
		x.to = o.Body.Pos
		x.to.Y += float64(o.Body.Size.Height) / 2
		return
	}
	t.phantomCircles()
}

// phantomGround is the height of what lies below a place, or of the place when that is not known.
func (t *thought) phantomGround(p geom.BlockPos) int32 {
	if c := t.w.room.Blocks.Column(p.Chunk()); c != nil {
		return c.Height(world.MotionBlocking, p.X, p.Z)
	}
	return p.Y
}

// phantomHits reports whether an attack is over, because it bites, or something is in the way.
func (t *thought) phantomHits(o *entity.Entity) bool {
	x, b := t.m.Nature.(*Phantom), t.b
	if entity.Overlap(entity.Grow(b.Box(), phantomTouch, phantomTouch, phantomTouch), o.Body.Box()) && (t.w.s.data.Version.Data <= phantomWalls || t.sees(o)) {
		t.plan(deed{do: phantomBites, other: o.ID})
		return true
	}
	if t.m.ground.X || t.m.ground.Z {
		return true
	}
	if t.e.Age < x.shies {
		return false
	}
	x.shies = t.e.Age + phantomShies
	return t.phantomShuns()
}

func (x *Phantom) ends() {
	x.swoops, x.spent, x.wide = false, true, 0
}

func (t *thought) phantomCircles() {
	x, d := t.m.Nature.(*Phantom), &t.m.mind.dice
	if !x.anchored {
		x.Anchor, x.anchored = blockAt(t.b.Pos), true
	}
	next := between(x.to, t.b.Pos) < phantomThere*phantomThere
	if x.wide == 0 {
		x.wide, x.high, x.left, next = phantomNear+d.share()*(phantomFar-phantomNear), phantomSinks+d.share()*phantomSpan, d.below(2) == 0, true
	}
	if d.below(phantomShifts) == 0 {
		x.high = phantomSinks + d.share()*phantomSpan
	}
	if d.below(phantomWidens) == 0 {
		if x.wide++; x.wide > phantomFar {
			x.wide, x.left = phantomNear, !x.left
		}
	}
	if d.below(phantomStrays) == 0 {
		x.turn, next = d.share()*360, true
	}
	if !next {
		return
	}
	if at := blockAt(t.b.Pos); x.to.Y < t.b.Pos.Y && !t.skyOpen(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}) {
		x.high = max(x.high, phantomLifts)
	} else if x.to.Y > t.b.Pos.Y && !t.skyOpen(geom.BlockPos{X: at.X, Y: at.Y + 1, Z: at.Z}) {
		x.high = min(x.high, phantomDips)
	}
	if x.left {
		x.turn -= phantomArc
	} else {
		x.turn += phantomArc
	}
	sin, cos := math.Sincos(x.turn * math.Pi / 180)
	x.to = geom.Vec3{X: float64(x.Anchor.X) + cos*x.wide, Y: float64(x.Anchor.Y) + x.high, Z: float64(x.Anchor.Z) + sin*x.wide}
}

// phantomSteers turns the head to where a phantom wants to be, and the speed to where the head is.
func (t *thought) phantomSteers() {
	x, b := t.m.Nature.(*Phantom), t.b
	d := geom.Vec3{X: x.to.X - b.Pos.X, Y: x.to.Y - b.Pos.Y, Z: x.to.Z - b.Pos.Z}
	if t.m.ground.X || t.m.ground.Z {
		b.Rot.Yaw, x.pace = turned(geom.Rot{Yaw: b.Rot.Yaw + 180}).Yaw, phantomSlow
	}
	was, yaw := b.Rot.Yaw, b.Rot.Yaw
	if flat := math.Hypot(d.X, d.Z); flat > boxMargin {
		short := 1 - math.Abs(d.Y)*phantomLevel/flat
		d.X, d.Z = d.X*short, d.Z*short
		yaw = towards(was, yawTo(d), phantomTurn)
	}
	far := max(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), boxMargin)
	b.Rot = turned(geom.Rot{Yaw: yaw, Pitch: pitchTo(d)})
	if math.Abs(float64(between180(b.Rot.Yaw-was))) < phantomAims {
		x.pace += phantomSpeeds / x.pace
	} else if x.pace > phantomCurve {
		x.pace = max(x.pace-phantomBrake, phantomCurve)
	} else {
		x.pace = min(x.pace+phantomBrake, phantomCurve)
	}
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	aim := geom.Vec3{X: -sin * x.pace * math.Abs(d.X) / far, Y: d.Y / far * math.Abs(d.Y) / far * x.pace, Z: cos * x.pace * math.Abs(d.Z) / far}
	b.Vel = geom.Vec3{X: b.Vel.X + (aim.X-b.Vel.X)*phantomEager, Y: b.Vel.Y + (aim.Y-b.Vel.Y)*phantomEager, Z: b.Vel.Z + (aim.Z-b.Vel.Z)*phantomEager}
}

// phantomGlides moves a phantom by its speed. It is a moves hook.
func phantomGlides(t *thought, _ gait) bool {
	if !t.sleeps {
		t.phantomSteers()
	}
	t.m.Fallen, t.b.HeadYaw = 0, t.b.Rot.Yaw
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Drag: phantomKeeps, Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	keeps := phantomKeeps
	if t.m.fluids.Water > 0 {
		keeps = ghastWaterKeeps
	} else if t.m.fluids.Lava > 0 {
		keeps = ghastLavaKeeps
	}
	t.b.Vel = overlay(t.b.Vel, keeps, keeps, keeps)
	return true
}

// phantomShuns reports whether a cat is close by, which hisses then.
func (t *thought) phantomShuns() bool {
	o := t.closestOf(t.w.s.classes["Cat"], phantomCats, phantomCats, func(o *entity.Entity, _ *Mob) bool {
		return between(o.Body.Pos, t.b.Pos) <= phantomCats*phantomCats
	})
	if o == nil {
		return false
	}
	t.plan(deed{do: phantomHissed, other: o.ID})
	return true
}

func phantomHissed(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.call(o, "hiss")
	}
}

func phantomCries(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.phantom.swoop", phantomLoud, 0.95+s.rand.Float32()*0.1, true)
}

func phantomBites(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	l, at := s.Level(e), blockAt(e.Body.Pos)
	hits(s, e, m, d)
	s.happen(l, at, "SOUND_PHANTOM_BITE", 0)
}

// phantomFlees sends one that is hurt back up.
func phantomFlees(_ *Entities, _ *entity.Entity, m *Mob, _ *Hit) {
	if x := m.Nature.(*Phantom); x.swoops {
		x.ends()
	}
}
