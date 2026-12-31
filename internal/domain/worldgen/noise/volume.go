package noise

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

// Room is the memory for filling volumes. It belongs to one goroutine at a time.
type Room struct {
	steps  []step
	values []float32
}

// take returns memory for so many values, whose content is unknown.
func (r *Room) take(steps, values int) ([]step, []float32) {
	if len(r.steps) < steps {
		r.steps = make([]step, steps)
	}
	if len(r.values) < values {
		r.values = make([]float32, values)
	}
	return r.steps[:steps], r.values[:values]
}

// step is what an octave needs to know about a height. It is the same for all columns of a volume.
type step struct {
	cell    int
	low, up float32 // the place in the cell that the gradients see, and how far it is to the cell above
	fade    float32
}

func (s *step) set(cell int, in, low float32) { *s = step{cell, low, low - 1, fade(in)} }

// shaft is a column of an octave: what all of its places share.
type shaft struct {
	n    *Perlin
	a, b int // the cells of x after the permutation
	z    int
	u, w float32        // the fades of x and z
	part [4][16]float32 // what x and z add to each gradient, at the four corners
}

// move goes to another column.
func (s *shaft) move(n *Perlin, x, z float64) {
	ix, fx := split(wrap(x) + n.xo)
	iz, fz := split(wrap(z) + n.zo)
	s.n, s.a, s.b, s.z = n, int(n.p[ix&511]), int(n.p[(ix+1)&511]), iz
	s.u, s.w = fade(fx), fade(fz)
	corner(&s.part[0], fx, fz)
	corner(&s.part[1], fx-1, fz)
	corner(&s.part[2], fx, fz-1)
	corner(&s.part[3], fx-1, fz-1)
}

func corner(to *[16]float32, x, z float32) {
	*to = [16]float32{x, -x, x, -x, x + z, -x + z, x - z, -x - z, z, z, -z, -z, x, z, -x, -z}
}

// rise is what the height adds to each gradient.
var rise = [16]float32{1, 1, -1, -1, 0, 0, 0, 0, 1, -1, 1, -1, 1, -1, 1, -1}

// add adds the noise times amplitude to each place of a column.
func (s *shaft) add(out []float32, steps []step, amplitude float32) {
	p, u, w := &s.n.p, s.u, s.w
	near, far := [4]*[16]float32{&s.part[0], &s.part[1], &s.part[2], &s.part[3]}, len(steps)
	out = out[:far]
	var c, r [8]float32 // of the eight corners: what x and z add, and what the height is multiplied with
	last := -1
	for j := range steps {
		q := &steps[j]
		if q.cell != last {
			last = q.cell
			a, b := s.a+last, s.b+last
			aa, ab, ba, bb := int(p[a&511])+s.z, int(p[(a+1)&511])+s.z, int(p[b&511])+s.z, int(p[(b+1)&511])+s.z
			h := [8]uint8{p[aa&511], p[ba&511], p[ab&511], p[bb&511], p[(aa+1)&511], p[(ba+1)&511], p[(ab+1)&511], p[(bb+1)&511]}
			c = [8]float32{near[0][h[0]&15], near[1][h[1]&15], near[0][h[2]&15], near[1][h[3]&15], near[2][h[4]&15], near[3][h[5]&15], near[2][h[6]&15], near[3][h[7]&15]}
			r = [8]float32{rise[h[0]&15], rise[h[1]&15], rise[h[2]&15], rise[h[3]&15], rise[h[4]&15], rise[h[5]&15], rise[h[6]&15], rise[h[7]&15]}
		}
		low, up, v := q.low, q.up, q.fade
		v0 := lerp(u, c[0]+float32(r[0]*low), c[1]+float32(r[1]*low))
		v1 := lerp(u, c[2]+float32(r[2]*up), c[3]+float32(r[3]*up))
		v2 := lerp(u, c[4]+float32(r[4]*low), c[5]+float32(r[5]*low))
		v3 := lerp(u, c[6]+float32(r[6]*up), c[7]+float32(r[7]*up))
		out[j] += float32(amplitude * lerp(w, lerp(v, v0, v1), lerp(v, v2, v3)))
	}
}

