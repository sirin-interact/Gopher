package noise

import "math"

// Volume is a box of places, step blocks apart.
type Volume struct {
	X, Y, Z    int32 // the first block
	SX, SY, SZ int32 // how many places
	DX, DY, DZ int32 // blocks between two places
}

// Len returns how many places a volume has.
func (v *Volume) Len() int { return int(v.SX) * int(v.SY) * int(v.SZ) }

// Index returns the place of a block in a volume of this shape. A column of y lies together.
func (v *Volume) Index(x, y, z int32) int { return (int(x)*int(v.SZ)+int(z))*int(v.SY) + int(y) }

// Fill writes every place of a volume into out, which holds v.Len() values and is overwritten.
// The value of a place is n.Get(float64(blockX)*xz, float64(blockY)*y, float64(blockZ)*xz), bit for bit.
func (n *Normal) Fill(out []float32, v *Volume, xz, y float64) {
	clear(out[:v.Len()])
	for l := range n.layers {
		if y == 0 {
			fillFlat(out, v, &n.layers[l], xz)
		} else {
			fillColumns(out, v, &n.layers[l], xz, y)
		}
	}
}

// fillFlat adds an octave whose y does not change, one value per column, spread over the whole column.
func fillFlat(out []float32, v *Volume, li *layer, xz float64) {
	sz, sy := int(v.SZ), int(v.SY)
	for k := range sz {
		z := float64(v.Z+int32(k)*v.DZ) * xz * li.frequency
		for i := range int(v.SX) {
			x := float64(v.X+int32(i)*v.DX) * xz * li.frequency
			val := float32(li.amplitude * li.noise.Get(x, 0, z))
			off := (i*sz + k) * sy
			for j := range sy {
				out[off+j] += val
			}
		}
	}
}

// fillColumns adds an octave to every place of a volume. The scales are multiplied one after the other, as in Get: together they would round differently.
func fillColumns(out []float32, v *Volume, li *layer, xz, y float64) {
	sz, sy := int(v.SZ), int(v.SY)
	for k := range sz {
		z := float64(v.Z+int32(k)*v.DZ) * xz * li.frequency
		for i := range int(v.SX) {
			x := float64(v.X+int32(i)*v.DX) * xz * li.frequency
			c := column{}
			c.xz(li.noise, x, z)
			c.add(out, li, v, (i*sz+k)*sy, y)
		}
	}
}

// column holds what a place of the column does not need: the cell and the place of x and of z, both fades,
// and the hashes of the gradients, for the cell of y they stand for.
type column struct {
	ix, iz int     // the cells of x and of z
	fx, fz float32 // the places in them
	ux, w  float32 // both fades
	y0     int     // the cell of y that hashes stands for, or -1
	hashes [8]uint8
}

// xz fills in everything that depends on x and z only.
func (c *column) xz(n *Perlin, x, z float64) {
	c.ix, c.fx = split(wrap(x) + n.xo)
	c.iz, c.fz = split(wrap(z) + n.zo)
	c.ux, c.w = fade(c.fx), fade(c.fz)
	c.y0 = -1
}

// add adds amplitude times the noise of the column to out[start:] while y runs through the volume.
// The cell of y, the eight hashes, and the order of the sums follow Get.
func (c *column) add(out []float32, li *layer, v *Volume, start int, y float64) {
	n := li.noise
	p := &n.p
	for j := range int(v.SY) {
		at := wrap(float64(v.Y+int32(j)*v.DY)*y*li.frequency) + n.yo
		floor := math.Floor(at)
		fy := float32(at - floor)
		cell := int(floor) & 255
		if cell != c.y0 {
			c.y0 = cell
			a, b := int(p[c.ix])+cell, int(p[c.ix+1])+cell
			aa, ab, ba, bb := int(p[a])+c.iz, int(p[a+1])+c.iz, int(p[b])+c.iz, int(p[b+1])+c.iz
			c.hashes = [8]uint8{p[aa], p[ba], p[ab], p[bb], p[aa+1], p[ba+1], p[ab+1], p[bb+1]}
		}
		c.hash(out, li, start, j, fy, fade(fy))
	}
}

