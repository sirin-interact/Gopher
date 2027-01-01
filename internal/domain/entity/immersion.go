package entity

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Immersion tells how deep a body is in fluids.
type Immersion struct {
	Water, Lava         float64 // height of the surface above its feet, 0 when it is outside
	EyesWet, EyesInLava bool
	currents            [2]current // of water and lava
}

type current struct {
	sum   geom.Vec3
	cells int
}

const (
	// Bodies are a little smaller for fluids than for blocks.
	fluidMargin = 0.001
	shallow     = 0.4 // currents are weaker below this height

	waterPull     = 0.014
	lavaPull      = 0.007 / 3
	fastLavaPull  = 0.007
	weakest       = 0.003
	leastPull     = 0.0045000000000000005
	fallingPull   = 6
	fallingHeight = 8.0 / 9
)

// Immerse looks at the fluids around b, whose eyes are at the given height above its feet.
func (s *Space) Immerse(b *Body, eye float32) Immersion {
	var im Immersion
	box := Grow(b.Box(), -fluidMargin, -fluidMargin, -fluidMargin)
	from, to := box.Min.Block(), geom.BlockPos{X: ceil(box.Max.X) - 1, Y: ceil(box.Max.Y) - 1, Z: ceil(box.Max.Z) - 1}
	if (cells{from, to}).tooMany() {
		return im
	}
	if blocks := world.ReaderOf(s.Blocks); blocks.Dry(from, to) {
		return im
	}
	eyes := geom.Vec3{X: b.Pos.X, Y: b.Pos.Y + float64(eye), Z: b.Pos.Z}
	column := eyes.Block()
	for dx := range to.X - from.X + 1 {
		for dy := range to.Y - from.Y + 1 {
			for dz := range to.Z - from.Z + 1 {
				p := geom.BlockPos{X: from.X + dx, Y: from.Y + dy, Z: from.Z + dz}
				f := s.fluidAt(p)
				l := &s.shapes.fluids[f]
				if l.kind == noFluid {
					continue
				}
				top := float64(p.Y) + float64(s.surface(l, p))
				if top < box.Min.Y {
					continue
				}
				height, eyesIn := &im.Water, &im.EyesWet
				if l.kind == lava {
					height, eyesIn = &im.Lava, &im.EyesInLava
				}
				if p.X == column.X && p.Z == column.Z && eyes.Y >= float64(p.Y) && eyes.Y <= float64(p.Y)+float64(s.sight(f, l, p)) {
					*eyesIn = true
				}
				*height = max(*height, top-b.Pos.Y)
				flow := s.flow(p, f, l)
				if *height < shallow {
					flow = flow.Times(*height)
				}
				c := &im.currents[l.kind-water]
				c.sum = c.sum.Plus(flow)
				c.cells++
			}
		}
	}
	return im
}

// Push adds the currents to a velocity. Only players feel how strong they are.
func (im *Immersion) Push(v *geom.Vec3, fastLava, player bool) {
	pull := lavaPull
	if fastLava {
		pull = fastLavaPull
	}
	push := im.currents[0].pull(waterPull, player).Plus(im.currents[1].pull(pull, player))
	if push == (geom.Vec3{}) {
		return
	}
	x, z, n := v.X+push.X, v.Z+push.Z, math.Sqrt(push.Squared())
	if x*x+z*z < weakest*weakest && n > shortest && n < leastPull {
		push = normalize(push).Times(leastPull)
	}
	*v = (*v).Plus(push)
}

func (c *current) pull(strength float64, player bool) geom.Vec3 {
	switch {
	case c.cells == 0 || c.sum.Squared() < shortest:
		return geom.Vec3{}
	case player:
		return c.sum.Times(1 / float64(c.cells)).Times(strength)
	}
	return normalize(c.sum).Times(strength)
}

func ceil(v float64) int32 { return int32(math.Ceil(v)) }

