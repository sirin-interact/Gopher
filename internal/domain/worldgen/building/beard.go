package building

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// near is how far from a structure the land still fits itself to it.
const near = 12

// Beard is what structures add to the density of the land around them, so that they neither float nor get buried, or do get buried. It
// belongs to one goroutine at a time.
//
// The data of the game names this value (minecraft:beardifier), so it was read number by number: jig_beard.py of the oracle makes a land whose
// blocks are the bits of it, and jig34.py to jig40.py find the formulas. Every number of 1.3 million is the same to the last bit, with
// all sums and products in 32 bits.
type Beard struct {
	mounds []mound
	joints []junction
	reach  []Box // where each of them can change something, first the mounds and then the joints, which is also how they are added up
}

// mound is a piece that the land fits itself to.
type mound struct {
	box    Box
	shape  string // terrain_adaptation in the file of the structure
	ground int32  // the first height above the ground that the piece was made for
}

// Set takes over the structures around a chunk and reports whether any of them changes the land. Pieces that follow the ground change
// nothing, but the places where they meet others do.
func (b *Beard) Set(cx, cz int32, starts []*Start) bool {
	b.mounds, b.joints, b.reach = b.mounds[:0], b.joints[:0], b.reach[:0]
	own := Box{cx << 4, math.MinInt32, cz << 4, cx<<4 + 15, math.MaxInt32, cz<<4 + 15}
	for _, s := range starts {
		if !s.adapts() {
			continue
		}
		for _, p := range s.Pieces {
			m := mound{box: p.Box(), shape: s.kind.adapts}
			m.ground = m.box.Y0
			if j, ok := p.(*jigsawPiece); ok {
				for _, k := range j.meets {
					// A joint reaches one block farther than it counts: 12 blocks beside a chunk it is passed over (jig41.py).
					if r := k.reach(); own.meets(Box{r.X0 + 1, r.Y0, r.Z0 + 1, r.X1, r.Y1, r.Z1}) {
						b.joints = append(b.joints, k)
					}
				}
				if !j.element.rigid {
					continue
				}
				m.ground += j.ground
			}
			if r := m.reach(); own.meets(r) {
				b.mounds = append(b.mounds, m)
				b.reach = append(b.reach, r)
			}
		}
	}
	for i := range b.joints {
		b.reach = append(b.reach, b.joints[i].reach())
	}
	return len(b.reach) > 0
}

// reach returns where a mound can change something.
func (m *mound) reach() Box {
	b := &m.box
	r := Box{b.X0 - near + 1, m.ground - near, b.Z0 - near + 1, b.X1 + near - 1, m.ground + near - 1, b.Z1 + near - 1}
	switch m.shape {
	case "beard_box":
		r.Y0, r.Y1 = m.ground-near+1, max(m.ground, b.Y1+near-1)
	case "encapsulate":
		r.Y0, r.Y1 = b.Y0-near+1, b.Y1+near-1
	}
	return r
}

// reach returns where a joint can change something: one block more towards the lower sides, where the table begins.
func (j *junction) reach() Box {
	return Box{j.x - near, j.y - near, j.z - near, j.x + near - 1, j.y + near - 1, j.z + near - 1}
}

// extent returns the box that the places of a volume lie in.
func extent(v *noise.Volume) Box {
	return Box{v.X, v.Y, v.Z, v.X + (v.SX-1)*v.DX, v.Y + (v.SY-1)*v.DY, v.Z + (v.SZ-1)*v.DZ}
}

// Near reports whether anything in a volume may change.
func (b *Beard) Near(v *noise.Volume) bool {
	e := extent(v)
	for i := range b.reach {
		if b.reach[i].meets(e) {
			return true
		}
	}
	return false
}

// Fill writes what is added to the density of each place.
func (b *Beard) Fill(v *noise.Volume, out []float32) {
	clear(out)
	e, t := extent(v), slopes()
	for i := range b.reach {
		r := &b.reach[i]
		if !r.meets(e) {
			continue
		}
		// the places of the volume that lie in reach
		x0, x1 := between(v.X, v.DX, v.SX, r.X0, r.X1)
		y0, y1 := between(v.Y, v.DY, v.SY, r.Y0, r.Y1)
		z0, z1 := between(v.Z, v.DZ, v.SZ, r.Z0, r.Z1)
		for x := x0; x < x1; x++ {
			for z := z0; z < z1; z++ {
				at := v.Index(x, 0, z)
				column := out[at+int(y0) : at+int(y1)]
				if wx, wz, wy := v.X+x*v.DX, v.Z+z*v.DZ, v.Y+y0*v.DY; i < len(b.mounds) {
					b.mounds[i].add(t, column, wx, wy, wz, v.DY)
				} else {
					j := &b.joints[i-len(b.mounds)]
					dx, dz := wx-j.x, wz-j.z
					t.beard(column, dx*dx+dz*dz, wy-j.y, v.DY, 0.4)
				}
			}
		}
	}
}

