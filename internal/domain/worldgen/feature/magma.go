package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the procedure; order and depth were measured.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"

	"github.com/sirin-interact/gopher/internal/domain/block"
)

func init() { kinds["underwater_magma"] = (*Book).magma }

// magma lies in the floor below water, where no side of it but the top is open.
type magma struct {
	search, radius int32
	chance         float32
	water, open    *Set // open is water and air
	state          State
}

func (b *Book) magma(o *object) (Feature, error) {
	m := &magma{search: o.integer("floor_search_range"), radius: o.integer("placement_radius_around_floor"), chance: float32(o.number("placement_probability_per_valid_position"))}
	var err error
	m.water, err = b.Named("water")
	o.fail(err)
	m.open, err = b.Named("water", "air", "cave_air", "void_air")
	o.fail(err)
	m.state, err = b.Parse("minecraft:magma_block")
	o.fail(err)
	return m, o.end()
}

func (m *magma) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !m.water.Has(a.Get(x, y, z)) {
		return false
	}
	floor := y - 1
	for k := int32(2); k < m.search && m.water.Has(a.Get(x, floor, z)); k++ {
		floor--
	}
	if m.water.Has(a.Get(x, floor, z)) {
		return false
	}
	some := false
	for pz := z - m.radius; pz <= z+m.radius; pz++ {
		for py := floor - m.radius; py <= floor+m.radius; py++ {
			for px := x - m.radius; px <= x+m.radius; px++ {
				if r.Float() < m.chance && m.fits(a, px, py, pz) {
					a.Set(px, py, pz, m.state)
					some = true
				}
			}
		}
	}
	return some
}

func (m *magma) fits(a *Area, x, y, z int32) bool {
	if m.open.Has(a.Get(x, y, z)) || !a.holds(x, y, z, geom.Down, block.Full) {
		return false
	}
	for _, side := range block.Sides {
		if !a.holds(x, y, z, side, block.Full) {
			return false
		}
	}
	return true
}
