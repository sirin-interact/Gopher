package feature

import (
	"fmt"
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
	// cherryTrunk has one branch, two that go opposite ways, or these and a top of its own.
	cherryTrunk struct {
		straightTrunk
		branches, length, end ints
		low, high             int32 // where a branch begins, from the top
	}
	// poplarTrunk has some short branches where its leaves begin, and four more, as long as the crown is wide, in the middle of them.
	poplarTrunk struct {
		straightTrunk
		branches ints
		above    int32
	}
	// mangroveTrunk may have a branch at each log, which goes out and up at once.
	mangroveTrunk struct {
		straightTrunk
		steps, length ints
		chance        float32
		through       *Set // what the trunk goes through besides what gives way to every tree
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
		if b := a.Get(px, y+h, pz); a.IsAir(b) || a.steps.of[b] > 0 { // all else in this corner, even litter, keeps the whole layer away (pale_dark.py)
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

func (s *cherryTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	t.dirt(a, r, x, y-1, z)
	first := max(height-1+random.Between(r, s.low, s.high), 0)
	second := max(height-1+random.Between(r, s.low, s.high-1), 0)
	if second >= first {
		second++
	}
	n := s.branches.draw(r)
	top := first + 1
	switch {
	case n >= 3:
		top = height
	case n == 2:
		top = max(first, second) + 1
	}
	for h := range top {
		t.log(a, r, x, y+h, z)
	}
	if n >= 3 {
		a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + top, z: z})
	}
	way := r.IntN(4)
	s.branch(t, a, r, height, x, y, z, compass[way], first, first < top-1)
	if n >= 2 {
		s.branch(t, a, r, height, x, y, z, compass[(way+2)%4], second, second < top-1)
	}
}

// branch goes out for a block, or for two below the top of the trunk, and from there out and up by chance until it is at its end.
func (s *cherryTrunk) branch(t *tree, a *Area, r random.Source, height, x, y, z int32, way [2]int32, from int32, below bool) {
	end := height - 1 + s.end.draw(r)
	left := s.length.draw(r)
	lies, free := uint8(0), int32(1)
	if way[1] != 0 {
		lies = 2
	}
	if below {
		left, free = left+1, 2
	}
	h := from
	for range free {
		x, z, left = x+way[0], z+way[1], left-1
		t.logAlong(a, r, lies, x, y+h, z)
	}
	for left > 0 || h != end {
		up := end - h
		if up < 0 {
			up = -up
		}
		if r.Float() < float32(up)/float32(up+left) {
			if h < end {
				h++
			} else {
				h--
			}
			t.logAlong(a, r, 1, x, y+h, z)
		} else {
			x, z, left = x+way[0], z+way[1], left-1
			t.logAlong(a, r, lies, x, y+h, z)
		}
	}
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + end + 1, z: z})
}

func (s *mangroveTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	for h := range height {
		if t.log(a, r, x, y+h, z) && h < height-1 && r.Float() < s.chance {
			way := compass[r.IntN(4)]
			s.length.draw(r)
			s.length.draw(r)
			steps := min(s.steps.draw(r), height)
			px, pz, top := x, z, int32(-1)
			for k := int32(1); k < steps; k++ {
				px, pz = px+way[0], pz+way[1]
				if t.log(a, r, px, y+h+k, pz) {
					top = h + k
				}
				a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + h + k, z: pz})
			}
			if top >= 0 {
				a.grown.ends = append(a.grown.ends, treeEnd{x: px, y: y + top + 1, z: pz}, treeEnd{x: px, y: y + top - 1, z: pz})
			}
		}
	}
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + height, z: z})
}

// allSides are the six sides in the order in which poplars shuffle them.
var allSides = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

func (s *poplarTrunk) grow(t *tree, a *Area, r random.Source, height, x, y, z int32) {
	t.dirt(a, r, x, y-1, z)
	low := height - 1 - s.above
	for h := range height {
		t.log(a, r, x, y+h, z)
		sides := allSides
		random.Shuffle(r, sides[:])
		if h != low {
			continue
		}
		left := s.branches.draw(r)
		for _, d := range sides {
			if d[1] == 0 && left > 0 {
				left--
				t.logAlong(a, r, axisOf(d), x+d[0], y+h, z+d[2])
			}
		}
	}
	logs, trunk := len(a.grown.logs), len(a.grown.trunk)
	if middle := low + a.grown.crown - 3; a.grown.wide > 5 {
		for _, d := range allSides[2:] {
			for k := range a.grown.wide - 5 {
				t.logAlong(a, r, axisOf(d), x+d[0]*(k+1), y+middle, z+d[2]*(k+1))
			}
		}
	}
	a.grown.dressed = append(a.grown.dressed, a.grown.logs[logs:]...)        // they belong to the tree, but
	a.grown.logs, a.grown.trunk = a.grown.logs[:logs], a.grown.trunk[:trunk] // leaves do not count their way to these
	a.grown.ends = append(a.grown.ends, treeEnd{x: x, y: y + low, z: z})
}

