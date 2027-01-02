package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	phantomBase  = 6 // damage of larger ones besides their size
	phantomMost  = 64
	phantomGrows = 0.15 // of the smallest for each point of its size

	phantomAside = 16.0 // blocks to each side of it in which it looks for prey
	phantomSight = 64.0
	phantomFirst = 20 // ticks until it looks for prey
	phantomLooks = 60 // ticks between two looks for prey
	phantomWaits = 10 // ticks until it swoops at prey that it has found
	phantomCats  = 16.0
	phantomShies = 20 // ticks between two looks for cats
	phantomTouch = 0.2
	phantomWalls = 5023 // the last version of data in which it bites through corners
	phantomLoud  = 10

	phantomAbove = 5  // blocks from where one appears that has no prey
	phantomHigh  = 20 // the least blocks above prey that it has just found
	phantomLow   = 10 // the same after a swoop
	phantomSpan  = 20
	phantomNear  = 5.0 // blocks from the middle of its circle
	phantomFar   = 15.0
	phantomDeep  = -8.0 // from the height of its circle
	phantomSway  = 9.0
	phantomStep  = math.Pi / 12 // from one place of its circle to the next
	phantomThere = 2.0          // blocks from such a place at which it goes on

	phantomShifts = 175 // one of so many looks takes another height
	phantomWidens = 125
	phantomLeaps  = 225 // or another place of its circle
	phantomLeast  = -3  // the height of its circle above the ground
	phantomUtmost = -5  // the same below a roof

	phantomTurns = 4.0 // degrees per tick
	phantomCalm  = 3.0 // degrees per tick up to which it gets faster
	phantomSlow  = 0.1 // its pace at first, and after it has hit a wall
	phantomEven  = 0.2 // the pace that it gets to in turns
	phantomEases = 0.025
	phantomGains = 0.009
	phantomFast  = 1.8
	phantomSteep = 0.7 // less wide for each block up or down
	phantomEager = 0.2 // share of the way to its new speed in a tick
)

// Phantom is what only phantoms have.
type Phantom struct {
	Size   int32
	Anchor geom.BlockPos // the middle of its circle

	anchored              bool
	hunts, swoops         bool  // it sees its prey, and wants to have it
	dives, circles, flies bool  // what it does
	looks, rest, shies    int32 // ticks until it looks for prey, swoops, and looks for cats

	left              bool
	angle, wide, high float64 // of its circle
	to                geom.Vec3
	pace              float64
}

func phantomKind() *species {
	k := monster("phantom", []goal{phantomHunts(1)}, nil)
	k.goals = []goal{
		habit("phantom_attack_strategy", 0), habit("phantom_sweep_attack", walks), habit("phantom_circle_around_anchor", walks),
	}
	k.costs, k.act, k.moves = path.Airy, phantomActs, phantomGlides
	k.gills, k.burns = true, true
	k.nature = func() nature { return &Phantom{looks: phantomFirst} }
	k.roams, k.born, k.blow = flies, phantomBorn, phantomBlow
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

func (x *Phantom) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Phantom)
	x.Size, x.Anchor, x.anchored = f.Size, f.Anchor, f.anchored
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
		if x.looks > 0 {
			x.looks -= 2
			return false
		}
		x.looks = phantomLooks
		var best *entity.Entity
		aside := phantomAside + float64(t.b.Size.Width)/2
		for _, p := range t.w.room.players {
			d := p.Body.Pos.Minus(t.b.Pos)
			if t.w.room.set.Phantoms.Fair && !p.weary || max(math.Abs(d.X), math.Abs(d.Z)) > aside {
				continue
			}
			reach := phantomSight * t.visible(p)
			if (best == nil || p.Body.Pos.Y > best.Body.Pos.Y) && d.Squared() <= reach*reach && t.chooses(p.Entity) != nil && t.sees(p.Entity) {
				best = p.Entity
			}
		}
		if best == nil {
			return false
		}
		t.aim(best, AtPlayer)
		return true
	}, stay: func(t *thought) bool { return t.phantomSees(t.prey()) }}
}

