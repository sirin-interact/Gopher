package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// wireTo returns how a wire goes on at a side: not at all, flat, or up the wall.
func (l *level) wireTo(p pos, side face, roofed bool) int {
	t := l.b.table
	at := block.Next(p, side)
	beside := l.get(at)
	if !roofed && (t.Sturdy(beside, geom.Up, block.Full) || l.kind(beside).is(hopper|trapdoor)) && l.kind(l.get(block.Next(at, geom.Up))).is(wire) {
		if t.Sturdy(beside, block.Opposite(side), block.Full) {
			return block.WireUp
		}
		return block.WireSide
	}
	if l.attractsWire(beside, side) || !t.Any(beside, registry.Conducts) && l.kind(l.get(block.Next(at, geom.Down))).is(wire) {
		return block.WireSide
	}
	return block.WireNone
}

// attractsWire reports whether a wire turns to a neighbour at a side.
func (l *level) attractsWire(s state, side face) bool {
	t, k := l.b.table, l.kind(s)
	switch {
	case k.is(wire):
		return true
	case k.is(diode) && !k.is(comparator):
		return block.AxisOf(t.Facing(s)) == block.AxisOf(side)
	case k.is(observer):
		return t.Facing(s) == side
	}
	return t.Any(s, registry.SignalSource)
}

func (l *level) roofed(p pos) bool {
	return l.b.table.Any(l.get(block.Next(p, geom.Up)), registry.Conducts)
}

func isDot(l *level, s state) bool {
	for _, side := range block.Sides {
		if l.b.table.Is(s, block.SideProperty(side)) {
			return false
		}
	}
	return true
}

func isCross(l *level, s state) bool {
	for _, side := range block.Sides {
		if !l.b.table.Is(s, block.SideProperty(side)) {
			return false
		}
	}
	return true
}

func (l *level) wireSides(s state, value int) state {
	for _, side := range block.Sides {
		s = l.b.table.With(s, block.SideProperty(side), value)
	}
	return s
}

// wireForm finds the form of a wire. One that ends somewhere goes on straight, one without neighbours is a dot or a cross.
func (l *level) wireForm(p pos, s state) state {
	t := l.b.table
	dot, roofed := isDot(l, s), l.roofed(p)
	for _, side := range block.Sides {
		s = t.With(s, block.SideProperty(side), l.wireTo(p, side, roofed))
	}
	if isDot(l, s) {
		if dot {
			return s
		}
		return l.wireSides(s, block.WireSide)
	}
	north, east := t.Is(s, block.North) || t.Is(s, block.South), t.Is(s, block.East) || t.Is(s, block.West)
	for _, side := range block.Sides {
		straight := east
		if block.AxisOf(side) == block.AxisX {
			straight = north
		}
		if !straight && !t.Is(s, block.SideProperty(side)) {
			s = t.With(s, block.SideProperty(side), block.WireSide)
		}
	}
	return s
}

func placeWire(l *level, c *placing, s state) (state, bool) {
	return l.wireForm(c.at, l.wireSides(s, block.WireSide)), true
}

func wireStands(l *level, p pos, _ state) bool {
	return l.holds(p, geom.Down, block.Full) || l.kind(l.get(block.Next(p, geom.Down))).is(hopper)
}

func shapeWire(l *level, p pos, s state, side face, _ state) state {
	if side == geom.Down {
		return s
	}
	return l.formOf(p, s)
}

// shapeWireDiagonals reaches the wires one step up or down at the sides.
func shapeWireDiagonals(l *level, p pos, s state, how change, depth int) {
	for _, side := range block.Sides {
		if !l.b.table.Is(s, block.SideProperty(side)) {
			continue
		}
		at := block.Next(p, side)
		if l.kind(l.get(at)).is(wire) {
			continue
		}
		for _, way := range [2]face{geom.Down, geom.Up} {
			if other := block.Next(at, way); l.kind(l.get(other)).is(wire) {
				l.reshapeOne(other, block.Opposite(side), l.get(block.Next(other, block.Opposite(side))), how, depth)
			}
		}
	}
}

func wirePower(l *level, p pos, s state, side face) int {
	n := l.b.table.Get(s, block.Power)
	if l.mute || n == 0 || side == geom.Up || side != geom.Down && !l.b.table.Is(l.formOf(p, s), block.SideProperty(side)) {
		return 0
	}
	return n
}

// strengthOf is wireStrength for a wire that remembers what is around it.
func (l *level) strengthOf(p pos) int {
	if n, ok := l.tension(l.knotAt(p)); ok {
		return int(n)
	}
	return l.wireStrength(p)
}

