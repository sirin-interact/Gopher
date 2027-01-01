package feature

// Measured with src/measure/e_cho1.py to e_cho6.py, e_chosim.py and e_arms.py of the oracle: 1,444 plants on a bare field, 1,600 among 20 kinds of blocks,
// 576 at the top of the world, and 1,024 places on 20 kinds of ground. Of 27,648 ways to grow only this one agrees with all of them.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["chorus_plant"] = (*Book).chorusPlant }

// The sides of a chorus plant that have an arm.
const (
	armDown = 1 << iota
	armUp
	armNorth // and the other sides as in compass
)

const chorusDepth = 4 // a branch of a branch of a branch of a branch has none of its own

// chorusPlant is a stem that ends in branches, which are stems themselves. Where nothing branches off there is a flower.
type chorusPlant struct {
	plant  [64]State // by arms
	flower State
	is     *Set // the plant with its flowers
	ground *Set // what it stands on
}

func (b *Book) chorusPlant(o *object) (Feature, error) {
	f := &chorusPlant{flower: o.parse(b, "minecraft:chorus_flower[age=5]")}
	s := o.parse(b, "minecraft:chorus_plant")
	var err error
	f.is, err = b.Named("chorus_plant", "chorus_flower")
	o.fail(err)
	f.ground = b.group("supports_chorus_plant", "end_stone")
	if o.err != nil {
		return nil, o.err
	}
	for arms := range f.plant {
		f.plant[arms] = s
		for i, side := range [6]string{"down", "up", "north", "east", "south", "west"} {
			if arms>>i&1 != 0 {
				f.plant[arms] = b.With(f.plant[arms], side, "true")
			}
		}
	}
	return f, o.end()
}

func (f *chorusPlant) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) || !f.ground.Has(a.Get(x, y-1, z)) {
		return false
	}
	arms := armDown
	for i, d := range compass { // plants that stand beside it are no hindrance for the first block
		if f.is.Has(a.Get(x+d[0], y, z+d[1])) {
			arms |= armNorth << i
		}
	}
	f.grow(a, r, x, y, z, 0, arms)
	return true
}

// room reports whether the four places beside one are air, all but that in the direction from.
func room(a *Area, x, y, z int32, from int) bool {
	for i, d := range compass {
		if i != from && !a.IsAir(a.Get(x+d[0], y, z+d[1])) {
			return false
		}
	}
	return true
}

// grow puts a stem on a place, whose own block has some arms already, and everything that grows out of it.
func (f *chorusPlant) grow(a *Area, r random.Source, x, y, z int32, depth, arms int) {
	tall := r.IntN(4) + 1
	if depth == 0 {
		tall++
	}
	for ; tall > 0; tall-- {
		if !room(a, x, y+1, z, -1) { // what is in the way above does not matter, it is replaced
			a.Set(x, y, z, f.plant[arms|f.above(a, x, y, z)])
			return
		}
		if y+1 < a.Top {
			arms |= armUp
		}
		a.Set(x, y, z, f.plant[arms])
		y++
		arms = armDown
	}
	tries := int32(0)
	if depth < chorusDepth {
		tries = r.IntN(4)
		if depth == 0 {
			tries++
		}
	}
	if tries > 0 {
		a.Set(x, y, z, f.plant[arms]) // the branches have to see it
	}
	for range tries {
		way := int(r.IntN(4))
		px, pz := x+compass[way][0], z+compass[way][1]
		back := way ^ 2
		if a.IsAir(a.Get(px, y, pz)) && a.IsAir(a.Get(px, y-1, pz)) && room(a, px, y, pz, back) {
			arms |= armNorth << way
			f.grow(a, r, px, y, pz, depth+1, armNorth<<back)
		}
	}
	if arms == armDown {
		a.Set(x, y, z, f.flower)
	} else {
		a.Set(x, y, z, f.plant[arms|f.above(a, x, y, z)])
	}
}

// above is the arm to a plant that stood over a block before.
func (f *chorusPlant) above(a *Area, x, y, z int32) int {
	if f.is.Has(a.Get(x, y+1, z)) {
		return armUp
	}
	return 0
}
