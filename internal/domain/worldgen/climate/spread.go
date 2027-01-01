package climate

// Zoomer gives each block of a chunk the biome of a cell nearby. It belongs to one goroutine at a time.
type Zoomer struct {
	scrambled int64
	shifts    []shift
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
	usual, one := Plain(height, cells)
	Fill(out, usual)
	if one {
		return
	}
	if n := Size(height) + 2*wide*wide; len(o.shifts) != n {
		o.shifts = make([]shift, n)
	}
	clear(o.shifts)
	// The groups begin two blocks before the cells do.
	for gx := int32(-1); gx < 4; gx++ {
		x0, x1 := max(gx*4+2, 0), min(gx*4+6, 16)
		for gz := int32(-1); gz < 4; gz++ {
			z0, z1 := max(gz*4+2, 0), min(gz*4+6, 16)
			for gy := int32(-1); gy < tall; gy++ {
				y0, y1 := max(gy*4+2, 0), min(gy*4+6, height)
				var near [8]uint16
				same := true
				for i := range near {
					y := min(max(gy+int32(i>>1&1), 0), tall-1)
					near[i] = cells[Index(gx+int32(i>>2)+Around, y, gz+int32(i&1)+Around, height)]
					same = same && near[i] == near[0]
				}
				if same && near[0] == usual {
					continue // as it is already
				}
				if same {
					for y := y0; y < y1; y++ {
						for z := z0; z < z1; z++ {
							row := out[y<<8|z<<4|x0:][:x1-x0]
							for x := range row {
								row[x] = near[0]
							}
						}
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
				for y := y0; y < y1; y++ {
					dy := &yy[(y-2)&3]
					for z := z0; z < z1; z++ {
						dz := &zz[(z-2)&3]
						var flat [8]float64
						for i := range flat {
							flat[i] = dz[i] + dy[i]
						}
						for x := x0; x < x1; x++ {
							dx := &xx[(x-2)&3]
							best, at := flat[0]+dx[0], 0
							for i := 1; i < len(flat); i++ {
								if d := flat[i] + dx[i]; best > d {
									best, at = d, i
								}
							}
							out[y<<8|z<<4|x] = near[at]
						}
					}
				}
			}
		}
	}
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
