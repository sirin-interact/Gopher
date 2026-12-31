package random

import "math"

// gaussian keeps one value of a polar pair between two calls.
type gaussian struct {
	value float64
	ok    bool
}

// nextGaussian is the polar method of Marsaglia. Only the pair that satisfies
// s < 1 and s != 0 is accepted, so the rejection loop is unbounded.
func nextGaussian[T Source](r T, g *gaussian) float64 {
	if g.ok {
		v := g.value
		*g = gaussian{}
		return v
	}

	var u, v, s float64
	for {
		u = float64(2*r.Double()) - 1
		v = float64(2*r.Double()) - 1
		s = float64(u*u) + float64(v*v)
		if s < 1 && s != 0 {
			break
		}
	}

	m := math.Sqrt(-2 * math.Log(s) / s)
	g.value = float64(v * m)
	g.ok = true
	return float64(u * m)
}
