package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const edgeBounce = 0.1 // of its speed that an arrow keeps

// border is where a level ends.
type border struct{ west, north, east, south float64 }

func (b *border) holds(p geom.Vec3) bool {
	return p.X >= b.west && p.X < b.east && p.Z >= b.north && p.Z < b.south
}

// meets returns which share of a way lies inside of the border, and the side of the edge at its end. Who is outside
// already goes where it wants.
func (b *border) meets(from, to geom.Vec3) (share float64, side geom.Face, ok bool) {
	if !b.holds(from) || b.holds(to) {
		return 1, 0, false
	}
	share = 1
	for _, w := range [...]struct {
		at, from, to float64
		side         geom.Face
	}{{b.west, from.X, to.X, geom.East}, {b.east, from.X, to.X, geom.West}, {b.north, from.Z, to.Z, geom.South}, {b.south, from.Z, to.Z, geom.North}} {
		if t := (w.at - w.from) / (w.to - w.from); w.from != w.to && t >= 0 && t <= share {
			share, side = t, w.side
		}
	}
	return share, side, true
}

// bounces throws an arrow back from the border.
func (b *border) bounces(speed geom.Vec3, to geom.Vec3) (at, back geom.Vec3) {
	at = geom.Vec3{X: math.Min(math.Max(to.X, b.west), b.east), Y: to.Y, Z: math.Min(math.Max(to.Z, b.north), b.south)}
	return at, overlay(speed, -edgeBounce, -edgeBounce, -edgeBounce)
}
