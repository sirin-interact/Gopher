package feature

// PROVENANCE: src/measure/wat_blue*.py with 9,008 places of the labs wat_blue_a to wat_blue_f; not measured: what it returns.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["blue_ice"] = (*Book).blueIce }

// blueIce is a lump that grows from one block at packed ice and water.
type blueIce struct {
	state State
	role  []uint8 // by state, what it is for a lump
}

// What a state can be for blue ice.
const (
	iceWater  = 1 << iota // a lump begins in it or right above it
	iceHold               // a lump begins beside or below it
	iceYields             // a lump takes its place
	iceOwn                // the lump itself
)

// iceTries is how often a lump tries to grow, and iceHighest how far above it does at most. Its depth is one more.
const iceTries, iceHighest, iceDeepest = 200, 4, 5

func (b *Book) blueIce(o *object) (Feature, error) {
	f := &blueIce{role: make([]uint8, len(b.Data.States))}
	for _, k := range []struct {
		role  uint8
		names []string
	}{{iceWater, []string{"water"}}, {iceHold, []string{"packed_ice"}}, {iceYields, []string{"water", "packed_ice", "ice", "air", "cave_air", "void_air"}}, {iceOwn, []string{"blue_ice"}}} {
		set, err := b.Named(k.names...)
		if o.fail(err); err != nil {
			break
		}
		for s := range f.role {
			if set.Has(State(s)) {
				f.role[s] |= k.role
			}
		}
	}
	var err error
	f.state, err = b.Parse("minecraft:blue_ice")
	o.fail(err)
	return f, o.end()
}

// touches reports whether one of the blocks around has a role, or the one below when it counts too.
func (f *blueIce) touches(a *Area, x, y, z int32, role uint8, below bool) bool {
	return f.role[a.Get(x, y+1, z)]&role != 0 || f.role[a.Get(x, y, z-1)]&role != 0 || f.role[a.Get(x, y, z+1)]&role != 0 ||
		f.role[a.Get(x-1, y, z)]&role != 0 || f.role[a.Get(x+1, y, z)]&role != 0 || below && f.role[a.Get(x, y-1, z)]&role != 0
}

func (f *blueIce) Place(a *Area, r random.Source, x, y, z int32) bool {
	if y >= a.SeaLevel || (f.role[a.Get(x, y, z)]|f.role[a.Get(x, y-1, z)])&iceWater == 0 || !f.touches(a, x, y, z, iceHold, false) {
		return false
	}
	a.Set(x, y, z, f.state)
	for range iceTries {
		h := r.IntN(iceHighest+1) - r.IntN(iceDeepest+1)
		wide := int32(3) // and less the deeper it is
		if h < 0 {
			wide += h / 2
		}
		px, pz := x+r.IntN(wide)-r.IntN(wide), z+r.IntN(wide)-r.IntN(wide)
		if f.role[a.Get(px, y+h, pz)]&iceYields != 0 && f.touches(a, px, y+h, pz, iceOwn, true) {
			a.Set(px, y+h, pz, f.state)
		}
	}
	return true
}
