package feature

// Measured with src/measure/sculk.py to sculk76.py of the oracle; the whole rule in Python is in sculklib.py. The same block by block: 5,000
// patches with the values of the data changed one by one, on flat ground, in ground full of holes, in a slit and in land made of sculk, and
// 9,216 tries of the game's own patches in real land. What blocks do that are neither whole nor air was measured twice: olk_soft.py and
// olk_half.py with 3,072 patches among 70 kinds of them and the land of 26.3, where sculk meets the lichen of chunks that were done before, and
// jig50.py to jig57.py with seven worlds of bricks, stairs, slabs and chests, and the ancient cities.
// not measured: growth_rounds, which no file of the game uses, and whether something can grow where grass or lichen stands on a block of sculk.

import (
	"fmt"
	"math/bits"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["sculk_patch"] = (*Book).sculkPatch }

// sculkPatch lets charges wander over the ground. They turn it into sculk as they go and leave veins at its edge.
type sculkPatch struct {
	count, charge, acts, rounds int32
	sculk, water                State
	sensor, shrieker            [2]State    // dry and in water
	vein                        [2][]State  // dry and in water, by the sides that it clings to
	clings                      []veinSides // by state, with sculkItself and sculkTurns
	bears                       []veinSides // by state, the sides of a vein that can cling to it, with sculkOpen
	shut                        []veinSides // by state, the directions in which nothing comes past its side
	grown                       *Set        // what keeps more from growing around it
	lures                       *Set        // what a charge goes to, which are not all blocks that it can turn
}

// veinSides are the sides of a place that a vein clings to, one bit for each geom.Face.
type veinSides uint8

// What else the tables by state say.
const (
	allSculkSides veinSides = 1<<6 - 1
	sculkItself   veinSides = 1 << 6 // in clings: a block of sculk
	sculkTurns    veinSides = 1 << 7 // in clings: what can become sculk
	sculkOpen     veinSides = 1 << 6 // in bears: a vein can be here, which also holds where one is and for what gives way to blocks
	sculkWhole    veinSides = 1 << 7 // in bears: one cannot walk through any part of it, so that a patch may begin beside it
)

// sideSteps are the ways to the sides by geom.Face.
var sideSteps = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

// A charge never goes farther from its start than this, to the sides.
const sculkReach = 12

// Chances in a block of sculk, as numbers of which one is meant.
const (
	sculkEnds     = 5  // that something may grow here, or that a charge loses half of itself where nothing is left to turn
	sculkGrows    = 50 // a charge lets something grow if it is more than a number below this, and has so much less afterwards
	sculkFades    = 10 // that a charge without room above loses one
	sculkShriekes = 11 // that it is a shrieker
)

// sculkSteps are the places that a charge may go to next: all around but the corners.
var sculkSteps = func() (l [18][3]int8) {
	n := 0
	for z := int8(-1); z <= 1; z++ {
		for y := int8(-1); y <= 1; y++ {
			for x := int8(-1); x <= 1; x++ {
				if far := x*x + y*y + z*z; far == 1 || far == 2 {
					l[n] = [3]int8{x, y, z}
					n++
				}
			}
		}
	}
	return l
}()

