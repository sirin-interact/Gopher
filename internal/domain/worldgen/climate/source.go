package climate

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// Source says which biome a cell of four blocks has. It does not change, so many goroutines may use it.
type Source interface {
	// Cells writes the biomes of a chunk and of the two cells around it, by Index.
	Cells(c *density.Context, cx, cz, bottom, height int32, out []uint16)
	// At returns the biome of one cell.
	At(x, y, z int32) uint16
}

// Around is how many cells beside a chunk are looked up with it. Blocks at its border may have their biome from one of them.
const Around = 2

const wide = 4 + 2*Around

// Index returns where Cells puts a cell, whose x and z count from two cells before the chunk and whose y counts from the lowest cell.
func Index(x, y, z, height int32) int32 { return (x*wide+z)*(height>>2) + y }

// Size returns how many cells Cells writes for a chunk of so many blocks in height.
func Size(height int32) int { return wide * wide * int(height>>2) }

// Points finds biomes by six numbers of the climate.
type Points struct {
	Functions [6]*density.Function // temperature, vegetation, continents, erosion, depth, ridges
	Precise   [6]density.Precise   // the same with doubles, for versions that compute with them, or nil
	Tree      *Tree
	Biomes    []uint16 // of the points of the tree

	searches sync.Pool
	kept     [keptWide * keptWide]kept
}

// Neighbours need some cells of a chunk too, so those of so many chunks in each direction are kept.
const keptWide = 32

// kept are the biomes of the cells of a chunk alone, by x, z and y.
type kept struct {
	sync.Mutex
	x, z, bottom int32
	cells        []uint16
}

// NewPoints prepares the search.
func NewPoints(functions [6]*density.Function, points []Point, biomes []uint16) *Points {
	p := &Points{Functions: functions, Tree: NewTree(points), Biomes: biomes}
	p.searches.New = func() any {
		return &search{part: make([]int64, len(p.Tree.nodes)), column: make([]uint32, len(p.Tree.nodes))}
	}
	return p
}

// At finds a cell on its own. Between equally near biomes this may decide otherwise than a whole chunk does.
func (p *Points) At(x, y, z int32) uint16 {
	var t [6]int64
	for i, f := range p.Functions {
		v := noise.Volume{X: x << 2, Y: y << 2, Z: z << 2, SX: 1, SY: 1, SZ: 1}
		one := [1]float32{f.At(v.X, v.Y, v.Z)}
		p.settle(i, &v, one[:])
		t[i] = int64(one[0] * 10000)
	}
	return p.Biomes[p.Tree.Find(&t, -1)]
}

// nearWhole is so much more than what rounding changes in a number of the climate times 10000 that the rest is sure. Only the whole part of that counts.
const nearWhole = 0.05

// settle computes those values of a part of the climate again with doubles that are next to a whole number.
func (p *Points) settle(part int, v *noise.Volume, values []float32) {
	precise := p.Precise[part]
	if precise == nil {
		return
	}
	for i, one := range values {
		if all := float64(one) * 10000; math.Abs(all-math.Round(all)) < nearWhole {
			column, y := int32(i)/v.SY, int32(i)%v.SY
			values[i] = float32(precise(v.X+column/v.SZ*v.DX, v.Y+y*v.DY, v.Z+column%v.SZ*v.DZ))
		}
	}
}

// Cells takes the cells around a chunk from the chunks that they belong to, as they decide on their own between equally near biomes.
func (p *Points) Cells(c *density.Context, cx, cz, bottom, height int32, out []uint16) {
	s := p.searches.Get().(*search)
	tall := int(height >> 2)
	for i := range int32(9) {
		dx, dz := i/3-1, i%3-1
		x, z := cx+dx, cz+dz
		k := &p.kept[x&(keptWide-1)*keptWide+z&(keptWide-1)]
		k.Lock()
		known := k.x == x && k.z == z && k.bottom == bottom && len(k.cells) == tall<<4
		if known {
			lend(out, k.cells, dx, dz, tall)
		}
		k.Unlock()
		if known {
			continue
		}
		p.chunk(s, c, x, z, bottom, height)
		lend(out, s.biomes, dx, dz, tall)
		k.Lock()
		k.x, k.z, k.bottom, k.cells = x, z, bottom, append(k.cells[:0], s.biomes...)
		k.Unlock()
	}
	p.searches.Put(s)
}

