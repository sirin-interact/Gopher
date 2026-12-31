package geom

import "math"

func (v Vec3) Plus(o Vec3) Vec3 { return Vec3{X: v.X + o.X, Y: v.Y + o.Y, Z: v.Z + o.Z} }

func (v Vec3) Minus(o Vec3) Vec3 { return Vec3{X: v.X - o.X, Y: v.Y - o.Y, Z: v.Z - o.Z} }

func (v Vec3) Times(f float64) Vec3 { return Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f} }

// Squared returns the square of the length.
func (v Vec3) Squared() float64 { return v.X*v.X + v.Y*v.Y + v.Z*v.Z }

// Block returns the block that a point is in.
func (v Vec3) Block() BlockPos {
	return BlockPos{X: int32(math.Floor(v.X)), Y: int32(math.Floor(v.Y)), Z: int32(math.Floor(v.Z))}
}

// Chunk returns the chunk that a point is in.
func (v Vec3) Chunk() ChunkPos {
	return ChunkPos{X: int32(math.Floor(v.X / 16)), Z: int32(math.Floor(v.Z / 16))}
}

// Corner returns the corner of a block with the lowest coordinates.
func (p BlockPos) Corner() Vec3 { return Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)} }

// Foot returns the middle of the lower side of a block.
func (p BlockPos) Foot() Vec3 {
	return Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y), Z: float64(p.Z) + 0.5}
}

// Direction returns the unit vector of the way somebody looks.
func (r Rot) Direction() Vec3 {
	yaw, pitch := float64(r.Yaw)*math.Pi/180, float64(r.Pitch)*math.Pi/180
	return Vec3{X: -math.Sin(yaw) * math.Cos(pitch), Y: -math.Sin(pitch), Z: math.Cos(yaw) * math.Cos(pitch)}
}