func (b *Book) sculkPatch(o *object) (Feature, error) {
	s := &sculkPatch{count: o.integer("charge_count"), charge: o.integer("amount_per_charge"), rounds: o.integer("spread_rounds")}
	s.acts = (o.integer("spread_attempts") + 1) / 2 // a charge rests after each act
	if o.integer("growth_rounds") != 0 {
		return nil, fmt.Errorf("%s with growth_rounds: %w", o.kind, ErrUnsupported)
	}
	parse := func(name string) State {
		s, err := b.Parse(name)
		o.fail(err)
		return s
	}
	s.sculk, s.water = parse("minecraft:sculk"), parse("minecraft:water[level=0]")
	for i, wet := range [2]string{"false", "true"} {
		s.sensor[i] = parse("minecraft:sculk_sensor[power=0,sculk_sensor_phase=inactive,waterlogged=" + wet + "]")
		s.shrieker[i] = parse("minecraft:sculk_shrieker[can_summon=true,shrieking=false,waterlogged=" + wet + "]")
	}
	soil, err := b.Named("#minecraft:sculk_replaceable_world_gen")
	o.fail(err)
	lures, err := b.Named("#minecraft:sculk_replaceable")
	o.fail(err)
	sculk, err := b.Named("minecraft:sculk")
	o.fail(err)
	bare, err := b.Named("minecraft:sculk", "minecraft:sculk_catalyst")
	o.fail(err)
	grown, err := b.Named("#minecraft:sculk_growth_inhibitors")
	o.fail(err)
	vein := parse("minecraft:sculk_vein")
	if o.err != nil {
		return nil, o.err
	}
	s.grown, s.lures = grown, lures
	s.clings, s.bears, s.shut = make([]veinSides, len(b.Data.States)), make([]veinSides, len(b.Data.States)), make([]veinSides, len(b.Data.States))
	for wet, in := range [2]string{"false", "true"} {
		s.vein[wet] = make([]State, 1<<6)
		for sides := veinSides(1); sides < 1<<6; sides++ {
			v := b.With(vein, "waterlogged", in)
			for f, name := range [6]string{"down", "up", "north", "south", "west", "east"} {
				v = b.With(v, name, [2]string{"false", "true"}[sides>>f&1])
			}
			s.vein[wet][sides], s.clings[v] = v, sides
		}
	}
	var holds [6]*Set
	for side := range holds {
		holds[side] = b.holdsGrowth(geom.Face(side))
	}
	for i := range s.clings {
		at := State(i)
		if soil.Has(at) {
			s.clings[i] |= sculkTurns
		}
		if sculk.Has(at) {
			s.clings[i] |= sculkItself
		}
		for side := range geom.Face(6) {
			if b.Table.Sturdy(registry.State(i), block.Opposite(side), block.Full) {
				s.shut[i] |= 1 << side
			}
			if !bare.Has(at) && holds[side].Has(at) {
				s.bears[i] |= 1 << side
			}
		}
		l := b.Fluid(at)
		soft := b.Is(at, registry.Replaceable) && (l.Amount == 0 || l.Source && l.Fluid == b.Fluid(s.water).Fluid)
		if s.clings[i]&allSculkSides != 0 || soft {
			s.bears[i] |= sculkOpen
		}
		if b.Is(at, registry.FullCollision) {
			s.bears[i] |= sculkWhole
		}
	}
	return s, o.end()
}

// sculkDraw is how charges draw whole numbers: with the rest of a division, unlike everything else.
func sculkDraw(r random.Source, n uint32) uint32 {
	bits := uint32(r.Int()) >> 1
	if n&(n-1) == 0 {
		return uint32(uint64(n) * uint64(bits) >> 31)
	}
	return bits % n
}

type sculkCharge struct {
	x, y, z int32
	left    uint32
	came    bool // with its last act
}

func (s *sculkPatch) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !s.begins(a, x, y, z) {
		return false
	}
	for range s.rounds {
		l := a.charges[:0]
		for range s.count {
			l = append(l, sculkCharge{x: x, y: y, z: z, left: uint32(s.charge)})
		}
		a.charges = l
		for act, left := int32(0), 1; act < s.acts && left > 0; act++ {
			left = 0
			for i := range l {
				if c := &l[i]; c.left > 0 {
					s.act(a, r, c, x, y, z)
					if c.left > 0 {
						s.move(a, r, c, x, z)
						left++
					}
				}
			}
		}
	}
	return true
}

// begins reports whether a patch can start at a place: in sculk, or in air, still water or a vein with a whole block beside it.
func (s *sculkPatch) begins(a *Area, x, y, z int32) bool {
	at := a.Get(x, y, z)
	if sides := s.clings[at]; sides&sculkItself != 0 {
		return true
	} else if sides&allSculkSides == 0 && at != s.water && !a.IsAir(at) {
		return false
	}
	for _, d := range sideSteps {
		if s.bears[a.Get(x+d[0], y+d[1], z+d[2])]&sculkWhole != 0 {
			return true
		}
	}
	return false
}

// act is what a charge does where it stands. The start of the patch is given too, as a vein has to come there first.
func (s *sculkPatch) act(a *Area, r random.Source, c *sculkCharge, x, y, z int32) {
	came := c.came
	c.came = false
	sides := s.clings[a.Get(c.x, c.y, c.z)]
	if sides&sculkItself != 0 {
		s.edge(a, c.x, c.y, c.z, [3]int32{c.x, c.y, c.z})
		if sculkDraw(r, sculkEnds) == 0 {
			s.grow(a, r, c, c.x == x && c.y == y && c.z == z)
		}
		return
	}
	sides &= allSculkSides
	fresh := false
	if sides == 0 {
		if c.x == x && c.y == y && c.z == z {
			sides = s.solidAround(a, x, y, z)
			fresh = sides != 0
		}
		if !fresh && !came {
			return
		}
	}
	order := [6]geom.Face{0, 1, 2, 3, 4, 5}
	for i := uint32(6); i > 1; i-- {
		k := sculkDraw(r, i)
		order[i-1], order[k] = order[k], order[i-1]
	}
	if fresh {
		s.setVein(a, x, y, z, sides)
	} else {
		for side := range geom.Face(6) {
			if sides>>side&1 != 0 {
				s.spread(a, c.x, c.y, c.z, side)
			}
		}
		sides = s.clings[a.Get(c.x, c.y, c.z)] & allSculkSides
	}
	for _, side := range order {
		d := sideSteps[side]
		if sides>>side&1 != 0 && s.clings[a.Get(c.x+d[0], c.y+d[1], c.z+d[2])]&sculkTurns != 0 {
			s.turn(a, c, side)
			c.left--
			return
		}
	}
	if sculkDraw(r, sculkEnds) == 0 {
		c.left /= 2
	}
}

