package terrain

import (
	"math"
	"math/bits"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Ground is a chunk before anything grows on it.
type Ground struct {
	States []uint16 // by y, z and x from the lowest block of the dimension
	Biomes []uint16 // of each block, in the same order. Other chunks may have the same slice, so nobody writes to it
	Plain  bool     // all blocks have the same biome. If it is not set they may have too
}

// Dimension is a world with its biomes, ready to make chunks. Many goroutines may use it.
type Dimension struct {
	*World
	Height  int32 // of the dimension, which may be more than what has ground
	Source  climate.Source
	Carvers func(biome uint16) []*Carver

	rules *Rules
	plain []atomic.Pointer[[]uint16] // by biome, what all chunks have that have no other one
}

// NewDimension prepares the rules for the surface. biomes has the names of all biomes by their numbers.
func (w *World) NewDimension(height int32, source climate.Source, biomes []string, carvers func(biome uint16) []*Carver) (*Dimension, error) {
	r, err := w.rules(biomes)
	if err != nil {
		return nil, err
	}
	return &Dimension{World: w, Height: height, Source: source, Carvers: carvers, rules: r, plain: make([]atomic.Pointer[[]uint16], len(biomes))}, nil
}

// plainBiomes returns the biomes of a chunk that has only one.
func (d *Dimension) plainBiomes(b uint16) []uint16 {
	l := d.plain[b].Load()
	if l == nil {
		all := make([]uint16, d.Height<<8)
		climate.Fill(all, b)
		l = &all
		d.plain[b].Store(l)
	}
	return *l
}

// Maker makes one chunk after the other. It belongs to one goroutine at a time.
type Maker struct {
	Lend func() []uint16 // where the memory for the blocks of a chunk comes from, which may hold anything. Without it, it is new each time

	d       *Dimension
	context density.Context
	ground  *density.Blocks
	top     int32   // heights, from the lowest block on, that may have something else than air
	calm    []uint8 // of each height: 1 when only the density can tell what is there, 2 when that is known, with the state in open
	open    []uint16
	room    []uint16   // for what one cell has in place of open
	level   [256]int32 // the preliminary surface, by z and x
	cells   []uint16
	zoomer  climate.Zoomer
	before  []uint16 // the ground without its surface
	turf    *mask    // where a cave took grass away, or nil for versions that do not ask for it
	spade   spade
	fluids  *fluids
	painter *painter
	digger  *digger
	caves   caves
	deep    [deepBiomes * deepBiomes]deepBiome
	cell    noise.Volume // that settle looks at
}

// NewMaker returns a maker with memory of its own.
func (d *Dimension) NewMaker() (*Maker, error) {
	size := int(d.Top-d.Bottom) << 8
	m := &Maker{
		d: d, ground: d.Ground.Blocks(), calm: make([]uint8, d.Top-d.Bottom), open: make([]uint16, d.Top-d.Bottom), room: make([]uint16, d.Top-d.Bottom), cells: make([]uint16, climate.Size(d.Height)), before: make([]uint16, size),
		zoomer: climate.NewZoomer(d.Seed), digger: d.newDigger(),
	}
	if d.turfOnly {
		m.turf = &mask{bits: make([]uint64, (size+63)/64)}
	}
	var err error
	m.fluids, err = d.newFluids(&m.context)
	m.caves = caves{w: d.World, fluids: m.fluids, bedrock: d.rules.bedrock}
	m.painter = d.rules.newPainter(&m.caves)
	return m, err
}

func (m *Maker) lend() []uint16 {
	if m.Lend != nil {
		return m.Lend()
	}
	return make([]uint16, m.d.Height<<8)
}

// Make returns the ground of a chunk. beard is what structures change about it, or nil.
func (m *Maker) Make(cx, cz int32, beard density.Beard) *Ground {
	d := m.d
	g := &Ground{States: m.lend()}
	m.context.Reset()
	m.context.Beard = beard
	d.Source.Cells(&m.context, cx, cz, d.Bottom, d.Height, m.cells)
	if b, one := climate.Plain(d.Height, m.cells); one {
		g.Biomes, g.Plain = d.plainBiomes(b), true
	} else {
		g.Biomes = m.lend()
		m.zoomer.Spread(cx, cz, d.Bottom, d.Height, m.cells, g.Biomes)
	}

	size := int(d.Top-d.Bottom) << 8
	blocks := g.States[:size]
	if size < len(g.States) {
		climate.Fill(g.States[size:], d.Air) // above everything that stone fills
	}
	m.stone(cx, cz, blocks)
	m.levels(cx, cz)
	var height [256]int32
	d.measure(blocks[:m.top<<8], &height)
	copy(m.before, blocks)
	if !d.turfOnly { // icebergs of older versions do not see the caves: TestOlderIcebergs has chunks where that counts
		m.caves.cx, m.caves.cz, m.caves.mask = cx, cz, m.digger.dig(cx, cz, m.carvers)
	}
	m.painter.prepare(&m.context, cx, cz, g.Plain)
	m.painter.paint(cx, cz, blocks, g.Biomes, &height, &m.level)
	m.dig(cx, cz, blocks, g.Biomes, &height)
	return g
}

// Cubes returns the biome of each cube of four blocks of the chunk that was made last, by y, z and x. Versions before 26.4 keep these in place of one for each block.
func (m *Maker) Cubes() []uint16 {
	high := m.d.Height >> 2
	cubes := make([]uint16, high<<4)
	for i := range cubes {
		i := int32(i)
		cubes[i] = m.cells[climate.Index(i&3+climate.Around, i>>4, i>>2&3+climate.Around, m.d.Height)]
	}
	return cubes
}

// stone fills the chunk with stone, fluids and air.
func (m *Maker) stone(cx, cz int32, blocks []uint16) {
	d, g := m.d, m.ground
	water := m.fluids // the same for every block
	m.fluids.begin(cx, cz)
	clear(m.calm)
	v := noise.Volume{X: cx << 4, Y: d.Bottom, Z: cz << 4, SX: 16, SY: d.Top - d.Bottom, SZ: 16, DX: 1, DY: 1, DZ: 1}
	ground, all := g.Open(&m.context, v), v.SY/g.Y // the layers of cells that may have some
	for y := all - 1; y >= ground; y-- {           // above them each height is the same everywhere, but where aquifers ask for the density
		if !m.isOpen(y*g.Y, g.Y) {
			ground = y + 1
		}
	}
	m.top = ground * g.Y
	for y := ground * g.Y; y < v.SY; y++ {
		if m.open[y] != d.Air {
			m.top = y + 1
		}
		climate.Fill(blocks[y<<8:][:256], m.open[y])
	}
	g.BeginBelow(&m.context, v, min((ground+3)&^3, all)) // rounded up, so that more neighbours can use the same corners
	stone := d.rules.stone
	for x := range g.SX {
		for z := range g.SZ {
			for y := range ground {
				g.Go(x, y, z)
				at := (y*g.Y)<<8 | (z*g.Z)<<4 | x*g.X
				low, high := g.Bounds()
				if low > d.near {
					for j := range g.Y {
						d.layer(blocks[at+j<<8:], g.X, g.Z, stone)
					}
					continue
				}
				if high <= -d.near && m.isOpen(y*g.Y, g.Y) {
					for j := range g.Y {
						d.layer(blocks[at+j<<8:], g.X, g.Z, m.open[y*g.Y+j])
					}
					continue
				}
				values := g.Values()
				if d.near > 0 {
					m.settle(values, g, cx<<4+x*g.X, d.Bottom+y*g.Y, cz<<4+z*g.Z)
				}
				// Often a height has the same everywhere in the cell where there is no ground.
				open := m.open[y*g.Y:][:g.Y]
				even := m.isOpen(y*g.Y, g.Y)
				if !even {
					open = m.room[:g.Y]
					even = water.even(open, cx<<4+x*g.X, d.Bottom+y*g.Y, cz<<4+z*g.Z, g.X, g.Z)
				}
				for i := range g.X {
					for k := range g.Z {
						for j, v := range values[:g.Y] {
							s := stone
							if v <= 0 {
								var ground bool
								if even {
									s = open[j]
								} else if s, ground = water.look(cx<<4+x*g.X+i, d.Bottom+y*g.Y+int32(j), cz<<4+z*g.Z+k, v, water.box.number); ground {
									s = stone
								}
							}
							blocks[at+int32(j)<<8+k<<4+i] = s
						}
						values = values[g.Y:]
					}
				}
			}
		}
	}
}

// settle computes those values of the cell at a place again with doubles that are too close to 0 to tell ground from air. What structures add is the same number as before.
func (m *Maker) settle(values []float32, g *density.Blocks, x, y, z int32) {
	d := m.d
	var added []float32
	for i, v := range values[:g.X*g.Y*g.Z] {
		if v >= d.near || v <= -d.near {
			continue
		}
		if added == nil && m.context.Beard != nil {
			m.cell = noise.Volume{X: x, Y: y, Z: z, SX: g.X, SY: g.Y, SZ: g.Z, DX: 1, DY: 1, DZ: 1}
			if m.context.Beard.Near(&m.cell) {
				added = m.context.Take(m.cell.Len())
				m.context.Beard.Fill(&m.cell, added)
			}
		}
		i := int32(i)
		exact := d.precise(x+i/(g.Y*g.Z), y+i%g.Y, z+i/g.Y%g.Z)
		if added != nil {
			exact += float64(added[i])
		}
		values[i] = float32(exact)
	}
	if added != nil {
		m.context.Give(added)
	}
}

// layer writes the same state to a rectangle of blocks that starts with the first one.
func (w *World) layer(blocks []uint16, x, z int32, state uint16) {
	if x == 4 && z == 4 {
		four := [4]uint16{state, state, state, state}
		*(*[4]uint16)(blocks[0:]), *(*[4]uint16)(blocks[16:]), *(*[4]uint16)(blocks[32:]), *(*[4]uint16)(blocks[48:]) = four, four, four, four
		return
	}
	for k := range z {
		row := blocks[k<<4:][:x]
		for i := range row {
			row[i] = state
		}
	}
}

// isOpen reports whether the same state is at all places without ground of so many layers, and leaves them in open.
func (m *Maker) isOpen(from, count int32) bool {
	for y := from; y < from+count; y++ {
		if m.calm[y] == 0 {
			m.calm[y] = 1
			if s, same := m.fluids.layer(m.d.Bottom + y); same {
				m.calm[y], m.open[y] = 2, s
			}
		}
		if m.calm[y] == 1 {
			return false
		}
	}
	return true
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

// spade digs one block after the other, as the versions before 26.3 do: each ellipse of a cave goes down its columns, and dirt that lies open below a block of grass that this ellipse
// has taken away gets a surface at once, which the next one may take away again.
type spade struct {
	m      *Maker
	cx, cz int32
	blocks []uint16
	biomes []uint16
	height *[256]int32
	digs   func(state uint16) bool
	grass  bool // the ellipse has dug grass or mycelium in this column
}

func (s *spade) dig(layer, column int) {
	m, i := s.m, layer<<8|column
	d := m.d
	b := s.blocks[i]
	if !s.digs(b) {
		return
	}
	s.grass = s.grass || d.rules.isTurf(b)
	y := d.Bottom + int32(layer)
	if y <= d.Bottom+lavaRises {
		s.blocks[i] = d.Lava
	} else if to, ground := m.fluids.at(s.cx<<4+int32(column&15), y, s.cz<<4+int32(column>>4), 0); ground {
		return
	} else if s.blocks[i] = to; to == d.Air {
		s.blocks[i] = d.hollow
	}
	if !s.grass || layer == 0 || s.blocks[i-256] != d.rules.dirt {
		return
	}
	below, water := int32(1), int32(none)
	for k := i - 512; k >= 0 && d.solid(m.before[k]); k -= 256 {
		below++
	}
	if s.blocks[i] != d.hollow { // what the cave leaves here counts as water, but one block lower than the water of the land does
		water = y
	}
	if to, ok := m.painter.top(s.cx, s.cz, int32(column&15), y-1, int32(column>>4), below, water, s.biomes, s.height, &m.level); ok {
		s.blocks[i-256] = to
	}
}

// caves are the blocks of a chunk that its caves reach.
type caves struct {
	*mask
	w       *World
	fluids  *fluids
	bedrock uint16
	cx, cz  int32
}

// open returns what a cave leaves of a block that it reaches, by y, z and x. Bedrock stays, and so does what keeps a fluid in.
func (c *caves) open(i int, block uint16) uint16 {
	if block == c.bedrock {
		return block
	}
	x, y, z := c.cx<<4+int32(i&15), c.w.Bottom+int32(i>>8), c.cz<<4+int32(i>>4&15)
	if y <= c.w.Bottom+lavaRises {
		return c.w.Lava
	}
	if s, ground := c.fluids.at(x, y, z, 0); !ground {
		return s
	}
	return block
}

// dig takes the caves out. Where one opens the ground, the dirt that is on top now becomes the surface.
func (m *Maker) dig(cx, cz int32, blocks, biomes []uint16, height *[256]int32) {
	d := m.d
	if d.near > 0 { // the versions before 26.3
		m.digger.hole.now = &m.spade
		m.spade = spade{m: m, cx: cx, cz: cz, blocks: blocks, biomes: biomes, height: height}
		m.digger.dig(cx, cz, m.carvers)
		return
	}
	caves := &m.caves
	if m.turf != nil {
		m.turf.clear()
		caves.cx, caves.cz, caves.mask = cx, cz, m.digger.dig(cx, cz, m.carvers)
	}
	for w, word := range caves.bits { // the places of a cave only, in the order of the blocks
		for word != 0 {
			i := w<<6 + int(bits.TrailingZeros64(word))
			word &= word - 1
			if m.turf != nil && d.rules.isTurf(blocks[i]) {
				m.turf.set(i)
			}
			blocks[i] = caves.open(i, blocks[i])
		}
	}
	var open [4]uint64 // the columns that have some of a cave
	for w, word := range caves.bits {
		open[w&3] |= word
	}
	for w, word := range open {
		for ; word != 0; word &= word - 1 {
			m.cover(cx, cz, w<<6+bits.TrailingZeros64(word), blocks, biomes, height, caves)
		}
	}
}

// cover looks at one column from above for dirt that a cave has uncovered from the top of the ground. Ground and water count as they were
// before the surface was painted: ground goes on through fluids, and the water that a swamp has instead of grass is ground.
func (m *Maker) cover(cx, cz int32, column int, blocks, biomes []uint16, height *[256]int32, caves *caves) {
	d := m.d
	above, water, fresh := 0, int32(none), false
	for i := int(height[column]-1-d.Bottom)<<8 | column; i >= 0; i -= 256 { // there is only air above
		switch b := m.before[i]; {
		case b == d.Air:
			above, water, fresh = 0, none, false
			continue
		case !d.solid(b):
			if water == none {
				water = d.Bottom + int32(i>>8) + 1
			}
			fresh = false
			continue
		}
		above++
		if caves.has(i) && !d.solid(blocks[i]) {
			if m.turf == nil {
				fresh = fresh || above == 1
			} else { // before 26.4 dirt only got a surface again below a block of grass or of mycelium: 504 of 504 there, and 0 of 122 below anything else
				fresh = fresh || m.turf.has(i)
			}
			continue
		}
		if fresh && blocks[i] == d.rules.dirt {
			below := int32(1)
			for k := i - 256; k >= 0 && d.solid(m.before[k]); k -= 256 {
				below++
			}
			if s, ok := m.painter.top(cx, cz, int32(column&15), d.Bottom+int32(i>>8), int32(column>>4), below, water, biomes, height, &m.level); ok {
				blocks[i] = s
			}
		}
		fresh = false
	}
}
