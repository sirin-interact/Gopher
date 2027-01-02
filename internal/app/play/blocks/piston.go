package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// pushLimit is how many blocks a piston moves.
const pushLimit = 12

// Kinds of the block event of a piston.
const (
	pistonExtends uint8 = iota
	pistonPulls
	pistonDrops // retracts so soon that it leaves the block behind
)

func (l *level) extended(s state) bool { return l.b.table.Is(s, block.Extended) }

func (l *level) fitsBase(head, base state) bool {
	t, k := l.b.table, l.kind(base)
	return k.is(pistonBase) && l.extended(base) && t.Facing(base) == t.Facing(head) && k.is(sticky) == (t.Get(head, block.Type) == block.PistonSticky)
}

// pistonFed reports whether a piston has power. Power for the place above it counts too.
func (l *level) pistonFed(p pos, facing face) bool {
	return l.arrives(p, everyDoor&^(1<<facing)) > 0 || l.arrives(l.atop(p), everyDoor&^below) > 0
}

// atop returns the place above a block that takes power from there too. When the block has a knot, the place gets one.
func (l *level) atop(p pos) pos {
	up := block.Next(p, geom.Up)
	if l.knots.find(p) >= 0 && l.knots.find(up) < 0 {
		l.tie(up, l.get(up))
	}
	return up
}

func placedPiston(l *level, p pos, s, old state, _ bool) {
	if l.kind(old) != l.kind(s) {
		l.checkPiston(p, s)
	}
}

func updatePiston(l *level, p pos, s state, _ registry.ID, _ bool) { l.checkPiston(p, s) }

func (l *level) checkPiston(p pos, s state) {
	facing := l.b.table.Facing(s)
	switch fed := l.pistonFed(p, facing); {
	case fed && !l.extended(s):
		if _, _, ok := l.pushed(p, facing, true); ok {
			l.announce(p, s, pistonExtends, uint8(facing))
		}
	case !fed && l.extended(s):
		if !l.kind(s).is(sticky) && !l.b.env.Listener.Moving(l.place(p, s), facing, false, nil) {
			return
		}
		kind := pistonPulls
		if m := l.movingAt(block.Far(p, facing, 2)); m != nil && m.facing == facing && m.extending && (m.progress < 0.5 || l.world.Time == m.ticked) {
			kind = pistonDrops
		}
		l.announce(p, s, kind, uint8(facing))
	}
}

// movable reports whether a piston gets a block out of its place.
func (l *level) movable(p pos, s state, way face, breaks bool, piston face) bool {
	t := l.b.table
	info, k := t.Info(s), l.kind(s)
	switch {
	case !l.inside(p) || !l.loaded(p) || !l.ends.Holds(p):
		return false
	case t.Any(s, registry.Air):
		return true
	case info.Hardness < 0 || way == geom.Down && p.Y == l.Dim.MinY || way == geom.Up && p.Y == l.Dim.MinY+l.Dim.Height()-1:
		return false
	case k.is(pistonBase):
		return !l.extended(s)
	}
	switch info.Push {
	case registry.PushBlocked:
		return false
	case registry.PushBreaks:
		return breaks
	case registry.PushOnly:
		return way == piston
	}
	return k.entity == nil
}

func (l *level) sticks(s state) bool { return l.b.is(s, l.b.known.slime) || l.b.is(s, l.b.known.honey) }

// stuck reports whether two neighbours hold on to each other. Slime and honey do not.
func (l *level) stuck(a, b state) bool {
	if l.sticks(a) && l.sticks(b) {
		return l.b.table.Block(a) == l.b.table.Block(b)
	}
	return l.sticks(a) || l.sticks(b)
}

// shove is the search for the blocks one stroke of a piston moves.
type shove struct {
	l      *level
	piston pos
	facing face // of the piston
	way    face // of the blocks
	push   []pos
	breaks []pos
}

type stroke struct {
	push, breaks []pos
	ok           bool
}

func (l *level) strokeBlocks(p pos, s state, facing face, extend bool) ([]pos, []pos, bool) {
	if extend {
		if j := l.surveyed(p, s, checkPiston); j != nil {
			r := &l.b.survey.strokes[j.value]
			return r.push, r.breaks, r.ok
		}
	}
	return l.pushed(p, facing, extend)
}

