package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	frogFarthest = 4 // blocks to each side that it jumps
	frogUp       = 2 // blocks up and down
	frogLoud     = 2 // volume of its landing, its tongue and its meals

	frogFirst     = 100 // ticks until its first jump
	frogRests     = 140 // ticks between two jumps, and up to so many more
	frogRestsMore = 41
	frogRethinks  = 64   // ticks until it looks again when there was nowhere to jump
	frogWeakest   = 0.42 // blocks per tick, upwards
	frogStrongest = 1.2
	frogShort     = 0.3 // blocks from the middle of a place at which it may come down
	frogLongest   = 60  // ticks in the air
)

var frogSteep = [...]float64{math.Tan(65 * math.Pi / 180), math.Tan(70 * math.Pi / 180), math.Tan(75 * math.Pi / 180), math.Tan(80 * math.Pi / 180)}

// frogLeap is what a frog knows of its jumps, and of the water that it wants to reach.
type frogLeap struct {
	rests int32 // ticks until the next one
	aloft int32 // ticks in the air
	spot  geom.BlockPos
	waits int32
}

// flies gives a frog in a jump back what the air has taken from its speed along the ground, until the jump is over.
func (x *frogLeap) flies(t *thought) {
	if x.aloft == 0 {
		x.rests = max(x.rests-1, 0)
		return
	}
	switch x.aloft++; {
	case x.aloft == 2: // it has not moved yet
	case x.aloft <= frogLongest && !t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0:
		if t.e.Friction == entity.Unsaid {
			t.b.Vel = overlay(t.b.Vel, 1/float64(legDrag), 1, 1/float64(legDrag))
		}
	default:
		if x.aloft = 0; t.b.OnGround {
			t.b.Vel.X, t.b.Vel.Z = 0, 0 // it does not slide off a lily pad
		}
	}
}

func frogLeaps(rank int8, about *shoreline) goal {
	return goal{rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if x.rests > 0 || !t.b.OnGround || t.m.fluids.Water > 0 || t.w.room.leadOf(t.e) != nil || len(t.e.Riders) > 0 || t.e.Vehicle != 0 {
			return false
		}
		speed, ok := t.frogJump(about.seats)
		if !ok {
			x.rests = frogRethinks
			return false
		}
		t.halt()
		t.b.Vel, t.b.Rot.Yaw, t.b.OnGround = speed, turned(geom.Rot{Yaw: yawTo(speed)}).Yaw, false
		x.aloft = 1
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Frog).aloft > 0 }, run: func(t *thought) {
		if t.m.Nature.(*Frog).aloft == 1 { // only now, because what it did before ends with another pose
			t.plan(deed{do: frogJumps})
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Frog)
		x.aloft, x.rests = 0, frogRests+t.m.mind.dice.below(frogRestsMore)
		t.plan(deed{do: frogTouchesDown})
	}}
}

func frogJumps(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.poses(e, e.Logic.(*Mob), s.Types.Pose("long_jumping"))
	s.frogMakes(e, "long_jump", s.sourceOf(e), 1)
}

func frogTouchesDown(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.frogMakes(e, "step", s.sourceOf(e), frogLoud)
	frogStands(s, e, m, d)
}

// frogJump returns the speed that takes a frog to where it wants to jump: onto a lily pad or the like, or to any place that it cannot simply walk to.
func (t *thought) frogJump(seats []bool) (geom.Vec3, bool) {
	dice, here := &t.m.mind.dice, blockAt(t.b.Pos)
	at, found, wet := t.frogSeat(here, seats)
	if found && dice.below(2) == 0 {
		return t.frogArc(at)
	}
	for at = here; dice.below(2*frogFarthest*frogFarthest) >= flatly(here, at); { // more often far away
		at = geom.BlockPos{X: here.X + dice.spread(frogFarthest), Y: here.Y + frogUp, Z: here.Z + dice.spread(frogFarthest)}
	}
	for !t.w.paths.Stands(at) {
		if at.Y--; at.Y < here.Y-frogUp {
			return geom.Vec3{}, false
		}
	}
	if !wet && t.frogWalks(here, at) {
		return geom.Vec3{}, false
	}
	return t.frogArc(at)
}

