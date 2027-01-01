package climate

import "math"

// Zoomer gives each block of a chunk the biome of a cell nearby. It belongs to one goroutine at a time.
type Zoomer struct {
	scrambled int64
	shifts    []shift
	even      []int32 // of each height of cells, the biome that all have, or -1
}

// shift is how far the middle of a cell is moved for the choice of blocks.
type shift struct {
	x, y, z float64
	known   bool
}

func NewZoomer(seed int64) Zoomer { return Zoomer{scrambled: Scramble(seed)} }

// Spread does for a whole chunk what Zoom does for one block. cells are those of Source.Cells, out is by y, z and x. Blocks come in groups
// of 64 that choose between the same eight cells.
func (o *Zoomer) Spread(cx, cz, bottom, height int32, cells []uint16, out []uint16) {
	tall := height >> 2
	if n := Size(height) + 2*wide*wide; len(o.shifts) != n {
		o.shifts = make([]shift, n)
		o.even = make([]int32, tall)
	}
	clear(o.shifts)
	for y := range o.even {
		o.even[y] = evenAt(height, int32(y), cells)
	}
	// The groups begin two blocks before the cells do.
	for gy := int32(-1); gy < tall; gy++ {
		y0 := max(gy*4+2, 0)
		if b := o.even[max(gy, 0)]; b >= 0 { // in most heights all cells have the same biome, and so have those above
			for gy+1 < tall && o.even[gy+1] == b {
				gy++
			}
			if y1 := min(gy*4+2, height); y1 > y0 {
				Fill(out[y0<<8:y1<<8], uint16(b))
				y0 = y1
			}
			if gy == tall-1 {
				Fill(out[y0<<8:height<<8], uint16(b))
				break
			}
		}
		y1 := min(gy*4+6, height)
		for gx := int32(-1); gx < 4; gx++ {
			for gz := int32(-1); gz < 4; gz++ {
				var near [8]uint16
				same := true
				for i := range near {
					y := min(max(gy+int32(i>>1&1), 0), tall-1)
					near[i] = cells[Index(gx+int32(i>>2)+Around, y, gz+int32(i&1)+Around, height)]
					same = same && near[i] == near[0]
				}
				g := group{x0: max(gx*4+2, 0), x1: min(gx*4+6, 16), z0: max(gz*4+2, 0), z1: min(gz*4+6, 16)}
				if same {
					for y := y0; y < y1; y++ {
						g.fill(out[y<<8:], near[0])
					}
					continue
				}
				// A block lies at one of four places of a cell on each axis, so the squares are worked out once for all 64 blocks. How
				// they are rounded and added up decides between cells that are nearly as far away.
				var xx, yy, zz [4][8]float64
				for i := range near {
					s := o.shift(cx*4, bottom>>2, cz*4, gx+int32(i>>2), gy+int32(i>>1&1), gz+int32(i&1), tall)
					for k := range xx {
						at := float64(k) / 4
						dx, dy, dz := at-float64(i>>2)+s.x, at-float64(i>>1&1)+s.y, at-float64(i&1)+s.z
						xx[k][i], yy[k][i], zz[k][i] = dx*dx, dy*dy, dz*dz
					}
				}
				xLeast, xMost := ends(&xx, g.x0, g.x1)
				zLeast, zMost := ends(&zz, g.z0, g.z1)
				for y := y0; y < y1; y++ {
					dy := &yy[(y-2)&3]
					// The least and the most that the blocks of this layer are away from each cell tell which cells can be the nearest at all. The sums are made in the order of
					// those of a block, so rounding cannot turn them around.
					var least [8]float64
					limit := math.MaxFloat64
					for i := range least {
						least[i] = zLeast[i] + dy[i] + xLeast[i]
						limit = min(limit, zMost[i]+dy[i]+xMost[i])
					}
					var some [8]int // the cells that are left, in order
					n, one := 0, true
					for i, d := range &least {
						if d <= limit {
							some[n] = i
							n++
							one = one && near[i] == near[some[0]]
						}
					}
					if one {
						g.fill(out[y<<8:], near[some[0]])
						continue
					}
					for z := g.z0; z < g.z1; z++ {
						dz := &zz[(z-2)&3]
						var flat [8]float64
						for k, i := range some[:n] {
							flat[k] = dz[i&7] + dy[i&7]
						}
						row := out[y<<8|z<<4|g.x0:][:g.x1-g.x0]
						for x := range row {
							dx := &xx[(g.x0+int32(x)-2)&3]
							at := some[0]
							best := flat[0] + dx[at&7]
							for k := 1; k < n; k++ {
								i := some[k&7]
								if d := flat[k&7] + dx[i&7]; best > d {
									best, at = d, i
								}
							}
							row[x] = near[at&7]
						}
					}
				}
			}
		}
	}
}

// group is a square of blocks between four columns of cells.
type group struct{ x0, x1, z0, z1 int32 }

// fill writes the same biome to the square of a layer of blocks.
func (g *group) fill(layer []uint16, b uint16) {
	if g.x1-g.x0 == 4 {
		four := [4]uint16{b, b, b, b}
		for z := g.z0; z < g.z1; z++ {
			*(*[4]uint16)(layer[z<<4|g.x0:]) = four
		}
		return
	}
	for z := g.z0; z < g.z1; z++ {
		row := layer[z<<4|g.x0:][:2] // at the sides of the chunk a square is half as wide
		row[0], row[1] = b, b
	}
}

// ends returns the least and the most that some blocks along an axis add, for each of the eight cells.
func ends(of *[4][8]float64, from, to int32) (least, most [8]float64) {
	least = of[(from-2)&3]
	most = least
	for k := from + 1; k < to; k++ {
		for i, d := range &of[(k-2)&3] {
			least[i], most[i] = min(least[i], d), max(most[i], d)
		}
	}
	return least, most
}

// evenAt returns the biome that all cells of a height have that are near enough for some block, or -1.
func evenAt(height, y int32, cells []uint16) int32 {
	b := cells[Index(1, y, 1, height)]
	for x := int32(1); x < wide-1; x++ {
		for z := int32(1); z < wide-1; z++ {
			if cells[Index(x, y, z, height)] != b {
				return -1
			}
		}
	}
	return int32(b)
}

// Plain returns a biome of a chunk and whether all blocks have it, as far as the cells show that. Spread has nothing to choose then.
func Plain(height int32, cells []uint16) (biome uint16, all bool) {
	biome = cells[Index(1, 0, 1, height)]
	for x := int32(1); x < wide-1; x++ { // the outermost cells are too far away for any block
		for _, b := range cells[Index(x, 0, 1, height):Index(x, 0, wide-1, height)] {
			if b != biome {
				return biome, false
			}
		}
	}
	return biome, true
}

// Fill writes the same biome everywhere, each time to twice as many blocks at once.
func Fill(out []uint16, v uint16) {
	out[0] = v
	for n := 1; n < len(out); n *= 2 {
		copy(out[n:], out[:n])
	}
}

// shift returns the shift of a cell, which counts from the corner of the chunk.
func (o *Zoomer) shift(x0, y0, z0, x, y, z, tall int32) *shift {
	s := &o.shifts[((x+Around)*wide+z+Around)*(tall+2)+y+1]
	if !s.known {
		a, b, c := int64(x0+x), int64(y0+y), int64(z0+z)
		m := next(next(next(next(next(next(o.scrambled, a), b), c), a), b), c)
		s.x = fiddle(m)
		m = next(m, o.scrambled)
		s.y = fiddle(m)
		s.z = fiddle(next(m, o.scrambled))
		s.known = true
	}
	return s
}
