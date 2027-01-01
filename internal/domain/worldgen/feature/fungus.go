package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure; height and thickness were read from samples.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["huge_fungus"] = (*Book).fungus }

// fungus is a tree of the nether, with a hat that frays out below. From that of the crimson forest vines hang.
type fungus struct {
	ground, stem, hat, decor State
	gives                    predicate // what the stem takes the place of, besides soft
	soft                     *Set      // what all of it takes the place of
	vine                     State
	ends                     [26]State // the lowest block of a vine by its age
	vines, planted           bool
}

func (b *Book) fungus(o *object) (Feature, error) {
	f := &fungus{gives: b.predicateOf(o, "replaceable_blocks", nil), planted: o.flag("planted", false)}
	for name, to := range map[string]*State{"valid_base_block": &f.ground, "stem_state": &f.stem, "hat_state": &f.hat, "decor_state": &f.decor} {
		s, err := b.state(o.raw(name))
		o.fail(err)
		*to = s
	}
	wart, vine := o.parse(b, "minecraft:nether_wart_block"), o.parse(b, "minecraft:weeping_vines")
	f.vine = o.parse(b, "minecraft:weeping_vines_plant")
	if o.err != nil {
		return nil, o.err
	}
	if f.planted {
		o.fail(o.unknown("one that a player has planted")) // no biome has it
	}
	f.soft = b.Tag("minecraft:replaceable")
	f.vines = b.Block(f.hat) == b.Block(wart)
	for i := range f.ends {
		f.ends[i] = b.With(vine, "age", strconv.Itoa(i))
	}
	return f, o.end()
}

func (f *fungus) Place(a *Area, r random.Source, x, y, z int32) bool {
	if a.Block(a.Get(x, y-1, z)) != a.Block(f.ground) {
		return false
	}
	height := r.IntN(10) + 4
	if r.IntN(12) == 0 {
		height *= 2
	}
	if y+height+1 >= a.Roof {
		return false
	}
	thick := int32(0)
	if r.Float() < 0.06 {
		thick = 1
	}
	a.Set(x, y, z, a.Air)
	for dx := -thick; dx <= thick; dx++ {
		for dz := -thick; dz <= thick; dz++ {
			corner := thick > 0 && dx != 0 && dz != 0
			for h := range height {
				if f.soft.Has(a.Get(x+dx, y+h, z+dz)) || f.gives.test(a, x+dx, y+h, z+dz) {
					if !corner || r.Float() < 0.1 {
						a.Set(x+dx, y+h, z+dz, f.stem)
					}
				}
			}
		}
	}
	tall := min(r.IntN(1+height/3)+5, height)
	low := height - tall
	for h := low; h <= height; h++ {
		wide := int32(1)
		if h < height-r.IntN(3) {
			wide = 2
		}
		if tall > 8 && h < low+4 {
			wide = 3
		}
		wide += thick
		for dx := -wide; dx <= wide; dx++ {
			for dz := -wide; dz <= wide; dz++ {
				rimX, rimZ := dx == -wide || dx == wide, dz == -wide || dz == wide
				inside := !rimX && !rimZ && h != height
				px, py, pz := x+dx, y+h, z+dz
				if !f.soft.Has(a.Get(px, py, pz)) {
					continue
				}
				switch {
				case h < low+3:
					if !inside {
						f.fray(a, r, px, py, pz)
					}
				case inside:
					f.fill(a, r, px, py, pz, 0.1, 0.2, 0.1)
				case rimX && rimZ:
					f.fill(a, r, px, py, pz, 0.01, 0.7, 0.083)
				default:
					f.fill(a, r, px, py, pz, 0.0005, 0.98, 0.07)
				}
			}
		}
	}
	return true
}

// fray goes on below the hat, and seldom begins anew.
func (f *fungus) fray(a *Area, r random.Source, x, y, z int32) {
	if a.Block(a.Get(x, y-1, z)) == a.Block(f.hat) {
		a.Set(x, y, z, f.hat)
	} else if r.Float() < 0.15 {
		a.Set(x, y, z, f.hat)
		if f.vines && r.IntN(11) == 0 {
			f.hang(a, r, x, y, z)
		}
	}
}

func (f *fungus) fill(a *Area, r random.Source, x, y, z int32, decor, hat, vines float32) {
	if r.Float() < decor {
		a.Set(x, y, z, f.decor)
	} else if r.Float() < hat {
		a.Set(x, y, z, f.hat)
		if !f.vines {
			vines = 0
		}
		if r.Float() < vines {
			f.hang(a, r, x, y, z)
		}
	}
}

func (f *fungus) hang(a *Area, r random.Source, x, y, z int32) {
	y--
	if !a.IsAir(a.Get(x, y, z)) {
		return
	}
	long := r.IntN(5) + 1
	if r.IntN(7) == 0 {
		long *= 2
	}
	for i := int32(0); i <= long; i++ {
		if a.IsAir(a.Get(x, y, z)) {
			if i == long || !a.IsAir(a.Get(x, y-1, z)) {
				a.Set(x, y, z, f.ends[random.Between(r, 23, 25)])
				return
			}
			a.Set(x, y, z, f.vine)
		}
		y--
	}
}
