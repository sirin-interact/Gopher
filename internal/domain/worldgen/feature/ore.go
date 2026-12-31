package feature

import (
	"math"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["ore"] = (*Book).ore
	kinds["scattered_ore"] = (*Book).scattered
}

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

// scattered puts single blocks around a place, each a little further away than the one before. The places of all 3312 blocks of such ores in
// a world for experiments were foretold by it.
type scattered struct{ ore }

func (b *Book) scattered(o *object) (Feature, error) {
	f, err := b.ore(o)
	if err != nil {
		return nil, err
	}
	return &scattered{*f.(*ore)}, nil
}

func (f *scattered) Place(a *Area, r random.Source, x, y, z int32) bool {
	for k := range r.IntN(f.size + 1) {
		far := float32(min(k, 7))
		off := func() int32 { return int32(math.Floor(float64((r.Float()-r.Float())*far) + 0.5)) }
		px := x + off()
		py := y + off()
		pz := z + off()
		if py >= a.Bottom && py < a.Top {
			f.put(a, r, px, py, pz)
		}
	}
	return true
}

// reachesGround reports whether a box around the blob comes down to the ground somewhere. If not, the game draws no more numbers. The box is as
// long as the row and as thick as the thickest ball, rounded up; of 288 other boxes none fits what the game did.
func (f *ore) reachesGround(a *Area, x, y, z int32) bool {
	thick := (f.size + 8 + 15) / 16 // half of (2*size/16 + 1), rounded up
	reach := (f.size+7)/8 + thick
	for pz := z - reach; pz < z+reach; pz++ {
		for px := x - reach; px < x+reach; px++ {
			if y-2-thick <= a.Height(FloorOfGround, px, pz) {
				return true
			}
		}
	}
	return false
}

const (
	maxOre  = 64
	oreWide = 40 // no blob reaches over a box of so many blocks
)

type ball struct{ x, y, z, r float64 }

// blob is the memory for one of them.
type blob struct {
	balls   [maxOre]ball
	columns [oreWide * oreWide]uint64 // by x and z, a bit for each y
}

func (f *ore) Place(a *Area, r random.Source, x, y, z int32) bool {
	turn := float64(r.Float() * float32(math.Pi))
	reach := float64(f.size) / 8
	dx, dz := math.Sin(turn)*reach, math.Cos(turn)*reach
	y0, y1 := float64(y+r.IntN(3)-2), float64(y+r.IntN(3)-2)
	if !f.reachesGround(a, x, y, z) {
		return false
	}
	b := &a.blob
	n := int(f.size)
	x0, low, z0 := x-oreWide/2, y-oreWide/2, z-oreWide/2
	xa, xb, za, zb := int32(oreWide), int32(-1), int32(oreWide), int32(-1) // the columns that have something
	for k := range n {
		t := float32(k) / float32(n)
		thick := float64(angle.Sin(float64(float32(math.Pi)*t))+1) * r.Double() * float64(f.size) / 16
		c := ball{float64(x) + dx - 2*dx*float64(t), y0 + (y1-y0)*float64(t), float64(z) + dz - 2*dz*float64(t), (thick + 1) / 2}
		pa, pb := int32(math.Floor(c.x-c.r))-x0, int32(math.Floor(c.x+c.r))-x0
		qa, qb := int32(math.Floor(c.z-c.r))-z0, int32(math.Floor(c.z+c.r))-z0
		xa, xb, za, zb = min(xa, pa), max(xb, pb), min(za, qa), max(zb, qb)
		ya, yb := int32(math.Floor(c.y-c.r)), int32(math.Floor(c.y+c.r))
		for p := pa; p <= pb; p++ {
			u := (float64(p+x0) + 0.5 - c.x) / c.r
			u *= u
			if u >= 1 {
				continue
			}
			for q := qa; q <= qb; q++ {
				w := (float64(q+z0) + 0.5 - c.z) / c.r
				w *= w
				inside := func(h int32) bool { v := (float64(h) + 0.5 - c.y) / c.r; return u+v*v+w < 1 }
				lo, hi := ya, yb
				for lo <= hi && !inside(lo) {
					lo++
				}
				for hi > lo && !inside(hi) {
					hi--
				}
				if lo <= hi {
					b.columns[p*oreWide+q] |= (1<<(hi-lo+1) - 1) << (lo - low)
				}
			}
		}
	}
	// the game looks at the blocks by x, z and y. That matters where a number decides about blocks beside air
	some := false
	for p := xa; p <= xb; p++ {
		for q := za; q <= zb; q++ {
			at := &b.columns[p*oreWide+q]
			for left := *at; left != 0; left &= left - 1 {
				if h := low + int32(bits.TrailingZeros64(left)); h >= a.Bottom && h < a.Top && f.put(a, r, p+x0, h, q+z0) {
					some = true
				}
			}
			*at = 0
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
