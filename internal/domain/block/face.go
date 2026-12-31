package block

import "github.com/sirin-interact/gopher/internal/domain/geom"

// Sides are the horizontal directions, clockwise from north.
var Sides = [4]geom.Face{geom.North, geom.East, geom.South, geom.West}

var steps = [6][3]int32{geom.Down: {0, -1, 0}, geom.Up: {0, 1, 0}, geom.North: {0, 0, -1}, geom.South: {0, 0, 1}, geom.West: {-1, 0, 0}, geom.East: {1, 0, 0}}

// Next returns the place beside p.
func Next(p geom.BlockPos, f geom.Face) geom.BlockPos { return Far(p, f, 1) }

// Far returns the place n blocks away from p.
func Far(p geom.BlockPos, f geom.Face, n int32) geom.BlockPos {
	d := &steps[f]
	return geom.BlockPos{X: p.X + d[0]*n, Y: p.Y + d[1]*n, Z: p.Z + d[2]*n}
}

func Add(p geom.BlockPos, x, y, z int32) geom.BlockPos {
	return geom.BlockPos{X: p.X + x, Y: p.Y + y, Z: p.Z + z}
}

func Opposite(f geom.Face) geom.Face { return f ^ 1 }

// AxisOf returns the axis a direction runs along.
func AxisOf(f geom.Face) int { return [6]int{AxisY, AxisY, AxisZ, AxisZ, AxisX, AxisX}[f] }

func Horizontal(f geom.Face) bool { return f > geom.Up }

// Right turns a horizontal direction clockwise, seen from above.
func Right(f geom.Face) geom.Face {
	return [6]geom.Face{geom.Down, geom.Up, geom.East, geom.West, geom.North, geom.South}[f]
}

// Left turns a horizontal direction counterclockwise.
func Left(f geom.Face) geom.Face { return Opposite(Right(f)) }

// Quarter returns the horizontal direction as a number from 0 for south, clockwise, as in the yaw of players.
func Quarter(f geom.Face) int { return [6]int{0, 0, 2, 0, 1, 3}[f] }

// Middle returns the middle of a place.
func Middle(p geom.BlockPos) geom.Vec3 {
	return geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.5, Z: float64(p.Z) + 0.5}
}

// Toward returns the unit vector of a direction.
func Toward(f geom.Face) geom.Vec3 {
	d := &steps[f]
	return geom.Vec3{X: float64(d[0]), Y: float64(d[1]), Z: float64(d[2])}
}

// SideProperty returns the property that says how a block goes on in a direction.
func SideProperty(f geom.Face) Property {
	return [6]Property{geom.Down: Down, geom.Up: Up, geom.North: North, geom.South: South, geom.West: West, geom.East: East}[f]
}

// Looking returns the direction of a yaw, rounded to the next quarter.
func Looking(yaw float32) geom.Face {
	return [4]geom.Face{geom.South, geom.West, geom.North, geom.East}[floor(float64(yaw)/90+0.5)&3]
}

// Gaze sorts all directions by how much somebody looks there, the best one first.
func Gaze(r geom.Rot) [6]geom.Face {
	look := r.Direction()
	x, y, z := geom.West, geom.Down, geom.North
	if look.X > 0 {
		x = geom.East
	}
	if look.Y > 0 {
		y = geom.Up
	}
	if look.Z > 0 {
		z = geom.South
	}
	ax, ay, az := abs(look.X), abs(look.Y), abs(look.Z)
	var order [3]geom.Face
	switch {
	case ax > az && ay > ax:
		order = [3]geom.Face{y, x, z}
	case ax > az && az > ay:
		order = [3]geom.Face{x, z, y}
	case ax > az:
		order = [3]geom.Face{x, y, z}
	case ay > az:
		order = [3]geom.Face{y, z, x}
	case ax > ay:
		order = [3]geom.Face{z, x, y}
	default:
		order = [3]geom.Face{z, y, x}
	}
	return [6]geom.Face{order[0], order[1], order[2], Opposite(order[2]), Opposite(order[1]), Opposite(order[0])}
}
