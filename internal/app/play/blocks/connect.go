package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// joins reports whether fences, panes and walls reach out to a neighbour that offers a full side.
func (l *level) joins(beside state, side face) bool {
	return l.b.table.Sturdy(beside, block.Opposite(side), block.Full) && !l.kind(beside).is(leaves|shulkerBox|aloof) && !l.b.is(beside, l.b.known.melon)
}

func (l *level) fenceJoins(s, beside state, side face) bool {
	t, k, other := l.b.table, l.kind(s), l.kind(beside)
	switch {
	case other.is(fence):
		return t.In(s, l.b.tags.WoodenFences) == t.In(beside, l.b.tags.WoodenFences) && k.is(fence)
	case other.is(gate):
		return block.AxisOf(t.Facing(beside)) != block.AxisOf(side)
	}
	return l.joins(beside, side)
}

func (l *level) paneJoins(_, beside state, side face) bool {
	return l.kind(beside).is(pane|wall) || l.joins(beside, side)
}

func (l *level) wallJoins(_, beside state, side face) bool {
	other := l.kind(beside)
	if other.is(gate) {
		return block.AxisOf(l.b.table.Facing(beside)) != block.AxisOf(side)
	}
	return other.is(wall|pane) || l.joins(beside, side)
}

// connecting makes the shape function of blocks with a yes or no for each side.
func connecting(joins func(l *level, s, beside state, side face) bool) func(*level, pos, state, face, state) state {
	return func(l *level, _ pos, s state, side face, beside state) state {
		if !block.Horizontal(side) {
			return s
		}
		return l.b.table.Put(s, block.SideProperty(side), joins(l, s, beside, side))
	}
}

var (
	shapeFence = connecting((*level).fenceJoins)
	shapePane  = connecting((*level).paneJoins)
)

// placeSettled puts a block down in the form its neighbours give it.
func placeSettled(l *level, c *placing, s state) (state, bool) {
	s = l.soaked(c.at, s)
	for _, side := range shapeOrder {
		s = l.kind(s).shape(l, c.at, s, side, l.get(block.Next(c.at, side)))
	}
	return s, true
}

// shapeWall joins a wall to what has changed at one of its sides, or lets go of it. The other sides stay joined as they are, also where that does not
// fit. But what lies above decides anew how high all of them reach, and whether there is a post.
func shapeWall(l *level, p pos, s state, side face, beside state) state {
	if side == geom.Down {
		return s
	}
	t := l.b.table
	up := beside
	if side != geom.Up {
		up = l.get(block.Next(p, geom.Up))
	}
	lid := t.Info(up).Collision
	for _, d := range block.Sides {
		joined := t.Get(s, block.SideProperty(d)) != block.WallNone
		if d == side {
			joined = l.wallJoins(s, beside, d)
		}
		height := block.WallNone
		if joined {
			height = block.WallLow
			if t.Hides(lid, geom.Down, &wallArms[d]) {
				height = block.WallTall
			}
		}
		s = t.With(s, block.SideProperty(d), height)
	}
	return t.Put(s, block.Up, l.wallPost(s, up, lid))
}

var (
	wallArms = [6]block.Patch{
		geom.North: block.PatchOf(block.Rect{A0: 7. / 16, B0: 0, A1: 9. / 16, B1: 9. / 16}),
		geom.South: block.PatchOf(block.Rect{A0: 7. / 16, B0: 7. / 16, A1: 9. / 16, B1: 1}),
		geom.West:  block.PatchOf(block.Rect{A0: 0, B0: 7. / 16, A1: 9. / 16, B1: 9. / 16}),
		geom.East:  block.PatchOf(block.Rect{A0: 7. / 16, B0: 7. / 16, A1: 1, B1: 9. / 16}),
	}
	wallMid = block.PatchOf(block.Rect{A0: 7. / 16, B0: 7. / 16, A1: 9. / 16, B1: 9. / 16})
)

