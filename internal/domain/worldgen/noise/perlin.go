// Package noise has the noises of world generation, exact to the last bit of every float32.
//
// Products are converted to float32 before they are added to something, so that no compiler fuses the two operations.
package noise

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Perlin is gradient noise on a lattice of 256 cells. Coordinates are float64 until the place inside the cell is known.
type Perlin struct {
	xo, yo, zo float64
	p          [512]uint8 // twice the same, so that a sum of two needs no mask
}

// NewPerlin draws the offsets and the permutation.
func NewPerlin(r random.Source) *Perlin {
	n := &Perlin{xo: r.Double() * 256, yo: r.Double() * 256, zo: r.Double() * 256}
	for i := range 256 {
		n.p[i] = uint8(i)
	}
	for i := range 256 {
		j := i + int(r.IntN(int32(256-i)))
		n.p[i], n.p[j] = n.p[j], n.p[i]
	}
	copy(n.p[256:], n.p[:256])
	return n
}

// Get returns the noise at a place.
func (n *Perlin) Get(x, y, z float64) float32 {
	ix, fx := split(wrap(x) + n.xo)
	iy, fy := split(wrap(y) + n.yo)
	iz, fz := split(wrap(z) + n.zo)
	return n.sample(ix, iy, iz, fx, fy, fz, fade(fy))
}

// Smeared is Perlin noise whose gradients see the height only in steps.
type Smeared struct {
	Perlin
	smear float64
}

// NewSmeared draws the noise. The steps are smear high.
func NewSmeared(r random.Source, smear float64) *Smeared {
	return &Smeared{Perlin: *NewPerlin(r), smear: smear}
}

// Get returns the noise at a place.
func (n *Smeared) Get(x, y, z float64) float32 {
	ix, fx := split(wrap(x) + n.xo)
	iz, fz := split(wrap(z) + n.zo)
	iy, fy, low := n.height(y)
	return n.sample(ix, iy, iz, fx, low, fz, fade(fy))
}

// height returns the cell of y, the place in it, and the place that the gradients see.
func (n *Smeared) height(y float64) (cell int, fy, low float32) {
	at := wrap(y) + n.yo
	floor := math.Floor(at)
	in := at - floor
	most := in
	if y >= 0 && y < in {
		most = y
	}
	return int(floor) & 255, float32(in), float32(in - float64(math.Floor(most/n.smear+float64(float32(1e-7)))*n.smear))
}

// wrap keeps far coordinates small enough to have a fraction.
func wrap(v float64) float64 { return v - float64(math.Floor(v/(1<<25)+0.5)*(1<<25)) }

// split returns the cell of a coordinate and the place in it.
func split(v float64) (cell int, in float32) {
	floor := math.Floor(v)
	return int(floor) & 255, float32(v - floor)
}

func fade(t float32) float32 {
	return float32(t*t*t) * float32(float32(t*float32(float32(t*6)-15))+10)
}

func lerp(t, a, b float32) float32 { return a + float32(t*(b-a)) }

// dot multiplies the gradient that a hash stands for with a distance.
func dot(hash uint8, x, y, z float32) float32 {
	switch hash & 15 {
	case 0, 12:
		return x + y
	case 1, 14:
		return -x + y
	case 2:
		return x - y
	case 3:
		return -x - y
	case 4:
		return x + z
	case 5:
		return -x + z
	case 6:
		return x - z
	case 7:
		return -x - z
	case 8:
		return y + z
	case 9, 13:
		return -y + z
	case 10:
		return y - z
	default:
		return -y - z
	}
}

// sample mixes the gradients at the corners of a cell. The height counts twice: y for the gradients and v, already faded, for the mix.
func (n *Perlin) sample(ix, iy, iz int, x, y, z, v float32) float32 {
	p := &n.p
	a, b := int(p[ix])+iy, int(p[ix+1])+iy
	aa, ab, ba, bb := int(p[a])+iz, int(p[a+1])+iz, int(p[b])+iz, int(p[b+1])+iz
	u, w := fade(x), fade(z)
	return lerp(w,
		lerp(v,
			lerp(u, dot(p[aa], x, y, z), dot(p[ba], x-1, y, z)),
			lerp(u, dot(p[ab], x, y-1, z), dot(p[bb], x-1, y-1, z))),
		lerp(v,
			lerp(u, dot(p[aa+1], x, y, z-1), dot(p[ba+1], x-1, y, z-1)),
			lerp(u, dot(p[ab+1], x, y-1, z-1), dot(p[bb+1], x-1, y-1, z-1))))
}
