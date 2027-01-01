package entity

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// mostRoom is how many places Room looks at. More there are only among a great many odd blocks.
const mostRoom = 1 << 12

// Room returns where the feet of a being get that grows around its middle: to the closest free place at which it still covers the one that
// it had. It fails without such a place, also while not all blocks around are loaded.
func (s *Space) Room(at geom.Vec3, was, now Size, st Stance) (geom.Vec3, bool) {
	old, wide, high := was.At(at), float64(now.Width-was.Width)/2, float64(now.Height-was.Height)/2
	box := now.At(geom.Vec3{X: at.X, Y: at.Y - high, Z: at.Z})
	if !s.collect(old, Grow(box, wide, high, wide), at.Y, st) {
		return at, false
	}
	x, y, z := []float64{box.Min.X}, []float64{box.Min.Y}, []float64{box.Min.Z} // of the lower corner
	for _, b := range s.found {
		x = beside(x, box.Max.X, b.Min.X, b.Max.X, wide)
		y = beside(y, box.Max.Y, b.Min.Y, b.Max.Y, high)
		z = beside(z, box.Max.Z, b.Min.Z, b.Max.Z, wide)
	}
	if len(x)*len(y)*len(z) > mostRoom {
		return at, false
	}
	best, closest := at, math.Inf(1)
	for _, x := range x {
		for _, y := range y {
			for _, z := range z {
				way := geom.Vec3{X: x, Y: y, Z: z}.Minus(box.Min)
				there := block.Shift(box, way.X, way.Y, way.Z)
				if far := way.Squared(); far < closest && !slices.ContainsFunc(s.found, func(b geom.AABB) bool { return collide(there, b) }) {
					best, closest = geom.Vec3{X: at.X + way.X, Y: y, Z: at.Z + way.Z}, far
				}
			}
		}
	}
	return best, closest < math.Inf(1)
}

// beside adds the places within reach of the first one where what ends at end there is next to something that goes from low to high.
func beside(places []float64, end, low, high, reach float64) []float64 {
	first := places[0]
	for _, v := range [...]float64{high, low - (end - first)} {
		if math.Abs(v-first) <= reach+margin && !slices.Contains(places, v) {
			places = append(places, v)
		}
	}
	return places
}
