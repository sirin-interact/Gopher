package entity

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Border is where a level ends.
type Border struct{ West, North, East, South float64 }

// NoBorder is the border of a level that ends nowhere.
var NoBorder = Border{math.Inf(-1), math.Inf(-1), math.Inf(1), math.Inf(1)}

// Holds reports whether a block lies inside of the border. Its corner in the north-west decides.
func (b *Border) Holds(p geom.BlockPos) bool {
	x, z := float64(p.X), float64(p.Z)
	return x >= b.West && x < b.East && z >= b.North && z < b.South
}

const edgeGap = 1e-5 // blocks before the far edges that still count as inside

// Nearest returns p, or the place inside that is the closest to it.
func (b *Border) Nearest(p geom.Vec3) geom.Vec3 {
	p.X, p.Z = max(min(p.X, b.East-edgeGap), b.West), max(min(p.Z, b.South-edgeGap), b.North)
	return p
}

// walls returns the border as entities feel it: in whole blocks, and never in front of the line that players see.
func (b *Border) walls() Border {
	return Border{math.Floor(b.West), math.Floor(b.North), math.Ceil(b.East), math.Ceil(b.South)}
}

// counts reports whether there are walls for what is in a box and gets through area. Farther outside than that is long there are none.
func (b *Border) counts(box, area geom.AABB) bool {
	far := max(area.Max.X-area.Min.X, area.Max.Z-area.Min.Z, 1)
	x, z := (box.Min.X+box.Max.X)/2, (box.Min.Z+box.Max.Z)/2
	return x >= b.West-far && x < b.East+far && z >= b.North-far && z < b.South+far
}

// Reaches reports whether a box reaches into the walls.
func (b *Border) Reaches(box geom.AABB) bool {
	w := b.walls()
	return (box.Min.X < w.West || box.Max.X > w.East || box.Min.Z < w.North || box.Max.Z > w.South) && b.counts(box, box)
}

// Touches reports whether a box stands right at one of the walls, on the inner side.
func (b *Border) Touches(box geom.AABB) bool {
	w := b.walls()
	at := func(gap float64) bool { return math.Abs(gap) <= margin }
	return at(box.Min.X-w.West) || at(w.East-box.Max.X) || at(box.Min.Z-w.North) || at(w.South-box.Max.Z)
}

// append adds the walls that box could run into on its way through area. The corners are walls of their own, so that they also stop who
// goes along outside.
func (b *Border) append(dst []geom.AABB, box, area geom.AABB) []geom.AABB {
	if area.Min.X >= b.West && area.Max.X <= b.East && area.Min.Z >= b.North && area.Max.Z <= b.South || !b.counts(box, area) {
		return dst
	}
	w, most := b.walls(), math.Inf(1)
	xs, zs := [...]float64{-most, w.West, w.East, most}, [...]float64{-most, w.North, w.South, most}
	for i := range 3 {
		for j := range 3 {
			if inside := i == 1 && j == 1; !inside && area.Max.X > xs[i] && area.Min.X < xs[i+1] && area.Max.Z > zs[j] && area.Min.Z < zs[j+1] {
				dst = append(dst, geom.AABB{Min: geom.Vec3{X: xs[i], Y: -most, Z: zs[j]}, Max: geom.Vec3{X: xs[i+1], Y: most, Z: zs[j+1]}})
			}
		}
	}
	return dst
}
