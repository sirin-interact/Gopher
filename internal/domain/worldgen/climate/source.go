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

// Square writes the biomes of a square of cells at the height 0, by z and then x, as a search finds them that looks at one after the other in this order and begins with what it found
// last. That decides between equally near biomes.
func Square(s Source, c *density.Context, x, z, wide int32, out []uint16) {
	if p, ok := s.(*Points); ok {
		p.square(c, x, z, wide, out)
		return
	}
	for i := range out[:wide*wide] {
		out[i] = s.At(x+int32(i)%wide, 0, z+int32(i)/wide)
	}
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

	layers   []layer // of the tree, or nil when it has too many
	order    []int32 // of the points in the tree
	searches sync.Pool
	kept     [keptWide * keptWide]chunkCells
}

// NewPoints prepares the search.
func NewPoints(functions [6]*density.Function, points []Point, biomes []uint16) *Points {
	p := &Points{Functions: functions, Tree: NewTree(points), Biomes: biomes}
	p.layers, p.order = p.Tree.layers()
	p.searches.New = func() any {
		return &search{part: make([]int64, len(p.Tree.nodes)), column: make([]uint32, len(p.Tree.nodes))}
	}
	return p
}

// NewOlderPoints prepares the search of the versions before 26.4. Those before 26.3 compute the climate with doubles, which are in precise then.
func NewOlderPoints(functions [6]*density.Function, precise [6]density.Precise, points []Point, biomes []uint16) *Points {
	p := NewPoints(functions, points, biomes)
	if p.Precise = precise; precise[0] != nil {
		p.Tree = newTree(points, maxKidsOnce)
	}
	p.Tree.includeEnds()
	p.layers, p.order = p.Tree.layers()
	return p
}

// At finds a cell on its own. Between equally near biomes this may decide otherwise than a whole chunk does.
func (p *Points) At(x, y, z int32) uint16 {
	t := p.climate(x, y, z)
	return p.Biomes[p.Tree.Find(&t, -1)]
}

func (p *Points) square(c *density.Context, x, z, wide int32, out []uint16) {
	v := noise.Volume{X: x << 2, Z: z << 2, SX: wide, SY: 1, SZ: wide, DX: 4, DY: 4, DZ: 4}
	s, values := p.find(c, v)
	last := int32(-1)
	for i := range out[:wide*wide] {
		at := v.Index(int32(i)%wide, 0, int32(i)/wide)
		last = s.after(p.Tree, &values, at, last)
		out[i] = p.Biomes[last]
	}
	p.giveBack(c, s, &values)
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

// rounds is at least twice of what rounding changes in a number of the climate times 10000, of which only the whole part counts.
func rounds(v float64) float64 { return 0.03 * (1 + math.Abs(v)) }

// settle computes those values of a part of the climate again with doubles that are next to a whole number.
func (p *Points) settle(part int, v *noise.Volume, values []float32) {
	precise := p.Precise[part]
	if precise == nil {
		return
	}
	at := func(i int) float64 {
		column, y := int32(i)/v.SY, int32(i)%v.SY
		return precise(v.X+column/v.SZ*v.DX, v.Y+y*v.DY, v.Z+column%v.SZ*v.DZ)
	}
	near := 1.0
	if part == depth {
		// What is off in the depth comes from the shape of the land and is the same for a whole column. So it is found once for each.
		for first := 0; first < len(values); first += int(v.SY) {
			column := values[first:][:v.SY]
			off := at(first) - float64(column[0])
			for y, one := range column {
				column[y] = float32(float64(one) + off)
			}
		}
		near = 1.0 / 3
	}
	for i, one := range values {
		if all := float64(one) * 10000; math.Abs(all-math.Round(all)) < near*rounds(float64(one)) {
			values[i] = float32(at(i))
		}
	}
}

// Cells looks up the cells as the chunks of the game do: each its own ones only, so those around a chunk come from its neighbours. Chunks ask for the same ones again and again.
func (p *Points) Cells(c *density.Context, cx, cz, bottom, height int32, out []uint16) {
	tall := height >> 2
	for i := int32(-1); i <= 1; i++ {
		for k := int32(-1); k <= 1; k++ {
			of := &p.kept[(cx+i)&(keptWide-1)*keptWide+(cz+k)&(keptWide-1)]
			of.Lock()
			biomes := p.chunk(c, of, cx+i, cz+k, bottom, tall)
			for x := max(i*4, -Around); x < min(i*4+4, 4+Around); x++ {
				for z := max(k*4, -Around); z < min(k*4+4, 4+Around); z++ {
					copy(out[Index(x+Around, 0, z+Around, height):][:tall], biomes[((x&3)<<2|z&3)*tall:])
				}
			}
			of.Unlock()
		}
	}
}

const keptWide = 32 // chunks in each direction whose cells are kept

// chunkCells are the biomes of the cells of one chunk, by x, z and y.
type chunkCells struct {
	sync.Mutex
	cx, cz, bottom int32
	biomes         []uint16
}

// chunk returns the cells of one chunk, whose place among those that are kept is locked.
func (p *Points) chunk(c *density.Context, of *chunkCells, cx, cz, bottom, tall int32) []uint16 {
	if int32(len(of.biomes)) == 16*tall && of.cx == cx && of.cz == cz && of.bottom == bottom {
		return of.biomes
	}
	if int32(len(of.biomes)) != 16*tall {
		of.biomes = make([]uint16, 16*tall)
	}
	of.cx, of.cz, of.bottom = cx, cz, bottom
	p.look(c, noise.Volume{X: cx << 4, Y: bottom, Z: cz << 4, SX: 4, SY: tall, SZ: 4, DX: 4, DY: 4, DZ: 4}, of.biomes)
	return of.biomes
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
		if p.layers != nil {
			s.byLayers(p.layers, p.order, &values, int(v.SX*v.SZ), int(v.SY))
		} else {
			s.columns(p.Tree, &values, &v)
		}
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

// look looks up one cell after the other: one section of 16 blocks after the other from below, in each by x, then y, then z. A search of the game begins with the find of the one before,
// which decides between equally near biomes, so the order counts. TestParting has chunks where orders part: this one has no block of 130 chunks of 26.4.1 wrong, and the whole chunk at
// once with the cells around it 688. It is the same in all versions.
func (p *Points) look(c *density.Context, v noise.Volume, out []uint16) {
	s, values := p.find(c, v)
	last := int32(-1)
	for from := int32(0); from < v.SY; from += 4 {
		for x := range v.SX {
			for y := from; y < min(from+4, v.SY); y++ {
				for z := range v.SZ {
					at := v.Index(x, y, z)
					last = s.after(p.Tree, &values, at, last)
					out[at] = p.Biomes[last]
				}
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
	flat, tall := e.Erosion.IsFlat(), height>>2
	for i := int32(-1); i <= 1; i++ {
		for k := int32(-1); k <= 1; k++ {
			first := out[Index(max(i*4, -Around)+Around, 0, max(k*4, -Around)+Around, height):][:tall] // all columns of a chunk are the same
			for y := range first {
				if first[y] = first[0]; y == 0 || !flat {
					first[y] = e.At((cx+i)*4, bottom>>2+int32(y), (cz+k)*4)
				}
			}
			for x := max(i*4, -Around); x < min(i*4+4, 4+Around); x++ {
				for z := max(k*4, -Around); z < min(k*4+4, 4+Around); z++ {
					copy(out[Index(x+Around, 0, z+Around, height):][:tall], first)
				}
			}
		}
	}
}
