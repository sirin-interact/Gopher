package feature

// PROVENANCE: src/measure/wat_mag*.py with 4,896 places of the labs wat_mag_a to wat_mag_c; not measured: the lowest and highest blocks of the world, and what it returns.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["underwater_magma"] = (*Book).magma }

// magma lies in the floor below water, in blocks that are closed below and at all four sides.
type magma struct {
	deep, radius int32 // how far below the start the floor may lie, and how far the magma spreads from there
	chance       float32
	water        *Set
	open         *Set    // what does not turn: water and air
	shut         []uint8 // by state, a bit for each face that hides what is behind it
	state        State
}

func (b *Book) magma(o *object) (Feature, error) {
	m := &magma{deep: o.integer("floor_search_range") - 1, radius: o.integer("placement_radius_around_floor"), chance: float32(o.number("placement_probability_per_valid_position")), shut: b.shutFaces()}
	var err error
	m.water, err = b.Named("water")
	o.fail(err)
	m.open, err = b.Named("water", "air", "cave_air", "void_air")
	o.fail(err)
	m.state, err = b.Parse("minecraft:magma_block")
	o.fail(err)
	return m, o.end()
}

// shutFaces finds the faces that are full and let nothing be seen through them. Glass and ice have none although things stand on them.
func (f *Facts) shutFaces() []uint8 {
	shut := make([]uint8, len(f.Data.States))
	for s := range shut {
		info := f.Info(State(s))
		if info.Flags&registry.Occludes == 0 {
			continue
		}
		for side := geom.Down; side <= geom.East; side++ {
			if block.Covers(block.Whole, side, f.Data.Shapes[info.Occlusion], nil) {
				shut[s] |= 1 << side
			}
		}
	}
	return shut
}

func (m *magma) Place(a *Area, r random.Source, x, y, z int32) bool {
	floor := y
	for m.water.Has(a.Get(x, floor, z)) {
		if floor--; y-floor > m.deep {
			return false
		}
	}
	if floor == y {
		return false
	}
	some := false
	for pz := z - m.radius; pz <= z+m.radius; pz++ {
		for py := floor - m.radius; py <= floor+m.radius; py++ {
			for px := x - m.radius; px <= x+m.radius; px++ {
				// Every place takes a number. What has turned already counts as closed for the next one.
				if r.Float() < m.chance && !m.open.Has(a.Get(px, py, pz)) && m.closed(a, px, py, pz) {
					some = a.Set(px, py, pz, m.state) || some
				}
			}
		}
	}
	return some
}

// closed reports whether nothing below and beside a block is open towards it.
func (m *magma) closed(a *Area, x, y, z int32) bool {
	return m.shut[a.Get(x, y-1, z)]>>geom.Up&1 != 0 && m.shut[a.Get(x, y, z-1)]>>geom.South&1 != 0 && m.shut[a.Get(x, y, z+1)]>>geom.North&1 != 0 &&
		m.shut[a.Get(x-1, y, z)]>>geom.East&1 != 0 && m.shut[a.Get(x+1, y, z)]>>geom.West&1 != 0
}
