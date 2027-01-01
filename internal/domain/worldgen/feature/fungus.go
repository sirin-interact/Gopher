package feature

// Measured with src/measure/n_fun2.py to n_fun19.py of the oracle (the whole rule is n_funlib.py): 3882 fungi on flat ground, in a world of holes with
// lava, up to the top of the world, and among all 1308 blocks of the game. All are the same block by block, as far as enough numbers were written down,
// and take as many numbers. Each limit was seen from both sides, the widest gap is 0.0599 to 0.0621 for the thick stems.
// not measured: a valid_base_block that has more than one state, and snow of more than one layer in the way.

import (
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["huge_fungus"] = (*Book).fungus }

// fungus is a stem with a wide hat around its upper part, which begins with a thin curtain. Vines hang from a hat of nether wart blocks.
type fungus struct {
	base, stem, hat, decor State
	planted                bool      // by a player: never with a thick stem, and as tall as it likes
	gives                  predicate // what the stem takes the place of besides soft
	air, soft              *Set      // soft is what the hat takes the place of, which is air and 27 blocks more
	vine                   State     // or 0 when none hang from this hat
	tips                   [3]State  // the lowest block of a vine, by luck
}

func (b *Book) fungus(o *object) (Feature, error) {
	f := &fungus{base: b.stateOf(o, "valid_base_block"), stem: b.stateOf(o, "stem_state"), hat: b.stateOf(o, "hat_state"), decor: b.stateOf(o, "decor_state"),
		planted: o.flag("planted", false), gives: b.predicateOf(o, "replaceable_blocks", nil)}
	f.air = b.Where(func(s *registry.StateInfo) bool { return s.Flags&registry.Air != 0 })
	f.soft = b.Tag("minecraft:replaceable")
	if wart, err := b.Parse("minecraft:nether_wart_block"); err == nil && o.err == nil && f.hat == wart {
		f.vine, err = b.Parse("minecraft:weeping_vines_plant")
		o.fail(err)
		for i := range f.tips {
			f.tips[i], err = b.Parse("minecraft:weeping_vines[age=" + strconv.Itoa(23+i) + "]")
			o.fail(err)
		}
	}
	return f, o.end()
}

func (f *fungus) Place(a *Area, r random.Source, x, y, z int32) bool {
	if a.Get(x, y-1, z) != f.base {
		return false
	}
	tall := 4 + r.IntN(10)
	if r.IntN(12) == 0 {
		tall *= 2
	}
	if !f.planted && y+tall+1 >= a.Roof {
		return false
	}
	thick := int32(0)
	if !f.planted && r.Float() < 0.06 {
		thick = 1
	}
	a.Set(x, y, z, a.Air) // whatever is there
	for dx := -thick; dx <= thick; dx++ {
		for dz := -thick; dz <= thick; dz++ {
			for h := range tall {
				if (f.soft.Has(a.Get(x+dx, y+h, z+dz)) || f.gives.test(a, x+dx, y+h, z+dz)) && (dx == 0 || dz == 0 || r.Float() < 0.1) {
					a.Set(x+dx, y+h, z+dz, f.stem)
				}
			}
		}
	}
	f.cover(a, r, x, y, z, tall, thick)
	return true
}

// How likely a cell of the hat is decor, the block of the hat if not, and has vines below it then.
type cellChances struct{ decor, hat, vines float32 }

var (
	insideOfHat = cellChances{0.1, 0.2, 0.1}
	edgeOfHat   = cellChances{0.0005, 0.98, 0.07} // also the middle of the highest layer
	cornerOfHat = cellChances{0.01, 0.7, 0.083}
)

// cover puts the hat around the stem, from its lowest layer up to the one above the stem.
func (f *fungus) cover(a *Area, r random.Source, x, y, z, tall, thick int32) {
	deep := min(5+r.IntN(tall/3+1), tall)
	low := tall - deep
	for h := low; h <= tall; h++ {
		wide := 1 + thick
		if h < tall-r.IntN(3) {
			wide++
		}
		if deep > 8 && h < low+4 {
			wide++
		}
		for dx := -wide; dx <= wide; dx++ {
			for dz := -wide; dz <= wide; dz++ {
				was := a.Get(x+dx, y+h, z+dz)
				if !f.soft.Has(was) {
					continue
				}
				if f.planted && !f.air.Has(was) && !f.air.Has(a.Get(x+dx, y+h-1, z+dz)) {
					a.Set(x+dx, y+h, z+dz, a.Air)
				}
				edgeX, edgeZ := dx == wide || dx == -wide, dz == wide || dz == -wide
				if h < low+3 {
					if edgeX || edgeZ {
						f.hang(a, r, x+dx, y+h, z+dz)
					}
					continue
				}
				c := &insideOfHat
				if edgeX && edgeZ {
					c = &cornerOfHat
				} else if edgeX || edgeZ || h == tall {
					c = &edgeOfHat
				}
				if r.Float() < c.decor {
					a.Set(x+dx, y+h, z+dz, f.decor)
				} else if r.Float() < c.hat {
					a.Set(x+dx, y+h, z+dz, f.hat)
					if r.Float() < c.vines { // drawn for every hat
						f.vines(a, r, x+dx, y+h-1, z+dz)
					}
				}
			}
		}
	}
}

// hang puts a block of one of the three lowest layers, where the hat is a curtain: always below it goes on upwards.
func (f *fungus) hang(a *Area, r random.Source, x, y, z int32) {
	if a.Get(x, y-1, z) == f.hat {
		a.Set(x, y, z, f.hat)
	} else if r.Float() < 0.15 {
		a.Set(x, y, z, f.hat)
		if f.vine != 0 && r.IntN(11) == 0 {
			f.vines(a, r, x, y-1, z)
		}
	}
}

// vines hang down as far as there is air. Without any nothing is drawn.
func (f *fungus) vines(a *Area, r random.Source, x, y, z int32) {
	if f.vine == 0 || !f.air.Has(a.Get(x, y, z)) {
		return
	}
	long := 1 + r.IntN(5)
	if r.IntN(7) == 0 {
		long *= 2
	}
	tip := f.tips[r.IntN(3)]
	for ; long > 0 && f.air.Has(a.Get(x, y-1, z)); long-- {
		a.Set(x, y, z, f.vine)
		y--
	}
	a.Set(x, y, z, tip)
}
