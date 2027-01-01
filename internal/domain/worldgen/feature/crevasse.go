package feature

// Measured with src/measure/crev.py to crev49.py of the oracle: 474 cracks apart from each other on flat ice and on hills, with the values of
// the data changed one by one, and 200,000 that cross each other in ground full of holes, water and lava. Not measured: whether the turn is a
// float32 too, which would show once in some million cracks.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["crevasse"] = (*Book).crevasse }

// crevasse is a crack in the ground. Two arms wind away from its middle and become narrower and flatter. A thin lid hides it, and water
// stands at its bottom.
type crevasse struct {
	barrier, carvable predicate
	depth, fill       ints
	steps, least      int32
	width, tapering   float64
	turn, twist       float32
	lid, water        State
	cursor, columns   reach
}

// reach is how far up and down something is looked for. The data has the height of both together.
type reach struct{ up, down int32 }

func reachOf(o *object, name string) reach { n := o.integer(name); return reach{n / 2, (n + 1) / 2} }

// A crack has at most 8 steps in each direction and is at most 4 blocks wide to each side of them.
const (
	crackArm  = 8
	crackSide = 4
	crackMid  = crackArm + crackSide + 1 // with an empty column around all
	crackWide = 2*crackMid + 1
)

func (b *Book) crevasse(o *object) (Feature, error) {
	c := &crevasse{
		barrier: b.predicateOf(o, "acceptable_barrier", nil), carvable: b.predicateOf(o, "carvable_blocks", nil),
		depth: o.ints("carve_depth"), fill: o.ints("fill_depth"), steps: o.integer("max_length") / 2, least: o.integer("min_footprint"),
		width: float64(o.integer("max_width")), tapering: o.number("tapering"), turn: float32(o.number("turn_factor")), twist: float32(o.number("twistiness")),
		lid: b.stateOf(o, "surface_block"), water: b.stateOf(o, "fill_block"),
		cursor: reachOf(o, "cursor_surface_search_range"), columns: reachOf(o, "column_surface_search_range"),
	}
	if c.steps > crackArm || c.width > 2*crackSide {
		return nil, o.unknown("size of a crevasse")
	}
	return c, o.end()
}

// crack is one crevasse while it is made: for each column around its middle the highest block of the ground and how deep it goes, or 0.
type crack struct {
	x, y, z int32
	ground  [crackWide * crackWide]int32
	deep    [crackWide * crackWide]int32
	joined  [crackWide * crackWide]bool  // with the middle
	top     [crackWide * crackWide]State // what lay there
}

// crackSides are the steps from a column of a crack to its neighbours, in the order of compass. The columns lie by x, then by z, because
// the walls are built in that order.
var crackSides = [4]int{-1, crackWide, 1, -crackWide}

const middleOfCrack = crackMid*crackWide + crackMid

// place returns where a column is.
func (k *crack) place(i int) (x, z int32) {
	return k.x + int32(i/crackWide) - crackMid, k.z + int32(i%crackWide) - crackMid
}

func (c *crevasse) Place(a *Area, r random.Source, x, y, z int32) bool {
	k := crack{x: x, y: y, z: z}
	depth := c.depth.draw(r)
	first := float32(r.Float() * (2 * math.Pi))
	fill := c.fill.draw(r)
	c.wind(a, r, &k, first, depth)
	lowest, n := k.join()
	if n < int(c.least) {
		return false
	}
	level := min(y-fill, lowest-1)
	c.limit(a, &k, level)
	c.carve(a, &k, level)
	return true
}

// wind follows both arms, of which one begins in the direction first, and finds the ground in the circles around their steps.
func (c *crevasse) wind(a *Area, r random.Source, k *crack, first float32, depth int32) {
	for arm := range 2 {
		yaw, turn := first+float32(arm)*math.Pi, float32(0)
		var px, pz float64
		cursor := k.y
		for i := range c.steps {
			yaw += float32(turn * c.turn)
			px += random.Cosine(float64(yaw))
			pz += random.Sine(float64(yaw))
			turn = float32(turn*0.5) + float32(float32(float32(r.Gaussian())*r.Float())*c.twist)
			dx, dz := int32(math.Floor(px)), int32(math.Floor(pz))
			if h, ok := c.ground(a, c.cursor, k.x+dx, cursor, k.z+dz); ok {
				cursor = h
				left := 1 - c.tapering*float64(i)/float64(c.steps)
				c.circle(a, k, dx, cursor, dz, c.width*left/2, int32(float64(depth)*left))
			}
		}
	}
}

