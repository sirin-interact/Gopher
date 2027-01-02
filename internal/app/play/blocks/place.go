package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// placing is an attempt to put a block down.
type placing struct {
	at        pos  // where the block goes
	side      face // of the clicked block
	cursor    geom.Vec3
	look      geom.Rot
	faced     float32 // yaw in the last tick, which counts for blocks that may also point up or down
	by        Player  // nil for dispensers
	stack     item.Stack
	replacing bool // the clicked block itself gives way
	sneaking  bool
	extends   bool        // the scaffolding that was clicked, which also goes on where it has to fall
	inside    blockEntity // of the new block with what its item brings, or nil
	climbs    state       // the upper part that a moss carpet is going to get, or air
}

// nearest returns the direction the player looks at most.
func (c *placing) nearest() face { return c.gaze()[0] }

func (c *placing) gaze() [6]face { return block.Gaze(geom.Rot{Yaw: c.faced, Pitch: c.look.Pitch}) }

// tries returns all directions in which a block may find its hold: first toward the clicked block, then by how much the
// player looks there.
func (c *placing) tries() [6]face {
	list := c.gaze()
	if !c.replacing {
		i := slices.Index(list[:], block.Opposite(c.side))
		copy(list[1:i+1], list[:i])
		list[0] = block.Opposite(c.side)
	}
	return list
}

func (c *placing) ahead() face { return block.Looking(c.look.Yaw) }

// soaked keeps the water of the place in a block that can hold it.
func (l *level) soaked(p pos, s state) state {
	t := l.b.table
	if !t.Has(s, block.Waterlogged) {
		return s
	}
	was := l.get(p)
	return t.Put(s, block.Waterlogged, t.Liquid(was) == block.Water && t.Fluid(was).Source)
}

// fitting finds the state a block takes at a place, and fails when it cannot stay there. It is air when there is none.
func (l *level) fitting(c *placing, id registry.ID) (state, bool) {
	k := &l.b.kinds[id]
	s := l.soaked(c.at, k.base)
	if k.place != nil {
		var ok bool
		if s, ok = k.place(l, c, s); !ok {
			return block.Air, false
		}
	}
	if fit := l.kind(s); fit.stands != nil && !c.extends && !fit.stands(l, c.at, s) {
		return s, false
	}
	return s, true
}

// choose picks among the blocks of one item: a torch stands on the ground or hangs on a wall.
func (l *level) choose(c *placing, item registry.ID) (state, bool) {
	standing, hanging := l.b.data.Items[item].Block, l.b.hanging[item]
	if standing <= 0 {
		return block.Air, false
	}
	if hanging == registry.None {
		return l.fitting(c, standing)
	}
	foot := geom.Down
	if l.b.kinds[standing].is(ceilingForm) {
		foot = geom.Up
	}
	for _, side := range c.tries() {
		if side == block.Opposite(foot) {
			continue
		}
		id := hanging
		if side == foot {
			id = standing
		}
		if s, ok := l.fitting(c, id); ok {
			return s, true
		}
	}
	return block.Air, false
}

func placeAxis(l *level, c *placing, s state) (state, bool) {
	return l.b.table.With(s, block.Axis, block.AxisOf(c.side)), true
}

// placeAhead lets a block face the way the player looks.
func placeAhead(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, c.ahead()), true
}

// placeToward lets a block face the player.
func placeToward(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, block.Opposite(c.ahead())), true
}

// placeTowardAny is placeToward for blocks that also face up and down.
func placeTowardAny(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, block.Opposite(c.nearest())), true
}

func placeAheadAny(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, c.nearest()), true
}

// placeOut lets a block grow out of the clicked face.
func placeOut(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, c.side), true
}

func placeRightOf(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Turn(s, block.Right(c.ahead())), true
}

func placeRod(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	behind := l.get(block.Next(c.at, block.Opposite(c.side)))
	if l.kind(behind) == l.kind(s) && t.Facing(behind) == c.side && !t.Has(s, block.Powered) {
		return t.Turn(s, block.Opposite(c.side)), true
	}
	return t.Turn(s, c.side), true
}

