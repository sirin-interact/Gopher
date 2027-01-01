package building

import (
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
)

// near is how far from a structure the land still fits itself to it.
const near = 12

// Beard changes the density around structures, so that they neither float nor get buried, or do get buried. It belongs to one goroutine
// at a time.
type Beard struct {
	pieces    []bearded
	junctions []junction
	reach     []Box // where each of them, first the pieces, can change something
	sum       []float64
}

type bearded struct {
	box    Box
	adapts string
	ground int32 // the height at which it stands
}

// Set takes over the structures around a chunk and reports whether any of them changes the land.
func (b *Beard) Set(cx, cz int32, starts []*Start) bool {
	b.pieces, b.junctions, b.reach = b.pieces[:0], b.junctions[:0], b.reach[:0]
	own := Box{cx<<4 - near, math.MinInt32, cz<<4 - near, cx<<4 + 15 + near, math.MaxInt32, cz<<4 + 15 + near}
	for _, s := range starts {
		if !s.adapts() {
			continue
		}
		for _, p := range s.Pieces {
			box := p.Box()
			if !own.meets(box) {
				continue
			}
			j, ok := p.(*jigsawPiece)
			if !ok {
				b.pieces = append(b.pieces, bearded{box, s.kind.adapts, box.Y0})
				continue
			}
			if j.element.rigid {
				b.pieces = append(b.pieces, bearded{box, s.kind.adapts, box.Y0 + j.ground})
			}
			for _, k := range j.meets {
				if k.x > own.X0 && k.z > own.Z0 && k.x < own.X1 && k.z < own.Z1 {
					b.junctions = append(b.junctions, k)
				}
			}
		}
	}
	for _, p := range b.pieces {
		r := Box{p.box.X0 - near, min(p.box.Y0, p.ground) - near, p.box.Z0 - near, p.box.X1 + near, max(p.box.Y1, p.ground) + near, p.box.Z1 + near}
		if p.adapts == "beard_thin" || p.adapts == "bury" {
			r.Y0, r.Y1 = p.ground-near, p.ground+near
		}
		b.reach = append(b.reach, r)
	}
	for _, j := range b.junctions {
		b.reach = append(b.reach, Box{j.x - near, j.y - near, j.z - near, j.x + near, j.y + near, j.z + near})
	}
	return len(b.reach) > 0
}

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
	if cap(b.sum) < len(out) {
		b.sum = make([]float64, len(out))
	}
	sum, e := b.sum[:len(out)], extent(v)
	clear(sum)
	k := kernel()
	for i := range b.reach {
		if !b.reach[i].meets(e) {
			continue
		}
		at := 0
		for x := v.X; x < v.X+v.SX*v.DX; x += v.DX {
			for z := v.Z; z < v.Z+v.SZ*v.DZ; z += v.DZ {
				for y := v.Y; y < v.Y+v.SY*v.DY; y += v.DY {
					if i < len(b.pieces) {
						sum[at] += b.pieces[i].at(k, x, y, z)
					} else {
						j := &b.junctions[i-len(b.pieces)]
						sum[at] += beard(k, x-j.x, y-j.y, z-j.z, y-j.y) * 0.4
					}
					at++
				}
			}
		}
	}
	for i, s := range sum {
		out[i] = float32(s)
	}
}

func (p *bearded) at(k *[24 * 24 * 24]float32, x, y, z int32) float64 {
	b := &p.box
	dx, dz := max(0, b.X0-x, x-b.X1), max(0, b.Z0-z, z-b.Z1)
	up := y - p.ground
	switch p.adapts {
	case "bury":
		return bury(float64(dx), float64(up)/2, float64(dz))
	case "beard_thin":
		return beard(k, dx, up, dz, up) * 0.8
	case "beard_box":
		return beard(k, dx, max(0, p.ground-y, y-b.Y1), dz, up) * 0.8
	case "encapsulate":
		return bury(float64(dx)/2, float64(max(0, b.Y0-y, y-b.Y1))/2, float64(dz)/2) * 0.8
	}
	return 0
}

// bury is 1 at a piece and 0 six blocks away.
func bury(x, y, z float64) float64 {
	d := math.Sqrt(float64(x*x) + float64(y*y) + float64(z*z))
	return 1 + min(max(d/6, 0), 1)*-1
}

// beard is positive below the ground of a piece and negative above.
func beard(k *[24 * 24 * 24]float32, x, y, z, up int32) float64 {
	i, j, l := x+near, y+near, z+near
	if uint32(i) >= 24 || uint32(j) >= 24 || uint32(l) >= 24 {
		return 0
	}
	h := float64(up) + 0.5
	d := float64(float64(x)*float64(x)) + float64(h*h) + float64(float64(z)*float64(z))
	return -h * inverseRoot(d/2) / 2 * float64(k[(l*24+i)*24+j])
}

// inverseRoot is about 1/sqrt(x), as wrong as in the game.
func inverseRoot(x float64) float64 {
	h := 0.5 * x
	y := math.Float64frombits(uint64(6910469410427058090 - int64(math.Float64bits(x))>>1))
	return y * (1.5 - float64(float64(h*y)*y))
}

// kernel says how much a beard counts at a distance, by z, x and y.
var kernel = sync.OnceValue(func() *[24 * 24 * 24]float32 {
	k := &[24 * 24 * 24]float32{}
	for z := range 24 {
		for x := range 24 {
			for y := range 24 {
				dx, dy, dz := float64(x-near), float64(y-near)+0.5, float64(z-near)
				k[(z*24+x)*24+y] = float32(math.Pow(math.E, -(float64(dx*dx)+float64(dy*dy)+float64(dz*dz))/16))
			}
		}
	}
	return k
})
