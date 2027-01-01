package flora

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	podzolNear   = 3  // blocks beside the trunk that always change, one more to the south and east
	podzolHigh   = 1  // above the foot of the trunk, where the search for soil begins
	podzolLow    = -4 // where it ends
	patchSize    = 5
	patchThrows  = 5     // for each log at the foot
	patchShare   = 0.438 // of the throws that make a patch
	patchField   = 8     // side of the square around a log that has the middles of patches on its edge
	patchesReach = podzolNear + patchSize/2
)

// patch is a square of soil without its four corners.
type patch struct{ x, z, size int32 }

func (p patch) holds(x, z int32) bool {
	x, z = x-p.x, z-p.z
	last := p.size - 1
	corner := (x == 0 || x == last) && (z == 0 || z == last)
	return min(x, z) >= 0 && max(x, z) <= last && !corner
}

// cover changes the soil near the trunk and in patches around each of its logs.
func (g *growth) cover(ground registry.State) {
	wide := g.width()
	patches := []patch{{-podzolNear, -podzolNear, wide + 2*podzolNear + 1}}
	for i := range wide * wide * patchThrows {
		if g.chance(patchShare) {
			x, z := edge(g.rand.Int32N(4*(patchField-1)), patchField)
			patches = append(patches, patch{i%wide + x - patchesReach, i/wide%wide + z - patchesReach, patchSize})
		}
	}
	for x := int32(-patchesReach); x <= wide+patchesReach; x++ {
		for z := int32(-patchesReach); z <= wide+patchesReach; z++ {
			if slices.ContainsFunc(patches, func(p patch) bool { return p.holds(x, z) }) {
				g.coverAt(x, z, ground)
			}
		}
	}
}

// edge returns place n on the edge of a square, counted around it.
func edge(n, side int32) (x, z int32) {
	x = n % (side - 1)
	for range n / (side - 1) {
		x, z = side-1-z, x
	}
	return x, z
}

// coverAt changes the highest soil of a column. Below the soil of the trunk only air lets the search go on.
func (g *growth) coverAt(x, z int32, ground registry.State) {
	for y := int32(podzolHigh); y >= podzolLow; y-- {
		p := block.Add(g.at, x, y, z)
		if s, ok := g.state(p); ok && g.table.In(s, g.litter) {
			above, _ := g.state(block.Next(p, geom.Up))
			g.replace(p, g.table.Put(ground, block.Snowy, g.table.In(above, g.snow)))
			return
		}
		if y < -1 && !g.isAir(p) {
			return
		}
	}
}
