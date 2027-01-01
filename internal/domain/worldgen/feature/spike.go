package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["spike"] = (*Book).spike }

// spike is a cone of ice that points up and another one that points down, on legs that go into the ground. Some are much higher. It agrees
// with 676 spikes on a field of snow.
type spike struct {
	ground, gives predicate
	state         State
}

func (b *Book) spike(o *object) (Feature, error) {
	s, err := b.state(o.raw("state"))
	o.fail(err)
	return &spike{b.predicateOf(o, "can_place_on", nil), b.predicateOf(o, "can_replace", nil), s}, o.end()
}

func (s *spike) put(a *Area, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) && !s.gives.test(a, x, y, z) {
		return false
	}
	a.Set(x, y, z, s.state)
	return true
}

func (s *spike) Place(a *Area, r random.Source, x, y, z int32) bool {
	for a.IsAir(a.Get(x, y, z)) && y > a.Bottom+2 {
		y--
	}
	if !s.ground.test(a, x, y, z) {
		return false
	}
	y += r.IntN(4)
	height := r.IntN(4) + 7
	wide := height/4 + r.IntN(2)
	if wide > 1 && r.IntN(60) == 0 {
		y += 10 + r.IntN(30)
	}
	for h := range height {
		f := float32((1 - float32(float32(h)/float32(height))) * float32(wide))
		reach := int32(math.Ceil(float64(f)))
		for dx := -reach; dx <= reach; dx++ {
			u := float32(max(dx, -dx)) - 0.25
			for dz := -reach; dz <= reach; dz++ {
				v := float32(max(dz, -dz)) - 0.25
				if (dx != 0 || dz != 0) && float32(u*u)+float32(v*v) > float32(f*f) {
					continue
				}
				if (dx == -reach || dx == reach || dz == -reach || dz == reach) && r.Float() > 0.75 {
					continue
				}
				s.put(a, x+dx, y+h, z+dz)
				if h != 0 && reach > 1 {
					s.put(a, x+dx, y-h, z+dz)
				}
			}
		}
	}
	leg := min(max(wide-1, 0), 1)
	for dx := -leg; dx <= leg; dx++ {
		for dz := -leg; dz <= leg; dz++ {
			left := int32(50)
			if dx*dx == 1 && dz*dz == 1 {
				left = r.IntN(5)
			}
			for h := y - 1; h > 50; h-- {
				if a.Get(x+dx, h, z+dz) != s.state && !s.put(a, x+dx, h, z+dz) {
					break
				}
				if left--; left <= 0 {
					h -= r.IntN(5) + 1
					left = r.IntN(5)
				}
			}
		}
	}
	return true
}