// pushed returns the blocks that move and those that break. It fails when something does not move.
func (l *level) pushed(piston pos, facing face, extend bool) (push, breaks []pos, ok bool) {
	x := shove{l: l, piston: piston, facing: facing, way: facing}
	start := block.Next(piston, facing)
	if !extend {
		x.way, start = block.Opposite(facing), block.Far(piston, facing, 2)
	}
	s := l.get(start)
	if !l.movable(start, s, x.way, false, facing) {
		if extend && l.b.table.Info(s).Push == registry.PushBreaks && l.inside(start) {
			return nil, []pos{start}, true
		}
		return nil, nil, false
	}
	if !x.line(start, x.way) {
		return nil, nil, false
	}
	for i := 0; i < len(x.push); i++ {
		if l.sticks(l.get(x.push[i])) && !x.branches(x.push[i]) {
			return nil, nil, false
		}
	}
	return x.push, x.breaks, true
}

// line adds the block at p with all blocks before it, and those that stick behind it.
func (x *shove) line(p pos, from face) bool {
	l := x.l
	s := l.get(p)
	if l.b.table.Any(s, registry.Air) || !l.movable(p, s, x.way, false, from) || p == x.piston || slices.Contains(x.push, p) {
		return true
	}
	back := block.Opposite(x.way)
	n := int32(1)
	if len(x.push)+1 > pushLimit {
		return false
	}
	for l.sticks(s) {
		at := block.Far(p, back, n)
		behind := l.get(at)
		if l.b.table.Any(behind, registry.Air) || !l.stuck(s, behind) || !l.movable(at, behind, x.way, false, back) || at == x.piston {
			break
		}
		if n++; int(n)+len(x.push) > pushLimit {
			return false
		}
		s = behind
	}
	added := 0
	for i := n - 1; i >= 0; i-- {
		x.push = append(x.push, block.Far(p, back, i))
		added++
	}
	for ahead := int32(1); ; ahead++ {
		at := block.Far(p, x.way, ahead)
		if i := slices.Index(x.push, at); i >= 0 {
			// Blocks of an earlier line move first, so this line goes before them.
			line := slices.Clone(x.push[len(x.push)-added:])
			x.push = slices.Insert(x.push[:len(x.push)-added], i, line...)
			for j := range i + added + 1 {
				if l.sticks(l.get(x.push[j])) && !x.branches(x.push[j]) {
					return false
				}
			}
			return true
		}
		s := l.get(at)
		if l.b.table.Any(s, registry.Air) {
			return true
		}
		if !l.movable(at, s, x.way, true, x.way) || at == x.piston {
			return false
		}
		if l.b.table.Info(s).Push == registry.PushBreaks {
			x.breaks = append(x.breaks, at)
			return true
		}
		if len(x.push) >= pushLimit {
			return false
		}
		x.push = append(x.push, at)
		added++
	}
}

// branches adds the lines beside a sticky block.
func (x *shove) branches(p pos) bool {
	s := x.l.get(p)
	for side := geom.Down; side <= geom.East; side++ {
		if block.AxisOf(side) == block.AxisOf(x.way) {
			continue
		}
		at := block.Next(p, side)
		if x.l.stuck(x.l.get(at), s) && !x.line(at, side) {
			return false
		}
	}
	return true
}

func eventPiston(l *level, p pos, s state, what, _ uint8) bool {
	t := l.b.table
	facing := t.Facing(s)
	out := t.Put(s, block.Extended, true)
	switch fed := l.pistonFed(p, facing); {
	case fed && what != pistonExtends:
		l.set(p, out, 0)
		return false
	case !fed && what == pistonExtends:
		return false
	}
	if what == pistonExtends {
		if !l.stroke(p, s, facing, true) {
			return false
		}
		if l.kind(l.get(p)) != l.kind(s) && !l.settings.HeadlessPistons {
			return true // the stroke has destroyed it
		}
		l.set(p, out, notify|moved)
		l.sound(p, l.b.sounds.PistonExtend, 0.5, l.b.rand.Float32()*0.25+0.6, 0)
		l.noiseAt(noise.BlockActivate, p, nil, s)
		return true
	}
	front := block.Next(p, facing)
	l.finishMoving(front)
	k := l.kind(s)
	mover := t.With(t.Turn(l.b.known.mover, facing), block.Type, block.PistonNormal)
	if k.is(sticky) {
		mover = t.With(mover, block.Type, block.PistonSticky)
	}
	l.putMoving(p, mover, &movingData{state: t.Turn(k.base, facing), facing: facing, source: true}, rigid|unplaced)
	l.around(p, t.Block(mover), noFace)
	l.reshapeAround(p, mover, 0, deepest)
	if k.is(sticky) {
		far := block.Far(p, facing, 2)
		there := l.get(far)
		dropped := false
		if m := l.movingAt(far); m != nil && m.facing == facing && m.extending {
			l.finishMoving(far)
			dropped = true
		}
		if !dropped {
			pulls := what == pistonPulls && !t.Any(there, registry.Air) && l.movable(far, there, block.Opposite(facing), false, facing) &&
				(t.Info(there).Push == registry.PushPull || l.kind(there).is(pistonBase))
			if !pulls || !l.stroke(p, s, facing, false) {
				l.dropHead(front, facing)
			}
		}
	} else {
		l.dropHead(front, facing)
	}
	l.sound(p, l.b.sounds.PistonContract, 0.5, l.b.rand.Float32()*0.15+0.6, 0)
	l.noiseAt(noise.BlockDeactivate, p, nil, s)
	return true
}