// lend copies those cells of a chunk that Cells wants. The chunk lies so many chunks beside the one that they are for.
func lend(out, cells []uint16, dx, dz int32, tall int) {
	for i := range int32(16) {
		if x, z := dx*4+Around+i>>2, dz*4+Around+i&3; x >= 0 && x < wide && z >= 0 && z < wide {
			copy(out[int(x*wide+z)*tall:][:tall], cells[int(i)*tall:])
		}
	}
}

// chunk looks up the cells of one chunk. A search of the game begins with the find of the one before, which stays when another biome is only as near, so the order
// counts: through each section of 16 blocks from the lowest up, and in it by x, then y, then z. Of 240 orders this is the only one that gives all of 412 biomes where two
// were equally near; the next best is wrong for 16 (src/measure/wat_order.py,
// wat_order2.py). 26.3 does the same, with 5,125 such biomes (wat_order4.py).
// not measured: whether the first cell of a chunk remembers the chunk that was made before.
func (p *Points) chunk(s *search, c *density.Context, cx, cz, bottom, height int32) {
	v := noise.Volume{X: cx << 4, Y: bottom, Z: cz << 4, SX: 4, SY: height >> 2, SZ: 4, DX: 4, DY: 4, DZ: 4}
	flat := v
	flat.SY = 1
	columns := true // only the depth depends on the height
	var values [6][]float32
	for i, f := range p.Functions {
		w := &v
		if i != depth {
			w = &flat
			columns = columns && f.IsFlat()
		}
		values[i] = c.Take(w.Len())
		f.Fill(c, *w, values[i])
		p.settle(i, w, values[i])
	}
	if columns {
		s.columns(p.Tree, &values, &v)
	} else {
		for i, f := range p.Functions {
			if i != depth {
				c.Give(values[i])
				values[i] = c.Take(v.Len())
				f.Fill(c, v, values[i])
				p.settle(i, &v, values[i])
			}
		}
		s.cells(p.Tree, &values, &v)
	}
	if len(s.biomes) != v.Len() {
		s.biomes = make([]uint16, v.Len())
	}
	last := int32(-1)
	for i := range int32(v.Len()) {
		at := v.Index(i>>4&3, i>>6<<2|i>>2&3, i&3)
		if f := &s.found[at]; f.point != last && (last < 0 || s.far(p.Tree, &values, at, int(last)) != f.far) {
			last = f.point
		}
		s.biomes[at] = p.Biomes[last]
	}
	for _, b := range values {
		c.Give(b)
	}
}

// Fixed is a world with one biome.
type Fixed uint16

func (f Fixed) At(int32, int32, int32) uint16 { return uint16(f) }

func (f Fixed) Cells(_ *density.Context, _, _, _, _ int32, out []uint16) {
	for i := range out {
		out[i] = uint16(f)
	}
}

// End is the source of the end: an island in the middle and others far away, told apart by the erosion.
type End struct {
	Erosion                                     *density.Function
	Middle, Highlands, Midlands, Small, Barrens uint16
}

func (e *End) At(x, y, z int32) uint16 {
	sx, sz := int64(x>>2), int64(z>>2)
	if sx*sx+sz*sz <= 4096 {
		return e.Middle
	}
	switch v := e.Erosion.At(int32(sx*2+1)*8, y<<2, int32(sz*2+1)*8); {
	case v > 0.25:
		return e.Highlands
	case v >= -0.0625:
		return e.Midlands
	case v < -0.21875:
		return e.Small
	}
	return e.Barrens
}

func (e *End) Cells(_ *density.Context, cx, cz, bottom, height int32, out []uint16) {
	for x := range int32(wide) {
		for z := range int32(wide) {
			px, pz := cx*4-Around+x, cz*4-Around+z
			for y := range height >> 2 {
				out[Index(x, y, z, height)] = e.At(px, bottom>>2+y, pz)
			}
		}
	}
}
