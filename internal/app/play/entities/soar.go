package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// wings are what gets a being up to speed in the air, little by little.
type wings struct {
	push  float64 // strength, 0 for its speed
	feet  bool    // on the ground it pushes itself off like those that walk
	lands bool    // falls while it goes nowhere
	light bool    // never falls
	wary  bool    // looks for its way also where nothing is in between, and keeps off plants
}

const (
	wingAhead = 2.0  // blocks to a place of its way from which on it goes to the next one
	wingWide  = 90.0 // degrees to both sides in which it looks for a place to go
	wingDeep  = 16   // gravity in fluids is so many times weaker
	wingFar   = 64   // blocks, a longer way has no places in between

	wingTires  = 150 // ticks after which some give up a place, at least
	wingVaries = 101 // the same evenly up to so many more
)

// wingbeat is the speed with which a being pushes itself on.
func (t *thought) wingbeat() float32 {
	p := t.m.power(&t.w.s.known)
	if t.m.kind.wings.feet && t.b.OnGround {
		return float32(t.m.mind.want.pace * p.speed)
	}
	return float32(t.m.mind.want.pace * p.airspeed)
}

// soar is stride for those with wings.
func (t *thought) soar(g gait) bool {
	m, b, w, known := t.m, t.b, t.m.kind.wings, &t.w.s.known
	m.Fallen = 0
	m.fluids.Push(&b.Vel, t.w.room.fastLava, false)
	hovers, _ := t.e.Meta[known.noGravity].(bool)
	if on := g.heads; on != hovers && (on || w.lands) {
		t.plan(deed{do: takesOff, n: float32(switched(on))})
		hovers = on
	}
	gravity := 0.0
	if !hovers && !w.light {
		gravity = m.power(known).gravity
	}
	able := &m.power(known).losses
	keeps := float64(legDrag)
	if !w.light && able.air != 1 {
		keeps = lost(legDrag, able.air)
	}
	keeps = t.e.Keeps(keeps)
	strength, side, up := airPace, keeps, keeps
	switch {
	case m.fluids.Water > 0:
		side, up, gravity = swimDrag, swimDrag, gravity/wingDeep
	case m.fluids.Lava > 0:
		side, up, gravity = 0.5, 0.5, gravity/wingDeep
	case w.push == 0:
		strength = float64(g.pace)
	case b.OnGround && w.feet:
		slip := t.w.space.Slip(b, &m.ground)
		side, _ = able.keeps(slip)
		strength, side = float64(g.pace*pushedOff(able.grip(slip))), t.e.Keeps(side)
	default:
		strength = w.push
	}
	g.push(b, strength)
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &m.Living), Drag: float32(up), Step: float32(m.power(known).step), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	b.Vel.Y -= gravity
	b.Vel = overlay(b.Vel, side, up, side)
	return true
}

// takesOff notes that a being carries itself, or no longer does.
func takesOff(s *Entities, e *entity.Entity, _ *Mob, d *deed) { e.Switch(s.known.noGravity, d.n > 0) }

// line is the way to a place from which nothing separates a being, block by block. It keeps off the ground in between.
// It returns false when a place on it is one of those that the being never enters.
func (t *thought) line(to geom.BlockPos) bool {
	m, f, from, costs := &t.m.mind, t.w.paths, blockAt(t.b.Pos), t.minds()
	if away := middle(from); max(math.Abs(float64(to.X)-away.X), math.Abs(float64(to.Y)-away.Y), math.Abs(float64(to.Z)-away.Z)) > wingFar {
		m.way = append(m.way, to)
		return true
	}
	d := geom.BlockPos{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	n := max(max(d.X, -d.X), max(d.Y, -d.Y), max(d.Z, -d.Z), 1)
	last := n
	if t.after != 0 { // it stops beside somebody
		last--
	}
	at := func(from, d, i int32) int32 { return from + int32(math.Round(float64(d*i)/float64(n))) }
	for i := range n + 1 {
		p := geom.BlockPos{X: at(from.X, d.X, i), Y: at(from.Y, d.Y, i), Z: at(from.Z, d.Z, i)}
		if above := (geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}); i > 0 && i < last && f.Kind(p) == path.Walkable && f.Kind(above) == path.Open {
			p = above
		}
		if on := f.Kind(p); i > 0 && costs[on] < 0 && !(on == path.Rail && t.onRails()) {
			return false
		}
		m.way = append(m.way, p)
	}
	return true
}

// skips reports whether a being with wings turns to the place after the next one. It does so early, so that it flies in curves.
func (t *thought) skips() bool {
	m := &t.m.mind
	return m.at+1 < len(m.way) && between(middle(m.way[m.at]), t.b.Pos) < wingAhead*wingAhead && (m.toll == 0 || t.straight(middle(m.way[m.at+1])))
}

// roost picks a place in front of a being with wings, in a square around it. fits says where in the column it is.
func (t *thought) roost(side, up int32, yaw, wide float64, fits func(geom.BlockPos) geom.BlockPos) (best geom.Vec3, found bool) {
	d, f, here := &t.m.mind.dice, t.w.paths, blockAt(t.b.Pos)
	reach, fence := float64(side), t.fence(side)
	for range placeTries {
		sin, cos := math.Sincos((yaw + (2*d.share()-1)*wide) * math.Pi / 180)
		far := math.Sqrt(2*d.share()) * reach
		x, z := -sin*far, cos*far
		if math.Abs(x) > reach || math.Abs(z) > reach {
			continue
		}
		p := fits(geom.BlockPos{X: here.X + int32(math.Floor(x+0.5)), Y: here.Y + d.spread(up), Z: here.Z + int32(math.Floor(z+0.5))})
		p = fence.pulls(t, p)
		if kind := f.Kind(p); t.heldFrom(p) || fence.shuts(p, true) || kind != path.Open && kind != path.Walkable {
			continue
		}
		if best, found = middle(p), true; t.straight(best) {
			break
		}
	}
	return best, found
}

// perch brings a place down to the ground if that is not deeper than low. It is on the ground in some of 100 cases, otherwise up to
// so many blocks above.
func (t *thought) perch(p geom.BlockPos, low, grounded, most int32) geom.BlockPos {
	d := &t.m.mind.dice
	if p = t.w.paths.Ground(p, low); t.w.paths.Stands(p) && d.below(100) >= grounded {
		p.Y += 1 + d.below(most)
	}
	return p
}