// dropHead removes the head of a piston that retracts. Somebody may have put another block there.
func (l *level) dropHead(front pos, facing face) {
	if there := l.get(front); l.settings.BreakingPistons || l.kind(there).is(pistonHead) && l.b.table.Facing(there) == facing {
		l.set(front, block.Air, notify)
	}
}

// stroke moves everything one block.
func (l *level) stroke(p pos, s state, facing face, extend bool) bool {
	t := l.b.table
	front := block.Next(p, facing)
	if !extend && l.kind(l.get(front)).is(pistonHead) {
		l.set(front, block.Air, rigid)
	}
	push, breaks, ok := l.strokeBlocks(p, s, facing, extend)
	if !ok {
		return false
	}
	now := l.get(p)
	if !l.b.env.Listener.Moving(l.place(p, s), facing, extend, slices.Concat(push, breaks)) || l.get(p) != now {
		l.balked = append(l.balked, p)
		return false
	}
	// The listener may have changed the blocks.
	if push, breaks, ok = l.strokeBlocks(p, s, facing, extend); !ok {
		return false
	}
	way := facing
	if !extend {
		way = block.Opposite(facing)
	}
	states, left := make([]state, len(push)), slices.Clone(push)
	for i, at := range push {
		states[i] = l.get(at)
	}
	gone := make([]state, len(breaks))
	for i := len(breaks) - 1; i >= 0; i-- {
		at := breaks[i]
		gone[i] = l.get(at)
		l.oust(&Broken{Pos: at, State: gone[i], Entity: l.entity(at)}, p, block.Air, rigid)
	}
	missed := func() {
		for i := len(breaks) - 1; i >= 0; i-- {
			l.reshapeAround(breaks[i], block.Air, 0, deepest-1)
			l.around(breaks[i], t.Block(gone[i]), noFace)
		}
	}
	// Who has heard of the drops may have put something in the way, or taken the piston.
	open := !slices.ContainsFunc(breaks, func(at pos) bool { return !l.air(at) }) && l.get(p) == now
	for i, at := range push {
		open = open && l.get(at) == states[i]
	}
	if !open {
		l.balked = append(l.balked, p)
		missed()
		return false
	}
	arrives := func(at pos) {
		if i := slices.Index(left, at); i >= 0 {
			left = slices.Delete(left, i, i+1)
		}
	}
	how := rigid | moved | sealed
	if l.settings.DoublingPistons {
		how = moved | sealed
	}
	for i := len(push) - 1; i >= 0; i-- {
		if !l.settings.DoublingPistons {
			// Each block leaves its place first. An update on the way, such as from an observer that goes, would double it otherwise.
			states[i] = l.get(push[i])
			l.set(push[i], block.Air, rigid|moved)
		}
		to := block.Next(push[i], way)
		arrives(to)
		l.putMoving(to, t.Turn(l.b.known.mover, facing), &movingData{state: states[i], facing: facing, extending: extend}, how)
	}
	if extend {
		head := t.With(t.Turn(l.b.known.pistonHead, facing), block.Type, block.PistonNormal)
		if l.kind(s).is(sticky) {
			head = t.With(head, block.Type, block.PistonSticky)
		}
		arrives(front)
		l.putMoving(front, t.With(t.Turn(l.b.known.mover, facing), block.Type, t.Get(head, block.Type)), &movingData{state: head, facing: facing, extending: true, source: true}, rigid|moved|sealed)
	}
	// Those beside see that something comes as soon as it is on its way, as observers do.
	seen := func(at pos) {
		if now := l.get(at); l.kind(now).is(movingPiston) {
			l.reshapeAround(at, now, 0, deepest-1)
		}
	}
	for i := len(push) - 1; i >= 0 && !l.settings.DoublingPistons; i-- {
		seen(block.Next(push[i], way))
	}
	if extend {
		seen(front)
	}
	was := func(at pos) state { return states[slices.Index(push, at)] }
	for _, at := range left {
		old := was(at)
		if l.settings.DoublingPistons {
			l.set(at, block.Air, rigid|moved)
		}
		if k := l.kind(old); k.diagonal != nil {
			k.diagonal(l, at, old, 0, deepest-1)
		}
		l.reshapeAround(at, block.Air, 0, deepest-1)
	}
	missed()
	for i := len(push) - 1; i >= 0; i-- {
		l.around(push[i], t.Block(states[i]), noFace)
	}
	if extend {
		l.around(front, t.Block(l.b.known.pistonHead), noFace)
	}
	return true
}