// circle adds the columns around a step that no step before has found. Their highest block has to be one that can be carved.
func (c *crevasse) circle(a *Area, k *crack, mx, y, mz int32, radius float64, depth int32) {
	if depth <= 0 {
		return
	}
	for dx, most := -int32(radius), radius*radius; float64(dx) <= radius; dx++ {
		for dz := -int32(radius); float64(dz) <= radius; dz++ {
			i := (mx+dx+crackMid)*crackWide + mz + dz + crackMid
			if float64(dx*dx+dz*dz) > most || k.deep[i] != 0 {
				continue
			}
			px, pz := k.x+mx+dx, k.z+mz+dz
			if h, ok := c.ground(a, c.columns, px, y, pz); ok {
				k.ground[i], k.deep[i] = h, depth
			}
		}
	}
}

// ground looks from above for the highest block below air, which has to be one that can be carved.
func (c *crevasse) ground(a *Area, r reach, x, y, z int32) (int32, bool) {
	open := a.IsAir(a.Get(x, y+r.up+1, z))
	for h := y + r.up; h >= y-r.down; h-- {
		if a.IsAir(a.Get(x, h, z)) {
			open = true
			continue
		}
		if open && c.carvable.test(a, x, h, z) {
			return h, true
		}
		open = false
	}
	return 0, false
}

// join leaves only the columns that can be reached from the middle, and returns the lowest ground of them and how many they are. Where the
// ground makes a step of two blocks or more, both of its sides belong to no crack.
func (k *crack) join() (lowest int32, n int) {
	var list [crackWide * crackWide]int16
	add := func(i int) {
		if k.deep[i] == 0 || k.joined[i] {
			return
		}
		for _, d := range crackSides {
			if k.deep[i+d] != 0 && uint32(k.ground[i+d]-k.ground[i]+1) > 2 {
				return
			}
		}
		k.joined[i] = true
		list[n] = int16(i)
		n++
	}
	add(middleOfCrack)
	lowest = math.MaxInt32
	for at := 0; at < n; at++ {
		i := int(list[at])
		lowest = min(lowest, k.ground[i])
		for _, d := range crackSides {
			add(i + d)
		}
	}
	return lowest, n
}

// limit ends each column above the first block that cannot be carved or where a fluid would come in from above the level.
func (c *crevasse) limit(a *Area, k *crack, level int32) {
	for i, in := range k.joined {
		if !in {
			k.deep[i] = 0
			continue
		}
		x, z := k.place(i)
		for d := range k.deep[i] {
			if y := k.ground[i] - d; d > 0 && !c.carvable.test(a, x, y, z) || y > level && a.besideFluid(x, y, z) {
				k.deep[i] = d
				break
			}
		}
	}
}

func (a *Area) besideFluid(x, y, z int32) bool {
	for _, d := range compass {
		if a.Fluid(a.Get(x+d[0], y, z+d[1])).Amount > 0 {
			return true
		}
	}
	return false
}

// carve takes the blocks out. Beside water and below it, what is no wall is filled with the block that lay on top of the column. That
// happens to anything else than air beside the other blocks too.
func (c *crevasse) carve(a *Area, k *crack, level int32) {
	for i, depth := range k.deep {
		if depth == 0 {
			continue
		}
		x, z := k.place(i)
		top, end := k.ground[i], k.ground[i]-depth
		k.top[i] = a.Get(x, top, z)
		a.Set(x, top, z, c.lid)
		for y := top - 1; y > end; y-- {
			if y <= level {
				a.Set(x, y, z, c.water)
			} else {
				a.Set(x, y, z, a.Air)
			}
		}
	}
	for i, depth := range k.deep {
		if depth == 0 {
			continue
		}
		x, z := k.place(i)
		top, end := k.ground[i], k.ground[i]-depth
		for y := top; y > end; y-- {
			for side, d := range compass {
				if j := i + crackSides[side]; y > k.ground[j] || y <= k.ground[j]-k.deep[j] {
					c.shut(a, x+d[0], y, z+d[1], y <= level, k.top[i])
				}
			}
		}
		if end < level {
			c.shut(a, x, end, z, true, k.top[i])
		}
	}
}

func (c *crevasse) shut(a *Area, x, y, z int32, wet bool, wall State) {
	s := a.Get(x, y, z)
	if (wet || !a.IsAir(s)) && s != c.water && !c.barrier.test(a, x, y, z) {
		a.Set(x, y, z, wall)
	}
}
