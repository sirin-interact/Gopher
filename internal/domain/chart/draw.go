package chart

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	dark uint8 = iota
	normal
	bright
)

const (
	rounds = 16  // turns until every column had its share
	sight  = 128 // blocks around somebody that get on the map
	fuzzy  = 2   // pixels at the edge of what somebody sees where only every other one is drawn
)

// Painter draws land. It never changes, so everybody may use it at once.
type Painter struct {
	colors             []uint8 // by state
	wet                []uint8 // by state: the colour of its fluid where that is what one sees from above, or notWet
	water, nothing     uint8
	stone, dirt, abyss uint8
}

const (
	notWet  = 255
	flooded = 254 // full to the top, so that one sees the block and not the fluid
)

func NewPainter(d *registry.Data) *Painter {
	p := &Painter{colors: make([]uint8, len(d.States)), wet: make([]uint8, len(d.States))}
	colorOf := func(name key.Key) uint8 {
		id := d.ID("minecraft:block", name)
		if id == registry.None {
			return 0
		}
		return d.States[d.Blocks[id].Default].MapColor
	}
	p.water, p.stone, p.dirt, p.abyss = colorOf("minecraft:water"), colorOf("minecraft:stone"), colorOf("minecraft:dirt"), colorOf("minecraft:bedrock")
	for i := range d.States {
		s := &d.States[i]
		p.colors[i], p.wet[i] = s.MapColor, notWet
		if int(s.Fluid) < len(d.Fluids) && d.Fluids[s.Fluid].Amount > 0 {
			p.wet[i] = d.States[d.Fluids[s.Fluid].Block].MapColor
			if s.Sturdy>>(uint(geom.Up)*3)&1 != 0 {
				p.wet[i] = flooded
			}
		}
	}
	return p
}

// Hand is how far somebody who holds a map is with drawing it.
type Hand struct {
	turn  uint8
	quiet uint8 // turns in which nothing changed
	at    [2]int32
}

// Rests reports whether nothing has changed lately around somebody who stands still.
func (h *Hand) Rests() bool { return h.quiet >= rounds }

// Draw adds a share of the land around a place. It only reads the blocks. The work it does is at most 1/16 of the picture and what is next
// to changes. It returns how many blocks it has looked at.
func (p *Painter) Draw(m *Map, blocks world.Blocks, roofed bool, at geom.Vec3, h *Hand) (looks int) {
	size := int32(1) << m.Scale
	cx := int32(math.Floor(at.X-float64(m.X)))/size + Side/2
	cy := int32(math.Floor(at.Z-float64(m.Z)))/size + Side/2
	radius := sight / size
	if roofed {
		radius /= 2
	}
	h.turn = (h.turn + 1) % rounds
	if spot := [2]int32{cx, cy}; spot != h.at {
		h.at, h.quiet = spot, 0
	}
	x0, z0 := (m.X/size-Side/2)*size, (m.Z/size-Side/2)*size
	any, spread := false, false
	w := view{p: p, blocks: blocks, size: size}
	for x := max(cx-radius+1, 0); x < min(cx+radius, Side); x++ {
		if uint8(x)%rounds != h.turn && !spread {
			continue
		}
		spread = false
		before := 0.0
		for y := max(cy-radius-1, -1); y < min(cy+radius, Side); y++ {
			var color uint8
			var height, deep float64
			if roofed {
				if blocks.Column(geom.ChunkPos{X: (x0 + x*size) >> 4, Z: (z0 + y*size) >> 4}) == nil {
					continue
				}
				color, height = p.roof(x0+x*size, z0+y*size), 100
			} else {
				var ok bool
				if color, height, deep, ok = w.look(x0+x*size, z0+y*size); !ok {
					continue
				}
			}
			odd := float64((x + y) & 1)
			shade := normal
			if color == p.water {
				switch v := deep*0.1 + odd*0.2; {
				case v < 0.5:
					shade = bright
				case v > 0.9:
					shade = dark
				}
			} else {
				switch v := (height-before)*4/float64(size+4) + (odd-0.5)*0.4; {
				case v > 0.6:
					shade = bright
				case v < -0.6:
					shade = dark
				}
			}
			before = height
			dx, dy := x-cx, y-cy
			away := dx*dx + dy*dy
			if y < 0 || away >= radius*radius || away > (radius-fuzzy)*(radius-fuzzy) && odd == 0 {
				continue
			}
			spread = m.Paint(int(x), int(y), color*Shades+shade) || spread
		}
		any = any || spread
	}
	if any {
		h.quiet = 0
	} else if h.quiet < rounds {
		h.quiet++
	}
	return w.looks
}

// roof is what one sees of a dimension that has one: a pattern of two colours.
func (p *Painter) roof(x, z int32) uint8 {
	v := x + z*231871
	v = v*v*31287121 + v*11
	if v>>20&1 == 0 {
		return p.dirt
	}
	return p.stone
}

// view looks at the world from above.
type view struct {
	p      *Painter
	blocks world.Blocks
	size   int32
	column *world.Column
	at     geom.ChunkPos
	known  bool
	looks  int
}

// look returns what the blocks of one pixel have most of, their mean height and how deep their water is.
func (w *view) look(x0, z0 int32) (color uint8, height, deep float64, ok bool) {
	if at := (geom.ChunkPos{X: x0 >> 4, Z: z0 >> 4}); !w.known || at != w.at {
		w.column, w.at, w.known = w.blocks.Column(at), at, true
	}
	c := w.column
	if c == nil || c.Status != world.Full {
		return 0, 0, 0, false
	}
	low := c.Dim.MinY
	var seen [64]uint8
	var counts [64]int32
	kinds, wet, sum := 0, 0, int64(0)
	for x := x0; x < x0+w.size; x++ {
		for z := z0; z < z0+w.size; z++ {
			y, now := c.Height(world.WorldSurface, x, z), w.p.abyss
			if y > low {
				state := registry.State(0)
				for {
					y--
					if state = c.Get(x, y, z); w.p.colors[state] != 0 || y <= low {
						break
					}
				}
				now = w.p.colors[state]
				if fluid := w.p.wet[state]; y > low && fluid != notWet {
					for under := y - 1; ; under-- {
						wet++
						if under <= low || w.p.wet[c.Get(x, under, z)] == notWet {
							break
						}
					}
					if fluid != flooded {
						now = fluid
					}
				}
			}
			sum += int64(y)
			i := 0
			for i < kinds && seen[i] != now {
				i++
			}
			if i == kinds && kinds < len(seen)-1 {
				seen[i], kinds = now, kinds+1
			}
			counts[i]++
		}
	}
	w.looks += int(w.size * w.size)
	best := 0
	for i := 1; i < kinds; i++ {
		if counts[i] > counts[best] {
			best = i
		}
	}
	n := w.size * w.size
	return seen[best], float64(sum) / float64(n), float64(int32(wet) / n), true
}
