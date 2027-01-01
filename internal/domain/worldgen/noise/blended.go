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

// octaves adds up noises, each half as fine and twice as strong as the one before.
func octaves(of []*Smeared, x, y, z float64, amplitude float32) (sum float32) {
	for i, n := range of {
		f := math.Ldexp(1, -i)
		sum += float32(amplitude * n.Get(x*f, y*f, z*f))
		amplitude *= 2
	}
	return sum
}