func placeStairs(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	s = t.Turn(s, c.ahead())
	s = t.With(s, block.Half, upperHalf(c))
	return t.With(s, block.Shape, l.corner(c.at, s)), true
}

// upperHalf tells which half of the place was pointed at.
func upperHalf(c *placing) int {
	if c.side == geom.Down || c.side != geom.Up && c.cursor.Y > 0.5 {
		return block.Upper
	}
	return block.Lower
}

func placeSlab(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if there := l.get(c.at); l.kind(there) == l.kind(s) {
		return t.Put(t.With(there, block.Type, block.SlabDouble), block.Waterlogged, false), true
	}
	if upperHalf(c) == block.Upper {
		return t.With(s, block.Type, block.SlabTop), true
	}
	return s, true
}

func mergeSlab(l *level, c *placing, s state) bool {
	kind := l.b.table.Get(s, block.Type)
	if kind == block.SlabDouble {
		return false
	}
	if !c.replacing {
		return true
	}
	if kind == block.SlabBottom {
		return c.side == geom.Up || block.Horizontal(c.side) && c.cursor.Y > 0.5
	}
	return c.side == geom.Down || block.Horizontal(c.side) && c.cursor.Y <= 0.5
}

// stacking makes the rules of blocks that grow with every item: candles, pickles, eggs, petals.
func stacking(p block.Property) (func(*level, *placing, state) (state, bool), func(*level, *placing, state) bool) {
	place := func(l *level, c *placing, s state) (state, bool) {
		t := l.b.table
		if there := l.get(c.at); l.kind(there) == l.kind(s) {
			return t.With(there, p, t.Get(there, p)+1), true
		}
		if t.Has(s, block.Facing) {
			s = t.Turn(s, block.Opposite(c.ahead()))
		}
		return s, true
	}
	merges := func(l *level, c *placing, s state) bool {
		return !c.sneaking && l.b.table.Get(s, p) < l.b.table.Most(s, p)
	}
	return place, merges
}

var (
	placeCandle, mergeCandle = stacking(block.Candles)
	placePickle, mergePickle = stacking(block.Pickles)
	placeEggs, mergeEggs     = stacking(block.Eggs)
	placePetals, mergePetals = stacking(block.Flowers)
	placeLitter, mergeLitter = stacking(block.Segments)
)

func placeSnow(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if there := l.get(c.at); l.kind(there) == l.kind(s) {
		return t.With(there, block.Layers, min(8, t.Get(there, block.Layers)+1)), true
	}
	return s, true
}

func mergeSnow(l *level, c *placing, s state) bool {
	if n := l.b.table.Get(s, block.Layers); n < 8 && l.b.isItemOf(c.stack, s) {
		return !c.replacing || c.side == geom.Up
	} else {
		return n == 1
	}
}

func placeDoor(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	top := block.Next(c.at, geom.Up)
	if !l.inside(top) || !l.givesWay(top, c) {
		return s, false
	}
	powered := l.powered(c.at) || l.powered(top)
	s = t.With(t.Turn(s, c.ahead()), block.Hinge, l.hinge(c))
	return t.Put(t.Put(s, block.Powered, powered), block.Open, powered), true
}

// hinge puts the hinge at the side with the better hold, and lets double doors open to both sides.
func (l *level) hinge(c *placing) int {
	t := l.b.table
	way := c.ahead()
	left, right := block.Next(c.at, block.Left(way)), block.Next(c.at, block.Right(way))
	solid := func(p pos) (n int) {
		for _, at := range [2]pos{p, block.Next(p, geom.Up)} {
			if t.Any(l.get(at), registry.FullCollision) {
				n++
			}
		}
		return n
	}
	isDoor := func(p pos) bool {
		s := l.get(p)
		return l.kind(s).is(door) && t.Get(s, block.Half) == block.Lower
	}
	hold := solid(right) - solid(left)
	switch {
	case isDoor(left) && !isDoor(right) || hold > 0:
		return block.HingeRight
	case isDoor(right) && !isDoor(left) || hold < 0:
		return block.HingeLeft
	}
	// The hinge is on the side that was pointed at.
	x, z := c.cursor.X, c.cursor.Z
	switch way {
	case geom.West:
		if z < 0.5 {
			return block.HingeRight
		}
	case geom.East:
		if z > 0.5 {
			return block.HingeRight
		}
	case geom.North:
		if x > 0.5 {
			return block.HingeRight
		}
	default:
		if x < 0.5 {
			return block.HingeRight
		}
	}
	return block.HingeLeft
}

