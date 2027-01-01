package feature

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// compass are the sides in the order in which numbers choose them: north, east, south and west, by x and z.
var compass = [4][2]int32{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

type (
	// forkingTrunk leans to one side near its top, and often has a branch to another side. Both the lean and the branch of all 324 trees that
	// were looked at were foretold by it.
	forkingTrunk struct{ straightTrunk }
	// darkOakTrunk is four blocks thick, may lean, and has short posts around its top.
	darkOakTrunk struct{ straightTrunk }
	// giantTrunk is four blocks thick and straight. One of the four is a block higher than the others.
	giantTrunk struct{ straightTrunk }
	// giantJungleTrunk has branches of five logs all around its upper half.
	giantJungleTrunk struct{ giantTrunk }
	// bendingTrunk leans to one side at its top and goes on level from there. Leaves belong to every log from a height on.
	bendingTrunk struct {
		straightTrunk
		bare  int32
		level ints
	}
	// fancyTrunk has one branch for each layer of its crown. All 797 branches of 361 trees were where it puts them.
	fancyTrunk struct{ straightTrunk }
)

func (s *forkingTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	t.dirt(a, r, x, y-1, z)
	way := r.IntN(4)
	from, steps := height-r.IntN(4)-1, 3-r.IntN(3)
	px, pz, top := x, z, int32(-1)
	for h := range height {
		if h >= from && steps > 0 {
			px, pz, steps = px+compass[way][0], pz+compass[way][1], steps-1
		}
		if t.log(a, r, px, y+h, pz) {
			top = h + 1
		}
	}
	if top >= 0 {
		a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + top, z: pz, more: 1})
	}
	other := r.IntN(4)
	if other == way {
		return
	}
	h, steps := from-r.IntN(2)-1, 1+r.IntN(3)
	px, pz, top = x, z, -1
	for ; h < height && steps > 0; h, steps = h+1, steps-1 {
		if h < 1 {
			continue
		}
		px, pz = px+compass[other][0], pz+compass[other][1]
		if t.log(a, r, px, y+h, pz) {
			top = h + 1
		}
	}
	if top >= 0 {
		a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + top, z: pz})
	}
}

func (s *darkOakTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	for _, c := range square {
		t.dirt(a, r, x+c[0], y-1, z+c[1])
	}
	way := r.IntN(4)
	from, steps := height-r.IntN(4), 2-r.IntN(3)
	px, pz := x, z
	for h := range height {
		if h >= from && steps > 0 {
			px, pz, steps = px+compass[way][0], pz+compass[way][1], steps-1
		}
		if t.free.Has(a.Get(px, y+h, pz)) {
			t.log(a, r, px, y+h, pz)
			t.log(a, r, px+1, y+h, pz)
			t.log(a, r, px, y+h, pz+1)
			t.log(a, r, px+1, y+h, pz+1)
		}
	}
	top := y + height - 1
	a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: top, z: pz, wide: true})
	for dx := int32(-1); dx <= 2; dx++ {
		for dz := int32(-1); dz <= 2; dz++ {
			if (dx == 0 || dx == 1) && (dz == 0 || dz == 1) || r.IntN(3) > 0 {
				continue
			}
			for k := range r.IntN(3) + 2 {
				t.log(a, r, x+dx, top-1-k, z+dz)
			}
			a.grown.ends = append(a.grown.ends, treeEnd{x: x + dx, y: top, z: z + dz})
		}
	}
}

// square are the four columns of a thick trunk.
var square = [4][2]int32{{0, 0}, {1, 0}, {0, 1}, {1, 1}}

func (s *giantTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	for _, c := range square {
		t.dirt(a, r, x+c[0], y-1, z+c[1])
	}
	for h := range height {
		for i, c := range square {
			if i == 0 || h < height-1 {
				t.log(a, r, x+c[0], y+h, z+c[1])
			}
		}
	}
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + height, z: z, wide: true})
}

func (s *giantJungleTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	s.giantTrunk.grow(t, a, r, height, x, y, z)
	for h := height - 2 - r.IntN(4); h > height/2; h -= 2 + r.IntN(4) {
		way := float64(r.Float() * (math.Pi * 2))
		dx, dz := angle.Cos(way), angle.Sin(way)
		var px, pz int32
		for i := range int32(5) {
			px, pz = int32(1.5+float32(dx*float32(i))), int32(1.5+float32(dz*float32(i)))
			t.log(a, r, x+px, y+h-3+i/2, z+pz)
		}
		a.grown.ends = append(a.grown.ends, treeEnd{x: x + px, y: y + h, z: z + pz, more: -2})
	}
}

