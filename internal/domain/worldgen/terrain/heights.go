package terrain

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Heights tells how the ground of single columns will be, long before there is a chunk. It belongs to one goroutine at a time.
type Heights struct {
	d       *Dimension
	context *density.Context
	ground  *density.Blocks
	fluids  *fluids
	turn    uint32   // of the fluids, when they last began a chunk for the heights
	open    int32    // a layer of cells from which on there was surely only air in the last column,
	gaps    [2]int32 // and how many layers below that were air as well, by the two kinds of looking. The next column is often near
	known   map[[2]int32]*column
	tops    map[[2]int32]top
}

// column is the land at a place before its surface and the caves are made, from the lowest block to the highest that is not air.
type column struct{ states []uint16 }

// top has the first free places of a column above everything and above the ground alone. The second is found when somebody asks for it.
type top struct {
	all, floor int32
	known      bool // the floor
}

// Solid stands for the ground in what Heights.State returns.
const Solid = 0xFFFF

// NewHeights returns one with memory of its own.
func (d *Dimension) NewHeights() (*Heights, error) {
	c := &density.Context{}
	f, err := d.newFluids(c)
	return d.heights(c, f), err
}

// Heights returns one that shares what it finds out with the maker: where a structure asks for heights chunks are made soon, and these need the
// same flat noises and the same aquifers. Both belong to the same goroutine then, and the heights must not be asked while a chunk is made.
func (m *Maker) Heights() *Heights { return m.d.heights(&m.context, m.fluids) }

func (d *Dimension) heights(c *density.Context, f *fluids) *Heights {
	return &Heights{d: d, context: c, ground: d.Ground.Blocks(), fluids: f, known: map[[2]int32]*column{}, tops: map[[2]int32]top{}}
}

// Free returns the first height above everything in a column, or with floor above everything but water and lava. Neither the surface
// nor caves count, as they come later.
func (h *Heights) Free(x, z int32, floor bool) int32 {
	at := [2]int32{x, z}
	t, ok := h.tops[at]
	if !ok || floor && !t.known {
		if len(h.tops) >= 1<<12 {
			clear(h.tops)
		}
		t = h.top(x, z, floor)
		h.tops[at] = t
	}
	if floor {
		return t.floor
	}
	return t.all
}

// State returns what will be at a place: Solid, a fluid or air.
func (h *Heights) State(x, y, z int32) uint16 {
	at := [2]int32{x, z}
	c := h.known[at]
	if c == nil {
		if len(h.known) >= 1<<10 {
			clear(h.known)
		}
		c = h.measure(x, z)
		h.known[at] = c
	}
	if y -= h.d.Bottom; y < 0 || int(y) >= len(c.states) {
		return h.d.Air
	}
	return c.states[y]
}

// enter goes to the cells of a column and returns the box around them, from the lowest block to the highest of the world.
func (h *Heights) enter(x, z int32) noise.Volume {
	d, g := h.d, h.ground
	h.context.Reset()
	h.context.Beard = nil // what structures change does not count, and whoever shares the context sets his own
	if f, cx, cz := h.fluids, x>>4, z>>4; h.turn == 0 || h.turn != f.turn || cx != f.cx || cz != f.cz {
		f.begin(cx, cz)
		for i := range f.quick { // ask the 12 spots around a place, and not whether those of the whole chunk agree
			f.quick[i] = 1
		}
		h.turn = f.turn
	}
	return noise.Volume{X: x - mod(x, g.X), Y: d.Bottom, Z: z - mod(z, g.Z), SX: g.X, SY: d.Top - d.Bottom, SZ: g.Z, DX: 1, DY: 1, DZ: 1}
}

// layersAtOnce is the most layers of cells that top looks at at once. In villages the highest block lies five to seven layers below the first cell
// that may have one by what is known before any noise.
const layersAtOnce = 8

