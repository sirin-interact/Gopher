package feature

// PROVENANCE: not clean. Written from what its author remembered of the game and then compared with samples: the whole procedure; its constants stand in the data files of 1.21.11.
// It has to be derived from measurements anew, see README of the oracle.

import (
	"math"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["geode"] = (*Book).geode }

// geode is a hollow with layers around it. How near a place is to some points together says which layer it is in. What newer files leave out
// stands in those of 1.21.11; the shape agrees with 441 geodes in solid stone.
type geode struct {
	filling, inner, other, middle, outer provider
	crystals                             [][6]State // by facing, in the order of allSides, dry; wet ones follow from the block there
	invalid, keep                        *Set
	tooMany                              int32
	reach                                [4]float64 // of the filling and of the three layers
	crackChance                          float32
	crackSize                            float64
	crackOffset                          int32
	wall, points, offset                 ints
	wallMost                             int32
	otherChance, crystalChance           float64
	onlyAtOther                          bool
	least, most                          int32
	rough                                float64
	roughness                            atomic.Pointer[seededNoise]
	watered                              [2][]State
	water                                *Set
}

func (b *Book) geode(o *object) (Feature, error) {
	g := &geode{tooMany: o.integer("invalid_blocks_threshold"), wall: o.ints("outer_wall_distance"), points: intUniform{3, 4}, offset: intUniform{1, 2},
		otherChance: o.number("use_alternate_layer0_chance", 0), crystalChance: o.number("use_potential_placements_chance", 0.35), onlyAtOther: o.flag("placements_require_layer0_alternate", true),
		least: o.integer("min_gen_offset", -16), most: o.integer("max_gen_offset", 16), rough: o.number("noise_multiplier", 0.05)}
	if o.has("distribution_points") {
		g.points = o.ints("distribution_points")
	}
	if o.has("point_offset") {
		g.offset = o.ints("point_offset")
	}
	l := open(o.raw("blocks"), "")
	g.filling, g.inner, g.other = b.providerOf(l, "filling_provider"), b.providerOf(l, "inner_layer_provider"), b.providerOf(l, "alternate_inner_layer_provider")
	g.middle, g.outer = b.providerOf(l, "middle_layer_provider"), b.providerOf(l, "outer_layer_provider")
	for _, raw := range l.list("inner_placements") {
		s, err := b.state(raw)
		l.fail(err)
		var all [6]State
		for i, name := range [6]string{"down", "up", "north", "south", "west", "east"} {
			if err == nil {
				all[i] = b.With(s, "facing", name)
			}
		}
		g.crystals = append(g.crystals, all)
	}
	var err error
	g.invalid, err = b.NamedIn(l.raw("invalid_blocks"))
	l.fail(err)
	g.keep, err = b.NamedIn(l.raw("cannot_replace"))
	l.fail(err)
	o.fail(l.end())
	l = open(o.raw("layers"), "")
	g.reach = [4]float64{l.number("filling", 1.7), l.number("inner_layer", 2.2), l.number("middle_layer", 3.2), l.number("outer_layer", 4.2)}
	o.fail(l.end())
	l = open(o.raw("crack"), "")
	g.crackChance, g.crackSize, g.crackOffset = float32(l.number("generate_crack_chance", 1)), l.number("base_crack_size", 2), l.integer("crack_point_offset", 2)
	o.fail(l.end())
	if u, ok := g.wall.(intUniform); ok {
		g.wallMost = u.max
	} else {
		o.fail(o.unknown("other forms of outer_wall_distance"))
	}
	g.water, err = b.Named("water")
	o.fail(err)
	if o.err == nil {
		g.watered = b.waterlogged()
	}
	return g, o.end()
}

// geodeNoise makes the layers rough.
var geodeNoise = noise.Params{BaseAmplitude: 0.955388882960065, BaseOctave: -4, Modifiers: []float64{1}}

type geodePoint struct{ x, y, z, by int32 }

