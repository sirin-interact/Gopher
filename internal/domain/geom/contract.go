// Package geom holds positions, directions and boxes.
package geom

type Vec3 struct{ X, Y, Z float64 }

type Rot struct{ Yaw, Pitch float32 }

type BlockPos struct{ X, Y, Z int32 }

type ChunkPos struct{ X, Z int32 }

type AABB struct{ Min, Max Vec3 }

// Face order is the wire order.
type Face uint8

const (
	Down Face = iota
	Up
	North
	South
	West
	East
)

func (p BlockPos) Chunk() ChunkPos { return ChunkPos{p.X >> 4, p.Z >> 4} }
