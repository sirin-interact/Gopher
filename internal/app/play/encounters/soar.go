package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// witherWay is how a wither gets somewhere.
type witherWay struct {
	places []geom.BlockPos // the next one first, none while it stays where it is
	whole  []geom.BlockPos // the same from the beginning, also after its end
	spare  []geom.BlockPos
	hunts  bool          // it leads to the target
	end    geom.BlockPos // where it leads to
	since  uint64        // age when it turned to the next place, or at the last look at how far it has come from there
	origin geom.Vec3     // its place at that time
	spent  float64       // ticks since the way began in which it has not come to a place
	most   float64       // spent after which it gives up
	idle   witherSearch  // the last one, when it led to the way that it had just gone
}

// witherSearch is everything that a search for a way depends on.
type witherSearch struct {
	who      path.Walker
	from, to geom.BlockPos
	reach    int32
	limit    float64
	lands    uint64 // tells whether a block has changed near by
}

// witherLook is where a wither looks that hunts nobody.
type witherLook struct {
	yaw   float32
	until uint64  // age
	body  float32 // where the body below the head looks, which clients work out by themselves
	still int32   // ticks in which the head has not turned
}

const (
	witherAbove  = 5 // blocks above its target
	witherClose  = 3 // blocks to the side of it
	witherForce  = 0.3
	witherSlows  = 0.6 // share of its speed that it loses in a tick when it goes somewhere
	witherFloats = 0.6 // share of its speed up or down that it keeps
	witherSlides = 0.6 // the same to the side on the ground
	witherWeight = 0.08
	witherStops  = 0.003 // blocks per tick, slower than this is no speed at all
	witherFast   = 0.05  // square of the blocks per tick from which on it looks where it flies

	witherSearches = 375                    // places that it looks at for a way, too few to find one over a high wall to somebody close behind it
	witherNear     = 20                     // blocks from which on it needs no way to a target
	witherKnows    = 5                      // ticks that it has to see it for that
	witherDrift    = float64(float32(0.02)) // share of its speed that it gains in a tick on a way in the air
	witherThere    = 0.45                   // blocks to the side of the last place from which on it is there
	witherPasses   = 2                      // blocks from the other places
	witherChecks   = 101                    // ticks in which it has to come to the next place, or witherGetsOn blocks farther, from 26.4 on
	witherGetsOn   = 25                     // at a speed of 1, less than its share for one that is slower
	witherPatience = 60                     // ticks for each block to the next place at a speed of 1, without those in which it comes to one
	witherTurns    = 90                     // degrees per tick to a place on its way

	witherStays  = 120 // ticks until it goes somewhere without a target, on average
	witherSpots  = 10  // places that it looks at for that
	witherWide   = 7   // blocks to a side
	witherLow    = 3   // blocks above the ground
	witherSinks  = 6   // blocks that it goes down at most when there is no ground near
	witherClimbs = 2

	witherBows     = 30  // degrees, the most that its middle head looks up or down
	witherNods     = 30  // degrees per tick to a target
	witherGlances  = 10  // the same to anything else
	witherTwists   = 75  // degrees between its head and its body
	witherSettles  = 10  // ticks after which the body follows the head
	witherGlanceAt = 100 // ticks until it looks somewhere else, on average

	witherPaces = 0.6  // steps for each block
	witherTread = 0.15 // volume of a step
)

// witherCosts let a wither keep off the ground on its way.
var witherCosts = func() path.Costs {
	c := path.Airy
	c[path.Walkable] = 1
	return c
}()

// witherArmored reports whether arrows cannot hurt a wither any more.
func (s *Service) witherArmored(e *entity.Entity) bool {
	return entities.LivingOf(e).Health <= s.mostHealth(e)/2
}

// --- ways ---------------------------------------------------------------------------------------------------------------

