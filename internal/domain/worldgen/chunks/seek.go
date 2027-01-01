package chunks

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// NearestStructure finds a structure as the game does, see building.Planner.Nearest.
func (m *Maker) NearestStructure(q *building.Quest) (f building.Find, ok bool) {
	if m.g.planner == nil {
		return f, false
	}
	return m.g.planner.Nearest(m.land, q)
}

// BiomeReach is how many blocks away in each direction commands and plugins look for a biome.
const BiomeReach = 6400

// The search for a biome looks at columns that are so many blocks apart, and in each of them at places that are so far above each other.
const (
	biomeStep  = 32
	biomeLayer = 64

	biomeRow = 16 // columns that are looked up together
)

// NearestBiome finds a place with one of some biomes, which are given by number, as the game does. It goes around the place in growing squares:
// down the east side to the south, then along the south to the west, up to the north and back to the east. In a column the height of the place
// comes first, then those above and below it in turns.
func (m *Maker) NearestBiome(from geom.BlockPos, reach int32, wanted []bool, stop func() bool) (at geom.BlockPos, biome uint16, ok bool) {
	if !m.HasBiome(wanted) {
		return at, 0, false
	}
	bottom, top := m.g.o.Bottom, m.g.o.Bottom+m.g.o.Height
	from.Y = min(max(from.Y, bottom+1), top)
	below, above := (from.Y-bottom-1)/biomeLayer, (top-from.Y)/biomeLayer
	order := []int32{below} // of the heights, which count from the lowest
	for i := int32(1); i <= max(below, above); i++ {
		if i <= above {
			order = append(order, below+i)
		}
		if i <= below {
			order = append(order, below-i)
		}
	}
	tall := int32(len(order))
	if len(m.around) < int(biomeRow*tall) {
		m.around = make([]uint16, biomeRow*tall)
	}
	// look goes along a row of columns, n steps to the east or to the south, or back when n is below 0.
	look := func(i, k, n int32, south bool) bool {
		for n != 0 {
			some := min(max(n, -n), biomeRow)
			first, turn := int32(0), int32(1)
			if n < 0 {
				first, turn = some-1, -1
			}
			v := noise.Volume{X: from.X&^3 + i*biomeStep, Y: from.Y&^3 - below*biomeLayer, Z: from.Z&^3 + k*biomeStep, SX: 1, SY: tall, SZ: 1, DX: biomeStep, DY: biomeLayer, DZ: biomeStep}
			if south {
				v.SZ = some
				v.Z -= first * biomeStep
			} else {
				v.SX = some
				v.X -= first * biomeStep
			}
			climate.Places(m.g.ground.Source, &m.seeks, v, m.around)
			m.seeks.Reset()
			for c := range some {
				column := first + turn*c
				for _, y := range order {
					if biome = m.around[column*tall+y]; wanted[biome] {
						at = geom.BlockPos{X: from.X + i*biomeStep, Y: from.Y + (y-below)*biomeLayer, Z: from.Z + k*biomeStep}
						if south {
							at.Z += turn * c * biomeStep
						} else {
							at.X += turn * c * biomeStep
						}
						return true
					}
				}
			}
			if n -= turn * some; south {
				k += turn * some
			} else {
				i += turn * some
			}
		}
		return false
	}
	if look(0, 0, 1, false) {
		return at, biome, true
	}
	for r := int32(1); r <= reach/biomeStep && (stop == nil || !stop()); r++ {
		if look(r, 1-r, 2*r, true) || look(r-1, r, -2*r, false) || look(-r, r-1, -2*r, true) || look(1-r, -r, 2*r, false) {
			return at, biome, true
		}
	}
	return geom.BlockPos{}, 0, false
}

// BlockBiome returns the biome of blocks. It remembers the cells that they have it from, for somebody who asks for many.
func (m *Maker) BlockBiome() func(x, y, z int32) uint16 {
	scrambled, known := climate.Scramble(m.g.o.Seed), map[[3]int32]uint16{}
	return func(x, y, z int32) uint16 {
		cx, cy, cz := climate.Zoom(scrambled, x, y, z)
		b, ok := known[[3]int32{cx, cy, cz}]
		if !ok {
			b = m.land.Biome(cx, cy, cz)
			known[[3]int32{cx, cy, cz}] = b
		}
		return b
	}
}

// HasBiome reports whether the dimension has one of some biomes, which are given by number.
func (m *Maker) HasBiome(wanted []bool) bool {
	for _, b := range m.g.used {
		if int(b) < len(wanted) && wanted[b] {
			return true
		}
	}
	return false
}

// SeaLevel is the height above the highest block of the sea.
func (g *Generator) SeaLevel() int32 { return g.ground.SeaLevel }

// Origin returns the chunk around which the spawn of a new world has to be.
func (g *Generator) Origin() (x, z int32, err error) {
	if g.cubes {
		return 0, 0, fmt.Errorf("%w: nobody has compared the spawn of older versions", feature.ErrUnsupported)
	}
	if x, z, err = g.ground.Origin(); err != nil {
		err = errors.Join(feature.ErrUnsupported, err)
	}
	return x, z, err
}