// Fill writes every place of a volume into out, which holds v.Len() values and is overwritten.
// The value of a place is n.Get(float64(blockX)*xz, float64(blockY)*y, float64(blockZ)*xz), bit for bit.
func (n *Normal) Fill(r *Room, out []float32, v *Volume, xz, y float64) {
	clear(out[:v.Len()])
	if y == 0 {
		n.flat(out, v, xz)
		return
	}
	sy := int(v.SY)
	steps, _ := r.take(sy, 0)
	var s shaft
	for l := range n.layers {
		li := &n.layers[l]
		// The scales are multiplied one after the other, as in Get: together they would round differently.
		for j := range steps {
			cell, in := split(wrap(float64(v.Y+int32(j)*v.DY)*y*li.frequency) + li.noise.yo)
			steps[j].set(cell, in, in)
		}
		start := 0
		for i := range v.SX {
			x := float64(v.X+i*v.DX) * xz * li.frequency
			for k := range v.SZ {
				s.move(li.noise, x, float64(v.Z+k*v.DZ)*xz*li.frequency)
				s.add(out[start:], steps, li.amplitude)
				start += sy
			}
		}
	}
}

// flat fills a volume whose height does not matter.
func (n *Normal) flat(out []float32, v *Volume, xz float64) {
	sy, start := int(v.SY), 0
	for i := range v.SX {
		x := float64(v.X+i*v.DX) * xz
		for k := range v.SZ {
			value := n.Get(x, 0, float64(v.Z+k*v.DZ)*xz)
			column := out[start:][:sy]
			for j := range column {
				column[j] = value
			}
			start += sy
		}
	}
}

// strands are the octaves of one of the three noises in a Blended.
type strands struct {
	of        []*Smeared
	amplitude float32 // of the first, each one after it has twice as much
}

// steps computes the heights of all octaves for a volume. They follow each other octave by octave.
func (s *strands) steps(to []step, v *Volume, y, factor float64) {
	f, i := 1.0, 0
	for _, n := range s.of {
		for j := range v.SY {
			at := float64(v.Y+j*v.DY) * y
			if factor != 1 {
				at /= factor
			}
			to[i].set(n.height(at * f))
			i++
		}
		f /= 2
	}
}

// column writes a part of a column, from the place first on.
func (s *strands) column(out []float32, steps []step, first, sy int, x, z float64) {
	clear(out)
	var c shaft
	f, amplitude := 1.0, s.amplitude
	for i, n := range s.of {
		c.move(&n.Perlin, x*f, z*f)
		c.add(out, steps[i*sy+first:][:len(out)], amplitude)
		f /= 2
		amplitude *= 2
	}
}

// Fill writes every place of a volume into out, which holds v.Len() values and is overwritten.
// The value of a place is n.Get(float64(blockX), float64(blockY), float64(blockZ)), bit for bit.
func (n *Blended) Fill(r *Room, out []float32, v *Volume) {
	const choices = len(n.main)
	sy := int(v.SY)
	steps, values := r.take(sy*(choices+len(n.lower)+len(n.upper)), 2*sy)
	choice, upper := values[:sy], values[sy:]
	main := strands{n.main[:], 0.05}
	low, up := strands{n.lower[:], 1.0 / (1 << 16)}, strands{n.upper[:], 1.0 / (1 << 16)}
	mainSteps, lowSteps, upSteps := steps[:sy*choices], steps[sy*choices:][:sy*len(n.lower)], steps[sy*(choices+len(n.lower)):]
	main.steps(mainSteps, v, n.y, n.yFactor)
	low.steps(lowSteps, v, n.y, 1)
	up.steps(upSteps, v, n.y, 1)
	start := 0
	for i := range v.SX {
		x := float64(v.X+i*v.DX) * n.xz
		for k := range v.SZ {
			z := float64(v.Z+k*v.DZ) * n.xz
			column := out[start:][:sy]
			start += sy
			main.column(choice, mainSteps, 0, sy, x/n.xzFactor, z/n.xzFactor)
			// Each of the two others is computed only from the first to the last place that takes something of it.
			lowFrom, lowTo, upFrom, upTo := sy, 0, sy, 0
			for j := range choice {
				choice[j] += 0.5
				if choice[j] < 1 {
					lowFrom, lowTo = min(lowFrom, j), j+1
				}
				if choice[j] > 0 {
					upFrom, upTo = min(upFrom, j), j+1
				}
			}
			if lowFrom < lowTo {
				low.column(column[lowFrom:lowTo], lowSteps, lowFrom, sy, x, z)
			}
			if upFrom < upTo {
				up.column(upper[upFrom:upTo], upSteps, upFrom, sy, x, z)
			}
			for j, c := range choice {
				switch {
				case c <= 0:
				case c >= 1:
					column[j] = upper[j]
				default:
					column[j] = lerp(c, column[j], upper[j])
				}
			}
		}
	}
}