// grow may put something on a block of sculk, which costs the charge a lot even if nothing comes. Where nothing can come the charge at most
// fades a little: without room above, where the patch begins, and where enough stands around already.
func (s *sculkPatch) grow(a *Area, r random.Source, c *sculkCharge, begins bool) {
	above := a.Get(c.x, c.y+1, c.z)
	if begins || above != s.water && !a.IsAir(above) || s.crowded(a, c.x, c.y+1, c.z) { // not even a vein may be above
		if sculkDraw(r, sculkFades) == 0 {
			c.left--
		}
		return
	}
	luck := sculkDraw(r, sculkGrows)
	if luck < c.left {
		wet := 0
		if above == s.water {
			wet = 1
		}
		what := s.sensor[wet]
		if sculkDraw(r, sculkShriekes) == 0 {
			what = s.shrieker[wet]
		}
		a.Set(c.x, c.y+1, c.z, what)
	}
	c.left -= min(c.left, sculkGrows)
}

// crowded reports whether enough has grown around a place.
func (s *sculkPatch) crowded(a *Area, x, y, z int32) bool {
	n := 0
	for dy := int32(-1); dy <= 1; dy++ {
		for dz := int32(-4); dz <= 4; dz++ {
			for dx := int32(-4); dx <= 4; dx++ {
				if s.grown.Has(a.Get(x+dx, y+dy, z+dz)) {
					if n++; n > 2 {
						return true
					}
				}
			}
		}
	}
	return false
}

// move takes a charge to the first place in a shuffled list where a vein can still turn something, or else to the last one with any
// vein or with sculk. If there is none the charge is lost.
func (s *sculkPatch) move(a *Area, r random.Source, c *sculkCharge, x, z int32) {
	l := sculkSteps
	for i := uint32(len(l)); i > 1; i-- {
		k := sculkDraw(r, i)
		l[i-1], l[k] = l[k], l[i-1]
	}
	best := -1
	for i, d := range l {
		px, py, pz := c.x+int32(d[0]), c.y+int32(d[1]), c.z+int32(d[2])
		here := s.clings[a.Get(px, py, pz)] &^ sculkTurns
		if here == 0 { // most places have neither
			continue
		}
		if dx, dz := px-x, pz-z; dx*dx+dz*dz > sculkReach*sculkReach || !s.passes(a, c, d) {
			continue
		}
		best = i
		if s.lured(a, px, py, pz, here&allSculkSides) {
			break
		}
	}
	if best < 0 {
		c.left = 0
	} else {
		d := l[best]
		c.x, c.y, c.z, c.came = c.x+int32(d[0]), c.y+int32(d[1]), c.z+int32(d[2]), true
	}
}

// passes reports whether a charge comes past the two blocks beside a diagonal step. One of them has to be open towards it.
func (s *sculkPatch) passes(a *Area, c *sculkCharge, d [3]int8) bool {
	shut := 0
	for axis, step := range d {
		if step != 0 {
			if side := sculkSides[axis][(step+1)/2]; s.shuts(a, c.x+sideSteps[side][0], c.y+sideSteps[side][1], c.z+sideSteps[side][2], side) {
				shut++
			}
		}
	}
	return shut < 2
}

// sculkSides are the sides to go to for a step down and up on each axis.
var sculkSides = [3][2]geom.Face{{geom.West, geom.East}, {geom.Down, geom.Up}, {geom.North, geom.South}}

// turns reports whether at one of these sides of a place is a block that can become sculk.
func (s *sculkPatch) turns(a *Area, x, y, z int32, sides veinSides) bool {
	for ; sides != 0; sides &= sides - 1 {
		d := sideSteps[bits.TrailingZeros8(uint8(sides))]
		if s.clings[a.Get(x+d[0], y+d[1], z+d[2])]&sculkTurns != 0 {
			return true
		}
	}
	return false
}

// lured reports whether at one of these sides of a place is a block that a charge goes to.
func (s *sculkPatch) lured(a *Area, x, y, z int32, sides veinSides) bool {
	for ; sides != 0; sides &= sides - 1 {
		d := sideSteps[bits.TrailingZeros8(uint8(sides))]
		if s.lures.Has(a.Get(x+d[0], y+d[1], z+d[2])) {
			return true
		}
	}
	return false
}