// Fluids returns how high water and lava stand inside the block at p, which has the given state.
func (s *Space) Fluids(state registry.State, p geom.BlockPos) (inWater, inLava float32) {
	switch l := &s.shapes.fluids[s.shapes.data.States[state].Fluid]; l.kind {
	case water:
		inWater = s.surface(l, p)
	case lava:
		inLava = s.surface(l, p)
	}
	return inWater, inLava
}

// Stream returns how high a fluid stands that is in the block at p, and where it runs. f is an index into Data.Fluids.
func (s *Space) Stream(f uint16, p geom.BlockPos) (height float32, flow geom.Vec3) {
	l := &s.shapes.fluids[f]
	if l.kind == noFluid {
		return 0, flow
	}
	return s.surface(l, p), s.flow(p, f, l)
}

// fluidAt returns an index into Data.Fluids.
func (s *Space) fluidAt(p geom.BlockPos) uint16 {
	state, _ := s.Blocks.Get(p)
	return s.shapes.data.States[state].Fluid
}

func (s *Space) sameAbove(l *liquid, p geom.BlockPos) bool {
	p.Y++
	return s.shapes.fluids[s.fluidAt(p)].kind == l.kind
}

// surface returns the height of a fluid inside its block.
func (s *Space) surface(l *liquid, p geom.BlockPos) float32 {
	if s.sameAbove(l, p) {
		return 1
	}
	return l.height
}

// sight is the height up to which a fluid is all one sees. A block above a source leaves no gap.
func (s *Space) sight(f uint16, l *liquid, p geom.BlockPos) float32 {
	if s.shapes.data.Fluids[f].Source {
		up := p
		up.Y++
		if state, _ := s.Blocks.Get(up); s.sturdy(state, geom.Down) {
			return 1
		}
	}
	return s.surface(l, p)
}

// sturdy reports whether a side of a state is a full face.
func (s *Space) sturdy(state registry.State, f geom.Face) bool {
	return s.shapes.data.States[state].Sturdy>>(3*uint(f))&1 != 0
}

var sides = [...]struct {
	face geom.Face
	x, z int32
}{{geom.North, 0, -1}, {geom.East, 1, 0}, {geom.South, 0, 1}, {geom.West, -1, 0}}

// flow returns the direction in which the fluid at p runs.
func (s *Space) flow(p geom.BlockPos, f uint16, l *liquid) geom.Vec3 {
	var x, z float64
	for _, side := range sides {
		next := geom.BlockPos{X: p.X + side.x, Y: p.Y, Z: p.Z + side.z}
		state, _ := s.Blocks.Get(next)
		beside := &s.shapes.fluids[s.shapes.data.States[state].Fluid]
		if beside.kind != noFluid && beside.kind != l.kind {
			continue
		}
		var slope float32
		if beside.height > 0 {
			slope = l.height - beside.height
		} else if !s.shapes.dams[state] {
			next.Y--
			if under := &s.shapes.fluids[s.fluidAt(next)]; under.kind == l.kind && under.height > 0 {
				slope = l.height - (under.height - fallingHeight)
			}
		}
		if slope != 0 {
			x += float64(float32(side.x) * slope)
			z += float64(float32(side.z) * slope)
		}
	}
	v := geom.Vec3{X: x, Z: z}
	if s.shapes.data.Fluids[f].Falling {
		for _, side := range sides {
			next := geom.BlockPos{X: p.X + side.x, Y: p.Y, Z: p.Z + side.z}
			if s.wall(next, side.face, l) || s.wall(geom.BlockPos{X: next.X, Y: next.Y + 1, Z: next.Z}, side.face, l) {
				v = normalize(v)
				v.Y -= fallingPull
				break
			}
		}
	}
	return normalize(v)
}

// wall reports whether falling fluid runs down along the block at p.
func (s *Space) wall(p geom.BlockPos, f geom.Face, l *liquid) bool {
	state, _ := s.Blocks.Get(p)
	info := &s.shapes.data.States[state]
	return s.shapes.fluids[info.Fluid].kind != l.kind && !s.shapes.ground[info.Block].ice && s.sturdy(state, f)
}