// top looks for the highest block of a column from above. Most of a column is air above it and ground below it, and neither is computed.
func (h *Heights) top(x, z int32, floor bool) top {
	d, g := h.d, h.ground
	v := h.enter(x, z)
	s := search{top: top{all: d.Bottom, floor: d.Bottom, known: true}, bottom: d.Bottom, air: d.Air, down: floor}
	// A number that no density of a cell is above is as good as the density, as long as no wall of an aquifer could make ground of it.
	pass := func(c int32, most float32) (sure bool) {
		for y := d.Bottom + c*g.Y + g.Y - 1; y >= d.Bottom+c*g.Y; y-- {
			k, ground := h.fluids.at(x, y, z, most)
			if ground {
				return false
			}
			if s.see(y, k) {
				return true
			}
		}
		return true
	}
	to := v.SY / g.Y // the layers of cells below this one are still to be looked at
	open := min(h.open, to)
	for open < to && !g.Clear(h.context, v, open) {
		open = min(open+2, to)
	}
	for ; to > open && pass(to-1, -density.Surely); to-- {
		if s.done {
			return s.top
		}
	}
	h.open = max(open-1, 0) // the next column tries to begin a little lower, and comes up again where the land does
	// Then come numbers that cost more and more and are nearer and nearer to the density.
	var most [layersAtOnce]float32
	for pace, finer := range [2]bool{false, true} {
		begun, layers := to, min(h.gaps[pace]+1, layersAtOnce)
		for rough := true; rough && to > 0; layers = 2 {
			low := max(0, to-layers)
			part := v
			part.Y, part.SY = d.Bottom+low*g.Y, (to-low)*g.Y
			g.Rough(h.context, part, finer, most[:to-low])
			for ; to > low; to-- {
				if k := most[to-low-1]; k >= -density.Surely || !pass(to-1, k) {
					rough = false
					break
				}
				if s.done {
					return s.top
				}
			}
		}
		h.gaps[pace] = begun - to
	}
	inside := (mod(x, g.X)*g.Z + mod(z, g.Z)) * g.Y
	for layers := int32(1); to > 0; layers = min(2*layers, layersAtOnce) {
		low := max(0, to-layers)
		part := v
		part.Y, part.SY = d.Bottom+low*g.Y, (to-low)*g.Y
		g.Begin(h.context, part)
		for ; to > low; to-- {
			g.Go(0, to-low-1, 0)
			var values []float32
			if least, _ := g.Bounds(); least <= d.near {
				values = g.Values()[inside:]
			}
			for j := g.Y - 1; j >= 0; j-- {
				y, k := d.Bottom+(to-1)*g.Y+j, uint16(Solid)
				if values != nil {
					if state, ground := h.fluids.at(x, y, z, d.settled(values[j], x, y, z)); !ground {
						k = state
					}
				}
				if s.see(y, k) {
					return s.top
				}
			}
		}
	}
	s.known = true
	return s.top
}

// search goes down a column.
type search struct {
	top
	bottom int32
	air    uint16
	down   bool // on through fluids, to the ground
	done   bool
}

// see takes the next block from above, and reports whether nobody has to go on. What a search has seen already it does not take again.
func (s *search) see(y int32, state uint16) bool {
	if state == s.air {
		return false
	}
	if s.all == s.bottom {
		s.all = y + 1
	}
	if state == Solid {
		s.floor, s.known, s.done = y+1, true, true
		return true
	}
	s.known, s.done = false, !s.down
	return s.done
}

// settled returns a density that is too close to 0 to tell ground from air as doubles have it, as settle does for the blocks of a chunk. near is far below
// what density.Surely leaves out, so the quick bounds of top need no such look.
func (w *World) settled(v float32, x, y, z int32) float32 {
	if v < w.near && v > -w.near {
		return float32(w.precise(x, y, z))
	}
	return v
}

// measure computes a whole column.
func (h *Heights) measure(x, z int32) *column {
	d, g := h.d, h.ground
	v := h.enter(x, z)
	g.Begin(h.context, v)
	inside := (mod(x, g.X)*g.Z + mod(z, g.Z)) * g.Y
	c := &column{}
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
				if state, ground := h.fluids.at(x, at, z, d.settled(values[j], x, at, z)); !ground {
					s = state
				}
			}
			if s != d.Air && c.states == nil {
				c.states = make([]uint16, at+1-d.Bottom)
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