// turn makes sculk of the block at a side of a charge, and veins all around it.
func (s *sculkPatch) turn(a *Area, c *sculkCharge, side geom.Face) {
	d := sideSteps[side]
	x, y, z := c.x+d[0], c.y+d[1], c.z+d[2]
	a.Set(x, y, z, s.sculk)
	s.edge(a, x, y, z, [3]int32{c.x, c.y, c.z})
	for e := range geom.Face(6) {
		d := sideSteps[e]
		px, py, pz := x+d[0], y+d[1], z+d[2]
		if sides := s.clings[a.Get(px, py, pz)] & allSculkSides; sides != 0 {
			s.setVein(a, px, py, pz, sides&^(1<<block.Opposite(e)))
		}
	}
}

// edge puts veins around a block of sculk, as if one had faced it from each open side, which is one without a whole side of another block. At
// the place where the charge stands the other sides stay as they are.
func (s *sculkPatch) edge(a *Area, x, y, z int32, charge [3]int32) {
	for e := range geom.Face(6) {
		d, back := sideSteps[e], block.Opposite(e)
		px, py, pz := x+d[0], y+d[1], z+d[2]
		if !s.passable(a, px, py, pz, e) {
			continue
		}
		for f := range geom.Face(6) {
			if f == e || f == back {
				continue
			}
			if charge == [3]int32{px, py, pz} || !s.cling(a, px, py, pz, f) { // no vein clings in the place of another block
				d := sideSteps[f]
				s.cling(a, px+d[0], py+d[1], pz+d[2], back)
			}
		}
	}
}

// spread lets a vein grow on from one of its sides: in each direction to another side of its own place, or else straight on, or else around the edge.
// It comes past a block that is not whole there.
func (s *sculkPatch) spread(a *Area, x, y, z int32, side geom.Face) {
	at := sideSteps[side]
	for f := range geom.Face(6) {
		if f == side || f == block.Opposite(side) || s.cling(a, x, y, z, f) {
			continue
		}
		d := sideSteps[f]
		px, py, pz := x+d[0], y+d[1], z+d[2]
		if !s.passable(a, px, py, pz, f) || s.cling(a, px, py, pz, side) {
			continue
		}
		s.cling(a, px+at[0], py+at[1], pz+at[2], block.Opposite(f))
	}
}

// cling adds a side to the vein at a place, if one can be there, does not have it already and has something to cling to.
func (s *sculkPatch) cling(a *Area, x, y, z int32, side geom.Face) bool {
	at := a.Get(x, y, z)
	if sides := s.clings[at] & allSculkSides; s.bears[at]&sculkOpen != 0 && sides>>side&1 == 0 && s.carries(a, x, y, z, side) {
		s.setVein(a, x, y, z, sides|1<<side)
		return true
	}
	return false
}

// passable reports whether a vein can come to a place or past it in a direction: only a whole face stops it, and not even that where it can be.
func (s *sculkPatch) passable(a *Area, x, y, z int32, way geom.Face) bool {
	at := a.Get(x, y, z)
	return s.bears[at]&sculkOpen != 0 || s.shut[at]>>way&1 == 0
}

// carries reports whether a vein can cling to the block at a side of a place. It does not to sculk and to catalysts.
func (s *sculkPatch) carries(a *Area, x, y, z int32, side geom.Face) bool {
	d := sideSteps[side]
	return s.bears[a.Get(x+d[0], y+d[1], z+d[2])]>>side&1 != 0
}

// solidAround returns the sides of a place where something solid is.
func (s *sculkPatch) solidAround(a *Area, x, y, z int32) (l veinSides) {
	for side := range geom.Face(6) {
		if s.carries(a, x, y, z, side) {
			l |= 1 << side
		}
	}
	return l
}

// shuts reports whether the block at a place has a whole side towards the one before it, for who comes in a direction.
func (s *sculkPatch) shuts(a *Area, x, y, z int32, way geom.Face) bool {
	return s.shut[a.Get(x, y, z)]>>way&1 != 0
}

// setVein gives the vein at a place these sides. Without any it goes away.
func (s *sculkPatch) setVein(a *Area, x, y, z int32, sides veinSides) {
	old := a.Get(x, y, z)
	wet := 0
	if a.Fluid(old).Amount > 0 {
		wet = 1
	}
	to := s.vein[wet][sides]
	if sides == 0 {
		to = [2]State{a.Air, s.water}[wet]
	}
	if to != old {
		a.Set(x, y, z, to)
	}
}
