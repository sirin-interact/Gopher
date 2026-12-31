package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["spring_feature"] = (*Book).spring }

// spring lets a fluid run out of a wall. Of the four sides and the place below, so many have to be rock and so many open. That was read from
// 709 springs of the game.
type spring struct {
	state        State
	fluid        registry.ID
	ground       *Set
	rocks, holes uint8
	needsFloor   bool
}

func (b *Book) spring(o *object) (Feature, error) {
	s := &spring{ground: b.named(o, "valid_blocks"), rocks: uint8(o.integer("rock_count", 4)), holes: uint8(o.integer("hole_count", 1)), needsFloor: o.flag("requires_block_below", true)}
	f := open(o.raw("state"), "")
	name := f.text("id")
	delete(f.fields, "properties") // a source, and how full it is, which the state says as well
	o.fail(f.end())
	if o.err == nil {
		state, err := b.Parse(name + "[level=0]")
		o.fail(err)
		s.state, s.fluid = state, b.Fluid(state).Fluid
	}
	return s, o.end()
}

func (s *spring) Place(a *Area, _ random.Source, x, y, z int32) bool {
	if own := a.Get(x, y, z); !a.IsAir(own) && !s.ground.Has(own) || !s.ground.Has(a.Get(x, y+1, z)) {
		return false
	}
	rocks, holes := uint8(0), uint8(0)
	for i, d := range [5][3]int32{{0, -1, 0}, {-1, 0, 0}, {1, 0, 0}, {0, 0, -1}, {0, 0, 1}} {
		b := a.Get(x+d[0], y+d[1], z+d[2])
		switch {
		case s.ground.Has(b):
			rocks++
		case i == 0 && s.needsFloor:
			return false
		case a.IsAir(b):
			holes++
		}
	}
	if rocks != s.rocks || holes != s.holes {
		return false
	}
	a.Set(x, y, z, s.state)
	a.Later(x, y, z, true, s.fluid, 0)
	return true
}
