package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the border, the conditions and the order of the blobs' numbers; the constants of the blobs were fitted.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["lake"] = (*Book).lake }

// lake is a hollow of some blobs that run into each other, half full of a fluid, with a border. The blobs of 324 lakes in solid stone gave its
// constants.
type lake struct {
	fluid, border provider
	may           predicate // whether there is one at all
	hollow, wall  predicate // what its inside and its border take the place of
}

// A lake lies in a box of so many blocks, whose lower half holds the fluid.
const (
	lakeWide = 16
	lakeTall = 8
	lakeHalf = 4
)

func (b *Book) lake(o *object) (Feature, error) {
	return &lake{fluid: b.providerOf(o, "fluid"), border: b.providerOf(o, "barrier"), may: b.predicateOf(o, "can_place_feature", nil),
		hollow: b.predicateOf(o, "can_replace_with_air_or_fluid", nil), wall: b.predicateOf(o, "can_replace_with_barrier", nil)}, o.end()
}

// shape holds a column of bits for every x and z.
type lakeShape [lakeWide][lakeWide]uint8

func (s *lakeShape) in(x, y, z int32) bool {
	return x >= 0 && x < lakeWide && z >= 0 && z < lakeWide && y >= 0 && y < lakeTall && s[x][z]>>y&1 != 0
}

// beside reports whether a place outside has a hollow on one of its six sides.
func (s *lakeShape) beside(x, y, z int32) bool {
	return !s.in(x, y, z) && (s.in(x+1, y, z) || s.in(x-1, y, z) || s.in(x, y, z+1) || s.in(x, y, z-1) || s.in(x, y+1, z) || s.in(x, y-1, z))
}

func (s *lakeShape) blob(r random.Source) {
	wide, tall, deep := r.Double()*6+3, r.Double()*4+2, r.Double()*6+3
	x := r.Double()*(lakeWide-wide-2) + 1 + wide/2
	y := r.Double()*(lakeTall-tall-4) + 2 + tall/2
	z := r.Double()*(lakeWide-deep-2) + 1 + deep/2
	for i := 1; i < lakeWide-1; i++ {
		dx := (float64(i) - x) / (wide / 2)
		for k := 1; k < lakeWide-1; k++ {
			dz := (float64(k) - z) / (deep / 2)
			if float64(dx*dx)+float64(dz*dz) >= 1 {
				continue
			}
			for h := 1; h < lakeTall-1; h++ {
				dy := (float64(h) - y) / (tall / 2)
				if float64(float64(dx*dx)+float64(dy*dy))+float64(dz*dz) < 1 {
					s[i][k] |= 1 << h
				}
			}
		}
	}
}

func (l *lake) Place(a *Area, r random.Source, x, y, z int32) bool {
	if y <= a.Bottom+lakeHalf || !l.may.test(a, x, y, z) {
		return false
	}
	var s lakeShape
	for range 4 + r.IntN(4) {
		s.blob(r)
	}
	x, y, z = x-lakeWide/2, y-lakeHalf, z-lakeWide/2
	fluid, _ := l.fluid.at(a, r, x, y, z)
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for dy := range int32(lakeTall) {
				if !s.beside(dx, dy, dz) {
					continue
				}
				b := a.Get(x+dx, y+dy, z+dz)
				if dy >= lakeHalf && a.Is(b, registry.Liquid) || dy < lakeHalf && !a.Is(b, registry.Solid) && b != fluid {
					return false
				}
			}
		}
	}
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for dy := range int32(lakeTall) {
				if !s.in(dx, dy, dz) || !l.hollow.test(a, x+dx, y+dy, z+dz) {
					continue
				}
				if dy >= lakeHalf {
					a.Set(x+dx, y+dy, z+dz, a.CaveAir)
					a.Later(x+dx, y+dy, z+dz, false, a.Block(a.CaveAir), 0) // as all 447 933 blocks of air in lakes of the game
				} else {
					a.Set(x+dx, y+dy, z+dz, fluid)
				}
			}
		}
	}
	border, _ := l.border.at(a, r, x, y, z)
	if a.IsAir(border) {
		return true
	}
	for dx := range int32(lakeWide) {
		for dz := range int32(lakeWide) {
			for dy := range int32(lakeTall) {
				if s.beside(dx, dy, dz) && (dy < lakeHalf || r.IntN(2) != 0) && a.Is(a.Get(x+dx, y+dy, z+dz), registry.Solid) && l.wall.test(a, x+dx, y+dy, z+dz) {
					a.Set(x+dx, y+dy, z+dz, border)
				}
			}
		}
	}
	return true
}
