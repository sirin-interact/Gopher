package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["block_blob"] = (*Book).rock }

// rock is a boulder of three small balls, each a step away from the one before. How they look and move was found from 361 rocks on a flat
// meadow.
type rock struct {
	on    predicate
	state State
}

func (b *Book) rock(o *object) (Feature, error) {
	return &rock{on: b.predicateOf(o, "can_place_on", nil), state: b.stateOf(o, "state")}, o.end()
}

func (f *rock) Place(a *Area, r random.Source, x, y, z int32) bool {
	for !f.on.test(a, x, y-1, z) { // it falls until something holds it
		if y--; y <= a.Bottom+3 {
			return false
		}
	}
	for range 3 {
		rx, ry, rz := r.IntN(2), r.IntN(2), r.IntN(2)
		far := [4]int32{0, 0, 1, 2}[rx+ry+rz] // the square of how far the ball reaches
		for dy := -ry; dy <= ry; dy++ {
			for dz := -rz; dz <= rz; dz++ {
				for dx := -rx; dx <= rx; dx++ {
					if dx*dx+dy*dy+dz*dz <= far {
						a.Set(x+dx, y+dy, z+dz, f.state)
					}
				}
			}
		}
		x += r.IntN(2) - 1
		y -= r.IntN(2)
		z += r.IntN(2) - 1
	}
	return true
}