// wireStrength returns the power a wire should have.
func (l *level) wireStrength(p pos) int {
	t := l.b.table
	l.mute = true
	n := l.supply(p)
	l.mute = false
	if n == fullPower {
		return n
	}
	roofed := l.roofed(p)
	for _, side := range block.Sides {
		at := block.Next(p, side)
		beside := l.get(at)
		if l.kind(beside).is(wire) {
			n = max(n, t.Get(beside, block.Power)-1)
		}
		next := geom.Down
		if t.Any(beside, registry.Conducts) {
			if roofed {
				continue
			}
			next = geom.Up
		}
		if other := l.get(block.Next(at, next)); l.kind(other).is(wire) {
			n = max(n, t.Get(other, block.Power)-1)
		}
	}
	return n
}

// scattered returns a place and its neighbours in the order in which wires tell them about a new power. The order
// depends on the coordinates, and some machines work only in certain places because of it.
func scattered(p pos) (list [7]pos) {
	list[0] = p
	for side := geom.Down; side <= geom.East; side++ {
		list[side+1] = block.Next(p, side)
	}
	bucket := func(p pos) uint32 {
		h := uint32((p.Y+p.Z*31)*31 + p.X)
		return (h ^ h>>16) & 15
	}
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && bucket(list[j]) < bucket(list[j-1]); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
	return list
}

func (l *level) updateWire(p pos, s state) {
	if l.settings.Wires.Quick {
		l.updateNet(p, s)
		return
	}
	if l.b.directed {
		l.flowOn(p, s)
		return
	}
	t := l.b.table
	old := t.Get(s, block.Power)
	now := l.strengthOf(p)
	if now == old {
		return
	}
	if now = l.current(p, s, old, now); now == old {
		return
	}
	if l.get(p) == s {
		l.set(p, t.With(s, block.Power, now), 0)
	}
	for _, at := range scattered(p) {
		l.around(at, t.Block(s), noFace)
	}
}

// aroundWire tells the neighbours of a wire and their neighbours that it is connected differently.
func (l *level) aroundWire(p pos) {
	s := l.get(p)
	if !l.kind(s).is(wire) {
		return
	}
	l.around(p, l.b.table.Block(s), noFace)
	l.aroundAll(p, s)
}

func (l *level) aroundNextWires(p pos) {
	for _, side := range block.Sides {
		l.aroundWire(block.Next(p, side))
	}
	for _, side := range block.Sides {
		at := block.Next(p, side)
		if l.b.table.Any(l.get(at), registry.Conducts) {
			l.aroundWire(block.Next(at, geom.Up))
		} else {
			l.aroundWire(block.Next(at, geom.Down))
		}
	}
}

func placedWire(l *level, p pos, s, old state, _ bool) {
	if l.kind(old) == l.kind(s) {
		return
	}
	if l.b.directed {
		l.way = l.anyWay(p)
	}
	l.updateWire(p, s)
	if now := l.get(p); now != s && (l.b.directed || l.settings.Wires.Quick) && l.kind(now).is(wire) {
		l.reshapeAround(p, now, 0, deepest-1) // the power alone changes no wires around it
		shapeWireDiagonals(l, p, now, 0, deepest-1)
	}
	l.around(block.Next(p, geom.Up), l.b.table.Block(s), noFace)
	l.around(block.Next(p, geom.Down), l.b.table.Block(s), noFace)
	l.aroundNextWires(p)
}

func removedWire(l *level, p pos, s state, moved bool) {
	if moved {
		return
	}
	l.aroundAll(p, s)
	if l.b.directed && !l.settings.Wires.Quick {
		l.flowOff(p, s)
	} else if l.wireStrength(p) != l.b.table.Get(s, block.Power) {
		for _, at := range scattered(p) {
			l.around(at, l.b.table.Block(s), noFace)
		}
	}
	l.aroundNextWires(p)
}

func updateWireBlock(l *level, p pos, s state, _ registry.ID, _ bool) {
	if wireStands(l, p, s) {
		l.updateWire(p, s)
	} else {
		l.destroy(p, true)
	}
}

// useWire turns a dot into a cross and back.
func useWire(l *level, p pos, s state, c *Click) result {
	if !c.By.Builds(p, s) {
		return passed
	}
	next := s
	switch {
	case isCross(l, s):
		next = l.wireForm(p, l.wireSides(s, block.WireNone))
	case isDot(l, s):
		next = l.wireForm(p, l.wireSides(s, block.WireSide))
	}
	if next == s {
		return passed
	}
	l.set(p, next, notify)
	for _, side := range block.Sides {
		property := block.SideProperty(side)
		if l.b.table.Is(s, property) != l.b.table.Is(next, property) && l.b.table.Any(l.get(block.Next(p, side)), registry.Conducts) {
			l.around(block.Next(p, side), l.b.table.Block(s), block.Opposite(side))
		}
	}
	return done
}

