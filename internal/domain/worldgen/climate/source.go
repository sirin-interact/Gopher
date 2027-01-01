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

// Walk returns the At of a source for a search that looks at one cell after the other, which may decide between equally near biomes by the last one.
func Walk(s Source) func(x, y, z int32) uint16 {
	if p, ok := s.(*Points); ok {
		return p.Walk()
	}
	return s.At
}

// Places writes the biomes of cells that are some blocks apart, by the index of the volume. All of them are what At returns.
func Places(s Source, c *density.Context, v noise.Volume, out []uint16) {
	if p, ok := s.(*Points); ok {
		p.Places(c, v, out)
		return
	}
	for x := range v.SX {
		for z := range v.SZ {
			for y := range v.SY {
				out[v.Index(x, y, z)] = s.At((v.X+x*v.DX)>>2, (v.Y+y*v.DY)>>2, (v.Z+z*v.DZ)>>2)
			}
		}
	}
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
	t := p.climate(x, y, z)
	return p.Biomes[p.Tree.Find(&t, -1)]
}

// nearWhole is so much more than what rounding changes in a number of the climate times 10000 that the rest is sure. Only the whole part of that counts.
const nearWhole = 0.05

// Walk returns At for a search that looks at one cell after the other. It begins with what it found last, which decides between equally near biomes.
func (p *Points) Walk() func(x, y, z int32) uint16 {
	last := -1
	return func(x, y, z int32) uint16 {
		t := p.climate(x, y, z)
		last = p.Tree.Find(&t, last)
		return p.Biomes[last]
	}
}

// climate returns the numbers of a cell.
func (p *Points) climate(x, y, z int32) (t [6]int64) {
	for i, f := range p.Functions {
		v := noise.Volume{X: x << 2, Y: y << 2, Z: z << 2, SX: 1, SY: 1, SZ: 1}
		one := [1]float32{f.At(v.X, v.Y, v.Z)}
		p.settle(i, &v, one[:])
		t[i] = int64(one[0] * 10000)
	}
	return t
}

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

// find computes the climate of a volume of cells and finds the nearest point for each of them. Both results have to be given back.
func (p *Points) find(c *density.Context, v noise.Volume) (s *search, values [6][]float32) {
	flat := v
	flat.SY = 1
	columns := true // only the depth depends on the height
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
	s = p.searches.Get().(*search)
	if columns {
		s.columns(p.Tree, &values, &v)
		return s, values
	}
	for i, f := range p.Functions {
		if i != depth {
			c.Give(values[i])
			values[i] = c.Take(v.Len())
			f.Fill(c, v, values[i])
			p.settle(i, &v, values[i])
		}
	}
	s.cells(p.Tree, &values, &v)
	return s, values
}

func (p *Points) giveBack(c *density.Context, s *search, values *[6][]float32) {
	p.searches.Put(s)
	for _, b := range values {
		c.Give(b)
	}
}

// Cells looks up one cell after the other. A search of the game begins with the find of the one before, which decides between equally
// near biomes, so the order counts: x, then y, then z.
func (p *Points) Cells(c *density.Context, cx, cz, bottom, height int32, out []uint16) {
	v := noise.Volume{X: (cx*4 - Around) << 2, Y: bottom, Z: (cz*4 - Around) << 2, SX: wide, SY: height >> 2, SZ: wide, DX: 4, DY: 4, DZ: 4}
	s, values := p.find(c, v)
	last := int32(-1)
	for x := range v.SX {
		for y := range v.SY {
			for z := range v.SZ {
				at := v.Index(x, y, z)
				if f := &s.found[at]; f.point != last && (last < 0 || s.far(p.Tree, &values, at, int(last)) != f.far) {
					last = f.point
				}
				out[at] = p.Biomes[last]
			}
		}
	}
	p.giveBack(c, s, &values)
}

// Places writes the biomes of a volume of cells, each as At finds it. The volume counts in blocks.
func (p *Points) Places(c *density.Context, v noise.Volume, out []uint16) {
	s, values := p.find(c, v)
	for i := range out[:v.Len()] {
		out[i] = p.Biomes[s.found[i].point]
	}
	p.giveBack(c, s, &values)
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
