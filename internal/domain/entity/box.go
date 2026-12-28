package entity

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Box returns the space the body takes up.
func (b *Body) Box() geom.AABB {
	if b.Hold != nil {
		return shift(b.Hold.Space, b.Pos)
	}
	return b.Size.At(b.Pos)
}

// half returns how far a body reaches sideways.
func (b *Body) half() float64 {
	if b.Hold != nil {
		s := &b.Hold.Space
		return max(-s.Min.X, s.Max.X, -s.Min.Z, s.Max.Z)
	}
	return float64(b.Size.Width) / 2
}

// At returns the box of an entity of this size that stands at p.
func (s Size) At(p geom.Vec3) geom.AABB {
	half := float64(s.Width / 2)
	return geom.AABB{
		Min: geom.Vec3{X: p.X - half, Y: p.Y, Z: p.Z - half},
		Max: geom.Vec3{X: p.X + half, Y: p.Y + float64(s.Height), Z: p.Z + half},
	}
}

// Overlap reports whether two boxes share space. Touching sides do not count.
func Overlap(a, b geom.AABB) bool {
	return a.Min.X < b.Max.X && a.Max.X > b.Min.X && a.Min.Y < b.Max.Y && a.Max.Y > b.Min.Y && a.Min.Z < b.Max.Z && a.Max.Z > b.Min.Z
}

// Grow moves every side of b outwards, or inwards when the amounts are negative.
func Grow(b geom.AABB, x, y, z float64) geom.AABB {
	b.Min.X, b.Min.Y, b.Min.Z = b.Min.X-x, b.Min.Y-y, b.Min.Z-z
	b.Max.X, b.Max.Y, b.Max.Z = b.Max.X+x, b.Max.Y+y, b.Max.Z+z
	return b
}

func shift(b geom.AABB, d geom.Vec3) geom.AABB {
	b.Min, b.Max = add(b.Min, d), add(b.Max, d)
	return b
}

// sweep returns the box around b and everywhere it gets when it moves by d.
func sweep(b geom.AABB, d geom.Vec3) geom.AABB {
	b.Min.X, b.Max.X = b.Min.X+min(d.X, 0), b.Max.X+max(d.X, 0)
	b.Min.Y, b.Max.Y = b.Min.Y+min(d.Y, 0), b.Max.Y+max(d.Y, 0)
	b.Min.Z, b.Max.Z = b.Min.Z+min(d.Z, 0), b.Max.Z+max(d.Z, 0)
	return b
}

func add(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

func scale(v geom.Vec3, f float64) geom.Vec3 { return geom.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f} }

func squared(v geom.Vec3) float64 { return v.X*v.X + v.Y*v.Y + v.Z*v.Z }

// shortest is the length below which a vector has no direction.
const shortest = float64(float32(1e-5))

func normalize(v geom.Vec3) geom.Vec3 {
	n := math.Sqrt(squared(v))
	if n < shortest {
		return geom.Vec3{}
	}
	return geom.Vec3{X: v.X / n, Y: v.Y / n, Z: v.Z / n}
}

func floor(v float64) int32 { return int32(math.Floor(v)) }

func blockAt(p geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: floor(p.X), Y: floor(p.Y), Z: floor(p.Z)}
}

// ChunkAt returns the chunk that p lies in, or the outermost one in that direction.
func ChunkAt(p geom.Vec3) geom.ChunkPos {
	index := func(v float64) int32 { return int32(min(max(math.Floor(v/16), math.MinInt32), math.MaxInt32)) }
	return geom.ChunkPos{X: index(p.X), Z: index(p.Z)}
}