// hash adds one place of the column, mixing the gradients that c.hashes stands for.
func (c *column) hash(out []float32, li *layer, start, j int, fy float32, v float32) {
	h := &c.hashes
	x, y, z := c.fx, fy, c.fz
	u, w := c.ux, c.w
	v0 := lerp(u, dot(h[0], x, y, z), dot(h[1], x-1, y, z))
	v1 := lerp(u, dot(h[2], x, y-1, z), dot(h[3], x-1, y-1, z))
	v2 := lerp(u, dot(h[4], x, y, z-1), dot(h[5], x-1, y, z-1))
	v3 := lerp(u, dot(h[6], x, y-1, z-1), dot(h[7], x-1, y-1, z-1))
	out[start+j] += float32(li.amplitude * lerp(w, lerp(v, v0, v1), lerp(v, v2, v3)))
}

// piece is how many places of a column a Blended holds in one while it fills it.
const piece = 512

// Fill writes every place of a volume into out, which holds v.Len() values and is overwritten.
// The value of a place is n.Get(float64(blockX), float64(blockY), float64(blockZ)), bit for bit.
func (n *Blended) Fill(out []float32, v *Volume) {
	var choices, low, up [piece]float32
	sx, sy, sz := int(v.SX), int(v.SY), int(v.SZ)
	for k := range sz {
		z := float64(v.Z+int32(k)*v.DZ) * n.xz
		for i := range sx {
			x := float64(v.X+int32(i)*v.DX) * n.xz
			start := (i*sz + k) * sy
			for j0 := 0; j0 < sy; j0 += piece {
				count := min(piece, sy-j0)
				chosen := choices[:count]
				for j := range count {
					y := float64(v.Y+int32(j0+j)*v.DY) * n.y
					chosen[j] = octaves(n.main[:], x/n.xzFactor, y/n.yFactor, z/n.xzFactor, 0.05) + 0.5
				}
				// the lower noise only for the places whose choice is below one, the upper only for those above none
				if first, last, any := span(chosen, 1, true); any {
					n.column(low[:], n.lower[:], first, last-first+1, j0, x, z, v)
				}
				if first, last, any := span(chosen, 0, false); any {
					n.column(up[:], n.upper[:], first, last-first+1, j0, x, z, v)
				}
				for j, c := range chosen {
					switch {
					case c <= 0:
						out[start+j0+j] = low[j]
					case c >= 1:
						out[start+j0+j] = up[j]
					default:
						out[start+j0+j] = lerp(c, low[j], up[j])
					}
				}
			}
		}
	}
}

// span returns the first and the last place of a column whose choice passes, and whether any does.
// The lower noise passes where the choice is under the limit, the upper where it is over it.
func span(choice []float32, limit float32, lower bool) (first, last int, any bool) {
	first, last, any = -1, -1, false
	for j, c := range choice {
		pass := c < limit
		if !lower {
			pass = c > limit
		}
		if !pass {
			continue
		}
		if !any {
			first = j
			any = true
		}
		last = j
	}
	return first, last, any
}

// column adds a stack of octaves to dst[from:from+count], the places of a column from j0+from on.
func (n *Blended) column(dst []float32, of []*Smeared, from, count, j0 int, x, z float64, v *Volume) {
	for j := range count {
		amplitude := float32(1.0 / (1 << 16))
		y := float64(v.Y+int32(j0+from+j)*v.DY) * n.y
		var sum float32
		for i, s := range of {
			f := math.Ldexp(1, -i)
			sum += float32(amplitude * s.Get(x*f, y*f, z*f))
			amplitude *= 2
		}
		dst[from+j] = sum
	}
}
