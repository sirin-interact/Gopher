package noise

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// edgeVectors are the twelve gradients of a 2D simplex noise, all of the same length.
var edgeVectors = [12][2]float64{
	{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	{1, 0}, {-1, 0}, {1, 0}, {-1, 0},
	{0, 1}, {0, -1}, {0, 1}, {0, -1},
}

// Simplex is a 2D simplex noise, drawn as a Perlin noise of the same seed is.
// The noise is read only, so it is safe for many goroutines.
type Simplex struct {
	p [256]uint8
}

// NewSimplex draws the permutation. The three offsets of a Perlin noise are
// drawn as well, since they take numbers of the stream, but the noise has none.
func NewSimplex(r random.Source) *Simplex {
	for range 3 { // the three offsets of a Perlin noise, which this noise does not keep
		_ = r.Double() * 256
	}

	n := &Simplex{}
	for i := range 256 {
		n.p[i] = uint8(i)
	}
	for i := range 256 {
		j := i + int(r.IntN(int32(256-i)))
		n.p[i], n.p[j] = n.p[j], n.p[i]
	}
	return n
}

// Get returns the noise at a place, as a float64.
func (n *Simplex) Get(x, y float64) float64 {
	f := 0.5 * (math.Sqrt(3) - 1)
	g := (3 - math.Sqrt(3)) / 6
	k := float64((x + y) * f)
	i, j := math.Floor(x+k), math.Floor(y+k)
	t := float64((i + j) * g)
	x0, y0 := x-(i-t), y-(j-t)
	i1, j1 := 0, 0
	if x0 > y0 {
		i1 = 1
	} else {
		j1 = 1
	}
	x1, y1 := x0-float64(i1)+g, y0-float64(j1)+g
	x2, y2 := x0-1+float64(2*g), y0-1+float64(2*g)
	ii, jj := int(i)&255, int(j)&255

	return 70 * (n.corner(n.at(ii+int(n.at(jj))), x0, y0) +
		n.corner(n.at(ii+i1+int(n.at(jj+j1))), x1, y1) +
		n.corner(n.at(ii+1+int(n.at(jj+1))), x2, y2))
}

// at is P(n), the permutation at a place that may be below zero or above the array.
func (n *Simplex) at(k int) uint8 { return n.p[k&255] }

// corner is the contribution of one corner of the cell.
func (n *Simplex) corner(h uint8, x, y float64) float64 {
	d := 0.5 - float64(x*x) - float64(y*y)
	if d < 0 {
		return 0
	}
	d = d * d
	d = d * d
	g := edgeVectors[int(h)%12]
	return float64(d * (float64(g[0]*x) + float64(g[1]*y)))
}
