package entity

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Strike is where a straight way ends at something solid.
type Strike struct {
	At    geom.Vec3
	Block geom.BlockPos
	Face  geom.Face // side of what was hit
}

// longest is the number of blocks one ray looks at. Only a broken speed gets near it.
const longest = 1 << 10

// Trace finds the first block that a point runs into between two places.
func (s *Space) Trace(from, to geom.Vec3) (Strike, bool) {
	// A little beyond both ends, so that a way that ends at a side counts the block behind it.
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	start, end := from.Plus(d.Times(-margin)), to.Plus(d.Times(margin))
	p := start.Block()
	x, y, z := newWalk(start.X, end.X), newWalk(start.Y, end.Y), newWalk(start.Z, end.Z)
	// The reader finds the chunk of a block once and not for each block, and through sections of air the ray goes without a look
	// at any of their blocks.
	blocks := world.ReaderOf(s.Blocks)
	section, hollow := geom.BlockPos{X: math.MinInt32}, false
	for range longest {
		if in := (geom.BlockPos{X: p.X >> 4, Y: p.Y >> 4, Z: p.Z >> 4}); in != section {
			section, hollow = in, s.shapes.thin && blocks.Hollow(p)
		}
		if !hollow {
			if hit, ok := s.strike(&blocks, from, to, d, p); ok {
				return hit, true
			}
		}
		switch {
		case x.next > 1 && y.next > 1 && z.next > 1:
			return Strike{}, false
		case x.next < y.next && x.next < z.next:
			p.X += x.step
			x.next += x.every
		case y.next < z.next:
			p.Y += y.step
			y.next += y.every
		default:
			p.Z += z.step
			z.next += z.every
		}
	}
	return Strike{}, false
}

// walk counts the borders between blocks that a ray crosses along one axis. The ray goes from 0 to 1.
type walk struct {
	step        int32
	next, every float64
}

func newWalk(from, to float64) walk {
	d := to - from
	switch {
	case d > 0:
		return walk{1, (math.Floor(from) + 1 - from) / d, 1 / d}
	case d < 0:
		return walk{-1, (from - math.Floor(from)) / -d, -1 / d}
	}
	return walk{next: math.Inf(1)}
}

func (s *Space) strike(blocks *world.Reader, from, to, d geom.Vec3, p geom.BlockPos) (Strike, bool) {
	state, ok := blocks.Get(p)
	if !ok || s.shapes.states[state].kind == passable {
		return Strike{}, false
	}
	boxes := s.solids(state, p)
	inside := from.Plus(d.Times(0.001))
	for _, b := range boxes {
		if holds(b, inside) {
			return Strike{inside, p, towards(d) ^ 1}, true
		}
	}
	share, face, found := 1.0, geom.Down, false
	for _, b := range boxes {
		if t, f, ok := Clip(b, from, to); ok && t < share {
			share, face, found = t, f, true
		}
	}
	return Strike{from.Plus(d.Times(share)), p, face}, found
}

// solids returns the boxes of a state for somebody who is no entity that a block could treat in a special way.
func (s *Space) solids(state registry.State, p geom.BlockPos) []geom.AABB {
	o := &s.shapes.states[state]
	at := p.Corner()
	if o.kind == shifted {
		at = at.Plus(block.OffsetAt(s.shapes.data.BlockOf(state), p))
	}
	s.spare = s.spare[:0]
	if o.kind == moving {
		s.spare = s.onTheMove(s.spare, p)
		return s.spare
	}
	for _, b := range s.shapes.data.Shapes[o.shape] {
		s.spare = append(s.spare, block.Shift(b, at.X, at.Y, at.Z))
	}
	return s.spare
}

func holds(b geom.AABB, p geom.Vec3) bool {
	return p.X >= b.Min.X && p.X < b.Max.X && p.Y >= b.Min.Y && p.Y < b.Max.Y && p.Z >= b.Min.Z && p.Z < b.Max.Z
}

// towards returns the face that a direction points at most.
func towards(d geom.Vec3) geom.Face {
	x, y, z := math.Abs(d.X), math.Abs(d.Y), math.Abs(d.Z)
	face := geom.South
	far := d.Z
	if y >= x && y >= z {
		face, far = geom.Up, d.Y
	} else if x > z {
		face, far = geom.East, d.X
	}
	if far < 0 {
		face--
	}
	return face
}

// Clip returns which share of the way between two points lies in front of a box, and the side it reaches.
func Clip(b geom.AABB, from, to geom.Vec3) (share float64, face geom.Face, ok bool) {
	d := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	best := 1.0
	side := func(d, from, low, high float64, first geom.Face, d1, from1, low1, high1, d2, from2, low2, high2 float64) {
		at, f := low, first
		switch {
		case d < -margin:
			at, f = high, first+1
		case d <= margin:
			return
		}
		t := (at - from) / d
		a, b := from1+t*d1, from2+t*d2
		if t > 0 && t < best && a > low1-margin && a < high1+margin && b > low2-margin && b < high2+margin {
			best, face, ok = t, f, true
		}
	}
	side(d.X, from.X, b.Min.X, b.Max.X, geom.West, d.Y, from.Y, b.Min.Y, b.Max.Y, d.Z, from.Z, b.Min.Z, b.Max.Z)
	side(d.Y, from.Y, b.Min.Y, b.Max.Y, geom.Down, d.Z, from.Z, b.Min.Z, b.Max.Z, d.X, from.X, b.Min.X, b.Max.X)
	side(d.Z, from.Z, b.Min.Z, b.Max.Z, geom.North, d.X, from.X, b.Min.X, b.Max.X, d.Y, from.Y, b.Min.Y, b.Max.Y)
	return best, face, ok
}

// Clear reports whether nothing solid lies between two points.
func (s *Space) Clear(from, to geom.Vec3) bool {
	_, hit := s.Trace(from, to)
	return !hit
}