func removedHead(l *level, p pos, s state, _ bool) {
	at := block.Next(p, block.Opposite(l.b.table.Facing(s)))
	if base := l.get(at); l.fitsBase(s, base) {
		l.destroy(at, true)
	}
}

func shapeHead(l *level, p pos, s state, side face, _ state) state {
	if side == block.Opposite(l.b.table.Facing(s)) && !pistonHeadStands(l, p, s) {
		return block.Air
	}
	return s
}

// updateHead passes an update on to the piston behind the head.
func updateHead(l *level, p pos, s state, source registry.ID, _ bool) {
	if pistonHeadStands(l, p, s) {
		l.tell(block.Next(p, block.Opposite(l.b.table.Facing(s))), source, p)
	}
}

// movingData is a block on its way.
type movingData struct {
	state     state
	facing    face // of the piston
	extending bool
	source    bool // the piston itself or its head
	progress  float64
	before    float64
	ticked    int64
	table     *block.Table
}

func (m *movingData) way() face {
	if m.extending {
		return m.facing
	}
	return block.Opposite(m.facing)
}

func (l *level) movingAt(p pos) *movingData {
	if e := l.entity(p); e != nil {
		m, _ := e.Data.(*movingData)
		return m
	}
	return nil
}

func (l *level) putMoving(p pos, s state, m *movingData, how change) {
	m.table = l.b.table
	l.dropEntity(p)
	l.set(p, s, how)
	if l.get(p) == s {
		l.dropEntity(p)
		l.adoptData(p, l.b.known.pistonEntity, m)
		if !m.source || !m.extending { // clients are told of a new head, all else they move by themselves after the block event
			l.b.env.Audience.Hush(l.Level, p)
		}
	}
}

func (l *level) runMoving(p pos, m *movingData) {
	m.ticked = l.world.Time
	m.before = m.progress
	if m.before < 1 {
		next := min(m.progress+0.5, 1)
		l.carry(p, m, next)
		m.progress = next
		return
	}
	l.dropEntity(p)
	if !l.kind(l.get(p)).is(movingPiston) {
		return
	}
	s := l.settle(p, m.state)
	if l.b.table.Any(s, registry.Air) {
		l.set(p, m.state, rigid|unplaced)
		l.become(p, m.state, s, notify, deepest)
		return
	}
	s = l.b.table.Put(s, block.Waterlogged, false)
	l.set(p, s, notify|moved)
	l.tell(p, l.b.table.Block(s), p)
}

// finishMoving puts a block that is on its way in its place at once.
func (l *level) finishMoving(p pos) {
	m := l.movingAt(p)
	if m == nil || m.before >= 1 {
		return
	}
	l.dropEntity(p)
	if !l.kind(l.get(p)).is(movingPiston) {
		return
	}
	s := block.Air
	if !m.source {
		s = l.settle(p, m.state)
	}
	l.set(p, s, notify)
	l.tell(p, l.b.table.Block(s), p)
}

// longArm is the progress up to which the arm of a head that comes back reaches into the piston.
const longArm = 0.25

// wallsOf returns the boxes of a block on its way, as if it stood at the end of it. Of a piston that retracts that is the head.
func (l *level) wallsOf(m *movingData) []geom.AABB {
	if m.source && !m.extending {
		head := l.b.table.Turn(l.b.known.pistonHead, m.facing)
		if m.progress > longArm {
			head = l.b.table.With(head, block.Short, 1)
		}
		return l.b.table.Walls(head)
	}
	return l.b.table.Walls(m.state)
}

