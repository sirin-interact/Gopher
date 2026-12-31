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
	above, below int32 // blocks of ground from here to the next open place, with this one
	water        int32 // the height of the water above, or none
	depth        int32 // of the surface here
	secondary    float32
	level        int32 // the preliminary surface
	steep        bool
	slots        []uint8
	veins        [][]float32 // the density of each vein in the chunk, by x, z and y
	band         int32
	hasBand      bool
	ask          func(x, y, z int32) uint16
	here         uint16 // the biome
	knows        bool
}

func (r *Rules) newPainter() *painter {
	p := &painter{Rules: r, slots: make([]uint8, r.slots)}
	for range r.veins {
		p.veins = append(p.veins, make([]float32, (r.w.Top-r.w.Bottom)<<8))
	}
	return p
}

// prepare computes what the rules ask for in every block of a chunk.
func (p *painter) prepare(c *density.Context, cx, cz int32) {
	v := noise.Volume{X: cx << 4, Y: p.w.Bottom, Z: cz << 4, SX: 16, SY: p.w.Top - p.w.Bottom, SZ: 16, DX: 1, DY: 1, DZ: 1}
	for i, o := range p.Rules.veins {
		o.density.Fill(c, v, p.veins[i])
	}
}

func (p *painter) biome() uint16 {
	if !p.knows {
		p.knows = true
		p.here = p.ask(p.x, p.y, p.z)
	}
	return p.here
}

// column goes to a column of the chunk. height is the first air above each.
func (p *painter) column(cx, cz, x, z int32, height *[256]int32) {
	p.x, p.z = cx<<4+x, cz<<4+z
	h := func(x, z int32) int32 { return height[min(max(z, 0), 15)<<4|min(max(x, 0), 15)] }
	p.steep = h(x, z+1) >= h(x, z-1)+4 || h(x-1, z) >= h(x+1, z)+4
	d := float64(p.surface.Get(float64(p.x), 0, float64(p.z)))
	p.depth = int32(float64(d*2.75) + 3 + float64(p.columns.At(p.x, 0, p.z).Double()*0.25))
	p.secondary = p.Rules.secondary.Get(float64(p.x), 0, float64(p.z))
	clear(p.slots)
	p.hasBand = false
}

// paint lays the surface of a chunk. blocks holds stone, fluids and air by y, z and x. height grows where pillars do.
func (p *painter) paint(cx, cz int32, blocks []uint16, height *[256]int32, level *[256]int32, biome func(x, y, z int32) uint16) {
	w := p.w
	p.ask = biome
	for x := range int32(16) {
		for z := range int32(16) {
			i := z<<4 | x
			top := biome(cx<<4+x, height[i], cz<<4+z)
			if top == p.badlands.biome {
				p.badlands.raise(p, cx<<4+x, cz<<4+z, i, blocks, height)
			}
			p.column(cx, cz, x, z, height)
			p.level = level[i] + p.depth - 8
			above, water, ceiling := int32(0), int32(none), int32(math.MaxInt32)
			for y := height[i] - 1; y >= w.Bottom; y-- {
				at := (y-w.Bottom)<<8 | i
				switch b := blocks[at]; {
				case b == w.Air:
					above, water = 0, none
					continue
				case !w.solid(b):
					if water == none {
						water = y + 1
					}
					continue
				}
				if ceiling >= y {
					ceiling = math.MinInt32 / 2
					for v := y - 1; v >= w.Bottom; v-- {
						if !w.solid(blocks[(v-w.Bottom)<<8|i]) {
							ceiling = v + 1
							break
						}
					}
				}
				above++
				p.y, p.above, p.below, p.water, p.knows = y, above, y-ceiling+1, water, false
				if s, ok := p.first.at(p); ok {
					blocks[at] = s
				}
			}
			if warmth, ok := p.icebergs.warmth[top]; ok {
				p.icebergs.put(p, i, warmth, blocks, height[i])
			}
		}
	}
}

// top returns what the rules make of a block that has nothing on it but water.
func (p *painter) top(cx, cz, x, y, z, below, water int32, height *[256]int32, level *[256]int32, biome func(x, y, z int32) uint16) (uint16, bool) {
	p.ask = biome
	p.column(cx, cz, x, z, height)
	p.level = level[z<<4|x] + p.depth - 8
	p.y, p.above, p.below, p.water, p.knows = y, 1, below, water, false
	return p.first.at(p)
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
	if !p.hasBand {
		p.hasBand = true
		p.band = int32(math.Floor(float64(float64(b.offset.Get(float64(p.x), 0, float64(p.z)))*4) + 0.5))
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

// tower returns how strong the noise of a pillar is and how high its roof may be.
func tower(n *[3]*noise.Normal, x, z int32, scale, roof float64) (strength, height float64) {
	fx, fz := float64(x), float64(z)
	strength = min(math.Abs(float64(float64(n[0].Get(fx, 0, fz))*8.25)), float64(float64(n[1].Get(fx*scale, 0, fz*scale))*15))
	return strength, math.Abs(float64(float64(n[2].Get(fx*roof, 0, fz*roof)) * 1.5))
}

func (b *badlands) raise(p *painter, x, z, column int32, blocks []uint16, height *[256]int32) {
	w := p.w
	strength, roof := tower(&b.n, x, z, 0.2, 0.75)
	if strength <= 0 {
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

// icebergs puts ice into the frozen oceans.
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
	strength, roof := tower(&b.n, p.x, p.z, 1.28, 1.17)
	if strength <= 1.8 {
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
	r := p.columns.At(p.x, 0, p.z)
	most, line, snow := 2+r.IntN(4), w.SeaLevel+18+r.IntN(10), int32(0)
	for y := max(height, int32(tall)+1); y >= max(p.level, w.Bottom); y-- {
		if y >= w.Top {
			continue
		}
		at := (y-w.Bottom)<<8 | column
		switch s := blocks[at]; {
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
