package terrain

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Ground is a chunk before anything grows on it.
type Ground struct {
	States []uint16 // by y, z and x from the lowest block of the dimension
	Biomes []uint16 // of each block, in the same order
}

// Dimension is a world with its biomes, ready to make chunks. Many goroutines may use it.
type Dimension struct {
	*World
	Height  int32 // of the dimension, which may be more than what has ground
	Source  climate.Source
	Carvers func(biome uint16) []*Carver

	rules *Rules
}

// NewDimension prepares the rules for the surface. biomes has the names of all biomes by their numbers.
func (w *World) NewDimension(height int32, source climate.Source, biomes []string, carvers func(biome uint16) []*Carver) (*Dimension, error) {
	r, err := w.rules(biomes)
	if err != nil {
		return nil, err
	}
	return &Dimension{World: w, Height: height, Source: source, Carvers: carvers, rules: r}, nil
}

// Maker makes one chunk after the other. It belongs to one goroutine at a time.
type Maker struct {
	d       *Dimension
	context density.Context
	density []float32
	level   [256]int32 // the preliminary surface, by z and x
	cells   []uint16
	zoomer  climate.Zoomer
	before  []uint16
	fluids  *fluids
	painter *painter
	digger  *digger
	deep    [deepBiomes * deepBiomes]deepBiome
}

// NewMaker returns a maker with memory of its own.
func (d *Dimension) NewMaker() (*Maker, error) {
	f, err := d.newFluids()
	if err != nil {
		return nil, err
	}
	size := int(d.Top-d.Bottom) << 8
	return &Maker{
		d: d, density: make([]float32, size), cells: make([]uint16, climate.Size(d.Height)), before: make([]uint16, size),
		zoomer: climate.NewZoomer(d.Seed), fluids: f, painter: d.rules.newPainter(), digger: d.newDigger(),
	}, nil
}

// Make returns the ground of a chunk.
func (m *Maker) Make(cx, cz int32) *Ground {
	d := m.d
	g := &Ground{States: make([]uint16, d.Height<<8), Biomes: make([]uint16, d.Height<<8)}
	m.context.Reset()
	d.Source.Cells(&m.context, cx, cz, d.Bottom, d.Height, m.cells)
	m.zoomer.Spread(cx, cz, d.Bottom, d.Height, m.cells, g.Biomes)

	size := len(m.density)
	blocks := g.States[:size]
	if d.Air != 0 {
		for i := range g.States {
			g.States[i] = d.Air
		}
	}
	m.stone(cx, cz, blocks)
	m.levels(cx, cz)
	var height [256]int32
	d.measure(blocks, &height)
	biome := func(x, y, z int32) uint16 {
		y = min(max(y, d.Bottom), d.Bottom+d.Height-1)
		return g.Biomes[(y-d.Bottom)<<8|z&15<<4|x&15]
	}
	m.painter.prepare(&m.context, cx, cz)
	m.painter.paint(cx, cz, blocks, &height, &m.level, biome)
	m.dig(cx, cz, blocks, &height, biome)
	return g
}

// stone fills the chunk with stone, fluids and air.
func (m *Maker) stone(cx, cz int32, blocks []uint16) {
	d := m.d
	v := noise.Volume{X: cx << 4, Y: d.Bottom, Z: cz << 4, SX: 16, SY: d.Top - d.Bottom, SZ: 16, DX: 1, DY: 1, DZ: 1}
	d.Ground.Fill(&m.context, v, m.density)
	m.fluids.begin(cx, cz)
	i := 0
	for x := range int32(16) {
		for z := range int32(16) {
			for y := range v.SY {
				s, ground := m.fluids.at(v.X+x, d.Bottom+y, v.Z+z, m.density[i])
				if ground {
					s = d.rules.stone
				}
				blocks[y<<8|z<<4|x] = s
				i++
			}
		}
	}
}

// levels finds the height below which there is no surface.
func (m *Maker) levels(cx, cz int32) {
	v := noise.Volume{X: cx << 4, Z: cz << 4, SX: 16, SY: 1, SZ: 16, DX: 1, DY: 1, DZ: 1}
	out := m.context.Take(v.Len())
	m.d.Surface.Fill(&m.context, v, out)
	for x := range 16 {
		for z := range 16 {
			m.level[z<<4|x] = int32(math.Floor(float64(out[x<<4|z])))
		}
	}
	m.context.Give(out)
}

// measure finds the first air above everything else.
func (w *World) measure(blocks []uint16, height *[256]int32) {
	for i := range height {
		y := int32(len(blocks) >> 8)
		for y > 0 && blocks[int(y-1)<<8|i] == w.Air {
			y--
		}
		height[i] = w.Bottom + y
	}
}

// deepBiome is the biome at the height 0 of a chunk that somebody has asked for.
type deepBiome struct {
	x, z  int32
	biome uint16
	known bool
}

// deepBiomes is how many of them a maker remembers in each direction. A chunk asks for those of 17 times 17.
const deepBiomes = 64

func (m *Maker) carvers(x, z int32) []*Carver {
	b := &m.deep[(x&(deepBiomes-1))*deepBiomes+z&(deepBiomes-1)]
	if !b.known || b.x != x || b.z != z {
		*b = deepBiome{x, z, m.d.Source.At(x*4, 0, z*4), true}
	}
	return m.d.Carvers(b.biome)
}

// lavaRises is how far above the lowest block caves are full of lava.
const lavaRises = 8

// dig takes the caves out. Where one opens the ground, the dirt that is on top now becomes the surface.
func (m *Maker) dig(cx, cz int32, blocks []uint16, height *[256]int32, biome func(x, y, z int32) uint16) {
	d := m.d
	caves := m.digger.dig(cx, cz, m.carvers)
	copy(m.before, blocks)
	for i, b := range blocks {
		if !caves.has(i) || b == d.rules.bedrock {
			continue
		}
		x, y, z := cx<<4+int32(i&15), d.Bottom+int32(i>>8), cz<<4+int32(i>>4&15)
		if y <= d.Bottom+lavaRises {
			blocks[i] = d.Lava
		} else if s, ground := m.fluids.at(x, y, z, 0); !ground {
			blocks[i] = s
		}
	}
	for i := range 256 {
		m.cover(cx, cz, i, blocks, height, caves, biome)
	}
}

// cover looks at one column from above for dirt below a floor that a cave has taken away. Water counts as it stood before, unless the cave
// begins in the air above it.
func (m *Maker) cover(cx, cz int32, column int, blocks []uint16, height *[256]int32, caves *mask, biome func(x, y, z int32) uint16) {
	d := m.d
	above, water, fresh, dry := 0, int32(none), false, false
	for i := len(blocks) - 256 + column; i >= 0; i -= 256 {
		b := m.before[i]
		if !d.solid(b) {
			above, fresh = 0, false
			if b == d.Air {
				water = none
			} else if water == none && !(caves.has(i) && dry) {
				water = d.Bottom + int32(i>>8) + 1
			}
			dry = caves.has(i) && (dry || b == d.Air)
			continue
		}
		above++
		dry = false
		if caves.has(i) && !d.solid(blocks[i]) {
			fresh = fresh || above == 1
			continue
		}
		if fresh && b == d.rules.dirt {
			below := int32(1)
			for k := i - 256; k >= 0 && d.solid(m.before[k]); k -= 256 {
				below++
			}
			if s, ok := m.painter.top(cx, cz, int32(column&15), d.Bottom+int32(i>>8), int32(column>>4), below, water, height, &m.level, biome); ok {
				blocks[i] = s
			}
		}
		fresh = false
	}
}
