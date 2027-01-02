package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// gait is how a being wants to move in one tick, seen from the direction it faces.
type gait struct {
	ahead, side float64
	rise        float64 // of those that fly like birds
	pace        float32
	jump        bool
	heads       bool // for a place, even if it is too weak to get on
}

var (
	airDrag   = float64(float32(0.98))
	legDrag   = float32(0.91)
	pushOff   = float32(0.21600002) // of a block with the usual friction
	usualSlip = float32(0.6)
	airPace   = float64(float32(0.02))
	swimPace  = float64(float32(0.02))
	swimDrag  = float64(float32(0.8))
	wadeDrag  = float64(float32(0.54600006)) // of those who get through water as over land

	sleekDrag = float64(float32(0.96))
	paddle    = float64(float32(0.04)) // speed upwards of a jump in a fluid
	hopOut    = float64(float32(0.3))  // speed upwards at a shore
	climbRate = float64(float32(0.15))
)

const (
	halt       = 0.003 // slower than this is no speed at all
	wadeDepth  = 0.4   // fluids that are not deeper let beings stand
	shoreStep  = float64(float32(0.6))
	climbUp    = 0.2
	jumpPause  = 10 // ticks
	leastInput = 1e-7
)

func (g *gait) push(b *entity.Body, strength float64) {
	n := g.side*g.side + g.ahead*g.ahead + g.rise*g.rise
	if n < leastInput {
		return
	}
	if n > 1 {
		strength /= math.Sqrt(n)
	}
	sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
	b.Vel.X += (g.side*cos - g.ahead*sin) * strength
	b.Vel.Z += (g.ahead*cos + g.side*sin) * strength
	b.Vel.Y += g.rise * strength
}

// pushedOff is the share of its pace with which a being pushes itself off from ground with a slip.
func pushedOff(slip float32) float32 { return pushOff / (slip * slip * slip) }

// losses is how much of its speed a being loses to what it moves over and through.
type losses struct {
	easy, wading, bounce float64
	ground, air          float64 // factors of the usual loss
}

func (a *Attributes) losses(k *known) losses {
	value := func(id registry.ID, usual float64) float64 {
		if id == registry.None {
			return usual
		}
		return a.Value(id)
	}
	return losses{easy: value(k.easy, 0), wading: value(k.wading, 0), bounce: value(k.bounces, 0), ground: value(k.slides, 1), air: value(k.drags, 1)}
}

// keeps returns the shares of its speed that a being has left to the sides and up and down. slip is that of the ground, 1 in the air.
func (l *losses) keeps(slip float32) (side, up float64) {
	if l.ground == 1 && l.air == 1 {
		return float64(slip * legDrag), airDrag
	}
	return lost(slip, l.ground) * lost(legDrag, l.air), lost(float32(airDrag), l.air)
}

// lost returns what is left of a speed when something takes a factor of the usual loss from it.
func lost(share float32, factor float64) float64 {
	return min(max(1-(1-float64(share))*factor, 0), 1)
}

// grip returns the slip that the feet of a being feel, which never push harder than on usual ground.
func (l *losses) grip(slip float32) float32 {
	if l.ground == 1 {
		return slip
	}
	return max(float32(lost(slip, l.ground)), usualSlip)
}

// wades returns the strength of steps in the water and the share of the speed that is left to the sides after them.
func (l *losses) wades(pace float32, side float64, stands bool) (strength, keeps float64) {
	easy := l.wading
	if !stands {
		easy /= 2
	}
	if easy <= 0 {
		return swimPace, side
	}
	return swimPace + (float64(pace)-swimPace)*easy, side + (wadeDrag-side)*easy
}

// halted returns v without the parts that are too small to count.
func halted(v geom.Vec3) geom.Vec3 {
	if math.Abs(v.X) < halt {
		v.X = 0
	}
	if math.Abs(v.Y) < halt {
		v.Y = 0
	}
	if math.Abs(v.Z) < halt {
		v.Z = 0
	}
	return v
}