// wallPost tells whether a wall has a post: at corners, ends and crossings, and below things that need one.
func (l *level) wallPost(s, up state, lid uint16) bool {
	t := l.b.table
	if l.kind(up).is(wall) && t.Is(up, block.Up) {
		return true
	}
	north, south, west, east := t.Get(s, block.North), t.Get(s, block.South), t.Get(s, block.West), t.Get(s, block.East)
	if (north == 0) != (south == 0) || (west == 0) != (east == 0) || north+south+west+east == 0 {
		return true
	}
	if north == block.WallTall && south == block.WallTall || west == block.WallTall && east == block.WallTall {
		return false
	}
	return t.In(up, l.b.tags.WallPost) || t.Hides(lid, geom.Down, &wallMid)
}

func shapeStairs(l *level, p pos, s state, side face, _ state) state {
	if !block.Horizontal(side) {
		return s
	}
	return l.b.table.With(s, block.Shape, l.corner(p, s))
}

// corner finds the form of stairs from the stairs in front of and behind them.
func (l *level) corner(p pos, s state) int {
	t := l.b.table
	way := t.Facing(s)
	// turned returns the way of stairs beside these that run across them.
	turned := func(side face) (face, bool) {
		other := l.get(block.Next(p, side))
		if !l.kind(other).is(stairs) || t.Get(other, block.Half) != t.Get(s, block.Half) || block.AxisOf(t.Facing(other)) == block.AxisOf(way) {
			return 0, false
		}
		return t.Facing(other), true
	}
	// open tells that no stairs of the same kind go on at a side.
	open := func(side face) bool {
		other := l.get(block.Next(p, side))
		return !l.kind(other).is(stairs) || t.Facing(other) != way || t.Get(other, block.Half) != t.Get(s, block.Half)
	}
	if to, ok := turned(way); ok && open(block.Opposite(to)) {
		if to == block.Left(way) {
			return block.StairOuterLeft
		}
		return block.StairOuterRight
	}
	if to, ok := turned(block.Opposite(way)); ok && open(to) {
		if to == block.Left(way) {
			return block.StairInnerLeft
		}
		return block.StairInnerRight
	}
	return block.StairStraight
}

// otherHalf returns the side at which a door, a tall plant or a bed goes on.
func (l *level) otherHalf(s state) face {
	t := l.b.table
	switch {
	case !t.Has(s, block.Part):
		return [2]face{block.Lower: geom.Up, block.Upper: geom.Down}[t.Get(s, block.Half)]
	case t.Get(s, block.Part) == block.Foot:
		return t.Facing(s)
	}
	return block.Opposite(t.Facing(s))
}

// completes reports whether beside is the other half of s. The halves of a copper door may differ in age for a moment.
func (l *level) completes(s, beside state) bool {
	t, k, other := l.b.table, l.kind(s), l.kind(beside)
	if k != other && !(k.is(door) && other.is(door)) {
		return false
	}
	return t.Get(s, block.Half) != t.Get(beside, block.Half) || t.Get(s, block.Part) != t.Get(beside, block.Part)
}

// shapeHalves makes the shape function of blocks with two halves, of which none stays alone. follow gives a half what it
// takes over from the other one.
func shapeHalves(follow func(t *block.Table, s, other state) state) func(*level, pos, state, face, state) state {
	return func(l *level, _ pos, s state, side face, beside state) state {
		switch {
		case side != l.otherHalf(s):
			return s
		case !l.completes(s, beside):
			return block.Air
		}
		return follow(l.b.table, s, beside)
	}
}

var (
	shapeTall = shapeHalves(func(_ *block.Table, s, _ state) state { return s })
	shapeDoor = shapeHalves(func(t *block.Table, s, other state) state { return t.With(other, block.Half, t.Get(s, block.Half)) })
	shapeBed  = shapeHalves(func(t *block.Table, s, other state) state {
		return t.With(s, block.Occupied, t.Get(other, block.Occupied))
	})
)

// joinedAt returns the side at which a double chest goes on.
func (l *level) joinedAt(s state) face {
	if l.b.table.Get(s, block.Type) == block.ChestLeft {
		return block.Right(l.b.table.Facing(s))
	}
	return block.Left(l.b.table.Facing(s))
}

