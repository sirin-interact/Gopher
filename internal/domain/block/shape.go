package block

import (
	"iter"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func floor(v float64) int { return int(math.Floor(v)) }

func abs(v float64) float64 { return math.Abs(v) }

// At returns the block a point is in.
func At(v geom.Vec3) geom.BlockPos {
	return geom.BlockPos{X: int32(floor(v.X)), Y: int32(floor(v.Y)), Z: int32(floor(v.Z))}
}

// Offset returns how far the outline of a block at p is from its regular place.
func (t *Table) Offset(s registry.State, p geom.BlockPos) geom.Vec3 {
	b := &t.Data.Blocks[t.owner[s]]
	if b.Offset == 0 {
		return geom.Vec3{}
	}
	return OffsetAt(b, p)
}

// OffsetAt is Offset for a block that is known to have one.
func OffsetAt(b *registry.Block, p geom.BlockPos) geom.Vec3 {
	seed := int64(p.X*3129871) ^ int64(p.Z)*116129781
	seed = (seed*seed*42317861 + seed*11) >> 16
	side := func(bits int64) float64 {
		limit := float64(b.MaxOffsetXZ)
		return min(max((float64(float32(bits&15)/15)-0.5)*0.5, -limit), limit)
	}
	d := geom.Vec3{X: side(seed), Z: side(seed >> 8)}
	if b.Offset == offsetXYZ {
		d.Y = (float64(float32(seed>>4&15)/15) - 1) * float64(b.MaxOffsetY)
	}
	return d
}

const offsetXYZ = 2 // value of registry.Block.Offset

// Walls returns the boxes that stop entities, relative to the block.
func (t *Table) Walls(s registry.State) []geom.AABB { return t.Data.Shapes[t.Data.States[s].Collision] }

// Shift moves a box.
func Shift(b geom.AABB, x, y, z float64) geom.AABB {
	b.Min.X, b.Max.X = b.Min.X+x, b.Max.X+x
	b.Min.Y, b.Max.Y = b.Min.Y+y, b.Max.Y+y
	b.Min.Z, b.Max.Z = b.Min.Z+z, b.Max.Z+z
	return b
}

// Placed returns b as part of the block at p.
func Placed(b geom.AABB, p geom.BlockPos) geom.AABB {
	return Shift(b, float64(p.X), float64(p.Y), float64(p.Z))
}

// Clip returns where the way from one point to another enters a box first, as a share of the way.
func Clip(b geom.AABB, from, to geom.Vec3) (at float64, face geom.Face, hit bool) {
	enter, leave := 0.0, 1.0
	face = geom.Up
	for _, side := range [...]struct {
		from, way, low, high float64
		back, front          geom.Face
	}{
		{from.X, to.X - from.X, b.Min.X, b.Max.X, geom.West, geom.East},
		{from.Y, to.Y - from.Y, b.Min.Y, b.Max.Y, geom.Down, geom.Up},
		{from.Z, to.Z - from.Z, b.Min.Z, b.Max.Z, geom.North, geom.South},
	} {
		if side.way == 0 {
			if side.from < side.low || side.from > side.high {
				return 0, face, false
			}
			continue
		}
		in, out, f := (side.low-side.from)/side.way, (side.high-side.from)/side.way, side.back
		if in > out {
			in, out, f = out, in, side.front
		}
		if in > enter {
			enter, face = in, f
		}
		leave = min(leave, out)
	}
	return enter, face, enter < leave
}

// Cube fills a whole block.
var Cube = geom.AABB{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}

// Outline returns the boxes a player can point at in the block at p, relative to p.
func (t *Table) Outline(s registry.State, p geom.BlockPos) []geom.AABB {
	list := t.Data.Shapes[t.Data.States[s].Outline]
	if t.Data.States[s].Flags&registry.OutlineOffset == 0 || len(list) == 0 {
		return list
	}
	d := t.Offset(s, p)
	moved := make([]geom.AABB, len(list))
	for i, b := range list {
		moved[i] = Shift(b, d.X, d.Y, d.Z)
	}
	return moved
}

// Gazing returns the unit vector of the way somebody looks.
func Gazing(r geom.Rot) geom.Vec3 { return r.Direction() }

// Walk visits the blocks a line passes until visit returns false.
func Walk(from, to geom.Vec3, visit func(geom.BlockPos) bool) {
	type axis struct {
		step       int32
		next, each float64
	}
	along := func(from, to float64) axis {
		d := to - from
		switch {
		case d > 0:
			return axis{1, (math.Floor(from) + 1 - from) / d, 1 / d}
		case d < 0:
			return axis{-1, (from - math.Floor(from)) / -d, -1 / d}
		}
		return axis{next: math.Inf(1)}
	}
	x, y, z := along(from.X, to.X), along(from.Y, to.Y), along(from.Z, to.Z)
	p := At(from)
	for visit(p) {
		switch {
		case min(x.next, y.next, z.next) > 1:
			return
		case x.next <= y.next && x.next <= z.next:
			p.X, x.next = p.X+x.step, x.next+x.each
		case y.next <= z.next:
			p.Y, y.next = p.Y+y.step, y.next+y.each
		default:
			p.Z, z.next = p.Z+z.step, z.next+z.each
		}
	}
}

// Sees reports whether nothing that one cannot look through lies between the middle of a block and a point. The block itself hides nothing.
func Sees(d *registry.Data, get func(geom.BlockPos) registry.State, from geom.BlockPos, to geom.Vec3) bool {
	free, eye := true, Middle(from)
	Walk(eye, to, func(p geom.BlockPos) bool {
		if p == from {
			return true
		}
		for _, b := range d.Shapes[d.States[get(p)].View] {
			if _, _, hit := Clip(Placed(b, p), eye, to); hit {
				free = false
			}
		}
		return free
	})
	return free
}

// Rect is a part of a face. A runs along x, on the faces to the west and east along z. B runs along y, on floor and
// ceiling along z.
type Rect struct{ A0, B0, A1, B1 float64 }

// Whole is a complete face.
var Whole = Rect{0, 0, 1, 1}

// touching returns the part of a face that a box covers.
func touching(b geom.AABB, side geom.Face) (Rect, bool) {
	switch side {
	case geom.Down:
		return Rect{b.Min.X, b.Min.Z, b.Max.X, b.Max.Z}, b.Min.Y <= 0
	case geom.Up:
		return Rect{b.Min.X, b.Min.Z, b.Max.X, b.Max.Z}, b.Max.Y >= 1
	case geom.North:
		return Rect{b.Min.X, b.Min.Y, b.Max.X, b.Max.Y}, b.Min.Z <= 0
	case geom.South:
		return Rect{b.Min.X, b.Min.Y, b.Max.X, b.Max.Y}, b.Max.Z >= 1
	case geom.West:
		return Rect{b.Min.Z, b.Min.Y, b.Max.Z, b.Max.Y}, b.Min.X <= 0
	}
	return Rect{b.Min.Z, b.Min.Y, b.Max.Z, b.Max.Y}, b.Max.X >= 1
}

// Covers reports whether the boxes hide a part of a face. The boxes of more belong to the block on the other side. Table.Hides and
// Table.Sealed know the answers for the shapes of a version.
func Covers(r Rect, side geom.Face, boxes, more []geom.AABB) bool {
	if r.A0 >= r.A1 || r.B0 >= r.B1 {
		return true
	}
	for len(boxes) > 0 || len(more) > 0 {
		if len(boxes) == 0 {
			boxes, more, side = more, nil, Opposite(side)
		}
		c, ok := touching(boxes[0], side)
		boxes = boxes[1:]
		if !ok || c.A0 >= r.A1 || c.A1 <= r.A0 || c.B0 >= r.B1 || c.B1 <= r.B0 {
			continue
		}
		a0, a1 := max(r.A0, c.A0), min(r.A1, c.A1)
		return Covers(Rect{r.A0, r.B0, a0, r.B1}, side, boxes, more) && Covers(Rect{a1, r.B0, r.A1, r.B1}, side, boxes, more) &&
			Covers(Rect{a0, r.B0, a1, c.B0}, side, boxes, more) && Covers(Rect{a0, c.B1, a1, r.B1}, side, boxes, more)
	}
	return false
}

// Stretch makes a box longer in a direction, so that it holds its whole way.
func Stretch(b geom.AABB, x, y, z float64) geom.AABB {
	b.Min.X, b.Max.X = b.Min.X+min(x, 0), b.Max.X+max(x, 0)
	b.Min.Y, b.Max.Y = b.Min.Y+min(y, 0), b.Max.Y+max(y, 0)
	b.Min.Z, b.Max.Z = b.Min.Z+min(z, 0), b.Max.Z+max(z, 0)
	return b
}

const (
	farthest = 64 // blocks, more than anything gets in a tick
	skin     = 1e-5
)

// Reached returns the corners of the blocks that a box is in. To touch one is not enough.
func Reached(b geom.AABB) (from, to geom.BlockPos) {
	return At(geom.Vec3{X: b.Min.X + skin, Y: b.Min.Y + skin, Z: b.Min.Z + skin}), At(geom.Vec3{X: b.Max.X - skin, Y: b.Max.Y - skin, Z: b.Max.Z - skin})
}

// Along yields each block near the straight way of a box once, or none when it is too long for one tick.
func Along(b geom.AABB, way geom.Vec3) iter.Seq[geom.BlockPos] {
	return func(yield func(geom.BlockPos) bool) {
		long := max(abs(way.X), abs(way.Y), abs(way.Z))
		if !(long <= farthest) {
			return
		}
		n := max(math.Ceil(long), 1)
		x, y, z := way.X/n, way.Y/n, way.Z/n
		was, last := geom.BlockPos{}, geom.BlockPos{X: -1} // nothing is in there
		for i := range int(n) {
			from, to := Reached(Stretch(Shift(b, x*float64(i), y*float64(i), z*float64(i)), x, y, z))
			for p := from; p.Y <= to.Y; p.Y++ {
				for p.Z = from.Z; p.Z <= to.Z; p.Z++ {
					for p.X = from.X; p.X <= to.X; p.X++ {
						if seen := p.X >= was.X && p.X <= last.X && p.Y >= was.Y && p.Y <= last.Y && p.Z >= was.Z && p.Z <= last.Z; !seen && !yield(p) {
							return
						}
					}
				}
			}
			was, last = from, to
		}
	}
}