// stride moves a being by one tick, in the way of the place it is in. It fails while the blocks around are not loaded.
func (t *thought) stride(g gait, d *drift) bool {
	m, b, im := t.m, t.b, &t.m.fluids
	able := m.power(&t.w.s.known)
	gravity := able.gravity
	if weightless, _ := t.e.Meta[t.w.s.known.noGravity].(bool); weightless {
		gravity = 0
	}
	lift, soft, full := int32(0), false, gravity
	if len(m.ailments) > 0 {
		lift, soft = m.Effect(t.w.s.known.lift), m.Effect(t.w.s.known.softFall) > 0
		if soft || lift > 0 {
			m.Fallen = 0
		}
		if soft {
			gravity = softened(full, b.Vel.Y)
		}
	}
	height := b.Pos.Y
	slip, strength := float32(1), airPace
	if b.OnGround && im.Water <= 0 && im.Lava <= 0 {
		slip = t.w.space.Slip(b, &m.ground)
		strength = float64(g.pace * pushedOff(able.losses.grip(slip)))
	}
	side, up := able.losses.keeps(slip)
	side, up = t.e.Keeps(side), t.e.Keeps(up)
	traits := entity.Traits{
		Stance: t.w.s.feet(t.e, &m.Living), Gravity: gravity, Drag: float32(up), Step: float32(able.step), Living: true,
	}
	switch {
	case im.Water > 0:
		falling := b.Vel.Y <= 0
		side = swimDrag
		if m.kind != nil && m.kind.sleek {
			side = sleekDrag
		}
		strength, side = able.losses.wades(g.pace, side, b.OnGround)
		if g.push(b, strength); !t.step(d, &traits, false) {
			return false
		}
		b.Vel = overlay(b.Vel, side, swimDrag, side)
		b.Vel.Y = sinking(b.Vel.Y, gravity, falling)
		if len(t.e.Riders) > 0 && im.Water > wadeDepth && t.w.s.data.Tagged(entityTypes, "minecraft:can_float_while_ridden", t.e.Type) {
			b.Vel.Y += paddle // under any rider, besides what the mount does itself
		}
		t.hopOut(height, g.jump)
	case im.Lava > 0:
		falling := b.Vel.Y <= 0
		if g.push(b, swimPace); !t.step(d, &traits, false) {
			return false
		}
		if im.Lava <= wadeDepth {
			b.Vel = overlay(b.Vel, 0.5, swimDrag, 0.5)
			b.Vel.Y = sinking(b.Vel.Y, gravity, falling)
		} else {
			b.Vel = overlay(b.Vel, 0.5, 0.5, 0.5)
		}
		b.Vel.Y -= gravity / 4
		t.hopOut(height, g.jump)
	default:
		g.push(b, strength)
		if t.climbs(b) {
			m.Fallen = 0
			b.Vel.X, b.Vel.Z = min(max(b.Vel.X, -climbRate), climbRate), min(max(b.Vel.Z, -climbRate), climbRate)
			b.Vel.Y = max(b.Vel.Y, -climbRate)
		}
		if !t.step(d, &traits, g.jump) {
			return false
		}
		if soft { // it may have bounced or hit its head
			gravity = softened(full, b.Vel.Y)
		}
		if lift > 0 {
			b.Vel.Y += (liftSpeed*float64(lift) - b.Vel.Y) * liftShare
		} else {
			b.Vel.Y -= gravity
		}
		b.Vel = overlay(b.Vel, side, up, side)
	}
	return true
}

// softened is the gravity for a being that falls slowly. It counts in full while the being rises.
func softened(gravity, speed float64) float64 {
	if speed > 0 {
		return gravity
	}
	return min(gravity, softGravity)
}

// step moves the body by its speed. A being that touches what it climbs on, or jumps there, gets up.
func (t *thought) step(d *drift, traits *entity.Traits, jumps bool) (ok bool) {
	if t.e.Friction == entity.Never { // what pushes itself on gets faster and faster
		t.b.Vel, _ = limited(t.b.Vel)
	}
	loses := &t.m.power(&t.w.s.known).losses
	traits.Bounce, traits.Easy = loses.bounce, loses.easy
	t.m.ground, ok = t.w.travel(t.b, d, traits)
	if ok && (t.m.ground.X || t.m.ground.Z || jumps) && t.climbs(t.b) {
		t.b.Vel.Y = climbUp
	}
	return ok
}