func shapeChest(l *level, _ pos, s state, side face, beside state) state {
	t := l.b.table
	kind := t.Get(s, block.Type)
	if l.kind(beside).is(chest) && l.sameChest(s, beside) && block.Horizontal(side) {
		if other := t.Get(beside, block.Type); kind == block.ChestSingle && other != block.ChestSingle && t.Facing(s) == t.Facing(beside) && l.joinedAt(beside) == block.Opposite(side) {
			s = t.With(s, block.Type, block.ChestLeft+block.ChestRight-other)
		}
		if t.Get(s, block.Type) != block.ChestSingle && l.joinedAt(s) == side { // the halves of copper always look the same
			s = t.Copy(s, beside)
		}
		return s
	}
	if kind != block.ChestSingle && side == l.joinedAt(s) {
		return t.With(s, block.Type, block.ChestSingle)
	}
	return s
}

// sameChest tells whether two chests can be the halves of one. Copper chests of every age belong together.
func (l *level) sameChest(a, b state) bool {
	x, y := l.kind(a), l.kind(b)
	return x == y || x.is(copperChest) && y.is(copperChest)
}

func shapeGate(l *level, p pos, s state, side face, _ state) state {
	t := l.b.table
	if block.AxisOf(block.Right(t.Facing(s))) != block.AxisOf(side) {
		return s
	}
	return t.Put(s, block.InWall, l.besideWall(p, t.Facing(s)))
}

func (l *level) besideWall(p pos, way face) bool {
	return l.kind(l.get(block.Next(p, block.Right(way)))).is(wall) || l.kind(l.get(block.Next(p, block.Left(way)))).is(wall)
}

func shapeSnowy(l *level, _ pos, s state, side face, beside state) state {
	if side != geom.Up {
		return s
	}
	return l.b.table.Put(s, block.Snowy, l.b.table.In(beside, l.b.snow))
}

func shapeMushroomBlock(l *level, _ pos, s state, side face, beside state) state {
	if l.kind(beside) == l.kind(s) {
		return l.b.table.Put(s, block.SideProperty(side), false)
	}
	return s
}

func placeMushroomBlock(l *level, c *placing, s state) (state, bool) {
	for side := geom.Down; side <= geom.East; side++ {
		s = l.b.table.Put(s, block.SideProperty(side), l.kind(l.get(block.Next(c.at, side))) != l.kind(s))
	}
	return s, true
}

func shapeChorus(l *level, _ pos, s state, side face, beside state) state {
	on := l.kind(beside).is(chorus) || side == geom.Down && l.b.table.In(beside, l.kind(s).support)
	return l.b.table.Put(s, block.SideProperty(side), on)
}

// shapeFaces lets go of the faces of lichen that lost their hold.
func shapeFaces(l *level, p pos, s state, side face, _ state) state {
	t := l.b.table
	if t.Is(s, block.SideProperty(side)) && !l.clings(p, side) {
		s = t.Put(s, block.SideProperty(side), false)
	}
	for f := geom.Down; f <= geom.East; f++ {
		if t.Is(s, block.SideProperty(f)) {
			return s
		}
	}
	return block.Air
}

// shapeVine keeps the sides of vines that have a wall behind them, or the same vine above.
func shapeVine(l *level, p pos, s state, side face, _ state) state {
	if side == geom.Down {
		return s
	}
	t := l.b.table
	up := l.get(block.Next(p, geom.Up))
	left := false
	if t.Is(s, block.Up) {
		on := l.lets(up, geom.Down)
		s = t.Put(s, block.Up, on)
		left = on
	}
	for _, d := range block.Sides {
		f := block.SideProperty(d)
		if !t.Is(s, f) {
			continue
		}
		on := l.clings(p, d) || l.kind(up) == l.kind(s) && t.Is(up, f)
		s = t.Put(s, f, on)
		left = left || on
	}
	if !left {
		return block.Air
	}
	return s
}

func vineHangs(l *level, p pos, s state) bool {
	return !l.b.table.Any(shapeVine(l, p, s, geom.Up, block.Air), registry.Air)
}

