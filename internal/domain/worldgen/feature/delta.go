package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure; what it leaves alone was measured.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["delta_feature"] = (*Book).delta }

// delta is a pool like a diamond, often with a rim on two of its sides.
type delta struct {
	pool, rim     State
	size, rimSize ints
	keep          *Set
}

func (b *Book) delta(o *object) (Feature, error) {
	f := &delta{size: o.ints("size"), rimSize: o.ints("rim_size")}
	var err error
	f.pool, err = b.state(o.raw("contents"))
	o.fail(err)
	f.rim, err = b.state(o.raw("rim"))
	o.fail(err)
	// Of 28 kinds of blocks that lay in the way these stayed. Not measured: whether nether wart does, which no delta could reach.
	f.keep, err = b.Named("bedrock", "nether_bricks", "nether_brick_fence", "nether_brick_stairs", "chest", "spawner")
	o.fail(err)
	return f, o.end()
}

func (f *delta) Place(a *Area, r random.Source, x, y, z int32) bool {
	rimX, rimZ := int32(0), int32(0)
	if r.Double() < 0.9 {
		rimX, rimZ = f.rimSize.draw(r), f.rimSize.draw(r)
	}
	wide, deep := f.size.draw(r), f.size.draw(r)
	most := max(wide, deep)
	some := false
	for far := int32(0); far <= most; far++ {
		for dx := -min(far, wide); dx <= min(far, wide); dx++ {
			left := far - max(dx, -dx)
			if left > deep {
				continue
			}
			for _, dz := range [2]int32{left, -left} {
				if f.open(a, x+dx, y, z+dz) {
					if rimX != 0 && rimZ != 0 {
						a.Set(x+dx, y, z+dz, f.rim)
						some = true
					}
					if f.open(a, x+dx+rimX, y, z+dz+rimZ) {
						a.Set(x+dx+rimX, y, z+dz+rimZ, f.pool)
						some = true
					}
				}
				if left == 0 {
					break
				}
			}
		}
	}
	return some
}

// open reports whether a block may become part of the pool: only its top may be open.
func (f *delta) open(a *Area, x, y, z int32) bool {
	b := a.Get(x, y, z)
	if a.Block(b) == a.Block(f.pool) || f.keep.Has(b) {
		return false
	}
	for i, s := range allSides {
		if a.IsAir(a.Get(x+s[0], y+s[1], z+s[2])) != (i == 1) {
			return false
		}
	}
	return true
}
