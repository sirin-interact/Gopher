package noise

import "math"

// The versions before 26.3 compute noise with doubles. Their values are those of Get but for the last digits, which matters only where a value lies next to a limit. So
// everything is made with Get, and only what comes too close to a limit is computed again here. Speed does not matter for that.

// Precise returns the noise at a place as a float64.
func (n *Normal) Precise(x, y, z float64) float64 {
	sum := 0.0
	for i := range n.layers {
		l := &n.layers[i]
		sum += n.weights[i] * l.noise.precise(x*l.frequency, y*l.frequency, z*l.frequency, 0)
	}
	return sum
}

// Precise returns the noise at a place as a float64.
func (n *Blended) Precise(x, y, z float64) float64 {
	x, y, z = x*n.xz, y*n.y, z*n.xz
	sum := func(of []*Smeared, x, y, z, weight float64) (sum float64) {
		for i, n := range of {
			f := math.Ldexp(1, -i)
			sum += n.precise(x*f, y*f, z*f, n.smear) * weight / f
		}
		return sum
	}
	choice := sum(n.main[:], x/n.xzFactor, y/n.yFactor, z/n.xzFactor, 0.05) + 0.5
	switch {
	case choice <= 0:
		return sum(n.lower[:], x, y, z, 1.0/(1<<16))
	case choice >= 1:
		return sum(n.upper[:], x, y, z, 1.0/(1<<16))
	}
	low := sum(n.lower[:], x, y, z, 1.0/(1<<16))
	return low + choice*(sum(n.upper[:], x, y, z, 1.0/(1<<16))-low)
}

// precise is the noise at a place, whose gradients see the height only in steps when smear is not 0.
func (n *Perlin) precise(x, y, z, smear float64) float64 {
	part := func(v float64) (cell int, in float64) {
		floor := math.Floor(v)
		return int(floor) & 255, v - floor
	}
	ix, fx := part(wrap(x) + n.xo)
	iy, fy := part(wrap(y) + n.yo)
	iz, fz := part(wrap(z) + n.zo)
	low := fy
	if smear != 0 {
		most := fy
		if y >= 0 && y < fy {
			most = y
		}
		low -= math.Floor(most/smear+float64(float32(1e-7))) * smear
	}
	fade := func(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }
	lerp := func(t, a, b float64) float64 { return a + t*(b-a) }
	p := &n.p
	at := func(dx, dy, dz int) float64 {
		g := &gradients[p[(int(p[(int(p[(ix+dx)&255])+iy+dy)&255])+iz+dz)&255]&15]
		return float64(g[0])*(fx-float64(dx)) + float64(g[1])*(low-float64(dy)) + float64(g[2])*(fz-float64(dz))
	}
	u, v, w := fade(fx), fade(fy), fade(fz)
	return lerp(w, lerp(v, lerp(u, at(0, 0, 0), at(1, 0, 0)), lerp(u, at(0, 1, 0), at(1, 1, 0))), lerp(v, lerp(u, at(0, 0, 1), at(1, 0, 1)), lerp(u, at(0, 1, 1), at(1, 1, 1))))
}
