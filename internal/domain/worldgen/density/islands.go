package density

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

// islandNoise is a 2D simplex noise, drawn as a Perlin noise of the same seed is.
type islandNoise struct {
	p [256]uint8
}

// newIslandNoise draws the permutation. The three offsets of a Perlin noise are
// drawn as well, since they take numbers of the stream, but the noise has none.
func newIslandNoise(seed int64) *islandNoise {
	r := random.NewLegacy(seed)
	r.Consume(17292)
	for range 3 { // the three offsets of a Perlin noise, which this noise does not keep
		_ = r.Double() * 256
	}

	n := &islandNoise{}
	for i := range 256 {
		n.p[i] = uint8(i)
	}
	for i := range 256 {
		j := i + int(r.IntN(int32(256-i)))
		n.p[i], n.p[j] = n.p[j], n.p[i]
	}
	return n
}

// get returns the noise at a place, as a float64.
func (n *islandNoise) get(x, y float64) float64 {
	f := 0.5 * (math.Sqrt(3) - 1)
	g := (3 - math.Sqrt(3)) / 6
	k := (x + y) * f
	i, j := math.Floor(x+k), math.Floor(y+k)
	t := (i + j) * g
	x0, y0 := x-(i-t), y-(j-t)
	i1, j1 := 0, 0
	if x0 > y0 {
		i1 = 1
	} else {
		j1 = 1
	}
	x1, y1 := x0-float64(i1)+g, y0-float64(j1)+g
	x2, y2 := x0-1+2*g, y0-1+2*g
	ii, jj := int(i)&255, int(j)&255

	return 70 * (n.corner(n.at(ii+int(n.at(jj))), x0, y0) +
		n.corner(n.at(ii+i1+int(n.at(jj+j1))), x1, y1) +
		n.corner(n.at(ii+1+int(n.at(jj+1))), x2, y2))
}

// at is P(n), the permutation at a place that may be below zero or above the array.
func (n *islandNoise) at(k int) uint8 { return n.p[k&255] }

// corner is the contribution of one corner of the cell.
func (n *islandNoise) corner(h uint8, x, y float64) float64 {
	d := 0.5 - x*x - y*y
	if d < 0 {
		return 0
	}
	d = d * d
	d = d * d
	g := edgeVectors[int(h)%12]
	return d * (g[0]*x + g[1]*y)
}

// islands is the outer islands of the end, which reach far into the sky.
type islands struct{ n *islandNoise }

func (is *islands) at(x, y, z int32) float32 {
	n := is.n
	x8, z8 := int64(x)/8, int64(z)/8 // toward zero
	cx, cz := x8/2, z8/2
	rx, rz := x8%2, z8%2 // toward zero

	best := float32(-100)
	for i := int64(-12); i <= 12; i++ {
		for j := int64(-12); j <= 12; j++ {
			a, b := cx+i, cz+j
			if a*a+b*b > 4096 && n.get(float64(a), float64(b)) < float64(float32(-0.9)) {
				size := float32(math.Mod(float64(float32(float32(absCell(a))*3439)+float32(float32(absCell(b))*147)), 13)) + 9
				dx, dz := float32(rx-i*2), float32(rz-j*2)
				best = max(best, clamp(float32(100-float32(math.Sqrt(float64(float32(dx*dx)+float32(dz*dz))))*size), -100, 80))
			}
		}
	}
	return (best - 8) * 0.0078125
}

// absCell is the absolute value of the distance of a cell from the middle.
func absCell(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// islandsNode reads {"type": "end_outer_islands"}.
func (b *Builder) islandsNode(f fields, s *parseState) (node, error) {
	return &islands{n: newIslandNoise(b.seed)}, known(f)
}