// --- tripwire -------------------------------------------------------------------------------------------------------

const (
	stringReach = 42
	stringDelay = 10
)

func (l *level) stringJoins(s state, side face) bool {
	k := l.kind(s)
	return k.is(tripwire) || k.is(tripwireHook) && l.b.table.Facing(s) == block.Opposite(side)
}

func shapeString(l *level, _ pos, s state, side face, beside state) state {
	if !block.Horizontal(side) {
		return s
	}
	return l.b.table.Put(s, block.SideProperty(side), l.stringJoins(beside, side))
}

func placedString(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) {
		l.tug(p, s)
	}
}

func removedString(l *level, p pos, s state, moved bool) {
	if !moved {
		l.tug(p, l.b.table.Put(s, block.Powered, true))
	}
}

// tug lets the hooks at the ends of a string look at it again.
func (l *level) tug(p pos, s state) {
	t := l.b.table
	for _, side := range [2]face{geom.South, geom.West} {
		for i := int32(1); i < stringReach; i++ {
			at := block.Far(p, side, i)
			there := l.get(at)
			if l.kind(there).is(tripwireHook) {
				if t.Facing(there) == block.Opposite(side) {
					l.tighten(at, there, false, true, i, s)
				}
				break
			}
			if !l.kind(there).is(tripwire) {
				break
			}
		}
	}
}

func tickString(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Powered) {
		l.pressString(p, s, l.loadOn(p, s, l.stringArea(p, s), true, false, false) > 0)
	}
}

// insideString asks about somebody who touches a string between hooks. Any other string is of no use, so nobody asks.
func insideString(l *level, p pos, s state, e being) {
	t := l.b.table
	if t.Is(s, block.Powered) || !entity.Overlap(block.Placed(l.stringArea(p, s), p), e.Body.Box()) || !l.b.env.Beings.Describe(e).Weighs {
		return
	}
	if !t.Is(s, block.Attached) || l.mayTread(p, s, e) {
		l.pluckString(p)
	}
}

// pluckString presses a string that a listener may have pressed or taken away since.
func (l *level) pluckString(p pos) {
	if s := l.get(p); l.kind(s).is(tripwire) {
		l.pressString(p, l.b.table.Put(s, block.Powered, false), true)
	}
}

// stringArea is where a string feels somebody. A tied one lies lower than a loose one.
func (l *level) stringArea(p pos, s state) geom.AABB {
	if drawn := l.b.table.Outline(s, p); len(drawn) > 0 {
		return drawn[0]
	}
	return plateArea
}

const graze = 1e-5

// pluck presses a string that an entity has met on a straight way.
func (l *level) pluck(p pos, e being, from, to geom.Vec3) {
	s, hears := l.get(p), l.b.env.Listener
	if !l.kind(s).is(tripwire) || l.b.table.Is(s, block.Powered) || !l.b.env.Beings.Describe(e).Weighs {
		return
	}
	area, body := entity.Grow(block.Placed(l.stringArea(p, s), p), -graze, -graze, -graze), e.Body.Size.At(geom.Vec3{})
	area.Min, area.Max = geom.Vec3{X: area.Min.X - body.Max.X, Y: area.Min.Y - body.Max.Y, Z: area.Min.Z - body.Max.Z}, geom.Vec3{X: area.Max.X - body.Min.X, Y: area.Max.Y - body.Min.Y, Z: area.Max.Z - body.Min.Z}
	if _, _, meets := block.Clip(area, from, to); !meets {
		return
	}
	at := l.place(p, s)
	if (l.b.hot&Insides == 0 || hears.Crossing(e, at)) && (!l.b.table.Is(s, block.Attached) || l.mayTread(p, s, e)) {
		l.pluckString(p)
	}
}

func (l *level) pressString(p pos, s state, on bool) {
	if on != l.b.table.Is(s, block.Powered) {
		s = l.b.table.Put(s, block.Powered, on)
		l.set(p, s, notify)
		l.tug(p, s)
	}
	if on {
		l.schedule(p, s, stringDelay)
	}
}

const hooksQuit = 775 // protocol from which on a hook that is broken only lets go of the other one, without a sound, and leaves the string as it is

