package feature

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// step reads one step of a placement. A step turns a place into any number of places,
// calling v.next(i, r, x, y, z) for each, so that what comes later happens for a place
// before the next one is found.
func (b *Book) step(raw json.RawMessage) (step, error) {
	o := open(raw, "type")
	var s step
	switch o.kind {
	case "count":
		s = countStep{count: o.ints("count")}
	case "in_square":
		s = inSquare{}
	case "height_range":
		s = heightStep{height: o.heights("height")}
	case "heightmap":
		s = heightmapStep{kind: o.heightMap("heightmap")}
	case "rarity_filter":
		s = chanceStep{chance: 1 / float32(o.integer("chance", 1))}
	case "random_chance":
		s = chanceStep{chance: float32(o.number("chance", 1))}
	case "biome":
		s = biomeStep{}
	case "block_predicate_filter":
		s = blockFilter{p: b.predicateOf(o, "predicate", nil)}
	case "surface_water_depth_filter":
		s = waterDepth{max: o.integer("max_water_depth", 0)}
	case "surface_relative_threshold_filter":
		rel := surfaceRelative{kind: o.heightMap("heightmap")}
		rel.hasMin = o.has("min_inclusive")
		if rel.hasMin {
			rel.min = o.integer("min_inclusive")
		}
		rel.hasMax = o.has("max_inclusive")
		if rel.hasMax {
			rel.max = o.integer("max_inclusive")
		}
		s = rel
	case "environment_scan":
		dy := int32(1)
		switch dir := o.text("direction_of_search", "up"); dir {
		case "up":
		case "down":
			dy = -1
		default:
			o.fail(fmt.Errorf("environment_scan: the direction %q", dir))
		}
		var allowed predicate
		if o.has("allowed_search_condition") {
			allowed = b.predicateOf(o, "allowed_search_condition", nil)
		}
		s = envScan{target: b.predicateOf(o, "target_condition", nil), allowed: allowed, max: o.integer("max_steps", 0), dy: dy}
	case "offset":
		s = offsetStep{x: o.ints("x", 0), y: o.ints("y", 0), z: o.ints("z", 0)}
	case "cuboid":
		s = cuboidStep{wide: o.ints("xz_size"), tall: o.ints("y_size"), edges: o.flag("include_edges"), inside: o.flag("include_interior")}
	case "randomly_selected":
		var l oneStep
		for _, raw := range o.list("placements") {
			in, err := b.step(raw)
			o.fail(err)
			l = append(l, in)
		}
		if len(l) == 0 {
			o.fail(fmt.Errorf("randomly_selected: nothing to choose from: %w", ErrUnsupported))
		}
		s = l
	case "noise_based_count":
		s = noiseCount{ratio: o.integer("noise_to_count_ratio"), factor: o.number("noise_factor"), offset: o.number("noise_offset", 0)}
	case "noise_threshold_count":
		s = noiseThreshold{level: o.number("noise_level"), below: o.integer("below_noise"), above: o.integer("above_noise")}
	case "count_on_every_layer":
		empty, err := b.Named("air", "cave_air", "void_air", "water", "lava")
		o.fail(err)
		bedrock, _ := b.Named("minecraft:bedrock")
		s = everyLayer{count: o.ints("count"), empty: empty, bedrock: bedrock}
	case "fixed_placement":
		s = fixedPlacement{positions: b.positions(o)}
	default:
		return nil, o.unknown("placement")
	}
	return s, o.end()
}

// positions takes the list of fixed places.
func (b *Book) positions(o *object) (l [][3]int32) {
	for _, raw := range o.list("positions") {
		var p [3]int32
		if err := json.Unmarshal(raw, &p); err != nil {
			o.fail(fmt.Errorf("%s: positions: %w", o.kind, err))
			continue
		}
		l = append(l, p)
	}
	return l
}

// The steps. Each one is a small struct that only knows how to draw and to test.

type (
	countStep struct{ count ints }
	inSquare  struct{}
	// heightStep places at a drawn height.
	heightStep struct{ height heights }
	// heightmapStep places on the height of a map.
	heightmapStep struct{ kind int }
	// chanceStep places when a drawn number passes a limit.
	chanceStep struct{ chance float32 }
	// biomeStep places where the biome of a place lists the feature.
	biomeStep struct{}
	// blockFilter places where a predicate holds.
	blockFilter struct{ p predicate }
	// waterDepth places where the water is not too deep.
	waterDepth struct{ max int32 }
	// surfaceRelative places near the height of a map.
	surfaceRelative struct {
		kind           int
		hasMin, hasMax bool
		min, max       int32
	}
	// envScan walks up or down until a predicate holds.
	envScan struct {
		target, allowed predicate
		max             int32
		dy              int32
	}
	// offsetStep moves by drawn numbers.
	offsetStep struct{ x, y, z ints }
	// oneStep does one of its steps, which a number of its own chooses (measured with 512 blocks of sand in desert wells).
	oneStep []step
	// cuboidStep goes through the places of a box that begins at the place: its sides, and also its edges and what is inside when it is
	// told so (measured with 538 boxes of blocks whose colours tell their order).
	cuboidStep struct {
		wide, tall    ints
		edges, inside bool
	}
	// noiseCount counts places from a noise.
	noiseCount struct {
		ratio          int32
		factor, offset float64
	}
	// noiseThreshold counts places by a noise.
	noiseThreshold struct {
		level        float64
		below, above int32
	}
	// everyLayer walks down the ground of drawn columns.
	everyLayer struct {
		count          ints
		empty, bedrock *Set
	}
	// fixedPlacement places at fixed positions of the chunk.
	fixedPlacement struct{ positions [][3]int32 }
)