func followUpper(l *level, p pos, s state, c *placing) {
	t := l.b.table
	if top := block.Next(p, geom.Up); l.givesWay(top, c) { // still, after others have heard of the lower half
		l.set(top, l.soaked(top, t.With(s, block.Half, block.Upper)), notify)
	}
}

func placeTall(l *level, c *placing, s state) (state, bool) {
	top := block.Next(c.at, geom.Up)
	if l.b.table.Has(s, block.Facing) {
		s = l.b.table.Turn(s, block.Opposite(c.ahead()))
	}
	return s, l.inside(top) && l.givesWay(top, c)
}

func placeTrapdoor(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if !c.replacing && block.Horizontal(c.side) {
		s = t.With(t.Turn(s, c.side), block.Half, upperHalf(c))
	} else {
		s = t.With(t.Turn(s, block.Opposite(c.ahead())), block.Half, block.Upper)
		if c.side == geom.Up {
			s = t.With(s, block.Half, block.Lower)
		}
	}
	on := l.powered(c.at)
	return t.Put(t.Put(s, block.Open, on), block.Powered, on), true
}

func placeGate(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	on := l.powered(c.at)
	s = t.Put(t.Put(t.Turn(s, c.ahead()), block.Open, on), block.Powered, on)
	return t.Put(s, block.InWall, l.besideWall(c.at, c.ahead())), true
}

// placeMounted is for buttons, levers and grindstones: the first way the player looks where they hold.
func placeMounted(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	for _, way := range c.tries() {
		switch way {
		case geom.Down:
			s = t.Turn(t.With(s, block.Mount, block.OnFloor), c.ahead())
		case geom.Up:
			s = t.Turn(t.With(s, block.Mount, block.OnCeiling), c.ahead())
		default:
			s = t.Turn(t.With(s, block.Mount, block.OnWall), block.Opposite(way))
		}
		if stands := l.kind(s).stands; stands == nil || stands(l, c.at, s) {
			return s, true
		}
	}
	return s, false
}

// placeAtWall is for everything that hangs at a wall: ladders, wall torches, hooks.
func placeAtWall(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	for _, way := range c.tries() {
		if !block.Horizontal(way) {
			continue
		}
		if s = t.Turn(s, block.Opposite(way)); l.kind(s).stands == nil || l.kind(s).stands(l, c.at, s) {
			return s, true
		}
	}
	return s, false
}

// placePropagule plants one that is ripe already, or it would leave nothing when it is broken.
func placePropagule(l *level, c *placing, s state) (state, bool) {
	return l.b.table.With(s, block.Age, l.b.table.Most(s, block.Age)), true
}

// placeHead hangs a head at a block that does not give way. It stays there without it.
func placeHead(l *level, c *placing, s state) (state, bool) {
	for _, way := range c.tries() {
		if block.Horizontal(way) && !l.b.table.Any(l.get(block.Next(c.at, way)), registry.Replaceable) {
			return l.b.table.Put(l.b.table.Turn(s, block.Opposite(way)), block.Powered, l.powered(c.at)), true
		}
	}
	return s, false
}

func placeCocoa(l *level, c *placing, s state) (state, bool) {
	for _, way := range c.tries() {
		if block.Horizontal(way) {
			if s = l.b.table.Turn(s, way); cocoaHangs(l, c.at, s) {
				return s, true
			}
		}
	}
	return s, false
}

func placeLantern(l *level, c *placing, s state) (state, bool) {
	for _, way := range c.tries() {
		if block.Horizontal(way) {
			continue
		}
		if s = l.b.table.Put(s, block.Hanging, way == geom.Up); hangsLantern(l, c.at, s) {
			return s, true
		}
	}
	return s, false
}

