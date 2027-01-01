package flora

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// fancy grows a large oak: a cluster on the trunk and below it up to one branch on each layer.
func (g *growth) fancy(height int32) []end {
	size, top := height+2, height-3
	last := size * 618 / 1000 // branches leave the trunk no higher
	for y := range max(last, top) + 1 {
		g.wood(block.Add(g.at, 0, y, 0))
	}
	ends := []end{{at: block.Add(g.at, 0, top, 0)}}
	for y := (height*3 + 5) / 10; y < top; y++ {
		far := oval(y, height) * (0.082 + g.rand.Float64()/4)
		side := 2 * math.Pi * g.rand.Float64()
		x, z := nearest(far*math.Cos(side)), nearest(far*math.Sin(side))
		if from := min(g.start(x, y, z), last); from*5 >= size && g.limb(from, x, y, z) {
			ends = append(ends, end{at: block.Add(g.at, x, y, z)})
		}
	}
	return ends
}

// oval is about three times as far as branches of a large oak reach on a layer.
func oval(y, height int32) float64 {
	size, off := float64(height+2), float64(2*y-height)
	return math.Sqrt(size*size - off*off)
}

// start is where a branch leaves the trunk, rounded towards height 0 of the world.
func (g *growth) start(x, y, z int32) int32 {
	return int32(float64(g.at.Y+y)-0.38*math.Hypot(float64(x), float64(z))) - g.at.Y
}

// limb puts logs in a straight line from the trunk to the middle of a cluster, or none if blocks are in the way or up to 5 above its end.
func (g *growth) limb(from, x, y, z int32) bool {
	for up := range int32(6) {
		if !g.yields(block.Add(g.at, x, y+up, z)) {
			return false
		}
	}
	steps := max(x, -x, z, -z, y-from)
	line := make([]geom.BlockPos, steps)
	for i := range line {
		part := func(way int32) int32 { return nearest(float64(way*int32(i+1)) / float64(steps)) }
		if line[i] = block.Add(g.at, part(x), from+part(y-from), part(z)); !g.yields(line[i]) {
			return false
		}
	}
	for _, p := range line {
		axis := block.AxisX
		if dx, dz := p.X-g.at.X, p.Z-g.at.Z; max(dz, -dz) > max(dx, -dx) {
			axis = block.AxisZ
		}
		g.lying(p, axis)
	}
	return true
}

// nearest rounds to a whole number, halves go up.
func nearest(v float64) int32 { return int32(math.Floor(v + 0.5)) }
