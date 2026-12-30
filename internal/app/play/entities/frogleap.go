package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	frogFarthest = 8 // blocks that it jumps
	frogClosest  = 2
	frogUp       = 4 // blocks up and down
	frogLands    = 2 // volume of its steps when it lands

	frogRests     = 100 // ticks between two jumps, and up to so many more
	frogRestsMore = 41
	frogTries     = 12
	frogRethinks  = 40   // ticks until it looks again when there was nowhere to jump
	frogFastest   = 0.6  // blocks per tick, along the ground
	frogWeakest   = 0.42 // blocks per tick, upwards
	frogStrongest = 1.1
	frogLongest   = 60 // ticks in the air
)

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
		t.b.Vel = overlay(t.b.Vel, 1/float64(legDrag), 1, 1/float64(legDrag))
	default:
		if x.aloft = 0; t.b.OnGround {
			t.b.Vel.X, t.b.Vel.Z = 0, 0 // it does not slide off a lily pad
		}
	}
}

func frogLeaps(rank int8, about *shoreline) goal {
	return goal{rank: rank, uses: walks | looks | jumps, begin: func(t *thought) bool {
		x := t.m.Nature.(*Frog)
		if x.rests > 0 || !t.b.OnGround || t.m.fluids.Water > 0 || t.m.mind.idle >= boredAfter || len(t.e.Riders) > 0 || t.e.Vehicle != 0 {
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
	s.call(e, "long_jump")
}

func frogTouchesDown(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	s.play(e, "minecraft:entity.frog.step", frogLands, s.voice(), true)
	frogStands(s, e, m, d)
}

// frogJump returns the speed that takes a frog to where it wants to jump: onto a lily pad or the like, or else as high as it can.
func (t *thought) frogJump(seats []bool) (speed geom.Vec3, found bool) {
	if at, ok := t.frogSeat(seats); ok {
		if speed, found = t.frogArc(at); found {
			return speed, true
		}
	}
	dice, here, best := &t.m.mind.dice, blockAt(t.b.Pos), int32(math.MinInt32)
	for range frogTries {
		p := geom.BlockPos{X: here.X + dice.spread(frogFarthest), Y: here.Y + frogUp, Z: here.Z + dice.spread(frogFarthest)}
		for p.Y >= here.Y-frogUp && !t.w.paths.Stands(p) {
			p.Y--
		}
		if p.Y <= best || p.Y < here.Y-frogUp || !frogReaches(here, p) {
			continue
		}
		if v, ok := t.frogArc(p); ok {
			speed, best, found = v, p.Y, true
		}
	}
	return speed, found
}

func frogReaches(from, to geom.BlockPos) bool {
	far := sq(to.X-from.X) + sq(to.Z-from.Z)
	return far >= frogClosest*frogClosest && far <= frogFarthest*frogFarthest
}

// frogSeat returns the place above or in one of the blocks that frogs like, any of those in reach.
func (t *thought) frogSeat(seats []bool) (at geom.BlockPos, found bool) {
	here, count := blockAt(t.b.Pos), int32(0)
	for x := here.X - frogFarthest; x <= here.X+frogFarthest; x++ {
		for z := here.Z - frogFarthest; z <= here.Z+frogFarthest; z++ {
			for y := here.Y - frogUp - 1; y <= here.Y+frogUp; y++ {
				p := geom.BlockPos{X: x, Y: y, Z: z}
				if state, _ := t.w.room.Blocks.Get(p); !seats[state] || !frogReaches(here, p) {
					continue
				}
				if !t.w.paths.Stands(p) {
					p.Y++
				}
				if count++; t.m.mind.dice.below(count) == 0 {
					at, found = p, true
				}
			}
		}
	}
	return at, found
}

// frogArc returns the weakest jump that reaches a place, if nothing is in its way.
func (t *thought) frogArc(p geom.BlockPos) (geom.Vec3, bool) {
	from, to, pull := t.b.Pos, middle(p), t.m.power(&t.w.s.known).gravity
	to.Y = t.w.paths.Floor(p)
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	far := math.Hypot(d.X, d.Z)
	for up := frogWeakest; up <= frogStrongest; up += 0.04 {
		ticks, ok := frogFlight(up, pull, d.Y)
		if !ok || far/float64(ticks) > frogFastest {
			continue
		}
		speed := geom.Vec3{X: d.X / float64(ticks), Y: up, Z: d.Z / float64(ticks)}
		at, v := from, speed
		for range ticks - 1 {
			at = plus(at, v)
			if !t.w.space.Free(t.b.Size.At(at), entity.Stance{}) {
				return geom.Vec3{}, false
			}
			v.Y = (v.Y - pull) * airDrag
		}
		return speed, true
	}
	return geom.Vec3{}, false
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
