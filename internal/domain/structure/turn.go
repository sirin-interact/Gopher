package structure

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Mirror and Turn are numbered as on the wire.
type (
	Mirror uint8
	Turn   uint8
)

const (
	Unmirrored Mirror = iota
	LeftRight         // north becomes south
	FrontBack         // west becomes east
)

const (
	Unturned Turn = iota
	Clockwise
	Half
	Counterclockwise
)

// Pose is how a structure is put down: first mirrored, then turned around its lowest corner.
type Pose struct {
	Mirror Mirror
	Turn   Turn
}

// State returns what a block becomes.
func (p Pose) State(t *registry.Turns, s registry.State) registry.State {
	switch p.Mirror {
	case LeftRight:
		s = t.MirrorZ(s)
	case FrontBack:
		s = t.MirrorX(s)
	}
	for range p.Turn {
		s = t.Turn(s)
	}
	return s
}

// Block returns where the block at a place of the structure goes, seen from its corner.
func (p Pose) Block(at geom.BlockPos) geom.BlockPos {
	x, z := at.X, at.Z
	switch p.Mirror {
	case LeftRight:
		z = -z
	case FrontBack:
		x = -x
	}
	switch p.Turn {
	case Clockwise:
		x, z = -z, x
	case Half:
		x, z = -x, -z
	case Counterclockwise:
		x, z = z, -x
	}
	return geom.BlockPos{X: x, Y: at.Y, Z: z}
}

// Point is Block for places inside of blocks.
func (p Pose) Point(at geom.Vec3) geom.Vec3 {
	x, z := at.X, at.Z
	switch p.Mirror {
	case LeftRight:
		z = 1 - z
	case FrontBack:
		x = 1 - x
	}
	switch p.Turn {
	case Clockwise:
		x, z = 1-z, x
	case Half:
		x, z = 1-x, 1-z
	case Counterclockwise:
		x, z = z, 1-x
	}
	return geom.Vec3{X: x, Y: at.Y, Z: z}
}

// Quarter turns a side that counts the quarters from south.
func (p Pose) Quarter(q int32) int32 {
	switch {
	case p.Mirror == LeftRight && q%2 == 0, p.Mirror == FrontBack && q%2 != 0:
		q += 2
	}
	return (q + int32(p.Turn)) & 3
}

var sides = [...]geom.Face{geom.South, geom.West, geom.North, geom.East}

func (p Pose) Face(f geom.Face) geom.Face {
	for i, side := range sides {
		if f == side {
			return sides[p.Quarter(int32(i))]
		}
	}
	return f
}

// Look returns where somebody looks afterwards.
func (p Pose) Look(r geom.Rot) geom.Rot {
	switch p.Mirror {
	case LeftRight:
		r.Yaw = 180 - r.Yaw
	case FrontBack:
		r.Yaw = -r.Yaw
	}
	r.Yaw = float32(math.Mod(float64(r.Yaw)+90*float64(p.Turn), 360))
	return r
}

// Box returns the corners of what a structure of a size covers, seen from its corner.
func (p Pose) Box(size geom.BlockPos) (low, high geom.BlockPos) {
	a, b := p.Block(geom.BlockPos{}), p.Block(geom.BlockPos{X: size.X - 1, Y: size.Y - 1, Z: size.Z - 1})
	return geom.BlockPos{X: min(a.X, b.X), Y: min(a.Y, b.Y), Z: min(a.Z, b.Z)}, geom.BlockPos{X: max(a.X, b.X), Y: max(a.Y, b.Y), Z: max(a.Z, b.Z)}
}

// Order says how a structure is put down.
type Order struct {
	At        geom.BlockPos
	Pose      Pose
	Integrity float32 // share of the blocks that come
	Seed      int64   // of what is up to chance, 0 for another one each time
	Strict    bool    // the blocks neither fit themselves to their neighbours nor tell them
	Bodies    bool    // with its entities
}
