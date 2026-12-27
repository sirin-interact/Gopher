package entity

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Traits is what the motion of an entity depends on besides its body.
type Traits struct {
	Stance
	Gravity float64 // speed lost per tick
	Drag    float32 // share of the speed that is left after a tick in the air
	Step    float32 // highest edge it climbs without a jump
	Bounce  float64
	Living  bool
}

// Contact tells what stopped a move.
type Contact struct {
	X, Y, Z   bool
	Support   geom.BlockPos // carries the body
	Supported bool
}

const (
	noticeable = float64(float32(1e-5))

	// Depths below the feet at which blocks matter.
	stepDepth = float64(float32(0.2))
	dragDepth = float64(float32(0.500001))
	slipDepth = float64(float32(0.999999))

	deadBounce = float32(0.8) // share of the bounce of a block that things get

	// Slime holds what moves up or down slower than this.
	stickySpeed = 0.1
	stickyShare = 0.4
)

// Move moves b by its velocity and takes from the velocity what the blocks stopped. It changes nothing and fails while
// not all blocks around are loaded.
func (s *Space) Move(b *Body, t *Traits) (Contact, bool) { return s.MoveBy(b, b.Vel, t) }

// MoveBy is Move for a way that differs from the velocity.
func (s *Space) MoveBy(b *Body, d geom.Vec3, t *Traits) (Contact, bool) {
	var c Contact
	got, ok := s.Slide(b.Box(), d, t.Step, b.OnGround, t.Stance)
	if !ok {
		return c, false
	}
	if n := squared(got); n > margin || squared(d)-n < margin {
		b.Pos = add(b.Pos, got)
	}
	c.X, c.Y, c.Z = math.Abs(got.X-d.X) >= noticeable, d.Y != got.Y, math.Abs(got.Z-d.Z) >= noticeable
	if b.OnGround = c.Y && d.Y < 0; b.OnGround {
		c.Support, c.Supported = s.carrier(b, got, t.Stance)
	}
	s.rebound(b, &c, got, t)
	if f := float64(s.slowdown(b, &c, t.Living)); f != 1 {
		b.Vel.X, b.Vel.Z = b.Vel.X*f, b.Vel.Z*f
	}
	s.stick(b, &c, t.Stance)
	return c, true
}

// carrier finds the block that a body stands on after the way d. Beyond an edge that is still the block it comes from.
func (s *Space) carrier(b *Body, d geom.Vec3, st Stance) (geom.BlockPos, bool) {
	p, ok := s.Support(b.Box(), b.Pos, st)
	if !ok && (d.X != 0 || d.Z != 0) {
		p, ok = s.Support(shift(b.Box(), geom.Vec3{X: -d.X, Z: -d.Z}), b.Pos, st)
	}
	return p, ok
}

// Rest is what the ground does in a tick without a move.
func (s *Space) Rest(b *Body, st Stance) {
	if b.OnGround && (b.Vel.X != 0 || b.Vel.Z != 0) {
		var c Contact
		c.Support, c.Supported = s.Support(b.Box(), b.Pos, st)
		s.stick(b, &c, st)
	}
}

// stick slows down what lies on slime.
func (s *Space) stick(b *Body, c *Contact, st Stance) {
	up := math.Abs(b.Vel.Y)
	if b.OnGround && up < stickySpeed && !st.Sinks && s.groundAt(s.below(b, c, stepDepth)).slime {
		f := stickyShare + up*stickyShare/2
		b.Vel.X, b.Vel.Z = b.Vel.X*f, b.Vel.Z*f
	}
}

// rebound turns the velocity around where a block stopped the body.
func (s *Space) rebound(b *Body, c *Contact, got geom.Vec3, t *Traits) {
	bounce := t.Bounce
	if c.X {
		b.Vel.X *= -bounce
	}
	if c.Z {
		b.Vel.Z *= -bounce
	}
	if !c.Y {
		return
	}
	if b.OnGround {
		below := s.groundAt(s.below(b, c, stepDepth))
		if -b.Vel.Y <= t.Gravity || below.deadens {
			bounce = 0
		} else {
			own := below.bounce
			if !t.Living {
				own *= deadBounce
			}
			bounce = max(bounce, float64(own))
		}
	}
	if bounce <= 0 || b.Vel.Y == 0 {
		b.Vel.Y = 0
		return
	}
	// The way that is left of this tick already counts for the way back.
	share := got.Y / b.Vel.Y
	b.Vel.Y = (share*t.Gravity - b.Vel.Y) * (1 + share*(float64(t.Drag)-1)) * bounce
}

// below returns the block that the body stands on, seen at a depth below its feet.
func (s *Space) below(b *Body, c *Contact, depth float64) geom.BlockPos {
	if !c.Supported {
		return blockAt(geom.Vec3{X: b.Pos.X, Y: b.Pos.Y - depth, Z: b.Pos.Z})
	}
	if g := s.groundAt(c.Support); g.wall || g.fence && depth <= 0.5 {
		return c.Support
	}
	return geom.BlockPos{X: c.Support.X, Y: floor(b.Pos.Y - depth), Z: c.Support.Z}
}

// groundAt treats blocks that are not loaded as air.
func (s *Space) groundAt(p geom.BlockPos) *ground {
	state, _ := s.Blocks.Get(p)
	return &s.shapes.ground[s.shapes.data.States[state].Block]
}

func (s *Space) slowdown(b *Body, c *Contact, living bool) float32 {
	if inside := s.groundAt(blockAt(b.Pos)); inside.speed != 1 || inside.water {
		return inside.speed
	}
	depth := slipDepth
	if living {
		depth = dragDepth
	}
	return s.groundAt(s.below(b, c, depth)).speed
}

// Friction returns the share of its speed that a thing keeps when it slides over the ground.
func (s *Space) Friction(b *Body, c *Contact) float32 {
	return s.groundAt(s.below(b, c, slipDepth)).friction
}

// Below returns the block that takes the fall of a body that came to the ground on the way d.
func (s *Space) Below(b *Body, d geom.Vec3, st Stance) (geom.BlockPos, registry.State) {
	var c Contact
	c.Support, c.Supported = s.carrier(b, d, st)
	p := s.below(b, &c, stepDepth)
	state, _ := s.Blocks.Get(p)
	return p, state
}