func (t *thought) phantomSees(o *entity.Entity) bool { return o != nil && t.sees(o) }

// phantomRises moves its circle up above its prey, and out of the sea.
func (t *thought) phantomRises(x *Phantom, o *entity.Entity) {
	x.Anchor, x.anchored = blockAt(o.Body.Pos), true
	x.Anchor.Y += phantomHigh + t.m.mind.dice.below(phantomSpan)
	if sea := t.w.s.sea(t.w.room.Level); x.Anchor.Y < sea {
		x.Anchor.Y = sea + 1
	}
}

// phantomLeaves lets it circle where it did, above the ground or a roof.
func (t *thought) phantomLeaves(x *Phantom) {
	if c := t.w.room.Blocks.Column(x.Anchor.Chunk()); c != nil && c.Status == world.Full {
		x.Anchor.Y = c.Height(world.MotionBlocking, x.Anchor.X, x.Anchor.Z) + phantomLow + t.m.mind.dice.below(phantomSpan)
	}
}

// phantomActs decides where a phantom flies, in every second tick.
func phantomActs(t *thought) {
	x, o := t.m.Nature.(*Phantom), t.prey()
	x.flies = t.e.Vehicle == 0 && !t.m.mind.rule.lame()
	if t.e.Vehicle != 0 || t.odd() {
		return
	}
	sees := t.phantomSees(o)
	if x.hunts && !sees {
		x.hunts = false
		t.phantomLeaves(x)
	}
	if x.dives && (o == nil || !x.swoops || t.phantomShuns(x)) {
		x.dives, x.swoops, x.rest, t.aimed, o = false, false, phantomWaits, false, nil
		gives(t)
	}
	if o != nil && sees && !x.hunts {
		x.hunts, x.swoops, x.rest = true, false, phantomWaits
		t.phantomRises(x, o)
	}
	if x.dives = o != nil && (x.dives || x.swoops) && t.may("phantom_sweep_attack"); x.dives {
		x.circles = false
	}
	if x.hunts && !x.swoops && o != nil && t.may("phantom_attack_strategy") {
		if x.rest -= 2; x.rest <= 0 {
			x.swoops, x.shies = true, 0
			t.phantomRises(x, o)
			t.plan(deed{do: phantomCries})
		}
	}
	if x.dives {
		t.phantomDives(x, o)
	} else if t.may("phantom_circle_around_anchor") {
		t.phantomCircles(x)
	}
}

// phantomDives goes for its prey, until it has bitten it, hit a wall or was hurt.
func (t *thought) phantomDives(x *Phantom, o *entity.Entity) {
	x.to = o.Body.Pos
	x.to.Y += float64(o.Body.Size.Height) / 2
	if entity.Overlap(entity.Grow(t.b.Box(), phantomTouch, phantomTouch, phantomTouch), o.Body.Box()) && (t.w.s.data.Version.Data <= phantomWalls || t.sees(o)) {
		x.swoops = false
		t.plan(deed{do: phantomBites, other: o.ID})
	} else if t.m.ground.X || t.m.ground.Z || t.m.hurtTime() > 0 {
		x.swoops = false
	}
}

// phantomCircles goes from one place of a circle to the next.
func (t *thought) phantomCircles(x *Phantom) {
	d := &t.m.mind.dice
	if !x.anchored {
		x.Anchor, x.anchored = blockAt(t.b.Pos), true
	}
	next := !x.circles
	if next {
		x.circles, x.wide, x.left = true, phantomNear+d.share()*(phantomFar-phantomNear), d.below(2) == 0
	}
	if next || d.below(phantomShifts) == 0 {
		x.high = phantomDeep + d.share()*phantomSway
	}
	if d.below(phantomWidens) == 0 {
		if x.wide++; x.wide > phantomFar {
			x.wide, x.left = phantomNear, !x.left
		}
	}
	if d.below(phantomLeaps) == 0 {
		x.angle, next = d.share()*2*math.Pi, true
	}
	if next {
		x.next()
	}
	if between(x.to, t.b.Pos) < phantomThere*phantomThere {
		x.next()
	}
	if x.to.Y < t.b.Pos.Y && t.phantomNears(-1) {
		x.high = max(x.high, phantomLeast)
		x.next()
	}
	if x.to.Y > t.b.Pos.Y && t.phantomNears(1) {
		x.high = min(x.high, phantomUtmost)
		x.next()
	}
}