func (g *geode) Place(a *Area, r random.Source, x, y, z int32) bool {
	n := g.points.draw(r)
	rough := g.noiseOf(a.Seed)
	thin := float64(n) / float64(g.wallMost)
	filling := 1 / math.Sqrt(g.reach[0])
	inner, middle, outer := 1/math.Sqrt(g.reach[1]+thin), 1/math.Sqrt(g.reach[2]+thin), 1/math.Sqrt(g.reach[3]+thin)
	crack := r.Double() / 2
	if n > 3 {
		crack += thin
	}
	crack = 1 / math.Sqrt(g.crackSize+crack)
	cracked := r.Float() < g.crackChance
	var few [8]geodePoint
	points := few[:0]
	bad := int32(0)
	for range n {
		p := geodePoint{x: x + g.wall.draw(r), y: y + g.wall.draw(r), z: z + g.wall.draw(r)}
		if b := a.Get(p.x, p.y, p.z); a.IsAir(b) || g.invalid.Has(b) {
			if bad++; bad > g.tooMany {
				return false
			}
		}
		p.by = g.offset.draw(r)
		points = append(points, p)
	}
	var cracks [3]geodePoint
	if cracked {
		side, far := r.IntN(4), n*2+1
		for i := range cracks {
			c := &cracks[i]
			c.y = y + [3]int32{7, 5, 1}[i]
			c.x, c.z = x, z
			if side == 0 || side == 2 {
				c.x += far
			}
			if side == 1 || side == 2 {
				c.z += far
			}
		}
	}
	places := a.grown.patch[:0]
	for pz := z + g.least; pz <= z+g.most; pz++ {
		for py := y + g.least; py <= y+g.most; py++ {
			for px := x + g.least; px <= x+g.most; px++ {
				more := float64(rough.Get(float64(px), float64(py), float64(pz))) * g.rough
				near, split := 0.0, 0.0
				for _, p := range points {
					near += 1/math.Sqrt(squares(px-p.x, py-p.y, pz-p.z)+float64(p.by)) + more
				}
				if cracked {
					for _, c := range cracks {
						split += 1/math.Sqrt(squares(px-c.x, py-c.y, pz-c.z)+float64(g.crackOffset)) + more
					}
				}
				if near < outer {
					continue
				}
				switch {
				case cracked && split >= crack && near < filling:
					g.set(a, r, px, py, pz, nil)
				case near >= filling:
					g.set(a, r, px, py, pz, g.filling)
				case near >= inner:
					other := float64(r.Float()) < g.otherChance
					if other {
						g.set(a, r, px, py, pz, g.other)
					} else {
						g.set(a, r, px, py, pz, g.inner)
					}
					if (!g.onlyAtOther || other) && float64(r.Float()) < g.crystalChance {
						places = append(places, [3]int32{px, py, pz})
					}
				case near >= middle:
					g.set(a, r, px, py, pz, g.middle)
				default:
					g.set(a, r, px, py, pz, g.outer)
				}
			}
		}
	}
	a.grown.patch = places
	for _, p := range places {
		kind := &g.crystals[r.IntN(int32(len(g.crystals)))]
		for i, side := range allSides {
			px, py, pz := p[0]+side[0], p[1]+side[1], p[2]+side[2]
			b := a.Get(px, py, pz)
			wet := g.water.Has(b) && a.Fluid(b).Source
			if !wet && !a.IsAir(b) {
				continue
			}
			s := kind[i]
			if w := g.watered[wetness(wet)][s]; w != 0 {
				s = w
			}
			if !g.keep.Has(b) {
				a.Set(px, py, pz, s)
			}
			break
		}
	}
	return true
}

func wetness(wet bool) int {
	if wet {
		return 1
	}
	return 0
}

// set puts a block of a layer, or air where the geode is split.
func (g *geode) set(a *Area, r random.Source, x, y, z int32, of provider) {
	s := a.Air
	if of != nil {
		s, _ = of.at(a, r, x, y, z)
	}
	if !g.keep.Has(a.Get(x, y, z)) {
		a.Set(x, y, z, s)
	}
}

// noiseOf returns the noise of a world. All chunks of a world ask for the same.
func (g *geode) noiseOf(seed int64) *noise.Normal {
	if n := g.roughness.Load(); n != nil && n.seed == seed {
		return n.of
	}
	n := &seededNoise{seed, noise.NewNormal(random.NewLegacy(seed), geodeNoise)}
	g.roughness.Store(n)
	return n.of
}

type seededNoise struct {
	seed int64
	of   *noise.Normal
}

func squares(x, y, z int32) float64 { return float64(x*x + y*y + z*z) }
