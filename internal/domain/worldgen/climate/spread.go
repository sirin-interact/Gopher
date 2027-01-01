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
				var s [8]shift
				for i := range s {
					s[i] = *o.shift(cx*4, bottom>>2, cz*4, gx+int32(i>>2), gy+int32(i>>1&1), gz+int32(i&1), tall)
				}
				for y := y0; y < y1; y++ {
					fy := float64((y-2)&3) / 4
					for z := z0; z < z1; z++ {
						fz := float64((z-2)&3) / 4
						for x := x0; x < x1; x++ {
							fx := float64((x-2)&3) / 4
							best, at := 0.0, -1
							for i := range s {
								dx, dy, dz := fx-way[i][0]+s[i].x, fy-way[i][1]+s[i].y, fz-way[i][2]+s[i].z
								if d := float64(dz*dz) + float64(dy*dy) + float64(dx*dx); at < 0 || best > d {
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

// way is what each of the eight cells that a block may take its biome from lies beside it, by x, y and z.
var way = [8][3]float64{{0, 0, 0}, {0, 0, 1}, {0, 1, 0}, {0, 1, 1}, {1, 0, 0}, {1, 0, 1}, {1, 1, 0}, {1, 1, 1}}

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