func (s *bendingTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	way := compass[r.IntN(4)]
	t.dirt(a, r, x, y-1, z)
	put := func(h int32) {
		t.log(a, r, x, y+h, z)
		if h >= s.bare {
			a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + h, z: z})
		}
	}
	for h := range height {
		if h+2 >= height+r.IntN(2) {
			x, z = x+way[0], z+way[1]
		}
		put(h)
	}
	for range s.level.draw(r) + 1 {
		put(height)
		x, z = x+way[0], z+way[1]
	}
}

// What was measured of fancy trees. Steepness and bare were only narrowed down to 0.3714 to 0.3922 and 0.6 to 0.625: with the one size of
// such trees that there is, every value between puts the same blocks.
const (
	fancyReach     = 0.328 // added to the number that says how long a branch is
	fancySteepness = 0.381 // how far a branch rises on each block away from the trunk
	fancyBare      = 0.618 // share of the height up to which the trunk goes
	fancyLowest    = 0.2   // share of the height below which no branch begins
	fancyLayers    = 0.3   // share of the height below which no layer asks for a branch
)

func (s *fancyTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	h := height + 2
	trunk := int32(float64(h) * fancyBare)
	t.dirt(a, r, x, y-1, z)
	for i := range trunk + 1 {
		t.log(a, r, x, y+i, z)
	}
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + h - 5, z: z})
	for i := trunk + 1; i <= h-5; i++ {
		t.log(a, r, x, y+i, z)
	}
	half := float64(h) / 2
	for l := h - 5; float64(l) >= float64(h)*fancyLayers; l-- {
		q := half*half - (half-float64(l))*(half-float64(l))
		length := 0.5 * math.Sqrt(q) * (float64(r.Float()) + fancyReach)
		way := float64(r.Float()) * 2 * math.Pi
		dx, dz := int32(math.Floor(length*math.Sin(way)+0.5)), int32(math.Floor(length*math.Cos(way)+0.5))
		end := l - 1
		from := int32(float64(end) - math.Sqrt(float64(dx*dx+dz*dz))*fancySteepness)
		if float64(from) < float64(h)*fancyLowest {
			continue
		}
		t.branch(a, r, [3]int32{x, y + from, z}, [3]int32{dx, end - from, dz})
		a.grown.ends = append(a.grown.ends, treeEnd{x: x + dx, y: y + end, z: z + dz})
	}
}

// branch puts logs in a line that goes as far as by says. Each lies along that level direction in which it is further from the beginning, along x
// when both are the same, and stands right above the beginning.
func (t *tree) branch(a *Area, r random.Source, from, by [3]int32) {
	steps := max(by[0], -by[0], by[1], -by[1], by[2], -by[2])
	if steps == 0 {
		return
	}
	at := func(k int, i int32) int32 {
		return from[k] + int32(math.Floor(float64(float32(by[k])/float32(steps)*float32(i))+0.5))
	}
	for i := range steps + 1 {
		x, y, z := at(0, i), at(1, i), at(2, i)
		wide, deep, lies := max(x-from[0], from[0]-x), max(z-from[2], from[2]-z), uint8(1)
		if wide > 0 && wide >= deep {
			lies = 0
		} else if deep > 0 {
			lies = 2
		}
		t.logAlong(a, r, lies, x, y, z)
	}
}

func (b *Book) trunk(o, of *object) trunkShape {
	s := straightTrunk{o.integer("base_height"), o.integer("height_rand_a"), o.integer("height_rand_b")}
	var t trunkShape
	switch o.kind {
	case "straight_trunk_placer":
		t = &s
	case "forking_trunk_placer":
		t = &forkingTrunk{s}
	case "dark_oak_trunk_placer":
		t = &darkOakTrunk{s}
	case "giant_trunk_placer":
		t = &giantTrunk{s}
	case "mega_jungle_trunk_placer":
		t = &giantJungleTrunk{giantTrunk{s}}
	case "bending_trunk_placer":
		t = &bendingTrunk{s, o.integer("min_height_for_leaves", 1), o.ints("bend_length")}
	case "fancy_trunk_placer":
		if s.base != 3 || s.a != 11 || s.b != 0 {
			of.fail(o.unknown("size of fancy trunks"))
		}
		t = &fancyTrunk{s}
	default:
		of.fail(o.unknown("trunk"))
	}
	of.fail(o.end())
	return t
}