func (s countStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	for n := s.count.draw(r); n > 0; n-- {
		v.next(i, r, x, y, z)
	}
}

func (inSquare) each(v *visit, i int, r random.Source, x, y, z int32) {
	v.next(i, r, x+r.IntN(16), y, z+r.IntN(16))
}

func (s heightStep) each(v *visit, i int, r random.Source, x, _, z int32) {
	v.next(i, r, x, s.height.draw(r, v.Area), z)
}

func (s heightmapStep) each(v *visit, i int, r random.Source, x, _, z int32) {
	if h := v.Height(s.kind, x, z); h > v.Bottom {
		v.next(i, r, x, h, z)
	}
}

func (s chanceStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	if r.Float() < s.chance {
		v.next(i, r, x, y, z)
	}
}

func (biomeStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	if v.top == nil { // a mistake of the data: the feature does not know itself
		return
	}
	if v.Lists == nil || v.Lists(v.Biome(x, y, z), v.top) {
		v.next(i, r, x, y, z)
	}
}

func (s blockFilter) each(v *visit, i int, r random.Source, x, y, z int32) {
	if s.p.test(v.Area, x, y, z) {
		v.next(i, r, x, y, z)
	}
}

func (s waterDepth) each(v *visit, i int, r random.Source, x, y, z int32) {
	if v.Height(Surface, x, z)-v.Height(Floor, x, z) <= s.max {
		v.next(i, r, x, y, z)
	}
}

func (s surfaceRelative) each(v *visit, i int, r random.Source, x, y, z int32) {
	at := int64(v.Height(s.kind, x, z))
	if (s.hasMin && at+int64(s.min) > int64(y)) || (s.hasMax && int64(y) > at+int64(s.max)) {
		return
	}
	v.next(i, r, x, y, z)
}

func (s envScan) each(v *visit, i int, r random.Source, x, y, z int32) {
	a := v.Area
	if s.allowed != nil && !s.allowed.test(a, x, y, z) {
		return
	}
	for steps := s.max; steps > 0; steps-- {
		if s.target.test(a, x, y, z) {
			v.next(i, r, x, y, z)
			return
		}
		if y += s.dy; y < a.Bottom || y >= a.Top {
			return
		}
		if s.allowed != nil && !s.allowed.test(a, x, y, z) {
			break
		}
	}
	if s.target.test(a, x, y, z) {
		v.next(i, r, x, y, z)
	}
}

func (s offsetStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	v.next(i, r, x+s.x.draw(r), y+s.y.draw(r), z+s.z.draw(r))
}

func (s oneStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	s[r.IntN(int32(len(s)))].each(v, i, r, x, y, z)
}

func (s cuboidStep) each(v *visit, i int, r random.Source, x, y, z int32) {
	tall := s.tall.draw(r)
	wide, deep := s.wide.draw(r), s.wide.draw(r)
	for dx := range wide {
		for dy := range tall {
			for dz := range deep {
				outer := 0 // of how many pairs of sides it is part
				for _, end := range [3]bool{dx == 0 || dx == wide-1, dy == 0 || dy == tall-1, dz == 0 || dz == deep-1} {
					if end {
						outer++
					}
				}
				if outer == 1 || outer == 0 && s.inside || outer > 1 && s.edges {
					v.next(i, r, x+dx, y+dy, z+dz)
				}
			}
		}
	}
}

func (s noiseCount) each(v *visit, i int, r random.Source, x, y, z int32) {
	n := int32(math.Ceil((float64(climate.Info(float64(x)/s.factor, float64(z)/s.factor)) + s.offset) * float64(s.ratio)))
	for ; n > 0; n-- {
		v.next(i, r, x, y, z)
	}
}

func (s noiseThreshold) each(v *visit, i int, r random.Source, x, y, z int32) {
	n := s.below
	if float64(climate.Info(float64(x)/200, float64(z)/200)) >= s.level {
		n = s.above
	}
	for ; n > 0; n-- {
		v.next(i, r, x, y, z)
	}
}

func (s everyLayer) each(v *visit, i int, r random.Source, x, _, z int32) {
	a := v.Area
	places := a.layerPlaces[:0]
	for layer := int32(0); ; layer++ {
		found := false
		for n := s.count.draw(r); n > 0; n-- {
			px, pz := x+r.IntN(16), z+r.IntN(16)
			c := a.chunk(px, pz)
			if c == nil {
				continue
			}
			col := (pz&15)<<4 | (px & 15)
			py := c.Heights[Blocking][col] // the highest block or fluid
			state := a.Nothing
			if py >= a.Bottom && py < a.Top {
				state = c.States[(py-a.Bottom)<<8|col]
			}
			left := layer
			for h := py; h > a.Bottom; h-- {
				below := c.States[(h-1-a.Bottom)<<8|col]
				// The test that usually fails first comes first: through solid
				// ground the state is rarely empty.
				if s.empty.Has(state) && !s.empty.Has(below) && !s.bedrock.Has(below) {
					if left == 0 {
						places = append(places, [3]int32{px, h, pz})
						found = true
						break
					}
					left--
				}
				state = below
			}
		}
		if !found {
			break
		}
	}
	a.layerPlaces = places
	for _, p := range places {
		v.next(i, r, p[0], p[1], p[2])
	}
}

func (s fixedPlacement) each(v *visit, i int, r random.Source, x, _, z int32) {
	cx, cz := x>>4, z>>4
	for _, p := range s.positions {
		if p[0]>>4 == cx && p[2]>>4 == cz {
			v.next(i, r, p[0], p[1], p[2])
		}
	}
}