func shapeBell(l *level, p pos, s state, side face, _ state) state {
	t := l.b.table
	holds := block.Horizontal(side) && l.holds(p, side, block.Full)
	switch on := t.Get(s, block.Attachment); {
	case on == block.BellWall && side == block.Opposite(t.Facing(s)) && holds:
		return t.With(s, block.Attachment, block.BellBetween)
	case on == block.BellBetween && block.AxisOf(side) == block.AxisOf(t.Facing(s)) && !holds:
		return t.Turn(t.With(s, block.Attachment, block.BellWall), block.Opposite(side))
	}
	return s
}

// shapeAttachedStem lets the tip of a stem without its fruit grow again.
func shapeAttachedStem(l *level, _ pos, s state, side face, beside state) state {
	t, k := l.b.table, l.kind(s)
	if side == t.Facing(s) && !l.b.is(beside, k.partner) {
		if stem := k.second; stem != block.Air {
			return t.With(stem, block.Age, t.Most(stem, block.Age))
		}
	}
	return s
}

func shapeLeaves(l *level, p pos, s state, _ face, beside state) state {
	if d := l.fromLog(beside) + 1; d != 1 || l.b.table.Get(s, block.Distance) != d {
		l.schedule(p, s, 1)
	}
	return s
}

// fromLog returns how many leaves lie between a block and the next log.
func (l *level) fromLog(s state) int {
	return int(l.b.rates[s].distance)
}

const farFromLog = 7

func (l *level) leafDistance(p pos) int {
	d := farFromLog
	for side := geom.Down; side <= geom.East && d > 1; side++ {
		d = min(d, l.fromLog(l.get(block.Next(p, side)))+1)
	}
	return d
}

func tickLeaves(l *level, p pos, s state) {
	if to := l.b.table.With(s, block.Distance, l.leafDistance(p)); to != s {
		l.set(p, to, notify)
	}
}

func shapeScaffold(l *level, p pos, s state, _ face, _ state) state {
	l.schedule(p, s, 1)
	return s
}

func tickScaffold(l *level, p pos, s state) {
	t := l.b.table
	distance := l.distanceToFoot(p, s)
	now := t.Put(t.With(s, block.Distance, distance), block.Bottom, distance > 0 && !l.kind(l.get(block.Next(p, geom.Down))).is(scaffold))
	switch {
	case distance < scaffoldReach:
		l.set(p, now, notify)
	case t.Get(s, block.Distance) == scaffoldReach:
		l.fall(p, now)
	default:
		l.destroy(p, true)
	}
}

// spikeForm finds the form of a spike from what is before and behind it.
func (l *level) spikeForm(p pos, s state) int {
	t := l.b.table
	way := face(t.Get(s, block.Vertical))
	ahead, behind := l.get(block.Next(p, way)), l.get(block.Next(p, block.Opposite(way)))
	same := func(o state, dir face) bool { return l.kind(o) == l.kind(s) && face(t.Get(o, block.Vertical)) == dir }
	switch {
	case same(ahead, block.Opposite(way)):
		if t.Get(ahead, block.Thickness) == block.SpikeMerged || t.Get(s, block.Thickness) == block.SpikeMerged {
			return block.SpikeMerged
		}
		return block.SpikeTip
	case !same(ahead, way):
		return block.SpikeTip
	}
	if next := t.Get(ahead, block.Thickness); next == block.SpikeTip || next == block.SpikeMerged {
		return block.SpikeFrustum
	}
	if same(behind, way) {
		return block.SpikeMiddle
	}
	return block.SpikeBase
}

func shapeSpike(l *level, p pos, s state, side face, _ state) state {
	if block.Horizontal(side) {
		return s
	}
	t := l.b.table
	if way := face(t.Get(s, block.Vertical)); side != way && !spikeStands(l, p, s) {
		if way == geom.Down && !l.waits(p, s) {
			l.schedule(p, s, 2)
		} else if way == geom.Up {
			l.schedule(p, s, 1)
		}
		return s
	}
	return t.With(s, block.Thickness, l.spikeForm(p, s))
}

