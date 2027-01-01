package terrain

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Below the world is divided into cells, each with a spot somewhere inside that has a fluid of its own. A block belongs to the nearest
// spot. Where the fluids of the nearest spots differ, a wall of stone is between them.
const (
	cellXZ = 16
	cellY  = 12

	never    = -32512 // a level below everything
	deepLava = -54    // below is lava instead of the sea
	similar  = 25     // how much farther, in squares of blocks, a spot can be to count as well
)

// aquiferRules are the functions of the settings.
type aquiferRules struct {
	barrier, exclusion, flooded, spread, lava, surface *density.Function
	spots                                              random.Places
}

func (w *World) aquiferRules() (*aquiferRules, error) {
	if len(w.aquifers) == 0 {
		return nil, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(w.aquifers, &fields); err != nil {
		return nil, fmt.Errorf("aquifers: %w", err)
	}
	spots, err := w.positional("minecraft:aquifer")
	if err != nil {
		return nil, err
	}
	r := &aquiferRules{spots: spots}
	for name, to := range map[string]**density.Function{
		"barrier": &r.barrier, "exclusion": &r.exclusion, "fluid_level_floodedness": &r.flooded, "fluid_level_spread": &r.spread,
		"lava": &r.lava, "surface_level": &r.surface,
	} {
		var err error
		if *to, err = w.Builder.Function(fields[name]); err != nil {
			return nil, fmt.Errorf("aquifers: %s: %w", name, err)
		}
	}
	return r, nil
}

// fluid fills everything below a level.
type fluid struct {
	level int32
	state uint16
}

func (f fluid) at(y int32, air uint16) uint16 {
	if y < f.level {
		return f.state
	}
	return air
}

// spot is the place of a cell that decides about its surroundings.
type spot struct {
	x, y, z      int32
	gx, gz       int32 // of the cell
	fluid        fluid
	known, asked bool   // the place, and the fluid
	turn         uint32 // the only chunk that the fluid is for, or 0
}

// Neighbours ask for the same spots, so a fluids keeps them from one chunk to the next: of so many cells in each direction.
const spotsWide = 16

// The surface is asked for up to three cells around a spot, which is less than a cell away from its corner.
const (
	surfaceReach = 5 * cellXZ
	surfaceWide  = (16 + 2*surfaceReach) / 4
)

// fluids finds the fluids of one chunk after the other. It belongs to one goroutine at a time.
type fluids struct {
	w          *World
	r          *aquiferRules
	turn       uint32 // counts the chunks
	box        box
	varies     bool // the spot that is looked at now has another fluid for another chunk
	context    *density.Context
	cx, cz     int32
	low, tall  int32 // cells in height
	spots      []spot
	corners    []corner     // those of the chunk, by x, z and y
	one        [1]float32   // for a value that is asked for alone
	dice       random.Place // the stream of the spot that is made now
	seaOf      []uint16     // of each height, what the sea is there
	cells      []int32      // of each height, the layer of cells that holds it
	quick      []uint8      // of each height, whether a spot has to be looked at
	calm       []uint8      // of each layer of cells: 1 when some spot has another fluid than the sea, 2 when none has
	surface    [surfaceWide * surfaceWide]int32
	hasSurface [surfaceWide * surfaceWide]bool
}

func (w *World) newFluids(c *density.Context) (*fluids, error) {
	r, err := w.aquiferRules()
	if err != nil {
		return nil, err
	}
	low := floorDiv(w.Bottom+1, cellY) - 1
	tall := floorDiv(w.Top, cellY) + 1 - low + 1
	f := &fluids{w: w, r: r, context: c, low: low, tall: tall, spots: make([]spot, spotsWide*spotsWide*tall), corners: make([]corner, 4*tall), calm: make([]uint8, tall)}
	f.seaOf, f.cells, f.quick = make([]uint16, w.Top-w.Bottom), make([]int32, w.Top-w.Bottom), make([]uint8, w.Top-w.Bottom)
	for y := range f.seaOf {
		f.seaOf[y] = f.sea(w.Bottom+int32(y)).at(w.Bottom+int32(y), w.Air)
		f.cells[y] = floorDiv(w.Bottom+int32(y)+1, cellY)
	}
	return f, nil
}

// sea returns the fluid of a height where no spot decides.
func (f *fluids) sea(y int32) fluid {
	if y < min(deepLava, f.w.SeaLevel) {
		return fluid{deepLava, f.w.Lava}
	}
	return fluid{f.w.SeaLevel, f.w.Fluid}
}

// begin forgets the chunk before.
func (f *fluids) begin(cx, cz int32) {
	f.cx, f.cz = cx, cz
	if f.turn++; f.turn == 0 {
		f.turn++
	}
	f.box.number = anywhere
	clear(f.calm)
	clear(f.quick)
	clear(f.hasSurface[:])
}

func floorDiv(a, b int32) int32 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// at returns what is at a block of the chunk, or that it is ground. Density above 0 is ground anyway. y is one of the heights of the
// world.
func (f *fluids) at(x, y, z int32, density float32) (state uint16, ground bool) {
	return f.look(x, y, z, density, anywhere)
}

// look is at for a block of the box with a number, which is the last one that even was asked about, or for one that is anywhere.
func (f *fluids) look(x, y, z int32, density float32, box uint32) (state uint16, ground bool) {
	if density > 0 {
		return 0, true
	}
	w := f.w
	tall := int(y - w.Bottom)
	sea := f.seaOf[tall] // the same as f.sea(y).at(y, w.Air), for every height of the world
	if f.r == nil || sea == w.Lava {
		return sea, false
	}
	if f.calmOf(tall) == calm {
		return sea, false
	}
	c := &f.corners[((x-5)>>4&1<<1|(z-5)>>4&1)*f.tall+f.cells[tall]-f.low]
	if c.turn != f.turn {
		f.gather(c, (x-5)>>4, f.cells[tall], (z-5)>>4)
	}
	if c.same { // no walls between fluids that are the same
		return c.fluid.at(y, w.Air), false
	}
	if c.box != box {
		f.choose(c, box)
	}
	some := c.some[:c.n]
	if c.x != x || c.z != z {
		c.x, c.z = x, z
		for _, i := range some {
			s := c.spots[i]
			dx, dz := s.x-x, s.z-z
			c.flat[i] = dx*dx + dz*dz
		}
	}
	// The three nearest spots, as their squared distance times 16 and their number from behind: of equally near ones the last one counts.
	k0, k1, k2 := int32(math.MaxInt32), int32(math.MaxInt32), int32(math.MaxInt32)
	for _, i := range some {
		dy := c.high[i] - y
		k := (c.flat[i]+dy*dy)<<4 | int32(15-i)
		k0, k = min(k0, k), max(k0, k)
		k1, k = min(k1, k), max(k1, k)
		k2 = min(k2, k)
	}
	first := f.fluid(c.spots[15-k0&15])
	state = first.at(y, w.Air)
	like12 := alike(k0>>4, k1>>4)
	if like12 <= 0 || state == w.Water && f.sea(y-1).at(y-1, w.Air) == w.Lava {
		return state, false
	}
	wall := math.NaN()
	second := f.fluid(c.spots[15-k1&15])
	if float64(density)+float64(like12*f.pressure(x, y, z, &wall, first, second)) > 0 {
		return 0, true
	}
	like13, like23 := alike(k0>>4, k2>>4), alike(k1>>4, k2>>4)
	if like23 <= 0 { // and the first is farther away than the second
		return state, false
	}
	third := f.fluid(c.spots[15-k2&15])
	if like13 > 0 && float64(density)+float64(like12*like13*f.pressure(x, y, z, &wall, first, third)) > 0 {
		return 0, true
	}
	if float64(density)+float64(like12*like23*f.pressure(x, y, z, &wall, second, third)) > 0 {
		return 0, true
	}
	return state, false
}

// corner is where eight cells meet halfway. All blocks near it are nearest to one of the same 12 spots.
type corner struct {
	turn  uint32 // the chunk that it is for
	same  bool   // all spots have this fluid
	fluid fluid
	spots [12]*spot
	high  [12]int32 // the height of each spot

	box  uint32        // the box that the spots in some are for, or anywhere
	n    int           // how many
	some [12]spotIndex // those that can count for a block there, in order
	x, z int32         // the column that flat is for
	flat [12]int32     // the squared distance of each of them from the column
}

// spotIndex is a number below 12.
type spotIndex uint8

// Numbers of boxes that are none.
const (
	anywhere = 0
	nowhere  = math.MaxUint32
)

// box is a cell of blocks. Only a few of the spots around it can count for one of its blocks.
type box struct {
	number           uint32
	x, y, z          int32
	wide, tall, deep int32
}

// choose finds the spots that can count for a block of the box that even was asked about last, or takes all of them.
func (f *fluids) choose(c *corner, number uint32) {
	c.box, c.n, c.x, c.z = number, 0, math.MinInt32, math.MinInt32
	var least [12]int32
	limit := int32(math.MaxInt32 - 2*similar)
	if b := &f.box; number != anywhere {
		for i, s := range &c.spots {
			xl, xm := apart(s.x, b.x, b.wide)
			yl, ym := apart(s.y, b.y, b.tall)
			zl, zm := apart(s.z, b.z, b.deep)
			least[i] = xl*xl + yl*yl + zl*zl
			limit = min(limit, xm*xm+ym*ym+zm*zm)
		}
	}
	// The second spot counts for a block when it is less than similar farther than the nearest, and the third when it is less than that farther than the second. And for no block is
	// the nearest farther than the least of the most.
	for i, d := range &least {
		if d < limit+2*similar {
			c.some[c.n] = spotIndex(i)
			c.n++
		}
	}
}

func (f *fluids) gather(c *corner, gx, gy, gz int32) {
	c.turn, c.same, c.box = f.turn, true, nowhere
	n := 0
	for i := gx; i <= gx+1; i++ {
		for j := gy - 1; j <= gy+1; j++ {
			for k := gz; k <= gz+1; k++ {
				s := f.spot(i, j, k)
				c.spots[n], c.high[n] = s, s.y
				if c.same { // the fluids after a different one may never be asked for
					if n == 0 {
						c.fluid = f.fluid(s)
					}
					c.same = f.fluid(s) == c.fluid
				}
				n++
			}
		}
	}
}

// even writes what a box of blocks that is not calm has at each height where there is no ground, if that is the same everywhere and there are no walls, whatever the density is.
func (f *fluids) even(out []uint16, x, y, z, wide, deep int32) bool {
	tall := int32(len(out))
	f.box = box{f.box.number + 1, x, y, z, wide, tall, deep}
	var all fluid
	some := false
	for gx := (x - 5) >> 4; gx <= (x+wide-6)>>4; gx++ {
		for gz := (z - 5) >> 4; gz <= (z+deep-6)>>4; gz++ {
			for gy := f.cells[y-f.w.Bottom]; gy <= f.cells[y+tall-1-f.w.Bottom]; gy++ {
				c := &f.corners[(gx&1<<1|gz&1)*f.tall+gy-f.low]
				if c.turn != f.turn {
					f.gather(c, gx, gy, gz)
				}
				if c.same {
					if some && c.fluid != all {
						return false
					}
					all, some = c.fluid, true
					continue
				}
				f.choose(c, f.box.number)
				for _, i := range c.some[:c.n] {
					if s := f.fluid(c.spots[i]); !some {
						all, some = s, true
					} else if s != all {
						return false
					}
				}
			}
		}
	}
	for i := range out {
		if out[i] = all.at(y+int32(i), f.w.Air); f.seaOf[y-f.w.Bottom+int32(i)] == f.w.Lava {
			out[i] = f.w.Lava // whatever the spots have
		}
	}
	return true
}

// apart returns how far the nearest and the farthest of some blocks in a row are from a place.
func apart(at, from, count int32) (least, most int32) {
	a, b := from-at, at-(from+count-1)
	return max(a, b, 0), max(-a, -b)
}

// calm is what calmOf answers for a height where no spot decides.
const calm = 2

// calmOf says whether a height needs no spot to be looked at, and remembers it for all the places of its layer of cells.
func (f *fluids) calmOf(tall int) uint8 {
	k := &f.quick[tall]
	if *k == 0 {
		*k = 1
		gy := f.cells[tall]
		if f.isCalm(gy) && f.isCalm(gy-1) && f.isCalm(gy+1) {
			*k = calm
		}
	}
	return *k
}

// layer returns what is at all places of a height that are no ground, if that is the same everywhere.
func (f *fluids) layer(y int32) (state uint16, same bool) {
	state = f.sea(y).at(y, f.w.Air)
	gy := floorDiv(y+1, cellY)
	return state, f.r == nil || state == f.w.Lava || f.isCalm(gy) && f.isCalm(gy-1) && f.isCalm(gy+1)
}

// isCalm reports whether all spots of a layer have the fluid of the sea, so that blocks near them need no closer look.
func (f *fluids) isCalm(gy int32) bool {
	c := &f.calm[gy-f.low]
	if *c == 0 {
		*c = 2
		sea := fluid{f.w.SeaLevel, f.w.Fluid}
		for x := f.cx - 1; x <= f.cx+1 && *c == 2; x++ {
			for z := f.cz - 1; z <= f.cz+1; z++ {
				if f.fluid(f.spot(x, gy, z)) != sea {
					*c = 1
					break
				}
			}
		}
	}
	return *c == 2
}

func alike(near, far int32) float64 { return 1 - float64(far-near)/similar }

func (f *fluids) spot(gx, gy, gz int32) *spot {
	s := &f.spots[((gx&(spotsWide-1))*spotsWide+gz&(spotsWide-1))*f.tall+gy-f.low]
	if !s.known || s.gx != gx || s.gz != gz {
		*s = spot{gx: gx, gz: gz, known: true}
		r := &f.dice
		*r = f.r.spots.Place(gx, gy, gz)
		s.x = gx*cellXZ + r.IntN(10)
		s.y = gy*cellY + r.IntN(9)
		s.z = gz*cellXZ + r.IntN(10)
	}
	return s
}

func (f *fluids) fluid(s *spot) fluid {
	if !s.asked || s.turn != 0 && s.turn != f.turn {
		s.asked, s.turn, f.varies = true, 0, false
		s.fluid = f.find(s.x, s.y, s.z)
		if f.varies {
			s.turn = f.turn
		}
	}
	return s.fluid
}

// ground returns the preliminary surface, which is known for every fourth block only.
func (f *fluids) ground(x, z int32) int32 {
	i := (x>>2-(f.cx<<4-surfaceReach)>>2)*surfaceWide + z>>2 - (f.cz<<4-surfaceReach)>>2
	if !f.hasSurface[i] {
		f.hasSurface[i] = true
		f.surface[i] = int32(math.Floor(float64(f.r.surface.Flat(f.context, x&^3, z&^3))))
	}
	return f.surface[i]
}

// around are the places near a spot, in cells, where the surface counts.
var around = [...][2]int32{{0, 0}, {-2, -1}, {-1, -1}, {0, -1}, {1, -1}, {-3, 0}, {-2, 0}, {-1, 0}, {1, 0}, {-2, 1}, {-1, 1}, {0, 1}, {1, 1}}

// find decides about the fluid of a spot.
func (f *fluids) find(x, y, z int32) fluid {
	sea := f.sea(y)
	lowest, wet := int32(math.MaxInt32), false
	for i, o := range around {
		s := f.ground(x+o[0]*cellXZ, z+o[1]*cellXZ)
		up := s + 8
		if i == 0 && y-cellY > up {
			return sea
		}
		if above := y+cellY > up; above || i == 0 {
			if there := f.sea(up); there.at(up, f.w.Air) != f.w.Air {
				wet = wet || i == 0
				if above {
					return there
				}
			}
		}
		lowest = min(lowest, s)
	}
	out := fluid{f.level(x, y, z, sea, lowest, wet), sea.state}
	if out.level <= -10 && out.level != never && sea.state != f.w.Lava {
		if v := f.r.lava.At(floorDiv(x, 64), floorDiv(y, 40), floorDiv(z, 64)); v > 0.3 || v < -0.3 {
			out.state = f.w.Lava
		}
	}
	return out
}

// excluded reports whether a place is where no aquifer may be.
func (f *fluids) excluded(x, y, z int32) bool {
	here := f.r.exclusion.IsPositive(x, y, z)
	if f.w.near == 0 || (x|z)&3 == 0 {
		return here
	}
	// The versions before 26.3 know the shape of the land only at every fourth block of the chunk that they make, up to the first one behind it. Everywhere else they compute it for
	// the block itself: of 67 million blocks none is wrong so, 211 without that first one and 66 with a second. So the same spot may have a fluid for one chunk and none for its neighbour.
	at := &f.one // the shape of the land at the corner is known already, and Fill finds it
	f.r.exclusion.Fill(f.context, noise.Volume{X: x &^ 3, Y: y, Z: z &^ 3, SX: 1, SY: 1, SZ: 1, DX: 4, DY: 1, DZ: 4}, at[:])
	corner := at[0] > 0
	if corner == here {
		return here
	}
	f.varies = true
	if i, k := x>>2-f.cx<<2, z>>2-f.cz<<2; i >= 0 && i <= 4 && k >= 0 && k <= 4 {
		return corner
	}
	return here
}

func (f *fluids) level(x, y, z int32, sea fluid, lowest int32, wet bool) int32 {
	some, full := -1.0, -1.0
	if !f.excluded(x, y, z) {
		near := 0.0 // how near the surface with water on it is
		if wet {
			near = 1 - min(max(float64(lowest+8-y)/64, 0), 1)
		}
		v := min(max(float64(f.r.flooded.At(x, y, z)), -1), 1)
		some, full = v-(0.4+float64(near*(-0.8-0.4))), v-(0.8+float64(near*(-0.3-0.8)))
	}
	switch {
	case full > 0:
		return sea.level
	case some > 0:
		step := floorDiv(y, 40)
		s := float64(f.r.spread.At(floorDiv(x, cellXZ), step, floorDiv(z, cellXZ))) * 10
		return min(lowest, step*40+20+int32(math.Floor(s/3))*3)
	}
	return never
}

// pressure says how strong the wall between two fluids is. wall is the noise at the block, or NaN while nobody has asked for it.
func (f *fluids) pressure(x, y, z int32, wall *float64, p, q fluid) float64 {
	w := f.w
	a, b := p.at(y, w.Air), q.at(y, w.Air)
	if a == w.Lava && b == w.Water || a == w.Water && b == w.Lava {
		return 2
	}
	gap := p.level - q.level
	if gap < 0 {
		gap = -gap
	}
	if gap == 0 {
		return 0
	}
	from := float64(y) + 0.5 - float64(0.5*float64(p.level+q.level))
	in := float64(gap)/2 - math.Abs(from)
	var v float64
	if from > 0 {
		if in > 0 {
			v = in / 1.5
		} else {
			v = in / 2.5
		}
	} else if in += 3; in > 0 {
		v = in / 3
	} else {
		v = in / 10
	}
	n := 0.0
	if v >= -2 && v <= 2 {
		if math.IsNaN(*wall) {
			*wall = float64(f.r.barrier.At(x, y, z))
		}
		n = *wall
	}
	return 2 * (n + v)
}