func placeBell(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if !block.Horizontal(c.side) {
		on := block.BellFloor
		if c.side == geom.Down {
			on = block.BellCeiling
		}
		return t.Turn(t.With(s, block.Attachment, on), c.ahead()), true
	}
	behind := block.Opposite(c.side)
	s = t.Turn(t.With(s, block.Attachment, block.BellWall), behind)
	if l.holds(c.at, behind, block.Full) && l.holds(c.at, c.side, block.Full) {
		s = t.With(s, block.Attachment, block.BellBetween)
	}
	if holdsBell(l, c.at, s) {
		return s, true
	}
	s = t.With(s, block.Attachment, block.BellFloor)
	if !holdsBell(l, c.at, s) {
		s = t.With(s, block.Attachment, block.BellCeiling)
	}
	return s, true
}

func placeHopper(l *level, c *placing, s state) (state, bool) {
	to := block.Opposite(c.side)
	if !block.Horizontal(to) {
		to = geom.Down
	}
	return l.b.table.Put(l.b.table.Turn(s, to), block.Enabled, true), true
}

func placeBed(l *level, c *placing, s state) (state, bool) {
	head := block.Next(c.at, c.ahead())
	return l.b.table.Turn(s, c.ahead()), l.loaded(head) && l.ends.Holds(head) && l.givesWay(head, c)
}

func followBed(l *level, p pos, s state, c *placing) {
	t := l.b.table
	if head := block.Next(p, t.Facing(s)); l.givesWay(head, c) {
		l.set(head, t.With(s, block.Part, block.Head), notify)
	}
}

func placeChest(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	way := block.Opposite(c.ahead())
	s = t.Turn(s, way)
	if c.sneaking {
		// A sneaking player joins the chest that was clicked, or none.
		beside := block.Opposite(c.side)
		if !block.Horizontal(c.side) {
			return s, true
		}
		other := l.get(block.Next(c.at, beside))
		if !l.kind(other).is(chest) || !l.sameChest(s, other) || t.Get(other, block.Type) != block.ChestSingle || block.AxisOf(t.Facing(other)) == block.AxisOf(beside) {
			return s, true
		}
		way = t.Facing(other)
		s = t.Turn(l.b.mixedChest(s, other), way)
		if beside == block.Right(way) {
			return t.With(s, block.Type, block.ChestLeft), true
		}
		return t.With(s, block.Type, block.ChestRight), true
	}
	return l.joinedChest(c.at, s), true
}

func placeRotated(l *level, c *placing, s state) (state, bool) {
	return l.b.table.With(s, block.Rotation, sixteenth(float64(c.look.Yaw)+180)), true
}

func placeStandingHead(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Put(l.b.table.With(s, block.Rotation, sixteenth(float64(c.look.Yaw))), block.Powered, l.powered(c.at)), true
}

func placeHangingSign(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	up := l.get(block.Next(c.at, geom.Up))
	straight := t.Sturdy(up, geom.Down, block.Full)
	if k := l.kind(up); k.is(sign) && k.is(onWallForm) {
		straight = straight || block.AxisOf(t.Facing(up)) == block.AxisOf(c.ahead())
	} else if k.is(sign) && k.is(ceilingForm) {
		straight = straight || t.Get(up, block.Rotation)%8 == 4*block.Quarter(c.ahead())%8
	}
	// Below a whole block or a sign with the same axis it hangs straight, on a chain or when sneaking it turns freely.
	if c.sneaking || !straight {
		return t.With(t.Put(s, block.Attached, true), block.Rotation, sixteenth(float64(c.look.Yaw)+180)), true
	}
	return t.With(t.Put(s, block.Attached, false), block.Rotation, 4*block.Quarter(block.Opposite(c.ahead()))), true
}

func placeWallHangingSign(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	for _, way := range c.tries() {
		if !block.Horizontal(way) || block.AxisOf(way) == block.AxisOf(c.side) {
			continue
		}
		s = t.Turn(s, block.Opposite(way))
		if l.holdsSign(c.at, block.Right(way)) || l.holdsSign(c.at, block.Left(way)) {
			return s, true
		}
	}
	return s, false
}