// sinking is what gravity does in fluids.
func sinking(speed, gravity float64, falling bool) float64 {
	const share, slowest = 16, 0.003
	if gravity == 0 {
		return speed
	}
	if falling && math.Abs(speed-0.005) >= slowest && math.Abs(speed-gravity/share) < slowest {
		return -slowest
	}
	return speed - gravity/share
}

// hopOut lifts a being out of a fluid when it touches the shore, after 26.3 only while it jumps. height is where it was before.
func (t *thought) hopOut(height float64, jumps bool) {
	b := t.b
	if !t.m.ground.X && !t.m.ground.Z || !jumps && t.w.s.data.Version.Data > version263 ||
		t.m.kind.tamely && t.w.s.data.Version.Protocol >= protocol26_4 { // these hop by themselves there
		return
	}
	box := b.Box()
	d := geom.Vec3{X: b.Vel.X, Y: b.Vel.Y + shoreStep - b.Pos.Y + height, Z: b.Vel.Z}
	box.Min, box.Max = plus(box.Min, d), plus(box.Max, d)
	if t.w.space.Free(box, entity.Stance{}) && !t.w.s.flooded(t.w.space, box) {
		b.Vel.Y = hopOut
	}
}

// flooded reports whether there is any fluid in a box.
func (s *Entities) flooded(sp *entity.Space, box geom.AABB) bool {
	for p := range cellsIn(entity.Grow(box, -boxMargin, -boxMargin, -boxMargin)).all() {
		if state, _ := sp.Blocks.Get(p); s.data.Fluids[s.data.States[state].Fluid].Amount > 0 {
			return true
		}
	}
	return false
}

// climbs reports whether a body holds on to a ladder or a wall.
func (t *thought) climbs(b *entity.Body) bool { return t.w.s.holdsOn(t.w.room, t.m, b) }

func (s *Entities) holdsOn(r *room, m *Mob, b *entity.Body) bool {
	return m.clings || s.climbable(r.Blocks, blockAt(b.Pos)) != nil
}

// goesOn reports whether a block is an open trapdoor that goes on where a ladder ends.
func (s *Entities) goesOn(b world.Blocks, p geom.BlockPos, state registry.State) bool {
	if !s.touches[s.data.States[state].Block].lid || s.property(state, "open") != "true" {
		return false
	}
	below, _ := b.Get(beside(p, geom.Down))
	return s.data.BlockOf(below).Class == "LadderBlock" && s.property(below, "facing") == s.property(state, "facing")
}

// wadesAt returns the depth up to which somebody with such eyes walks through water.
func wadesAt(eyes float32) float64 {
	if eyes < wadeDepth {
		return 0
	}
	return wadeDepth
}

// leap starts a jump, with more force than its own, or swims up in more than such a depth. It reports a jump from the ground.
func (l *Living) leap(s *Entities, sp *entity.Space, b *entity.Body, ground *entity.Contact, deep float64, more float32) bool {
	if !l.Jumping {
		l.jumpWait = 0
		return false
	}
	if l.jumpWait > 0 {
		l.jumpWait--
	}
	im := &l.fluids
	depth := max(im.Lava, 0)
	if im.Water > 0 {
		depth = im.Water
	}
	switch {
	case depth > 0 && (!b.OnGround || depth > deep):
		b.Vel.Y += paddle
	case (b.OnGround || im.Water > 0 && depth <= deep) && l.jumpWait == 0:
		force := (float32(l.Value(s.known.jumpStrength)) + more) * sp.Spring(b, ground)
		if len(l.ailments) > 0 {
			force += hopHigher * float32(l.Effect(s.known.hop))
		}
		if force > 1e-5 {
			b.Vel.Y = max(b.Vel.Y, float64(force))
		}
		l.jumpWait = jumpPause
		return true
	}
	return false
}
