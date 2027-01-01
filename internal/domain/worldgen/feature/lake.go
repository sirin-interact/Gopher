package feature

// PROVENANCE: src/measure/wat_lake*.py with 17,689 lakes of the labs wat_lake_a to wat_lake_i; not measured: what it returns.

import (
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["lake"] = (*Book).lake }

// lake is a hollow of some blobs that run into each other, half full of a fluid, with a border.
type lake struct {
	fluid, border provider
	may           predicate // what has to hold for every block of the border
	hollow, wall  predicate // what its inside and its border take the place of
}

func (b *Book) lake(o *object) (Feature, error) {
	return &lake{fluid: b.providerOf(o, "fluid"), border: b.providerOf(o, "barrier"), may: b.predicateOf(o, "can_place_feature", nil),
		hollow: b.predicateOf(o, "can_replace_with_air_or_fluid", nil), wall: b.predicateOf(o, "can_replace_with_barrier", nil)}, o.end()
}

// A lake lies in a box of so many blocks, whose lower half holds the fluid. The hollow never reaches the outermost ones.
const (
	lakeWide = 16
	lakeTall = 8
	lakeHalf = 4
)

// lakeShape has a bit for the height of each block of the hollow, by x and z, with a rim of nothing around the box.
type lakeShape [lakeWide + 2][lakeWide + 2]uint8

// blob adds one ellipsoid.
func (s *lakeShape) blob(r random.Source) {
	wide, tall, deep := float64(r.Double()*6)+3, float64(r.Double()*4)+2, float64(r.Double()*6)+3
	x := float64(r.Double()*(lakeWide-2-wide)) + 1 + wide/2
	y := float64(r.Double()*(lakeTall-4-tall)) + 2 + tall/2
	z := float64(r.Double()*(lakeWide-2-deep)) + 1 + deep/2
	var high [lakeTall]float64
	for h := range high {
		d := (float64(h) - y) / (tall / 2)
		high[h] = float64(d * d)
	}
	for i := 1; i < lakeWide-1; i++ {
		dx := (float64(i) - x) / (wide / 2)
		across := float64(dx * dx)
		if across >= 1 {
			continue
		}
		for k := 1; k < lakeWide-1; k++ {
			dz := (float64(k) - z) / (deep / 2)
			along := float64(dz * dz)
			if across+along >= 1 {
				continue
			}
			column := &s[i+1][k+1]
			for h := 1; h < lakeTall-1; h++ {
				if across+high[h]+along < 1 {
					*column |= 1 << h
				}
			}
		}
	}
}

// beside returns the heights at which a column has a block of the border: one that is not hollow and has a hollow at one of its six sides.
func (s *lakeShape) beside(x, z int32) uint8 {
	own := s[x+1][z+1]
	return (own<<1 | own>>1 | s[x][z+1] | s[x+2][z+1] | s[x+1][z] | s[x+1][z+2]) &^ own
}

func (l *lake) Place(a *Area, r random.Source, x, y, z int32) bool {
	if y <= a.Bottom+lakeHalf {
		return false
	}
	var s lakeShape
	for range 4 + r.IntN(4) {
		s.blob(r)
	}
	x, y, z = x-lakeWide/2, y-lakeHalf, z-lakeWide/2 // the lowest corner of the box
	fluid, _ := l.fluid.at(a, r, x, y, z)
	if !l.fits(a, &s, x, y, z, fluid) {
		return false
	}
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for left := s[dx+1][dz+1]; left != 0; left &= left - 1 {
				dy := int32(bits.TrailingZeros8(left))
				if !l.hollow.test(a, x+dx, y+dy, z+dz) {
					continue
				}
				if dy < lakeHalf {
					a.Set(x+dx, y+dy, z+dz, fluid)
					continue
				}
				a.Set(x+dx, y+dy, z+dz, a.CaveAir)
				a.Later(x+dx, y+dy, z+dz, false, a.Block(a.CaveAir), 0)
			}
		}
	}
	border, _ := l.border.at(a, r, x, y, z)
	if a.IsAir(border) {
		return true
	}
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for left := s.beside(dx, dz); left != 0; left &= left - 1 {
				dy := int32(bits.TrailingZeros8(left))
				if dy >= lakeHalf && r.IntN(2) == 0 { // every block of the upper half throws its coin
					continue
				}
				if a.Is(a.Get(x+dx, y+dy, z+dz), registry.Solid) && l.wall.test(a, x+dx, y+dy, z+dz) {
					a.Set(x+dx, y+dy, z+dz, border)
				}
			}
		}
	}
	return true
}

// fits reports whether the land around the hollow keeps the lake in: no liquid may touch its air, and its fluid may touch only what is solid or the same fluid.
func (l *lake) fits(a *Area, s *lakeShape, x, y, z int32, fluid State) bool {
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for left := s.beside(dx, dz); left != 0; left &= left - 1 {
				dy := int32(bits.TrailingZeros8(left))
				b := a.Get(x+dx, y+dy, z+dz)
				if dy >= lakeHalf && a.Is(b, registry.Liquid) || dy < lakeHalf && b != fluid && !a.Is(b, registry.Solid) || !l.may.test(a, x+dx, y+dy, z+dz) {
					return false
				}
			}
		}
	}
	return true
}