// witherSteers chooses a way: to a target that is far away or hidden, and now and then to some place without one.
func (s *Service) witherSteers(l *land, e *entity.Entity, m *witherMind) {
	if m.age < m.starts {
		return
	}
	o := l.ents.ByID(m.heads[0].target)
	if o == nil {
		if m.seen = 0; m.way.hunts {
			m.way.stop()
		}
		if s.witherWalks(e, m); len(m.way.places) == 0 && s.rand.IntN(witherStays) == 0 {
			s.witherStrolls(l, e, m)
		}
		return
	}
	if m.seen++; !s.witherSees(l, e, o) {
		m.seen = 0
	}
	if !m.way.hunts {
		m.way.stop()
	}
	if m.seen >= witherKnows && apart(o.Body.Pos, e.Body.Pos) <= witherNear {
		m.way.stop()
		return
	}
	end, w := block.At(o.Body.Pos), &m.way
	if len(w.places) == 0 || w.end != end {
		s.witherFinds(l, e, m, end, 1, entities.LivingOf(e).Value(s.known.followRange))
		w.hunts = true
	}
	s.witherWalks(e, m)
}

// stop gives up a way, which it may look for again at once.
func (w *witherWay) stop() { w.places, w.whole, w.hunts = nil, w.whole[:0], false }

// witherFinds looks for a way that ends up to reach blocks from a place, or as close to it as one gets. It does not take the one
// again that it has just gone.
func (s *Service) witherFinds(l *land, e *entity.Entity, m *witherMind, to geom.BlockPos, reach int32, limit float64) {
	who := path.Walks(e.Body.Size.Width, e.Body.Size.Height)
	who.Free, who.Slants, who.Costs = true, true, &witherCosts
	if l.paths == nil {
		l.paths = s.terrain.Finder(l.Blocks, l.Dim.MinY)
	}
	w := &m.way
	from := block.At(plus(e.Body.Pos, geom.Vec3{Y: 0.5}))
	x := witherSearch{who, from, to, reach, limit, lands(l, from, limit)}
	if x == w.idle && len(w.whole) > 0 {
		return
	}
	w.spare, _ = l.paths.Find(append(w.spare[:0], from), &who, from, to, reach, float32(limit), witherSearches)
	l.paths.Forget() // the next search is far off, and it would hold on to chunks that are gone
	if w.end = to; slices.Equal(w.spare, w.whole) {
		w.idle = x
		return
	}
	w.whole, w.spare, w.idle = w.spare, w.whole, witherSearch{}
	w.places, w.since, w.origin, w.spent, w.most = w.whole[1:], m.age, e.Body.Pos, 0, math.Inf(1)
}

// lands returns another number once a block has changed as far from a place as somebody looks for a way.
func lands(l *land, at geom.BlockPos, far float64) (sum uint64) {
	c, r := at.Chunk(), int32(min(far, 120))/16+2
	for i := range (2*r + 1) * (2*r + 1) {
		sum *= 31
		if x := l.Blocks.Column(geom.ChunkPos{X: c.X - r + i%(2*r+1), Z: c.Z - r + i/(2*r+1)}); x != nil {
			sum += uint64(x.Rev) + 1
		}
	}
	return sum
}

// witherWalks goes on to the next place on the way of a wither that has come close to one, and gives up a way that is no good.
func (s *Service) witherWalks(e *entity.Entity, m *witherMind) {
	w, at := &m.way, e.Body.Pos
	if len(w.places) == 0 || w.since == m.age {
		return
	}
	to := func() geom.Vec3 { return minus(block.Middle(w.places[0]), plus(at, geom.Vec3{Y: 0.5})) }
	off := to()
	there := max(math.Abs(off.X), math.Abs(off.Z)) < witherThere && math.Abs(off.Y) < 1
	if there || len(w.places) > 1 && length(off) < witherPasses {
		w.places, w.since, w.origin = w.places[1:], m.age, at
		if len(w.places) > 0 {
			w.most = length(to()) * witherPatience / witherSpeed(e, s.known.flyingSpeed)
		}
	} else if w.spent++; w.spent > w.most {
		w.stop()
		return
	}
	if s.known.measures && m.age >= w.since+witherChecks {
		if speed := witherSpeed(e, s.known.flyingSpeed); apart(at, w.origin) < witherGetsOn*speed*min(speed, 1) {
			w.stop()
		}
		w.since, w.origin = m.age, at
	}
}

