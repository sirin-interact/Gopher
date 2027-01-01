package feature

// Measured with src/measure/n_del3.py to n_del8.py of the oracle: 3090 deltas on flat ground, in a world of holes, in ground of six kinds with lava and
// water, with pits of one block, in ground made of every block of the game, and of contents that lie there already. One of 24 readings of what has to
// be around a cell fits (the next one misses 11 of 1583), and one of 60 orders of the cells that are equally far (the next one misses 47 of 529). The
// seven blocks that stay are all there are: each of the 1308 blocks was seen 11 to 43 times where a delta came. Sizes and shifts up to 16 were measured too; where such a
// delta reaches the last row of the nine chunks, the game reads whatever the next chunk holds by then, and here it is nothing.
// The first two numbers are read as one Double, as the second of them alone changes nothing that could be seen.

import (
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["delta_feature"] = (*Book).delta }

// delta turns the top of the ground into a pool, a diamond that is cut off at two sides. Mostly it is made twice, a little shifted, first of the
// block of the edge and then of the contents. Only one layer changes.
type delta struct {
	contents, rim State
	size, shift   ints
	stays         *Set // also the contents, in any state
	air           *Set
}

func (b *Book) delta(o *object) (Feature, error) {
	d := &delta{contents: b.stateOf(o, "contents"), rim: b.stateOf(o, "rim"), size: o.ints("size"), shift: o.ints("rim_size")}
	if o.err != nil {
		return nil, o.err
	}
	d.air = b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
	stays, err := b.Named("bedrock", "chest", "nether_brick_fence", "nether_brick_stairs", "nether_bricks", "nether_wart", "spawner")
	o.fail(err)
	if err == nil {
		d.stays = b.merge(stays, b.Blocks([]registry.ID{b.Block(d.contents)}), func(p, q uint64) uint64 { return p | q })
	}
	return d, o.end()
}

func (d *delta) Place(a *Area, r random.Source, x, y, z int32) bool {
	var shiftX, shiftZ int32
	if r.Double() < 0.9 {
		shiftX, shiftZ = d.shift.draw(r), d.shift.draw(r)
	}
	wide, deep := d.size.draw(r), d.size.draw(r)
	edged := shiftX != 0 && shiftZ != 0 // a shift to one side only moves the pool
	any := false
	// From the middle outwards, as a cell that is the contents already gives nothing further. For the same reason the order of the cells that
	// are equally far counts: from west to east, and the southern one of two first.
	for far := int32(0); far <= max(wide, deep); far++ {
		for dx := -min(far, wide); dx <= min(far, wide); dx++ {
			dz := far - max(dx, -dx)
			if dz > deep {
				continue
			}
			any = d.cell(a, x+dx, y, z+dz, shiftX, shiftZ, edged) || any
			if dz > 0 {
				any = d.cell(a, x+dx, y, z-dz, shiftX, shiftZ, edged) || any
			}
		}
	}
	return any
}

// cell makes one cell of the edge and the one of the contents that belongs to it. It reports whether anything changed.
func (d *delta) cell(a *Area, x, y, z, shiftX, shiftZ int32, edged bool) bool {
	if !d.gives(a, x, y, z) {
		return false
	}
	if edged {
		a.Set(x, y, z, d.rim)
	}
	x, z = x+shiftX, z+shiftZ
	if !d.gives(a, x, y, z) {
		return edged
	}
	a.Set(x, y, z, d.contents)
	return true
}

// gives reports whether a block may become part of the delta: air has to be above it and at no other side.
func (d *delta) gives(a *Area, x, y, z int32) bool {
	if u, v := x&15, z&15; u > 0 && u < 15 && v > 0 && v < 15 && y > a.Bottom && y < a.Top-1 {
		if c := a.chunk(x, z); c != nil { // as mostly, all seven lie in one chunk
			i := int((y-a.Bottom)<<8 | v<<4 | u)
			l := c.States[i-256 : i+257]
			return !d.stays.Has(l[256]) && d.air.Has(l[512]) && !d.air.Has(l[0]) &&
				!d.air.Has(l[240]) && !d.air.Has(l[272]) && !d.air.Has(l[255]) && !d.air.Has(l[257])
		}
	}
	return !d.stays.Has(a.Get(x, y, z)) && d.air.Has(a.Get(x, y+1, z)) && !d.air.Has(a.Get(x, y-1, z)) &&
		!d.air.Has(a.Get(x, y, z-1)) && !d.air.Has(a.Get(x, y, z+1)) && !d.air.Has(a.Get(x-1, y, z)) && !d.air.Has(a.Get(x+1, y, z))
}