// flatly returns the square of the distance along the ground.
func flatly(a, b geom.BlockPos) int32 { return (b.X-a.X)*(b.X-a.X) + (b.Z-a.Z)*(b.Z-a.Z) }

// frogWalks reports whether the ground is level on the straight way to a place, and nowhere such that it does not go there.
func (t *thought) frogWalks(from, to geom.BlockPos) bool {
	high, steps := t.w.paths.Floor(from), max(abs(to.X-from.X), abs(to.Z-from.Z))
	for i := int32(1); i <= steps; i++ {
		share := float64(i) / float64(steps)
		p := geom.BlockPos{X: from.X + int32(math.Round(share*float64(to.X-from.X))), Y: from.Y, Z: from.Z + int32(math.Round(share*float64(to.Z-from.Z)))}
		if !t.w.paths.Stands(p) || t.w.paths.Floor(p) != high || t.m.kind.costs[t.w.paths.Kind(p)] < 0 {
			return false
		}
	}
	return to.Y == from.Y
}

// frogSeat returns the place above or in one of the blocks in reach that frogs like, and whether there is water in reach.
func (t *thought) frogSeat(here geom.BlockPos, seats []bool) (at geom.BlockPos, found, wet bool) {
	weight := int32(0)
	for x := here.X - frogFarthest; x <= here.X+frogFarthest; x++ {
		for z := here.Z - frogFarthest; z <= here.Z+frogFarthest; z++ {
			for y := here.Y - frogUp - 1; y <= here.Y+frogUp; y++ {
				p := geom.BlockPos{X: x, Y: y, Z: z}
				state, _ := t.w.room.Blocks.Get(p)
				wet = wet || t.w.wet(p)
				far := flatly(here, p)
				if !seats[state] || far == 0 {
					continue
				}
				if !t.w.paths.Stands(p) {
					p.Y++
				}
				if weight += far; t.m.mind.dice.below(weight) < far {
					at, found = p, true
				}
			}
		}
	}
	return at, found, wet
}

// frogArc returns a jump that reaches a place at one of the angles of frogs, if nothing is in its way.
func (t *thought) frogArc(p geom.BlockPos) (geom.Vec3, bool) {
	from, to, pull := t.b.Pos, middle(p), t.m.power(&t.w.s.known).gravity
	d := geom.Vec3{X: to.X - from.X, Y: t.w.paths.Floor(p) - from.Y, Z: to.Z - from.Z}
	far, first := math.Hypot(d.X, d.Z), t.m.mind.dice.below(int32(len(frogSteep)))
	for i := range frogSteep {
		steep := frogSteep[(int(first)+i)%len(frogSteep)]
		for up := frogWeakest; up <= frogStrongest; up += 0.02 {
			ticks, ok := frogFlight(up, pull, d.Y)
			way := up / steep * float64(ticks)
			if !ok || way < far-frogShort {
				continue
			}
			speed := geom.Vec3{X: d.X / far * up / steep, Y: up, Z: d.Z / far * up / steep}
			if way <= far+frogShort && t.frogPasses(speed, pull, ticks) {
				return speed, true
			}
			break
		}
	}
	return geom.Vec3{}, false
}

func (t *thought) frogPasses(speed geom.Vec3, pull float64, ticks int) bool {
	at := t.b.Pos
	for range ticks - 1 {
		at = plus(at, speed)
		if !t.w.space.Free(t.b.Size.At(at), entity.Stance{}) {
			return false
		}
		speed.Y = (speed.Y - pull) * airDrag
	}
	return true
}

// frogFlight returns the ticks until a body that goes up at a speed comes down at a height.
func frogFlight(up, pull, height float64) (ticks int, ok bool) {
	y := 0.0
	for ticks < frogLongest {
		was := y
		y += up
		ticks++
		if up < 0 && y <= height {
			return ticks, was > height
		}
		up = (up - pull) * airDrag
	}
	return 0, false
}