func (l *level) holdsSign(p pos, side face) bool {
	beside := l.get(block.Next(p, side))
	if l.kind(beside).is(sign) && l.kind(beside).is(onWallForm) {
		return block.AxisOf(l.b.table.Facing(beside)) != block.AxisOf(side)
	}
	return l.holds(p, side, block.Full)
}

func placeRail(l *level, c *placing, s state) (state, bool) {
	shape := block.RailNorthSouth
	if block.AxisOf(c.ahead()) == block.AxisX {
		shape = block.RailEastWest
	}
	return l.b.table.With(s, block.Shape, shape), true
}

// placeFaces adds one face to lichen, the first one the player looks at that holds.
func placeFaces(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	if there := l.get(c.at); l.kind(there) == l.kind(s) {
		s = there
	}
	for _, way := range c.tries() {
		if side := block.SideProperty(way); !t.Is(s, side) && l.clings(c.at, way) {
			return t.Put(s, side, true), true
		}
	}
	return s, false
}

func mergeFaces(l *level, c *placing, s state) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if !l.b.table.Is(s, block.SideProperty(side)) {
			return true
		}
	}
	return false
}

func placeVine(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	there, up := l.get(c.at), l.get(block.Next(c.at, geom.Up))
	if l.kind(there) == l.kind(s) {
		s = there
	}
	for _, way := range c.tries() {
		side := block.SideProperty(way)
		if way == geom.Down || t.Is(s, side) {
			continue
		}
		if l.clings(c.at, way) || block.Horizontal(way) && l.kind(up) == l.kind(s) && t.Is(up, side) {
			return t.Put(s, side, true), true
		}
	}
	return s, false
}

func mergeVine(l *level, _ *placing, s state) bool {
	t := l.b.table
	n := t.Get(s, block.Up)
	for _, side := range block.Sides {
		n += t.Get(s, block.SideProperty(side))
	}
	return n < 5
}

func placeScaffold(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	d := l.scaffoldDistance(c.at)
	s = t.With(s, block.Distance, d)
	return t.Put(s, block.Bottom, d > 0 && !l.kind(l.get(block.Next(c.at, geom.Down))).is(scaffold)), true
}

// extend moves to the end of the scaffolding that was clicked. One more goes on top of it, ahead when the top was clicked,
// and beside it for those who sneak.
func (l *level) extend(c *placing) bool {
	way := geom.Up
	if c.sneaking {
		way = c.side
	} else if c.side == geom.Up {
		way = c.ahead()
	}
	for n := 0; n < scaffoldReach; {
		c.at = block.Next(c.at, way)
		if s, ok := l.world.Get(c.at); !ok || !l.kind(s).is(scaffold) {
			if !l.inside(c.at) && way != c.side { // else the click itself leads out of the world
				l.tellEnd(c.by, way)
			}
			return l.givesWay(c.at, c)
		}
		if block.Horizontal(way) {
			n++
		}
	}
	return false
}

// placeLadder does not put a ladder in front of another one.
func placeLadder(l *level, c *placing, s state) (state, bool) {
	if clicked := l.get(block.Next(c.at, block.Opposite(c.side))); !c.replacing && l.kind(clicked) == l.kind(s) && l.b.table.Facing(clicked) == c.side {
		return s, false
	}
	return placeAtWall(l, c, s)
}

func placeSpike(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	way := geom.Up
	if c.look.Pitch < 0 {
		way = geom.Down
	}
	if s = t.With(s, block.Vertical, int(way)); !spikeStands(l, c.at, s) {
		if s = t.With(s, block.Vertical, int(block.Opposite(way))); !spikeStands(l, c.at, s) {
			return s, false
		}
	}
	form := l.spikeForm(c.at, s)
	if form == block.SpikeTip && !c.sneaking {
		way := face(t.Get(s, block.Vertical))
		if ahead := l.get(block.Next(c.at, way)); l.kind(ahead) == l.kind(s) && face(t.Get(ahead, block.Vertical)) != way {
			form = block.SpikeMerged
		}
	}
	return t.With(s, block.Thickness, form), true
}