// between returns which of n places that are step apart, from the first one on, lie between two blocks: from a up to but not b.
func between(first, step, n, low, high int32) (a, b int32) {
	if low > first {
		a = (low - first + step - 1) / step
	}
	if high < first {
		return a, a
	}
	return a, max(a, min(n, (high-first)/step+1))
}

// add adds what a mound changes in a part of a column, from the height y on.
func (m *mound) add(t *slope, column []float32, x, y, z, step int32) {
	b := &m.box
	dx, dz := max(0, b.X0-x, x-b.X1), max(0, b.Z0-z, z-b.Z1)
	s := dx*dx + dz*dz
	switch m.shape {
	case "beard_thin":
		t.beard(column, s, y-m.ground, step, 0.8)
	case "beard_box":
		for i := range column {
			// How strong it is counts from the piece, which begins at the ground. Which way it goes counts from the ground alone.
			if out := max(0, m.ground-y, y-b.Y1); out < near {
				column[i] += float32(t.lift(s, y-m.ground) * t.fade[s*near+out] * 0.8)
			}
			y += step
		}
	case "bury":
		for i := range column {
			up := y - m.ground
			if d := 4*s + up*up; d < int32(len(t.cover)) {
				column[i] += t.cover[d]
			}
			y += step
		}
	case "encapsulate":
		for i := range column {
			out := max(0, b.Y0-y, y-b.Y1)
			if d := s + out*out; d < int32(len(t.cover)) {
				column[i] += float32(t.cover[d] * 0.8)
			}
			y += step
		}
	}
}

// slope has what the land around structures is made of. Squares of distances to the side are its first index.
type slope struct {
	// thin is the value of a beard by height, from near blocks below the ground on: more land below it and less above it.
	thin [farthest * 2 * near]float32
	// fade says how much is left of it at a distance upwards or downwards from a piece.
	fade [farthest * near]float32
	// cover is what buries a place, by four times the square of its distance: 1 at the piece and nothing six blocks away.
	cover [4*6*6 + 1]float32
}

// farthest is one more than the greatest sum of the squares of two distances.
const farthest = 2*near*near + 1

var slopes = sync.OnceValue(func() *slope {
	t := &slope{}
	for s := range int32(farthest) {
		for out := range int32(near) {
			t.fade[s*near+out] = fading(s, float64(out)+0.5)
		}
		for i := range int32(2 * near) {
			up := i - near
			t.thin[s*2*near+i] = t.lift(s, up) * fading(s, float64(up)+0.5)
		}
	}
	for d := range t.cover {
		t.cover[d] = 1 - min(float32(math.Sqrt(float64(d)/4))/6, 1)
	}
	return t
})

func fading(s int32, up float64) float32 {
	return float32(math.Exp(-(float64(s) + float64(up*up)) / 16))
}

// lift returns how steep the land is at a place that is so many blocks above the ground, or below.
func (t *slope) lift(s, up int32) float32 {
	h := float64(up) + 0.5
	return float32(-h * float64(float32(inverseRoot((float64(s)+float64(h*h))/2))) / 2)
}

// beard adds the value of a beard to a part of a column that begins so many blocks above the ground.
func (t *slope) beard(column []float32, s, up, step int32, much float32) {
	row := t.thin[s*2*near:][:2*near]
	for i := range column {
		column[i] += float32(row[up+near] * much)
		up += step
	}
}

// inverseRoot is 1/sqrt(x), up to one part in 570 too small: a first guess from the bits of the number and one step of Newton's way. The
// constant is that of the papers about it. What was read of the game allows for no other way, and for constants within 5e9 of this one.
func inverseRoot(x float64) float64 {
	y := math.Float64frombits(0x5FE6EB50C7B537AA - math.Float64bits(x)>>1)
	return y * (1.5 - float64(float64(float64(0.5*x)*y)*y))
}
