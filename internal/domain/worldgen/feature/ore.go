package feature

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["ore"] = (*Book).ore }

// ore puts a blob into the ground. How blobs look was found from 2400 of them that the game made in a world of solid stone: a row of balls,
// as many as the size says, from one end to the other. The ends lie an eighth of the size to both sides of the place, in a drawn direction,
// each one or two blocks below it or at its height. The balls are thickest in the middle.
type ore struct {
	size    int32
	discard float32 // the chance that a block beside air is left out
	targets []oreTarget
}

type oreTarget struct {
	holds rule
	state State
}

func (b *Book) ore(o *object) (Feature, error) {
	f := &ore{size: o.integer("size"), discard: float32(o.number("discard_chance_on_air_exposure"))}
	for _, raw := range o.list("targets") {
		t := open(raw, "")
		f.targets = append(f.targets, oreTarget{b.ruleOf(t, "target"), b.stateOf(t, "state")})
		o.fail(t.end())
	}
	if f.size < 0 || f.size > maxOre {
		o.fail(ErrUnsupported)
	}
	return f, o.end()
}

const (
	maxOre  = 64
	oreWide = 40 // no blob reaches over a box of so many blocks
)

type ball struct{ x, y, z, r float64 }

// blob is the memory for one of them.
type blob struct {
	balls [maxOre]ball
	seen  [oreWide * oreWide]uint64 // by y and z, a bit for each x
}

func (f *ore) Place(a *Area, r random.Source, x, y, z int32) bool {
	turn := float64(r.Float() * float32(math.Pi))
	reach := float64(f.size) / 8
	dx, dz := math.Sin(turn)*reach, math.Cos(turn)*reach
	y0, y1 := float64(y+r.IntN(3)-2), float64(y+r.IntN(3)-2)
	b := &a.blob
	n := int(f.size)
	for k := range n {
		t := float64(float32(k) / float32(n))
		thick := (math.Sin(math.Pi*t) + 1) * r.Double() * float64(f.size) / 16
		b.balls[k] = ball{float64(x) + dx - 2*dx*t, y0 + (y1-y0)*t, float64(z) + dz - 2*dz*t, (thick + 1) / 2}
	}
	clear(b.seen[:])
	x0, low, z0 := x-oreWide/2, y-oreWide/2, z-oreWide/2
	some := false
	for k := range n {
		c := &b.balls[k]
		xa, xb := int32(math.Floor(c.x-c.r)), int32(math.Floor(c.x+c.r))
		ya, yb := int32(math.Floor(c.y-c.r)), int32(math.Floor(c.y+c.r))
		za, zb := int32(math.Floor(c.z-c.r)), int32(math.Floor(c.z+c.r))
		for px := xa; px <= xb; px++ {
			u := (float64(px) + 0.5 - c.x) / c.r
			if u*u >= 1 {
				continue
			}
			for py := ya; py <= yb; py++ {
				v := (float64(py) + 0.5 - c.y) / c.r
				if u*u+v*v >= 1 {
					continue
				}
				for pz := za; pz <= zb; pz++ {
					w := (float64(pz) + 0.5 - c.z) / c.r
					if u*u+v*v+w*w >= 1 || py < a.Bottom || py >= a.Top {
						continue
					}
					row, bit := &b.seen[(py-low)*oreWide+pz-z0], uint64(1)<<(px-x0)
					if *row&bit != 0 {
						continue
					}
					*row |= bit
					if f.put(a, r, px, py, pz) {
						some = true
					}
				}
			}
		}
	}
	return some
}

// put replaces a block by the first target that fits it.
func (f *ore) put(a *Area, r random.Source, x, y, z int32) bool {
	s := a.Get(x, y, z)
	for i := range f.targets {
		t := &f.targets[i]
		if !t.holds.matches(a, s, y, r) {
			continue
		}
		if f.discard > 0 && (f.discard >= 1 || r.Float() < f.discard) && a.besideAir(x, y, z) {
			continue
		}
		a.Set(x, y, z, t.state)
		return true
	}
	return false
}

func (a *Area) besideAir(x, y, z int32) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if a.IsAir(a.near(x, y, z, side)) {
			return true
		}
	}
	return false
}