func placeLeaves(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	return t.With(t.Put(s, block.Persistent, true), block.Distance, l.leafDistance(c.at)), true
}

func placeOrientation(l *level, c *placing, s state) (state, bool) {
	front := block.Opposite(c.nearest())
	top := geom.Up
	switch front {
	case geom.Up:
		top = c.ahead()
	case geom.Down:
		top = block.Opposite(c.ahead())
	}
	return l.b.withOrientation(s, front, top), true
}

// placeJigsaw lets the front of a jigsaw look away from the clicked block.
func placeJigsaw(l *level, c *placing, s state) (state, bool) {
	top := geom.Up
	if !block.Horizontal(c.side) {
		top = block.Opposite(c.ahead())
	}
	return l.b.withOrientation(s, c.side, top), true
}

func placeCampfire(l *level, c *placing, s state) (state, bool) {
	t := l.b.table
	s = t.Turn(s, c.ahead())
	s = t.Put(s, block.SignalFire, t.In(l.get(block.Next(c.at, geom.Down)), l.b.tags.CampfireSmoke))
	return t.Put(s, block.Lit, !t.Is(s, block.Waterlogged)), true
}

func placeGrowing(l *level, c *placing, s state) (state, bool) {
	t, k := l.b.table, l.kind(s)
	if k.is(submerged) && (t.Liquid(l.get(c.at)) != block.Water || t.Fluid(l.get(c.at)).Amount != 8) {
		return s, false
	}
	if l.sameVine(l.get(block.Next(c.at, k.grows)), s) {
		return t.Default(k.other), true
	}
	return t.With(s, block.Age, l.b.rand.IntN(maxVineAge)), true
}

// placeDripleaf lets all leaves of a stem face the same way.
func placeDripleaf(l *level, c *placing, s state) (state, bool) {
	if under := l.get(block.Next(c.at, geom.Down)); l.kind(under).is(dripleaf | dripleafStem) {
		return l.b.table.Turn(s, l.b.table.Facing(under)), true
	}
	return placeToward(l, c, s)
}

func placeInWater(l *level, c *placing, s state) (state, bool) {
	there := l.get(c.at)
	return s, l.b.table.Liquid(there) == block.Water && l.b.table.Fluid(there).Amount == 8
}

func placeTallInWater(l *level, c *placing, s state) (state, bool) {
	top := l.get(block.Next(c.at, geom.Up))
	if l.b.table.Liquid(top) != block.Water || l.b.table.Fluid(top).Amount != 8 {
		return s, false
	}
	return placeInWater(l, c, s)
}

func placeSettledSnowy(l *level, c *placing, s state) (state, bool) {
	return shapeSnowy(l, c.at, s, geom.Up, l.get(block.Next(c.at, geom.Up))), true
}

// placeOnPath is for paths and farmland, which are plain dirt below solid blocks.
func placeOnPath(l *level, c *placing, s state) (state, bool) {
	if !farmlandStands(l, c.at, s) {
		return l.kind(s).into, true
	}
	return s, true
}

func placeDiode(l *level, c *placing, s state) (state, bool) {
	s = l.b.table.Turn(s, block.Opposite(c.ahead()))
	return l.b.table.Put(s, block.Locked, l.locked(c.at, s)), true
}

func placeLamp(l *level, c *placing, s state) (state, bool) {
	return l.b.table.Put(s, block.Lit, l.powered(c.at)), true
}

func placeHook(l *level, c *placing, s state) (state, bool) {
	s = l.b.table.Put(l.b.table.Put(s, block.Powered, false), block.Attached, false)
	return placeAtWall(l, c, s)
}

func placeTripwire(l *level, c *placing, s state) (state, bool) {
	for _, side := range block.Sides {
		s = l.b.table.Put(s, block.SideProperty(side), l.stringJoins(l.get(block.Next(c.at, side)), side))
	}
	return s, true
}

// sixteenth returns a yaw as one of 16 directions.
func sixteenth(yaw float64) int { return int(math.Floor(yaw*16/360+0.5)) & 15 }