// behind returns a box of a block that is on its way to p, where that is now.
func (m *movingData) behind(b geom.AABB, p pos) geom.AABB {
	way, left := block.Toward(m.way()), m.progress-1
	return block.Shift(block.Placed(b, p), way.X*left, way.Y*left, way.Z*left)
}

// appendMoving adds what the block on its way to p puts in the way. Who is pushed goes through all blocks that are on the same way.
func (l *level) appendMoving(dst []geom.AABB, p pos) []geom.AABB {
	m := l.movingAt(p)
	if m == nil {
		return dst
	}
	if m.source && !m.extending {
		for _, b := range l.b.table.Walls(l.b.table.Put(m.state, block.Extended, true)) {
			dst = append(dst, block.Placed(b, p))
		}
	}
	if m == l.mover || l.mover != nil && m.way() == l.haul && m.progress < 1 {
		return dst
	}
	for _, b := range l.wallsOf(m) {
		dst = append(dst, m.behind(b, p))
	}
	return dst
}

// sweep returns the room that a box goes through on the next part of its way.
func sweep(b geom.AABB, way face, step float64) geom.AABB {
	switch way {
	case geom.Down:
		b.Min.Y, b.Max.Y = b.Min.Y-step, b.Min.Y
	case geom.Up:
		b.Min.Y, b.Max.Y = b.Max.Y, b.Max.Y+step
	case geom.North:
		b.Min.Z, b.Max.Z = b.Min.Z-step, b.Min.Z
	case geom.South:
		b.Min.Z, b.Max.Z = b.Max.Z, b.Max.Z+step
	case geom.West:
		b.Min.X, b.Max.X = b.Min.X-step, b.Min.X
	case geom.East:
		b.Min.X, b.Max.X = b.Max.X, b.Max.X+step
	}
	return b
}

func holds(b geom.AABB, p geom.Vec3) bool {
	return p.X >= b.Min.X && p.X <= b.Max.X && p.Y >= b.Min.Y && p.Y <= b.Max.Y && p.Z >= b.Min.Z && p.Z <= b.Max.Z
}

// wayOut returns how far a box has to go to get out of a room at the far end.
func wayOut(room, b geom.AABB, way face) float64 {
	return [6]float64{
		geom.Down: b.Max.Y - room.Min.Y, geom.Up: room.Max.Y - b.Min.Y, geom.North: b.Max.Z - room.Min.Z,
		geom.South: room.Max.Z - b.Min.Z, geom.West: b.Max.X - room.Min.X, geom.East: room.Max.X - b.Min.X,
	}[way]
}

// shoved is somebody in the way of a moving block, and how far he has to go.
type shoved struct {
	who being
	far float64
}

const (
	shoveMargin  = 0.01   // blocks that a piston pushes farther than it gets
	mostShoved   = 0.51   // blocks that all pistons together push somebody along an axis in a tick
	honeyHolds   = 0.9375 // blocks above its lower side from which on honey takes along who stands there
	honeyCarries = 1.5    // up to which, such as somebody on a slab on the honey
	rounding     = 1e-6

	slimePushesPlayers = 777 // protocol of 26.3, from which on slime moves players on the server, too
)

// budged is somebody who notices that a piston has moved him.
type budged interface {
	Budged(*entity.Entity, *entity.Space)
}

// carry moves the beings in the way of a moving block, and those that stick to it.
func (l *level) carry(p pos, m *movingData, next float64) {
	step, way, launch := next-m.progress, m.way(), l.b.is(m.state, l.b.known.slime)
	var hit []shoved
	for _, b := range l.wallsOf(m) {
		at, before := m.behind(b, p), hit
		room := sweep(at, way, step)
		reach := room
		if launch { // also whom it only surrounds
			to := block.Toward(way)
			reach = block.Stretch(at, to.X*step, to.Y*step, to.Z*step)
		}
		l.Ents.InBox(reach, func(e being) bool {
			far := 0.0
			if box := e.Body.Box(); entity.Overlap(room, box) {
				far = min(wayOut(room, box, way), step) + shoveMargin
			}
			if i := slices.IndexFunc(before, func(h shoved) bool { return h.who == e }); i < 0 {
				hit = append(hit, shoved{e, far})
			} else {
				hit[i].far = max(hit[i].far, far)
			}
			return true
		})
	}
	l.mover = m
	defer func() { l.mover = nil }()
	for _, h := range hit {
		if !l.has(h.who) {
			continue
		}
		if launch && h.who.Type != l.b.known.player { // clients of players do that on their own
			l.fling(h.who, way)
		} else if launch && l.b.data.Version.Protocol < slimePushesPlayers {
			continue
		}
		was := wayOut(block.Placed(block.Cube, p), h.who.Body.Box(), m.facing)
		if l.haulBy(h.who, way, h.far); m.source && !m.extending {
			l.throwOut(p, m, h.who, was)
		}
	}
	if l.b.is(m.state, l.b.known.honey) && block.Horizontal(way) {
		at := m.behind(block.Cube, p)
		at.Min.Y, at.Max.Y = at.Min.Y+honeyHolds, at.Min.Y+honeyCarries
		at = entity.Grow(at, rounding, rounding, rounding)
		l.visit(at, func(e being) bool { return e.Body.OnGround && holds(at, e.Body.Pos) }, func(e being) { l.haulBy(e, way, step) })
	}
}