func tickSpike(l *level, p pos, s state) {
	if !spikeStands(l, p, s) {
		l.dropSpike(p, s)
	}
}

// dropSpike lets a spike fall that hangs, with all below it. One that stands breaks.
func (l *level) dropSpike(p pos, s state) {
	if face(l.b.table.Get(s, block.Vertical)) == geom.Up {
		l.destroy(p, true)
		return
	}
	for at := p; l.kind(l.get(at)) == l.kind(s); at = block.Next(at, geom.Down) {
		hanging := l.get(at)
		if face(l.b.table.Get(hanging, block.Vertical)) != geom.Down {
			break
		}
		if f := l.fall(at, hanging); f != nil && l.b.table.Get(hanging, block.Thickness) == block.SpikeTip {
			f.Hurts = float32(max(1+p.Y-at.Y, 6))
		}
	}
}

// shapeGrowing swaps the head of a vine for its body when something of the same kind grows on.
func shapeGrowing(l *level, p pos, s state, side face, beside state) state {
	k, t := l.kind(s), l.b.table
	if side != k.grows {
		return s
	}
	other := t.Default(k.other)
	if goesOn := l.sameVine(beside, s); t.Has(s, block.Age) {
		if goesOn {
			return t.Copy(s, other)
		}
	} else if !goesOn {
		return t.With(t.Copy(s, other), block.Age, l.b.rand.IntN(maxVineAge))
	}
	return s
}

const maxVineAge = 25

func shapeHangingMoss(l *level, p pos, s state, side face, beside state) state {
	if side == geom.Down {
		return l.b.table.Put(s, block.Tip, l.kind(beside) != l.kind(s))
	}
	return s
}

func shapeCampfire(l *level, _ pos, s state, side face, beside state) state {
	if side == geom.Down {
		return l.b.table.Put(s, block.SignalFire, l.b.table.In(beside, l.b.tags.CampfireSmoke))
	}
	return s
}

func shapeDripleaf(l *level, _ pos, s state, side face, beside state) state {
	if side == geom.Up && l.kind(beside) == l.kind(s) {
		t := l.b.table
		return t.Copy(s, t.Default(l.kind(s).other))
	}
	return s
}

func shapeBambooSapling(l *level, _ pos, s state, side face, beside state) state {
	if side == geom.Up && l.kind(beside).is(bamboo) {
		return l.b.table.Default(l.kind(s).other)
	}
	return s
}

func shapeNoteBlock(l *level, p pos, s state, side face, _ state) state {
	if block.Horizontal(side) {
		return s
	}
	return l.b.table.With(s, block.Instrument, l.instrument(p))
}

// instrument is chosen by the head above or the block below a note block.
func (l *level) instrument(p pos) int {
	t := l.b.table
	if up := l.get(block.Next(p, geom.Up)); l.kind(up).is(skull) {
		return int(t.Info(up).Instrument)
	}
	under := l.get(block.Next(p, geom.Down))
	if l.kind(under).is(skull) {
		return 0
	}
	return int(t.Info(under).Instrument)
}

func placeNoteBlock(l *level, c *placing, s state) (state, bool) {
	return l.b.table.With(s, block.Instrument, l.instrument(c.at)), true
}

// shapeConcrete turns wet powder into concrete.
func shapeConcrete(l *level, p pos, s state, _ face, _ state) state {
	if l.touchesWater(p) {
		return l.kind(s).into
	}
	return s
}

func (l *level) touchesWater(p pos) bool {
	t := l.b.table
	if t.Liquid(l.get(p)) == block.Water {
		return true
	}
	for side := geom.Up; side <= geom.East; side++ {
		beside := l.get(block.Next(p, side))
		if t.Liquid(beside) == block.Water && !t.Sturdy(beside, block.Opposite(side), block.Full) {
			return true
		}
	}
	return false
}

func placeConcrete(l *level, c *placing, s state) (state, bool) {
	if l.touchesWater(c.at) {
		return l.kind(s).into, true
	}
	return s, true
}