// phantomNears reports whether something is right below or above the block that a phantom is in, even grass or water.
func (t *thought) phantomNears(up int32) bool {
	at := blockAt(t.b.Pos)
	at.Y += up
	state, ok := t.w.room.Blocks.Get(at)
	return ok && t.w.s.data.States[state].Flags&registry.Air == 0
}

// next goes on to the next place of the circle.
func (x *Phantom) next() {
	if x.left {
		x.angle -= phantomStep
	} else {
		x.angle += phantomStep
	}
	sin, cos := math.Sincos(x.angle)
	x.to = geom.Vec3{X: float64(x.Anchor.X) + cos*x.wide, Y: float64(x.Anchor.Y) + x.high, Z: float64(x.Anchor.Z) + sin*x.wide}
}

// phantomGlides steers a phantom and moves it by its speed. It is a moves hook.
func phantomGlides(t *thought, g gait) bool {
	if x := t.m.Nature.(*Phantom); x.flies {
		x.flies = false
		t.phantomSteers(x)
	}
	return ghastDrifts(t, g)
}

// phantomSteers turns towards the place where a phantom wants to be, and gets faster while it flies straight ahead.
func (t *thought) phantomSteers(x *Phantom) {
	b := t.b
	if t.m.ground.X || t.m.ground.Z {
		b.Rot.Yaw, x.pace = b.Rot.Yaw+180, 0
	}
	if x.pace == 0 {
		x.pace = phantomSlow
	}
	d := geom.Vec3{X: x.to.X - b.Pos.X, Y: x.to.Y - b.Pos.Y, Z: x.to.Z - b.Pos.Z}
	wide := math.Hypot(d.X, d.Z)
	if wide < tiny {
		return
	}
	slope := 1 - phantomSteep*math.Abs(d.Y)/wide
	d.X, d.Z, wide = d.X*slope, d.Z*slope, wide*math.Abs(slope)
	was := b.Rot.Yaw
	b.Rot.Yaw = turned(geom.Rot{Yaw: towards(was, yawTo(d), phantomTurns)}).Yaw
	if math.Abs(float64(between180(b.Rot.Yaw-was))) <= phantomCalm {
		x.pace = min(x.pace+phantomGains/x.pace, phantomFast)
	} else {
		x.pace += min(max(phantomEven-x.pace, -phantomEases), phantomEases)
	}
	if b.HeadYaw = b.Rot.Yaw; t.w.s.data.Version.Protocol < protocol26_4 {
		b.HeadYaw = was
	}
	b.Rot.Pitch = float32(math.Atan2(d.Y, wide) * 180 / math.Pi)
	far := math.Hypot(wide, d.Y)
	pace := x.pace / far
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	way := geom.Vec3{X: -sin * math.Abs(d.X) * pace, Y: d.Y / far * math.Abs(d.Y) * pace, Z: cos * math.Abs(d.Z) * pace}
	b.Vel = plus(b.Vel, overlay(geom.Vec3{X: way.X - b.Vel.X, Y: way.Y - b.Vel.Y, Z: way.Z - b.Vel.Z}, phantomEager, phantomEager, phantomEager))
}

// phantomShuns reports whether a cat is close by. All of them hiss then.
func (t *thought) phantomShuns(x *Phantom) (shuns bool) {
	if x.shies > 0 {
		x.shies -= 2
		return false
	}
	x.shies = phantomShies
	t.closestOf(t.w.s.classes["Cat"], phantomCats, phantomCats, func(o *entity.Entity, _ *Mob) bool {
		t.plan(deed{do: phantomHissed, other: o.ID})
		shuns = true
		return false
	})
	return shuns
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
	hits(s, e, m, d) // without moving an arm
	s.happen(l, at, "SOUND_PHANTOM_BITE", 0)
}
