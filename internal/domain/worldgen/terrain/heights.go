package terrain

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Heights tells how the ground of single columns will be, long before there is a chunk. It belongs to one goroutine at a time.
type Heights struct {
	d       *Dimension
	context density.Context
	ground  *density.Blocks
	fluids  *fluids
	known   map[[2]int32]*column
}

// column is the land at a place before its surface and the caves are made.
type column struct {
	all, floor int32    // the first free places above everything and above the ground alone
	states     []uint16 // from the lowest block to the highest that is not air
}

// Solid stands for the ground in what Heights.State returns.
const Solid = 0xFFFF

// NewHeights returns one with memory of its own.
func (d *Dimension) NewHeights() (*Heights, error) {
	h := &Heights{d: d, ground: d.Ground.Blocks(), known: map[[2]int32]*column{}}
	var err error
	h.fluids, err = d.newFluids(&h.context)
	return h, err
}

// Free returns the first height above everything in a column, or with floor above everything but water and lava. Neither the surface
// nor caves count, as they come later.
func (h *Heights) Free(x, z int32, floor bool) int32 {
	if c := h.column(x, z); floor {
		return c.floor
	} else {
		return c.all
	}
}

// State returns what will be at a place: Solid, a fluid or air.
func (h *Heights) State(x, y, z int32) uint16 {
	c := h.column(x, z)
	if y -= h.d.Bottom; y < 0 || int(y) >= len(c.states) {
		return h.d.Air
	}
	return c.states[y]
}

func (h *Heights) column(x, z int32) *column {
	c := h.known[[2]int32{x, z}]
	if c == nil {
		if len(h.known) >= 1<<10 {
			clear(h.known)
		}
		c = h.measure(x, z)
		h.known[[2]int32{x, z}] = c
	}
	return c
}

func (h *Heights) measure(x, z int32) *column {
	d, g := h.d, h.ground
	h.context.Reset()
	g.Begin(&h.context, noise.Volume{X: x - mod(x, g.X), Y: d.Bottom, Z: z - mod(z, g.Z), SX: g.X, SY: d.Top - d.Bottom, SZ: g.Z, DX: 1, DY: 1, DZ: 1})
	h.fluids.begin(x>>4, z>>4)
	inside := (mod(x, g.X)*g.Z + mod(z, g.Z)) * g.Y
	c := &column{all: d.Bottom, floor: d.Bottom}
	for y := g.SY - 1; y >= 0; y-- {
		g.Go(0, y, 0)
		low, _ := g.Bounds()
		var values []float32
		if low <= d.near {
			values = g.Values()[inside:]
		}
		for j := g.Y - 1; j >= 0; j-- {
			at, s := d.Bottom+y*g.Y+j, uint16(Solid)
			if values != nil {
				v := values[j]
				if v < d.near && v > -d.near {
					v = float32(d.precise(x, at, z)) // as settle does for the blocks
				}
				if state, ground := h.fluids.at(x, at, z, v); !ground {
					s = state
				}
			}
			if s != d.Air && c.all == d.Bottom {
				c.all = at + 1
				c.states = make([]uint16, at+1-d.Bottom)
			}
			if s == Solid && c.floor == d.Bottom {
				c.floor = at + 1
			}
			if c.states != nil {
				c.states[at-d.Bottom] = s
			}
		}
	}
	return c
}

func mod(a, b int32) int32 {
	m := a % b
	if m < 0 {
		m += b
	}
	return m
}
