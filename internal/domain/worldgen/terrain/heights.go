package terrain

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Heights tells how high the ground of single columns will be, long before there is a chunk. It belongs to one goroutine at a time.
type Heights struct {
	d       *Dimension
	context density.Context
	ground  *density.Blocks
	fluids  *fluids
	known   map[[2]int32]heights
}

// heights are the first free places above everything and above the ground alone.
type heights struct{ all, floor int32 }

// NewHeights returns one with memory of its own.
func (d *Dimension) NewHeights() (*Heights, error) {
	h := &Heights{d: d, ground: d.Ground.Blocks(), known: map[[2]int32]heights{}}
	var err error
	h.fluids, err = d.newFluids(&h.context)
	return h, err
}

// Free returns the first height above everything in a column, or with floor above everything but water and lava. Neither the surface
// nor caves count, as they come later.
func (h *Heights) Free(x, z int32, floor bool) int32 {
	k, ok := h.known[[2]int32{x, z}]
	if !ok {
		if len(h.known) > 1<<12 {
			clear(h.known)
		}
		k = h.measure(x, z)
		h.known[[2]int32{x, z}] = k
	}
	if floor {
		return k.floor
	}
	return k.all
}

func (h *Heights) measure(x, z int32) heights {
	d, g := h.d, h.ground
	h.context.Reset()
	g.Begin(&h.context, noise.Volume{X: x - mod(x, g.X), Y: d.Bottom, Z: z - mod(z, g.Z), SX: g.X, SY: d.Top - d.Bottom, SZ: g.Z, DX: 1, DY: 1, DZ: 1})
	h.fluids.begin(x>>4, z>>4)
	column := (mod(x, g.X)*g.Z + mod(z, g.Z)) * g.Y
	found := heights{d.Bottom, d.Bottom}
	for y := g.SY - 1; y >= 0; y-- {
		g.Go(0, y, 0)
		low, _ := g.Bounds()
		var values []float32
		if low <= 0 {
			values = g.Values()[column:]
		}
		for j := g.Y - 1; j >= 0; j-- {
			at := d.Bottom + y*g.Y + j
			if low <= 0 {
				if s, ground := h.fluids.at(x, at, z, values[j]); !ground {
					if s != d.Air && found.all == d.Bottom {
						found.all = at + 1
					}
					continue
				}
			}
			if found.all == d.Bottom {
				found.all = at + 1
			}
			found.floor = at + 1
			return found
		}
	}
	return found
}

func mod(a, b int32) int32 {
	if m := a % b; m < 0 {
		return m + b
	} else {
		return m
	}
}
