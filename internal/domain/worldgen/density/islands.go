package density

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// newIslandNoise draws the permutation. The three offsets of a Perlin noise are
// drawn as well, since they take numbers of the stream, but the noise has none.
func newIslandNoise(seed int64) *noise.Simplex {
	r := random.NewLegacy(seed)
	r.Consume(17292)
	return noise.NewSimplex(r)
}

// islands is the outer islands of the end, which reach far into the sky. The value of a place depends on the cell that the place lies in,
// on how far it is on the way to the next cell, and on the cells around it, but not on the height, so the same value comes back for a whole
// region and is kept.
type islands struct {
	n    *noise.Simplex
	kept [islandShards]islandKind // by hash of the cell, each with a lock of its own
}

// islandValue is what one kind of column holds: the cell that it lies in and how far it is inside it.
type islandValue struct {
	cx, cz int64
	rx, rz int64
	value  float32
	known  bool
}

// islandKind is a part of what is kept. Many makers may look at it at once; one that makes a value takes the lock.
type islandKind struct {
	lock sync.RWMutex
	by   [islandWide]islandValue
}

const (
	islandShards = 16
	islandWide   = 8 // power of two
)

// islandHash spreads the numbers of a cell over the parts that are kept.
func islandHash(a, b int64) int {
	h := uint64(a)*0x9E3779B97F4A7C15 + uint64(b)*0xC2B2AE3D27D4EB4F
	return int((h ^ (h >> 32)) * 0xFF51AFD7ED558CCD >> 52)
}

func (is *islands) at(x, y, z int32) float32 {
	x8, z8 := int64(x)/8, int64(z)/8 // toward zero
	cx, cz, rx, rz := x8/2, z8/2, x8%2, z8%2
	h := islandHash(cx*31+rx, cz*31+rz) % (islandShards * islandWide)
	kind, i := &is.kept[h/islandWide], h%islandWide
	if kind.lock.TryRLock() {
		if k := &kind.by[i]; k.known && k.cx == cx && k.cz == cz && k.rx == rx && k.rz == rz {
			v := k.value
			kind.lock.RUnlock()
			return v
		}
		kind.lock.RUnlock()
	}
	return is.made(cx, cz, rx, rz, kind, i)
}

// made makes the value of one kind of column and keeps it.
func (is *islands) made(cx, cz, rx, rz int64, kind *islandKind, i int) float32 {
	n := is.n
	kind.lock.Lock()
	if k := &kind.by[i]; k.known && k.cx == cx && k.cz == cz && k.rx == rx && k.rz == rz {
		v := k.value
		kind.lock.Unlock()
		return v
	}
	best := float32(-100)
	for a := cx - 12; a <= cx+12; a++ {
		for b := cz - 12; b <= cz+12; b++ {
			if a*a+b*b > 4096 && n.Get(float64(a), float64(b)) < float64(float32(-0.9)) {
				size := float32(math.Mod(float64(float32(float32(absCell(a))*3439)+float32(float32(absCell(b))*147)), 13)) + 9
				dx, dz := float32(rx-(a-cx)*2), float32(rz-(b-cz)*2)
				best = max(best, clamp(float32(100-float32(math.Sqrt(float64(float32(dx*dx)+float32(dz*dz))))*size), -100, 80))
			}
		}
	}
	value := (best - 8) * 0.0078125
	kind.by[i] = islandValue{cx, cz, rx, rz, value, true}
	kind.lock.Unlock()
	return value
}

// fillIslands writes the values of an islands node, one place after the other in the order of its values.
func (c *Context) fillIslands(n *islands, v *noise.Volume, out []float32) {
	i := 0
	for x := range v.SX {
		for z := range v.SZ {
			for range v.SY {
				out[i] = n.at(v.X+x*v.DX, 0, v.Z+z*v.DZ)
				i++
			}
		}
	}
}

// plain is the value of a place as it is found by asking the noise for every cell around it, without keeping anything. The test holds
// that the kept values are the same, down to the last bit.
func (is *islands) plain(x, z int32) float32 {
	n := is.n
	x8, z8 := int64(x)/8, int64(z)/8 // toward zero
	cx, cz := x8/2, z8/2
	rx, rz := x8%2, z8%2 // toward zero

	best := float32(-100)
	for i := int64(-12); i <= 12; i++ {
		for j := int64(-12); j <= 12; j++ {
			a, b := cx+i, cz+j
			if a*a+b*b > 4096 && n.Get(float64(a), float64(b)) < float64(float32(-0.9)) {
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