// tighten finds out whether a hook is connected to another one, and whether something is on the string between them.
// at and cut stand for a string that is about to change, when at is positive.
func (l *level) tighten(p pos, s state, gone, again bool, at int32, cut state) {
	t := l.b.table
	way := t.Facing(s)
	was, wasOn := t.Is(s, block.Attached), t.Is(s, block.Powered)
	attached, on := !gone, false
	length := int32(0)
	var between [stringReach]state
	for i := int32(1); i < stringReach; i++ {
		there := l.get(block.Far(p, way, i))
		if l.kind(there).is(tripwireHook) {
			if t.Facing(there) == block.Opposite(way) {
				length = i
			}
			break
		}
		if !l.kind(there).is(tripwire) && i != at {
			attached = false
			continue
		}
		if i == at {
			there = cut
		}
		armed := !t.Is(there, block.Disarmed)
		on = on || armed && t.Is(there, block.Powered)
		between[i] = there
		if i == at {
			l.schedule(p, s, stringDelay)
			attached = attached && armed
		}
	}
	attached = attached && length > 1
	on = on && attached
	next := t.Put(t.Put(t.With(t.Default(t.Block(s)), block.Facing, int(way)), block.Attached, attached), block.Powered, on)
	asks := on != wasOn && l.b.hot&Currents != 0
	if other := block.Far(p, way, length); length > 0 && (!asks || l.hookTurns(other, l.get(other), on)) {
		if asks && !l.kind(l.get(other)).is(tripwireHook) { // a listener has taken it away
			return
		}
		l.set(other, t.Turn(next, block.Opposite(way)), notify)
		l.aroundHook(other, next, block.Opposite(way))
		if gone && l.b.data.Version.Protocol >= hooksQuit {
			return
		}
		l.hookSound(other, attached, on, was, wasOn)
	}
	turns := true
	if asks {
		if !gone && l.get(p) != s {
			return
		}
		if turns = l.hookTurns(p, s, on); !gone && l.get(p) != s {
			return
		}
	}
	if turns {
		l.hookSound(p, attached, on, was, wasOn)
	}
	if !gone && turns && (l.settings.LooseHooks || l.kind(l.get(p)).is(tripwireHook)) {
		l.set(p, next, notify)
		if again {
			l.aroundHook(p, next, way)
		}
	}
	if was == attached {
		return
	}
	for i := int32(1); i < length; i++ {
		if between[i] != block.Air {
			if at := block.Far(p, way, i); l.kind(l.get(at)).is(tripwire) {
				l.set(at, t.Put(between[i], block.Attached, attached), notify)
			}
		}
	}
}

// hookTurns asks whether a hook turns on or off. With any other answer it stays as it is, tied or loose, and makes no sound.
func (l *level) hookTurns(p pos, s state, on bool) bool {
	old, now := fullPower, 0
	if on {
		old, now = now, old
	}
	return l.current(p, s, old, now) == now
}

func (l *level) hookSound(p pos, attached, on, was, wasOn bool) {
	x := &l.b.sounds
	switch {
	case on && !wasOn:
		l.sound(p, x.TripwireClickOn, 0.4, 0.6, 0)
	case !on && wasOn:
		l.sound(p, x.TripwireClickOff, 0.4, 0.5, 0)
	case attached && !was:
		l.sound(p, x.TripwireAttach, 0.4, 0.7, 0)
		l.noiseAt(noise.BlockAttach, p, nil, 0)
	case !attached && was:
		l.sound(p, x.TripwireDetach, 0.4, 1.2/(l.b.rand.Float32()*0.2+0.9), 0)
		l.noiseAt(noise.BlockDetach, p, nil, 0)
	}
}

func (l *level) aroundHook(p pos, s state, way face) {
	l.around(p, l.b.table.Block(s), noFace)
	l.around(block.Next(p, block.Opposite(way)), l.b.table.Block(s), noFace)
}

func tickHook(l *level, p pos, s state) { l.tighten(p, s, false, true, -1, 0) }

func followHook(l *level, p pos, s state, _ *placing) { l.tighten(p, s, false, false, -1, 0) }

func removedHook(l *level, p pos, s state, moved bool) {
	t := l.b.table
	if moved {
		return
	}
	attached, on := t.Is(s, block.Attached), t.Is(s, block.Powered)
	if attached || on {
		l.tighten(p, s, true, false, -1, 0)
	}
	if on {
		l.aroundHook(p, s, t.Facing(s))
	}
}

func hookStrong(l *level, p pos, s state, side face) int {
	if side == block.Opposite(l.b.table.Facing(s)) {
		return whenPowered(l, p, s, side)
	}
	return 0
}