// axisOf returns the axis of a side, as logAlong wants it.
func axisOf(side [3]int32) uint8 {
	switch {
	case side[0] != 0:
		return 0
	case side[1] != 0:
		return 1
	}
	return 2
}

// What was measured of fancy trees. Steepness and bare were only narrowed down to 0.3714 to 0.3922 and 0.6 to 0.625: with the one size of
// such trees that there is, every value between puts the same blocks.
const (
	fancyReach     = 0.328 // added to the number that says how long a branch is
	fancySteepness = 0.381 // how far a branch rises on each block away from the trunk
	fancyBare      = 0.618 // share of the height up to which the trunk goes
	fancyLowest    = 0.2   // share of the height below which no branch begins
	fancyLayers    = 0.3   // share of the height below which no layer asks for a branch
	fancyAbove     = 5     // blocks above the end of a branch that have to be free, as its whole way has to be (labs pale_fancy and pale_trunk, 1100 trees)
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
		dx, dz := int32(math.Floor(length*random.Sine(way)+0.5)), int32(math.Floor(length*random.Cosine(way)+0.5))
		end := l - 1
		from := int32(float64(y+end)-math.Sqrt(float64(dx*dx+dz*dz))*fancySteepness) - y // towards 0, which lies above the trees of the deep
		if float64(from) < float64(h)*fancyLowest {
			continue
		}
		at, by := [3]int32{x, y + from, z}, [3]int32{dx, end - from, dz}
		if !t.open(a, at, by) || !t.open(a, [3]int32{x + dx, y + end, z + dz}, [3]int32{0, fancyAbove, 0}) {
			continue
		}
		t.branch(a, r, at, by)
		a.grown.ends = append(a.grown.ends, treeEnd{x: x + dx, y: y + end, z: z + dz})
	}
}

// line is a row of blocks from one to another. It has a block for every step along the longest of its three ways.
type line struct {
	from, by [3]int32
	steps    int32
}

func lineOf(from, by [3]int32) line {
	return line{from, by, max(by[0], -by[0], by[1], -by[1], by[2], -by[2])}
}

func (l *line) at(i int32) (x, y, z int32) {
	along := func(k int) int32 {
		return l.from[k] + int32(math.Floor(float64(float32(l.by[k])/float32(l.steps)*float32(i))+0.5))
	}
	return along(0), along(1), along(2)
}

// open says whether nothing stands in a line but what gives way to trees, and logs.
func (t *tree) open(a *Area, from, by [3]int32) bool {
	l := lineOf(from, by)
	if l.steps == 0 {
		return true
	}
	for i := range l.steps + 1 {
		if b := a.Get(l.at(i)); !t.passes.Has(b) && !t.logs.Has(b) {
			return false
		}
	}
	return true
}

// branch puts logs in a line that goes as far as by says. Each lies along that level direction in which it is further from the beginning, along x
// when both are the same, and stands right above the beginning.
func (t *tree) branch(a *Area, r random.Source, from, by [3]int32) {
	l := lineOf(from, by)
	if l.steps == 0 {
		return
	}
	for i := range l.steps + 1 {
		x, y, z := l.at(i)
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
	s := straightTrunk{o.size("base_height"), o.size("height_rand_a"), o.size("height_rand_b")}
	if s.a < 0 || s.b < 0 {
		o.fail(fmt.Errorf("%s: height_rand below 0", o.kind))
	}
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
	case "cherry_trunk_placer":
		c := &cherryTrunk{straightTrunk: s, branches: o.ints("branch_count"), length: o.ints("branch_horizontal_length"), end: o.ints("branch_end_offset_from_top")}
		from := open(o.raw("branch_start_offset_from_top"), "")
		c.low, c.high = from.integer("min_inclusive"), from.integer("max_inclusive")
		of.fail(from.end())
		t = c
	case "poplar_trunk_placer":
		t = &poplarTrunk{s, o.ints("branch_amount"), o.integer("trunk_height_above_branches")}
	case "upwards_branching_trunk_placer":
		m := &mangroveTrunk{straightTrunk: s, steps: o.ints("extra_branch_steps"), length: o.ints("extra_branch_length"), chance: float32(o.number("place_branch_per_log_probability"))}
		if m.length != (intUniform{0, 1}) {
			of.fail(o.unknown("length of branches of mangroves")) // with this one it never matters which number is drawn
		}
		var err error
		m.through, err = b.NamedIn(o.raw("can_grow_through"))
		of.fail(err)
		t = m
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
