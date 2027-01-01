package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["netherrack_replace_blobs"] = (*Book).patches }

// patches replaces one block of the ground by another in a cut diamond: no further along an axis than the radius drawn for it, and no more
// steps away than the largest of the three.
type patches struct {
	from   *Set
	to     State
	radius ints
}

func (b *Book) patches(o *object) (Feature, error) {
	return &patches{from: b.Only(b.stateOf(o, "target")), to: b.stateOf(o, "state"), radius: o.sizes("radius")}, o.end()
}

func (f *patches) Place(a *Area, r random.Source, x, y, z int32) bool {
	low := a.Bottom + 1 // it falls to the first block that it can replace, but nothing begins as deep as this
	for y > low && !f.from.Has(a.Get(x, y, z)) {
		y--
	}
	if y <= low {
		return false
	}
	rx, ry, rz := f.radius.draw(r), f.radius.draw(r), f.radius.draw(r)
	most, some := max(rx, ry, rz), false
	for dy := -ry; dy <= ry; dy++ {
		if y+dy < a.Bottom || y+dy >= a.Top {
			continue
		}
		for dz := -rz; dz <= rz; dz++ {
			left := most - max(dy, -dy) - max(dz, -dz)
			for dx := -min(rx, left); dx <= min(rx, left); dx++ {
				if f.from.Has(a.Get(x+dx, y+dy, z+dz)) {
					a.Set(x+dx, y+dy, z+dz, f.to)
					some = true
				}
			}
		}
	}
	return some
}