// witherStrolls chooses some place ahead, a little above the ground when that is near.
func (s *Service) witherStrolls(l *land, e *entity.Entity, m *witherMind) {
	here := block.At(e.Body.Pos)
	for i := range 2 * witherSpots {
		sin, cos := math.Sincos((float64(e.Body.Rot.Yaw) - 90 + s.rand.Float64()*180) * math.Pi / 180)
		far := witherWide * math.Sqrt2 * math.Sqrt(s.rand.Float64())
		x, z := int32(math.Round(-sin*far)), int32(math.Round(cos*far))
		if max(x, -x, z, -z) > witherWide {
			continue
		}
		to := block.Add(here, x, s.rand.Int32N(2*witherWide+1)-witherWide, z)
		if i >= witherSpots {
			to.Y = here.Y - witherSinks + s.rand.Int32N(witherSinks+witherClimbs+1)
		} else if !s.aboveGround(l, &to) {
			continue
		}
		if !s.air(l, to) {
			continue
		}
		if s.witherFinds(l, e, m, to, 0, entities.LivingOf(e).Value(s.known.followRange)); len(m.way.places) > 0 {
			return
		}
	}
}

// aboveGround moves a place inside of the ground out of it, and reports whether the place is low above the ground then.
func (s *Service) aboveGround(l *land, at *geom.BlockPos) bool {
	solid := func(p geom.BlockPos) bool {
		st, ok := l.Blocks.Get(p)
		return !ok || s.data.States[st].Collision != 0
	}
	if solid(*at) {
		for range 2 * witherWide {
			if at.Y++; !solid(*at) {
				if s.rand.IntN(10) != 0 {
					at.Y += 1 + s.rand.Int32N(witherLow)
				}
				return true
			}
		}
		return false
	}
	for down := range int32(witherLow + 1) {
		if solid(block.Add(*at, 0, -1-down, 0)) {
			return true
		}
	}
	return false
}

// --- flight -------------------------------------------------------------------------------------------------------------

// witherFlies moves a wither: above the target that its middle head has shown since the last tick, along its way, or down.
func (s *Service) witherFlies(l *land, e *entity.Entity, m *witherMind) {
	if e.Vehicle != 0 {
		return
	}
	b, late := e.Body, geom.Vec3{} // late is what has pushed it since the tick began, such as its own skull: it flies on with that in the next one
	if x, ok := e.Logic.(*entities.Mob); ok && m.age > 1 {
		b.Vel, late = x.Calm, minus(b.Vel, x.Calm)
	}
	v, slides, weight := &b.Vel, float64(float32(0.91)), witherWeight
	if b.OnGround {
		slides = float64(float32(witherSlides) * float32(0.91))
	}
	v.Y *= witherFloats
	shown, _ := e.Meta[s.known.followed[0]].(int32)
	if o := l.ents.ByID(entity.ID(shown)); o != nil && witherChargeLeft(e) == 0 {
		to := o.Body.Pos
		if b.Pos.Y < to.Y || b.Pos.Y < to.Y+witherAbove && !s.witherArmored(e) {
			v.Y = max(v.Y, 0)
			v.Y += witherForce - witherSlows*v.Y
		}
		x, z := to.X-b.Pos.X, to.Z-b.Pos.Z
		if far := math.Hypot(x, z); far > witherClose {
			v.X += x/far*witherForce - witherSlows*v.X
			v.Z += z/far*witherForce - witherSlows*v.Z
		}
	}
	if v.X*v.X+v.Z*v.Z > witherFast {
		b.Rot.Yaw = yawOf(*v)
	}
	for _, x := range []*float64{&v.X, &v.Y, &v.Z} {
		if math.Abs(*x) < witherStops {
			*x = 0
		}
	}
	goes := len(m.way.places) > 0
	if goes {
		next := block.Middle(m.way.places[0])
		way, force := geom.Vec3{X: next.X - b.Pos.X, Y: float64(m.way.places[0].Y) - b.Pos.Y, Z: next.Z - b.Pos.Z}, s.witherDrives(e, b.OnGround)
		b.Rot.Yaw, weight = turned(b.Rot.Yaw, yawOf(way), witherTurns), 0
		sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
		up := -force
		if way.Y > 0 {
			up = force
		}
		*v = plus(*v, geom.Vec3{X: -sin * force, Y: up, Z: cos * force})
	}
	if was, _ := e.Meta[s.known.weightless].(bool); was != goes {
		e.Set(s.known.weightless, goes)
	}
	if _, ok := l.space.Move(&b, &entity.Traits{Gravity: weight, Step: 0.6, Living: true}); !ok {
		return
	}
	v.X, v.Y, v.Z = v.X*slides, (v.Y-weight)*float64(float32(0.98)), v.Z*slides
	*v = plus(*v, late)
	s.turnWither(l, &b, e, m)
	*v = plus(*v, s.env.Entities().Jostle(e, &b))
	was := e.Body.Pos
	if !s.move(l, e, b) {
		return
	}
	m.went += math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z) * witherPaces // somebody may have kept it where it was
	if e.Body.OnGround && m.went > 1 {
		m.went -= math.Floor(m.went)
		s.witherTreads(l, e)
	}
}

