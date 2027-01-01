package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the conditions at the start and the two draws for the height; the 200 tries were measured.
// It has to be derived from measurements anew, see README of the oracle.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["blue_ice"] = (*Book).blueIce }

// blueIce grows from one block at packed ice under water: of 200 tries around it each one that touches it makes it larger. 200 is the only
// number that gives all of 300 lumps.
type blueIce struct {
	state              State
	water, hold, gives *Set
}

const blueIceTries = 200

func (b *Book) blueIce(o *object) (Feature, error) {
	f := &blueIce{}
	var err error
	f.state, err = b.Parse("minecraft:blue_ice")
	o.fail(err)
	f.water, err = b.Named("water")
	o.fail(err)
	f.hold, err = b.Named("packed_ice")
	o.fail(err)
	f.gives, err = b.Named("water", "packed_ice", "ice", "air", "cave_air", "void_air")
	o.fail(err)
	return f, o.end()
}

func (f *blueIce) Place(a *Area, r random.Source, x, y, z int32) bool {
	if y > a.SeaLevel-1 || !f.water.Has(a.Get(x, y, z)) && !f.water.Has(a.Get(x, y-1, z)) {
		return false
	}
	held := false
	for _, s := range allSides {
		held = held || s[1] >= 0 && f.hold.Has(a.Get(x+s[0], y+s[1], z+s[2])) // ice below does not do
	}
	if !held {
		return false
	}
	a.Set(x, y, z, f.state)
	for range blueIceTries {
		dy := r.IntN(5) - r.IntN(6)
		wide := int32(3)
		if dy < 2 {
			wide += dy / 2
		}
		if wide < 1 {
			continue
		}
		px := x + r.IntN(wide) - r.IntN(wide)
		pz := z + r.IntN(wide) - r.IntN(wide)
		if !f.gives.Has(a.Get(px, y+dy, pz)) {
			continue
		}
		for _, s := range allSides {
			if a.Get(px+s[0], y+dy+s[1], pz+s[2]) == f.state {
				a.Set(px, y+dy, pz, f.state)
				break
			}
		}
	}
	return true
}
