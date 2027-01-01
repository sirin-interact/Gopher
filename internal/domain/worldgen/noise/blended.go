package noise

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// BlendedParams stretches a Blended.
type BlendedParams struct{ XZScale, YScale, XZFactor, YFactor, Smear float64 }

// Blended is the oldest noise of the terrain: a noise that chooses between two others.
type Blended struct {
	xz, y, xzFactor, yFactor float64
	lower, upper             [16]*Smeared
	main                     [8]*Smeared
}

// NewBlended draws all its octaves one after the other, the highest frequency first.
func NewBlended(r random.Source, p BlendedParams) *Blended {
	const scale = 684.412
	n := &Blended{xz: scale * p.XZScale, y: scale * p.YScale, xzFactor: p.XZFactor, yFactor: p.YFactor}
	smear := n.y * p.Smear
	for i := range n.lower {
		n.lower[i] = NewSmeared(r, math.Ldexp(smear, -i))
	}
	for i := range n.upper {
		n.upper[i] = NewSmeared(r, math.Ldexp(smear, -i))
	}
	for i := range n.main {
		n.main[i] = NewSmeared(r, math.Ldexp(smear/p.YFactor, -i))
	}
	return n
}

// Get returns the noise at a place.
func (n *Blended) Get(x, y, z float64) float32 {
	x, y, z = x*n.xz, y*n.y, z*n.xz
	switch choice := octaves(n.main[:], x/n.xzFactor, y/n.yFactor, z/n.xzFactor, 0.05) + 0.5; {
	case choice <= 0:
		return octaves(n.lower[:], x, y, z, 1.0/(1<<16))
	case choice >= 1:
		return octaves(n.upper[:], x, y, z, 1.0/(1<<16))
	default:
		return lerp(choice, octaves(n.lower[:], x, y, z, 1.0/(1<<16)), octaves(n.upper[:], x, y, z, 1.0/(1<<16)))
	}
}

// Most returns a number that no value of the noise is farther from zero than.
func (n *Blended) Most() float32 {
	if !(n.lower[0].smear >= 0) { // the steps would go the other way
		return math.MaxFloat32
	}
	return smearedMost // the amplitudes add up to less than 1
}

// strongest is how many of the 16 octaves of each of the two noises FillAbove computes. They have seven parts in eight of the noise.
const strongest = 3

// FillAbove writes for every place of a volume a number that the noise is not above. It computes a sixth of what Fill does: the strongest octaves of the two noises, whichever of them is
// chosen in the end, and for the others only how large they can get.
func (n *Blended) FillAbove(r *Room, out []float32, v *Volume) {
	rest := n.Most()
	if rest == math.MaxFloat32 {
		for i := range out {
			out[i] = rest
		}
		return
	}
	const first = len(n.lower) - strongest
	rest = rest/(1<<strongest) + 1.0/1024 // and what rounding can do to the sums
	f := math.Ldexp(1, -first)
	sy := int(v.SY)
	steps, values := r.take(2*sy*strongest, sy)
	amplitude := float32(math.Ldexp(1, first-len(n.lower)))
	two := [2]strands{{n.lower[first:], amplitude}, {n.upper[first:], amplitude}}
	for i := range two {
		two[i].steps(steps[i*sy*strongest:][:sy*strongest], v, n.y*f, 1)
	}
	for i := range v.SX {
		x := float64(v.X+i*v.DX) * n.xz * f
		for k := range v.SZ {
			z := float64(v.Z+k*v.DZ) * n.xz * f
			column := out[:sy]
			out = out[sy:]
			two[0].column(column, steps[:sy*strongest], 0, sy, x, z)
			two[1].column(values, steps[sy*strongest:], 0, sy, x, z)
			for j, a := range values {
				column[j] = max(column[j], a) + rest
			}
		}
	}
}

// octaves adds up noises, each half as fine and twice as strong as the one before.
func octaves(of []*Smeared, x, y, z float64, amplitude float32) (sum float32) {
	for i, n := range of {
		f := math.Ldexp(1, -i)
		sum += float32(amplitude * n.Get(x*f, y*f, z*f))
		amplitude *= 2
	}
	return sum
}