// haulBy pushes somebody, but not farther than all pistons together may in a tick. He keeps his speed unless he hits something.
func (l *level) haulBy(e being, way face, far float64) {
	if l.hauled == nil {
		l.hauled = map[entity.ID]geom.Vec3{}
	}
	if now := l.world.Time; l.hauledAt != now {
		clear(l.hauled)
		l.hauledAt = now
	}
	done, to := l.hauled[e.ID], block.Toward(way)
	part := func(done, by float64) float64 { return min(max(done+by, -mostShoved), mostShoved) - done }
	by := geom.Vec3{X: part(done.X, to.X*far), Y: part(done.Y, to.Y*far), Z: part(done.Z, to.Z*far)}
	if by == (geom.Vec3{}) {
		return
	}
	l.hauled[e.ID] = done.Plus(by)
	l.haul = way
	c, ok := l.shove(e, by)
	if !ok {
		return
	}
	v := e.Body.Vel
	if c.X {
		v.X = 0
	}
	if c.Y {
		v.Y = 0
	}
	if c.Z {
		v.Z = 0
	}
	l.setSpeed(e, v)
	if e.Type != l.b.known.player { // whose client knows that
		e.Body.OnGround = c.Y && by.Y < 0
		e.Next.OnGround = e.Body.OnGround
	}
	if x, ok := e.Logic.(budged); ok {
		x.Budged(e, l.space)
	}
}

// throwOut pushes somebody out of a piston that retracts, after its head has pushed him in. was is how deep he was in it before.
func (l *level) throwOut(p pos, m *movingData, e being, was float64) {
	room := block.Placed(block.Cube, p)
	if !l.has(e) || !entity.Overlap(room, e.Body.Box()) {
		return
	}
	far := wayOut(room, e.Body.Box(), m.facing)
	switch was -= rounding; { // all measured
	case was <= 0.25:
		far += 2 * shoveMargin
	case was <= 0.5:
		far += shoveMargin
	case was <= 0.75:
		far = max(far-0.25+shoveMargin, mostShoved)
	default:
		return
	}
	l.haulBy(e, m.facing, far)
}

// Save implements the saved form of a moving block.
func (m *movingData) Save(into *nbt.Compound) {
	into.Put("blockState", m.table.Data.SaveState(m.state)).Put("facing", int32(m.facing)).Put("progress", float32(m.before)).
		PutBool("extending", m.extending).PutBool("source", m.source)
}

// Untold keeps the data from those who have the chunk and have seen the piston begin. Recorded on Paper 26.4.1 and 1.21.11: they get the block and the event, and none of the
// data. Who gets the chunk on the way finds the data of all moving blocks in it.
func (*movingData) Untold() {}

func (m *movingData) ClientData() *nbt.Compound {
	c := nbt.NewCompound()
	m.Save(c)
	return c
}

func readMoving(b *Blocks, c *nbt.Compound) entityData {
	m := &movingData{table: b.table, state: readState(b.table, c, "blockState")}
	facing, _ := c.Int32("facing")
	m.facing = face(min(max(facing, 0), int32(geom.East)))
	m.progress, _ = c.Float64("progress")
	m.before = m.progress
	m.extending, _ = c.Bool("extending")
	m.source, _ = c.Bool("source")
	return m
}

func runMovingPiston(l *level, p pos, _ state, e *world.BlockEntity) {
	if m, ok := e.Data.(*movingData); ok {
		l.runMoving(p, m)
	}
}
