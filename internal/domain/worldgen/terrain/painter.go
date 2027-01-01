package terrain

import (
	"encoding/json"
	"errors"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// painter lays the surface of one chunk after the other. It belongs to one goroutine at a time. Its fields say where the rules are.
type painter struct {
	*Rules
	x, y, z      int32
	above, below int32   // blocks of ground from here to the next open place, with this one
	water        int32   // the height of the water above, or none
	depth        int32   // of the surface here
	secondary    float32 // use second
	hasSecond    bool
	level        int32 // the preliminary surface
	until        int32 // the lowest block of the same ground for which the rules say the same
	steep        bool
	slots        []uint8
	veins        []veinMap
	band         int32
	hasBand      bool
	biomes       []uint16     // of the blocks of the chunk by y, z and x
	caves        *caves       // that are dug later
	floor        int32        // no rule asks for a biome below
	dice         random.Place // the stream of the place that a rule asks for now
	here         uint16       // the biome from known to knownTo
	known        int32
	knownTo      int32
	plain        bool // the whole chunk has one biome
}

func (r *Rules) newPainter(c *caves) *painter {
	p := &painter{Rules: r, caves: c, slots: make([]uint8, r.slots)}
	for _, v := range r.veins {
		p.veins = append(p.veins, veinMap{blocks: v.density.Blocks()})
	}
	return p
}

// only says that an answer holds down to a height, but maybe not below.
func (p *painter) only(y int32) { p.until = max(p.until, y) }

// over reports whether a height is not below another, which ends further below.
func (p *painter) over(y, least int32) bool {
	if y < least {
		return false
	}
	p.only(least)
	return true
}

// prepare computes what the rules ask for in many blocks of a chunk. plain says that all of them have the same biome.
func (p *painter) prepare(c *density.Context, cx, cz int32, plain bool) {
	p.plain = plain
	v := noise.Volume{X: cx << 4, Y: p.w.Bottom, Z: cz << 4, SX: 16, SY: p.w.Top - p.w.Bottom, SZ: 16, DX: 1, DY: 1, DZ: 1}
	for i := range p.veins {
		p.veins[i].fill(c, v)
	}
}

// veinMap knows how dense a vein is in the cells of a chunk that have some of it.
type veinMap struct {
	blocks *density.Blocks
	where  []int32 // of each cell, the place of its values. Where it has nothing of the vein, -1 less the lowest cell from which on there is nothing up to here
	values []float32
	column int32 // the first cell of the current column
	inside int32 // the column in its cell
}

func (m *veinMap) fill(c *density.Context, v noise.Volume) {
	b := m.blocks
	b.BeginBelow(c, v, b.Open(c, v)) // veins end far below the top
	m.where, m.values = m.where[:0], m.values[:0]
	for x := range b.SX {
		for z := range b.SZ {
			for y := range b.SY {
				b.Go(x, y, z)
				if _, high := b.Bounds(); high <= 0 {
					from := y
					if y > 0 && m.where[len(m.where)-1] < 0 {
						from = -1 - m.where[len(m.where)-1]
					}
					m.where = append(m.where, -1-from)
					continue
				}
				m.where = append(m.where, int32(len(m.values)))
				m.values = append(m.values, b.Values()...)
			}
		}
	}
}

// move goes to a column of the chunk.
func (m *veinMap) move(x, z int32) {
	b := m.blocks
	m.column = (x/b.X*b.SZ + z/b.Z) * b.SY
	m.inside = (x%b.X*b.Z + z%b.Z) * b.Y
}

// at returns the density at a block, or 0 for less, and down to where that holds.
func (m *veinMap) at(p *painter) (d float32, low int32) {
	y := p.y - p.w.Bottom
	cell := y / m.blocks.Y
	at := m.where[m.column+cell]
	if at < 0 {
		return 0, p.w.Bottom + (-1-at)*m.blocks.Y
	}
	values := m.values[at+m.inside:][:m.blocks.Y]
	i := y - cell*m.blocks.Y
	if d = values[i]; d > 0 {
		return d, p.y
	}
	for i > 0 && values[i-1] <= 0 {
		i--
	}
	return 0, p.w.Bottom + cell*m.blocks.Y + i
}

// biome returns the biome here, and remembers how far down it goes.
func (p *painter) biome() uint16 {
	if p.y < p.known || p.y > p.knownTo {
		i := (p.y-p.w.Bottom)<<8 | p.z&15<<4 | p.x&15
		p.here, p.known, p.knownTo = p.biomes[i], p.y, p.y
		for p.known > p.floor && p.biomes[i-256] == p.here {
			i -= 256
			p.known--
		}
	}
	p.only(p.known)
	return p.here
}

// column goes to a column of the chunk. height is the first air above each, and level the preliminary surface.
func (p *painter) column(cx, cz, x, z int32, height, level *[256]int32) {
	p.x, p.z = cx<<4+x, cz<<4+z
	h := func(x, z int32) int32 { return height[min(max(z, 0), 15)<<4|min(max(x, 0), 15)] }
	p.steep = h(x, z+1) >= h(x, z-1)+4 || h(x-1, z) >= h(x+1, z)+4
	d := float64(p.surface.Get(float64(p.x), 0, float64(p.z)))
	p.dice = p.columns.Place(p.x, 0, p.z)
	more := float64(p.dice.Double() * 0.25)
	depth := float64(d*2.75) + 3 + more
	if p.w.unsure(depth, 2.75*nearNoise) {
		depth = float64(p.surface.Precise(float64(p.x), 0, float64(p.z))*2.75) + 3 + more
	}
	p.depth = int32(depth)
	p.level = level[z<<4|x] + p.depth - 8
	if p.floor = p.w.Bottom; !p.sides[0].asks {
		p.floor = max(p.floor, p.level)
	}
	clear(p.slots)
	p.hasBand, p.hasSecond = false, false
	p.known, p.knownTo = math.MaxInt32, math.MinInt32
	if p.plain {
		p.here, p.known, p.knownTo = p.biomes[0], math.MinInt32, math.MaxInt32
	}
	for i := range p.veins {
		p.veins[i].move(x, z)
	}
}

// second returns the noise that makes the ground below the surface deeper in some columns. Few rules ask for it.
func (p *painter) second() float32 {
	if !p.hasSecond {
		p.secondary, p.hasSecond = p.Rules.secondary.Get(float64(p.x), 0, float64(p.z)), true
	}
	return p.secondary
}

// paint lays the surface of a chunk. blocks holds stone, fluids and air by y, z and x. height grows where pillars do. biomes holds
// those of the blocks in the same order, and may go on above them.
func (p *painter) paint(cx, cz int32, blocks, biomes []uint16, height, level *[256]int32) {
	w := p.w
	p.biomes = biomes
	for x := range int32(16) {
		for z := range int32(16) {
			i := z<<4 | x
			top := biomes[min((height[i]-w.Bottom)<<8, int32(len(biomes))-256)|i]
			if top == p.badlands.biome {
				p.badlands.raise(p, cx<<4+x, cz<<4+z, i, blocks, height)
			}
			p.column(cx, cz, x, z, height, level)
			above, water := int32(0), int32(none) // ground counts on through fluids, but not through air
			for y := height[i] - 1; y >= w.Bottom; y-- {
				switch b := blocks[(y-w.Bottom)<<8|i]; {
				case b == w.Air:
					above, water = 0, none
					continue
				case !w.solid(b):
					if water == none {
						water = y + 1
					}
					continue
				}
				first, last := y+above, y // of the ground
				for last > w.Bottom && w.solid(blocks[(last-1-w.Bottom)<<8|i]) {
					last--
				}
				end := last
				if last == w.Bottom && w.endless {
					end = math.MinInt32 / 2
				}
				for y >= last {
					p.y, p.above, p.below, p.water, p.until = y, first-y+1, y-end+1, water, last
					s, ok := p.answer()
					if !ok {
						y = p.until - 1
						continue
					}
					for ; y >= p.until; y-- {
						blocks[(y-w.Bottom)<<8|i] = s
					}
				}
				y, above = last, first-last+1
			}
			if warmth, ok := p.icebergs.warmth[top]; ok {
				p.icebergs.put(p, i, warmth, blocks, height[i])
			}
		}
	}
}

// top returns what the rules make of a block that has nothing on it but water.
func (p *painter) top(cx, cz, x, y, z, below, water int32, biomes []uint16, height, level *[256]int32) (uint16, bool) {
	p.biomes = biomes
	p.column(cx, cz, x, z, height, level)
	p.y, p.above, p.below, p.water, p.until = y, 1, below, water, y
	return p.answer()
}

// bands are the layers of clay in the badlands.
type bands struct {
	layers [192]uint16
	offset *noise.Normal
}

func (r *reader) newBands() (*bands, error) {
	b := &bands{}
	var errs []error
	color := func(name string) uint16 {
		s, err := r.w.state(json.RawMessage(`"minecraft:` + name + `terracotta"`))
		errs = append(errs, err)
		return s
	}
	d := r.w.Builder.Random("minecraft:clay_bands")
	plain := color("")
	for i := range b.layers {
		b.layers[i] = plain
	}
	orange, white, gray := color("orange_"), color("white_"), color("light_gray_")
	const n = int32(len(b.layers))
	for i := int32(0); i < n; i++ {
		if i += d.IntN(5) + 1; i < n {
			b.layers[i] = orange
		}
	}
	for _, c := range []struct {
		thin  int32
		color uint16
	}{{1, color("yellow_")}, {2, color("brown_")}, {1, color("red_")}} {
		for range random.Between(d, 6, 15) {
			thick, at := c.thin+d.IntN(3), d.IntN(n)
			for k := at; k < min(at+thick, n); k++ {
				b.layers[k] = c.color
			}
		}
	}
	for left, at := random.Between(d, 9, 15), int32(0); left > 0 && at < n; left-- {
		b.layers[at] = white
		if at > 1 && d.Bool() {
			b.layers[at-1] = gray
		}
		if at+1 < n && d.Bool() {
			b.layers[at+1] = gray
		}
		at += d.IntN(16) + 4
	}
	var err error
	b.offset, err = r.w.Builder.Noise("minecraft:clay_bands_offset")
	return b, errors.Join(append(errs, err)...)
}

func (b *bands) at(p *painter) (uint16, bool) {
	p.only(p.y)
	if !p.hasBand {
		p.hasBand = true
		v := float64(float64(b.offset.Get(float64(p.x), 0, float64(p.z)))*4) + 0.5
		if p.w.near > 0 && math.Abs(v-math.Round(v)) < 1e-4 {
			v = b.offset.Precise(float64(p.x), 0, float64(p.z))*4 + 0.5
		}
		p.band = int32(math.Floor(v))
	}
	const n = int32(len(b.layers))
	return b.layers[((p.y+p.band)%n+n)%n], true
}

// noBiome is the number of a biome that the game does not have.
const noBiome = math.MaxUint16

func (r *Rules) biome(name string) uint16 {
	if b, ok := r.biomes[name]; ok {
		return b
	}
	return noBiome
}

func (r *Rules) noises(names ...string) (l [3]*noise.Normal, err error) {
	for i, n := range names {
		var e error
		l[i], e = r.w.Builder.Noise("minecraft:" + n)
		err = errors.Join(err, e)
	}
	return l, err
}

// badlands raises pillars where the ground is eroded.
type badlands struct {
	biome uint16
	n     [3]*noise.Normal // surface, pillar, roof
}

func (r *Rules) newBadlands() (*badlands, error) {
	n, err := r.noises("badlands_surface", "badlands_pillar", "badlands_pillar_roof")
	return &badlands{r.biome("minecraft:eroded_badlands"), n}, err
}

// tower returns how strong the noise of a pillar is, if that is more than the least that counts, and how high its roof may be. Versions that compute with doubles get them here too, as
// the heights are cut to whole blocks: an iceberg of 26.2 was one block too high and had all its random numbers shifted.
func (w *World) tower(n *[3]*noise.Normal, x, z int32, scale, roof, least float64) (strength, height float64, ok bool) {
	fx, fz := float64(x), float64(z)
	strong := func(a, b float64) float64 { return min(math.Abs(float64(a*8.25)), float64(b*15)) }
	strength = strong(float64(n[0].Get(fx, 0, fz)), float64(n[1].Get(fx*scale, 0, fz*scale)))
	if w.near == 0 {
		if strength <= least {
			return 0, 0, false
		}
		return strength, math.Abs(float64(float64(n[2].Get(fx*roof, 0, fz*roof)) * 1.5)), true
	}
	if strength <= least-0.01 {
		return 0, 0, false
	}
	strength = strong(n[0].Precise(fx, 0, fz), n[1].Precise(fx*scale, 0, fz*scale))
	return strength, math.Abs(n[2].Precise(fx*roof, 0, fz*roof) * 1.5), strength > least
}

func (b *badlands) raise(p *painter, x, z, column int32, blocks []uint16, height *[256]int32) {
	w := p.w
	strength, roof, ok := w.tower(&b.n, x, z, 0.2, 0.75, 0)
	if !ok {
		return
	}
	top := int32(math.Floor(64 + min(float64(strength*strength*2.5), math.Ceil(roof*50)+24)))
	if height[column] > top {
		return
	}
	at := func(y int32) *uint16 { return &blocks[(y-w.Bottom)<<8|column] }
	for y := top; y >= w.Bottom; y-- {
		if s := *at(y); s == p.stone {
			break
		} else if s == w.Water {
			return
		}
	}
	for y := top; y >= w.Bottom && *at(y) == w.Air; y-- {
		*at(y) = p.stone
	}
	height[column] = max(height[column], top+1)
}

// icebergs puts ice into the frozen oceans. They meet the land as the caves leave it, so air and water in a cave take their numbers too, and then the caves take the
// ice out again. 89,020 blocks of 3,671 columns agree with that, and 149 of them do not when the caves come later alone (src/measure/wat_ice8.py).
type icebergs struct {
	warmth    map[uint16]float32 // of the biomes that have some
	n         [3]*noise.Normal   // surface, pillar, roof
	ice, snow uint16
}

func (r *Rules) newIcebergs() (*icebergs, error) {
	n, err := r.noises("iceberg_surface", "iceberg_pillar", "iceberg_pillar_roof")
	b := &icebergs{warmth: map[uint16]float32{r.biome("minecraft:frozen_ocean"): 0, r.biome("minecraft:deep_frozen_ocean"): 0.5}, n: n}
	delete(b.warmth, noBiome)
	var ice, snow error
	b.ice, ice = r.w.state(json.RawMessage(`"minecraft:packed_ice"`))
	b.snow, snow = r.w.state(json.RawMessage(`"minecraft:snow_block"`))
	return b, errors.Join(err, ice, snow)
}

func (b *icebergs) put(p *painter, column int32, warmth float32, blocks []uint16, height int32) {
	w := p.w
	strength, roof, ok := w.tower(&b.n, p.x, p.z, 1.28, 1.17, 1.8)
	if !ok {
		return
	}
	sea := float64(w.SeaLevel)
	tall, low := min(float64(strength*strength*1.2), math.Ceil(roof*40)+14), 0.0
	if climate.Melts(climate.Warmth(warmth, true, p.x, w.SeaLevel, p.z, w.SeaLevel)) {
		tall -= 2
	}
	if tall > 2 {
		low = sea - tall - 7
		tall += sea
	} else {
		tall = 0
	}
	r := &p.dice
	*r = p.columns.Place(p.x, 0, p.z)
	most, line, snow := 2+r.IntN(4), w.SeaLevel+18+r.IntN(10), int32(0)
	for y := max(height, int32(tall)+1); y >= max(p.level, w.Bottom); y-- {
		if y >= w.Top {
			continue
		}
		at := (y-w.Bottom)<<8 | column
		s := blocks[at]
		if !w.turfOnly && p.caves.has(int(at)) {
			s = p.caves.open(int(at), s)
		}
		switch {
		case s == w.Air && y < int32(tall) && r.Double() > 0.01:
		case s == w.Water && y > int32(low) && y < w.SeaLevel && low != 0 && r.Double() > 0.15:
		default:
			continue
		}
		if snow <= most && y > line {
			blocks[at] = b.snow
			snow++
		} else {
			blocks[at] = b.ice
		}
	}
}