// witherDrives returns the force of a wither on its way, the same to the side and up or down. More than 1 in all is too much for it.
func (s *Service) witherDrives(e *entity.Entity, ground bool) float64 {
	speed, share := witherSpeed(e, s.known.flyingSpeed), witherDrift
	if ground {
		speed = witherSpeed(e, s.known.walkSpeed)
		share = speed
	}
	return min(float64(float32(speed)), math.Sqrt2/2) * float64(float32(share))
}

// witherSpeed returns one of the two speeds of a wither, 0 in a version that does not have it.
func witherSpeed(e *entity.Entity, attribute registry.ID) float64 {
	if attribute == registry.None {
		return 0
	}
	return entities.LivingOf(e).Value(attribute)
}

// witherTreads lets the ground below a wither be heard.
func (s *Service) witherTreads(l *land, e *entity.Entity) {
	st := l.stateAt(block.At(minus(e.Body.Pos, geom.Vec3{Y: 0.2})))
	i := int(s.data.States[st].Sound)
	if i >= len(s.data.Sounds) || s.silent(e) {
		return
	}
	if own := s.data.Sounds[i]; own.Step != registry.None {
		s.play(l, e.Body.Pos, s.data.Reg["minecraft:sound_event"].Key(own.Step), own.Volume*witherTread, own.Pitch)
	}
}

// turnWither turns the middle head: to a target, now and then somewhere else, and back to the body before it has begun.
func (s *Service) turnWither(l *land, b *entity.Body, e *entity.Entity, m *witherMind) {
	x, goes, was := &m.look, len(m.way.places) > 0, b.HeadYaw
	charges := witherChargeLeft(e) > 0
	if m.age == 1 {
		x.body = b.Rot.Yaw
	}
	o := l.ents.ByID(m.heads[0].target)
	switch {
	case charges || o != nil || goes:
		x.until = 0
	case m.age >= x.until && s.rand.IntN(witherGlanceAt) == 0:
		x.yaw, x.until = s.rand.Float32()*360, m.age+20+2*s.rand.Uint64N(10)
	}
	pitch := float32(0)
	switch {
	case o != nil && !charges && m.age >= m.starts:
		way := minus(s.eyes(o), s.eyes(e))
		b.HeadYaw = turned(b.HeadYaw, yawOf(way), witherNods)
		pitch = float32(-math.Atan2(way.Y, math.Hypot(way.X, way.Z)) * 180 / math.Pi)
	case m.age < x.until:
		b.HeadYaw = turned(b.HeadYaw, x.yaw, witherGlances)
	default:
		b.HeadYaw = turned(b.HeadYaw, x.body, witherGlances)
	}
	b.Rot.Pitch = min(max(pitch, -witherBows), witherBows)
	if goes {
		b.HeadYaw = turned(b.Rot.Yaw, b.HeadYaw, witherTwists)
	}

	if x.still++; b.HeadYaw != was {
		x.still = 0
	}
	if b.Pos.X != e.Body.Pos.X || b.Pos.Z != e.Body.Pos.Z {
		x.body = b.Rot.Yaw
		return
	}
	most := float32(witherTwists)
	if x.still > witherSettles {
		most = 0
	}
	x.body = turned(b.HeadYaw, x.body, most)
}
