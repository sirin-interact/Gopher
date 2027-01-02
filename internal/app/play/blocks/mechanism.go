package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// --- doors, trapdoors and gates -------------------------------------------------------------------------------------

func (l *level) creak(p pos, id registry.ID, except being) {
	if except != nil {
		l.sound(p, id, 1, l.b.rand.Float32()*0.1+0.9, except.ID)
		return
	}
	l.sound(p, id, 1, l.b.rand.Float32()*0.1+0.9, 0)
}

func (l *level) doorSound(p pos, s state, open bool, by being) {
	w := &l.kind(s).wood
	id := w.doorClose
	switch k := l.kind(s); {
	case k.is(trapdoor) && open:
		id = w.trapOpen
	case k.is(trapdoor):
		id = w.trapClose
	case k.is(gate) && open:
		id = w.gateOpen
	case k.is(gate):
		id = w.gateClose
	case open:
		id = w.doorOpen
	}
	l.creak(p, id, by)
}

func useDoor(l *level, p pos, s state, c *Click) result {
	t := l.b.table
	if !l.kind(s).wood.byHand && !l.kind(s).is(gate) {
		return passed
	}
	open := !t.Is(s, block.Open)
	if l.kind(s).is(gate) && open {
		// A gate swings away from whoever opens it.
		if ahead := block.Looking(c.By.Body().Body.Rot.Yaw); t.Facing(s) == block.Opposite(ahead) {
			s = t.Turn(s, ahead)
		}
	}
	l.set(p, t.Put(s, block.Open, open), 0)
	l.soak(p, s)
	l.doorSound(p, s, open, c.By.Body())
	return done
}

// soak lets the water inside of a block flow again after its shape changed.
func (l *level) soak(p pos, s state) {
	if l.b.table.Is(s, block.Waterlogged) {
		l.wake(p, s)
	}
}

func updateDoor(l *level, p pos, s state, source registry.ID, _ bool) {
	t := l.b.table
	other := block.Next(p, geom.Up)
	if t.Get(s, block.Half) == block.Upper {
		other = block.Next(p, geom.Down)
	}
	on := l.powered(p) || l.powered(other)
	if source == t.Block(s) || on == t.Is(s, block.Powered) {
		return
	}
	if on = l.currentOn(p, s, on); l.get(p) != s || on == t.Is(s, block.Powered) {
		return
	}
	if on != t.Is(s, block.Open) {
		l.doorSound(p, s, on, nil)
	}
	l.set(p, t.Put(t.Put(s, block.Powered, on), block.Open, on), 0)
}

func updateHatch(l *level, p pos, s state, _ registry.ID, _ bool) {
	t := l.b.table
	on := l.powered(p)
	if on == t.Is(s, block.Powered) {
		return
	}
	if on = l.currentOn(p, s, on); l.get(p) != s || on == t.Is(s, block.Powered) {
		return
	}
	next := t.Put(s, block.Powered, on)
	if on != t.Is(s, block.Open) {
		next = t.Put(next, block.Open, on)
		l.doorSound(p, s, on, nil)
	}
	l.set(p, next, 0)
	l.soak(p, next)
}

// --- rails ----------------------------------------------------------------------------------------------------------

// railEnds returns the two places a rail leads to, seen from its own place.
func railEnds(shape int) [2]geom.BlockPos {
	switch shape {
	case block.RailEastWest:
		return [2]pos{{X: -1}, {X: 1}}
	case block.RailUpEast:
		return [2]pos{{X: -1}, {X: 1, Y: 1}}
	case block.RailUpWest:
		return [2]pos{{X: -1, Y: 1}, {X: 1}}
	case block.RailUpNorth:
		return [2]pos{{Y: 1, Z: -1}, {Z: 1}}
	case block.RailUpSouth:
		return [2]pos{{Z: -1}, {Y: 1, Z: 1}}
	case block.RailSouthEast:
		return [2]pos{{X: 1}, {Z: 1}}
	case block.RailSouthWest:
		return [2]pos{{X: -1}, {Z: 1}}
	case block.RailNorthWest:
		return [2]pos{{X: -1}, {Z: -1}}
	case block.RailNorthEast:
		return [2]pos{{X: 1}, {Z: -1}}
	}
	return [2]pos{{Z: -1}, {Z: 1}}
}

// railAt finds a rail at a place, or one step above or below it.
func (l *level) railAt(p pos) (pos, state, bool) {
	for _, dy := range [3]int32{0, 1, -1} {
		at := block.Add(p, 0, dy, 0)
		if s := l.get(at); l.kind(s).is(rail) {
			return at, s, true
		}
	}
	return p, block.Air, false
}

// leadsTo reports whether the rail at p has an end at the column of to.
func (l *level) leadsTo(p pos, s state, to pos) bool {
	for _, e := range railEnds(l.b.table.Get(s, block.Shape)) {
		if p.X+e.X == to.X && p.Z+e.Z == to.Z {
			return true
		}
	}
	return false
}

// railTies returns the rails a rail is really connected with, in both directions.
func (l *level) railTies(p pos, s state) (ties []pos) {
	for _, e := range railEnds(l.b.table.Get(s, block.Shape)) {
		at, other, ok := l.railAt(block.Add(p, e.X, e.Y, e.Z))
		if ok && l.leadsTo(at, other, p) {
			ties = append(ties, at)
		}
	}
	return ties
}

// connectable reports whether the rail at the side of p goes to it or still has a free end.
func (l *level) connectable(p pos, side face) bool {
	at, s, ok := l.railAt(block.Next(p, side))
	return ok && (l.leadsTo(at, s, p) || len(l.railTies(at, s)) < 2)
}

// layRail chooses the form of a rail from the rails around it, and lets those turn to it.
func (l *level) layRail(p pos, s state, fresh bool) state {
	t := l.b.table
	bends := !l.kind(s).is(straightRail)
	north, south, west, east := l.connectable(p, geom.North), l.connectable(p, geom.South), l.connectable(p, geom.West), l.connectable(p, geom.East)
	old := t.Get(s, block.Shape)
	shape := -1
	ns, ew := north || south, west || east
	switch {
	case ns && !ew:
		shape = block.RailNorthSouth
	case ew && !ns:
		shape = block.RailEastWest
	}
	if bends && ns && ew {
		// With several choices the power decides, so that switches work.
		curves := [4]int{-1, -1, -1, -1}
		if south && east {
			curves[0] = block.RailSouthEast
		}
		if south && west {
			curves[1] = block.RailSouthWest
		}
		if north && east {
			curves[2] = block.RailNorthEast
		}
		if north && west {
			curves[3] = block.RailNorthWest
		}
		order := [4]int{0, 1, 2, 3}
		if l.powered(p) {
			order = [4]int{3, 2, 1, 0}
		}
		for _, i := range order {
			if shape < 0 {
				shape = curves[i]
			}
		}
	}
	alone := shape < 0
	if alone {
		shape = old
		if shape > block.RailUpSouth && !bends {
			shape = block.RailNorthSouth
		}
	}
	if up := l.climb(p, shape); !alone || slopes(up) || !slopes(shape) {
		shape = up
	}
	next := t.With(s, block.Shape, shape)
	if next != s || fresh {
		l.set(p, next, notify)
		for _, e := range railEnds(shape) {
			at, other, ok := l.railAt(block.Add(p, e.X, e.Y, e.Z))
			if ok && (l.leadsTo(at, other, p) || len(l.railTies(at, other)) < 2) {
				l.bendTo(at, other, p)
			}
		}
	}
	return l.get(p)
}

func slopes(shape int) bool { return shape >= block.RailUpEast && shape <= block.RailUpSouth }

// climb lets a straight rail go up to a rail one step higher.
func (l *level) climb(p pos, shape int) int {
	isRail := func(side face) bool { return l.kind(l.get(block.Next(block.Next(p, side), geom.Up))).is(rail) }
	switch shape {
	case block.RailNorthSouth, block.RailUpNorth, block.RailUpSouth:
		shape = block.RailNorthSouth
		if isRail(geom.North) {
			shape = block.RailUpNorth
		}
		if isRail(geom.South) {
			shape = block.RailUpSouth
		}
	case block.RailEastWest, block.RailUpEast, block.RailUpWest:
		shape = block.RailEastWest
		if isRail(geom.East) {
			shape = block.RailUpEast
		}
		if isRail(geom.West) {
			shape = block.RailUpWest
		}
	}
	return shape
}

// bendTo turns a rail with a free end to a new rail at to, and keeps the connection it has.
func (l *level) bendTo(p pos, s state, to pos) {
	var goes [6]bool
	for _, tie := range append(l.railTies(p, s), to) {
		for _, side := range block.Sides {
			if at := block.Next(p, side); at.X == tie.X && at.Z == tie.Z {
				goes[side] = true
			}
		}
	}
	bends := !l.kind(s).is(straightRail)
	shape := block.RailNorthSouth
	switch {
	case bends && goes[geom.South] && goes[geom.East] && !goes[geom.North] && !goes[geom.West]:
		shape = block.RailSouthEast
	case bends && goes[geom.South] && goes[geom.West] && !goes[geom.North] && !goes[geom.East]:
		shape = block.RailSouthWest
	case bends && goes[geom.North] && goes[geom.West] && !goes[geom.South] && !goes[geom.East]:
		shape = block.RailNorthWest
	case bends && goes[geom.North] && goes[geom.East] && !goes[geom.South] && !goes[geom.West]:
		shape = block.RailNorthEast
	case (goes[geom.West] || goes[geom.East]) && !(bends && (goes[geom.North] || goes[geom.South])):
		shape = block.RailEastWest // rails that cannot bend prefer it
	}
	l.set(p, l.b.table.With(s, block.Shape, l.climb(p, shape)), notify)
}

func placedRail(l *level, p pos, s, old state, _ bool) {
	if l.kind(old) == l.kind(s) {
		return
	}
	s = l.layRail(p, s, true)
	if l.kind(s).is(straightRail) && l.kind(s).is(rail) {
		l.tell(p, l.b.table.Block(s), p)
	}
	if now := l.get(p); l.kind(now) == l.kind(s) && l.kind(s).inside != nil { // a detector rail, which may bring power along, looks for a cart
		l.detect(p, now)
	}
}

func removedRail(l *level, p pos, s state, moved bool) {
	if moved {
		return
	}
	id := l.b.table.Block(s)
	if slopes(l.b.table.Get(s, block.Shape)) {
		l.around(block.Next(p, geom.Up), id, noFace)
	}
	if l.kind(s).is(straightRail) {
		l.around(p, id, noFace)
		l.around(block.Next(p, geom.Down), id, noFace)
	}
}

// bears reports whether a rail can lie on the block at p, or on the one that lands there in this tick, as slime does with its rail. That one
// has to fill the face.
func (l *level) bears(p pos) bool {
	if m := l.movingAt(p); m != nil && m.progress >= 1 {
		return l.b.table.Hides(l.b.table.Info(m.state).Collision, geom.Up, &block.Side)
	}
	return l.firm(p, geom.Up, block.Rigid)
}

func (l *level) railHeld(p pos, s state) bool {
	if !l.bears(block.Next(p, geom.Down)) {
		return false
	}
	var side face
	switch l.b.table.Get(s, block.Shape) {
	case block.RailUpEast:
		side = geom.East
	case block.RailUpWest:
		side = geom.West
	case block.RailUpNorth:
		side = geom.North
	case block.RailUpSouth:
		side = geom.South
	default:
		return true
	}
	at := block.Next(p, side)
	return !l.loaded(at) || l.bears(at)
}

func updateRail(l *level, p pos, s state, source registry.ID, _ bool) {
	if !l.railHeld(p, s) {
		l.spoil(&Broken{Pos: p, State: s}, l.remains(s), notify)
		return
	}
	switch k := l.kind(s); {
	case k.runs != nil:
		k.runs(l, p, s)
	case source != registry.None && l.b.table.Any(l.b.table.Default(source), registry.SignalSource):
		// A switch turns when exactly three rails meet.
		n := 0
		for _, side := range block.Sides {
			if l.connectable(p, side) {
				n++
			}
		}
		if n == 3 {
			l.layRail(p, s, false)
		}
	}
}

const boostReach = 8

// runPoweredRail switches a powered or activator rail by itself or through the rails it is connected with.
func runPoweredRail(l *level, p pos, s state) {
	t := l.b.table
	on := l.powered(p) || l.boosted(p, s, true, 0) || l.boosted(p, s, false, 0)
	if on == t.Is(s, block.Powered) {
		return
	}
	if on = l.currentOn(p, s, on); l.get(p) != s || on == t.Is(s, block.Powered) {
		return
	}
	l.set(p, t.Put(s, block.Powered, on), notify)
	l.around(block.Next(p, geom.Down), t.Block(s), noFace)
	if slopes(t.Get(s, block.Shape)) {
		l.around(block.Next(p, geom.Up), t.Block(s), noFace)
	}
}

// boosted follows a line of powered rails in one direction until it finds a power source.
func (l *level) boosted(p pos, s state, forward bool, steps int) bool {
	if steps >= boostReach {
		return false
	}
	shape := l.b.table.Get(s, block.Shape)
	ends := railEnds(shape)
	e := ends[0]
	if forward {
		e = ends[1]
	}
	at := block.Add(p, e.X, e.Y, e.Z)
	axis := block.AxisZ
	if shape == block.RailEastWest || shape == block.RailUpEast || shape == block.RailUpWest {
		axis = block.AxisX
	}
	if l.boostedFrom(at, s, axis, forward, steps) {
		return true
	}
	return e.Y == 0 && l.boostedFrom(block.Next(at, geom.Down), s, axis, forward, steps)
}

func (l *level) boostedFrom(at pos, s state, axis int, forward bool, steps int) bool {
	t := l.b.table
	other := l.get(at)
	if l.kind(other) != l.kind(s) {
		return false
	}
	shape := t.Get(other, block.Shape)
	across := axis == block.AxisX != (shape == block.RailEastWest || shape == block.RailUpEast || shape == block.RailUpWest)
	return !across && t.Is(other, block.Powered) && (l.powered(at) || l.boosted(at, other, forward, steps+1))
}

func railStrong(l *level, p pos, s state, side face) int {
	if side == geom.Down {
		return whenPowered(l, p, s, side)
	}
	return 0
}

// tickDetector looks whether a cart is still on the rail.
func tickDetector(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Powered) {
		l.detect(p, s)
	}
}

func insideDetector(l *level, p pos, s state, _ being) {
	if !l.b.table.Is(s, block.Powered) {
		l.detect(p, s)
	}
}

// cartMeasure tells a comparator how full the minecart on a rail is, or how often its command has worked, which comes first.
func cartMeasure(l *level, p pos, s state) int {
	if !l.b.table.Is(s, block.Powered) {
		return 0
	}
	if n, ok := l.b.env.Beings.OrderIn(l.Level, block.Placed(onRail, p)); ok {
		return int(min(max(n, 0), fullPower))
	}
	_, v := l.b.env.Beings.CargoIn(l.Level, block.Placed(onRail, p))
	if v == nil {
		return 0
	}
	var x filling
	x.add(l.b, v)
	return x.signal()
}

func (l *level) detect(p pos, s state) {
	t := l.b.table
	was, on := t.Is(s, block.Powered), l.cartsOn(p)
	if on != was {
		if on = l.currentOn(p, s, on); l.get(p) != s {
			return
		}
	}
	if on != was {
		s = t.Put(s, block.Powered, on)
		l.set(p, s, notify)
		aroundWithBelow(l, p, s)
		for _, tie := range l.railTies(p, s) {
			l.tell(tie, t.Block(s), p)
		}
	}
	if on {
		l.schedule(p, s, 20)
	}
	l.measured(p, t.Block(s))
}

// --- things that answer to power ------------------------------------------------------------------------------------

func updateNote(l *level, p pos, s state, _ registry.ID, _ bool) {
	on := l.powered(p)
	if on == l.b.table.Is(s, block.Powered) {
		return
	}
	if on {
		l.playNote(p, s)
	}
	l.swap(p, s, l.b.table.Put(s, block.Powered, on), notify)
}

// playNote sounds unless something lies on the note block.
func (l *level) playNote(p pos, s state) {
	if up := l.get(block.Next(p, geom.Up)); l.kind(up).is(skull) || l.b.table.Any(up, registry.Air) {
		l.announce(p, s, 0, 0)
		l.noiseAt(noise.NoteBlock, p, l.b.deed.by, 0)
		l.b.env.Beings.HearNote(l.Level, p)
	}
}

func useNote(l *level, p pos, s state, c *Click) result {
	if c.Side == geom.Up && l.b.data.Tagged("minecraft:item", "minecraft:noteblock_top_instruments", c.Stack.Item) {
		return passed // the head goes on top
	}
	l.b.env.Count.Once(c.By.Body(), "minecraft:tune_noteblock")
	s = l.b.table.With(s, block.Note, (l.b.table.Get(s, block.Note)+1)%25)
	l.set(p, s, notify)
	l.playNote(p, s)
	return done
}

const (
	notesPerOctave = 12
	noteReach      = 3
	records        = 2 // number of out.Sound.Source
)

// eventNote lets everybody hear a note. Clients only draw it.
func eventNote(l *level, p pos, s state, _, _ uint8) bool {
	if !l.b.env.Listener.Playing(l.place(p, s), &s) {
		return false
	}
	b := l.b.data.BlockOf(s)
	i := slices.IndexFunc(b.Props, func(p registry.Property) bool { return p.Name == "instrument" })
	if i < 0 {
		return true
	}
	name, pitch := b.Props[i].Values[b.Index(s, i)], math.Pow(2, float64(l.b.table.Get(s, block.Note)-notesPerOctave)/notesPerOctave)
	switch name {
	case "zombie", "skeleton", "creeper", "wither_skeleton", "piglin":
		name, pitch = "imitate."+name, 1
	case "dragon":
		name, pitch = "imitate.ender_dragon", 1
	}
	sound := "minecraft:block.note_block." + name
	if name == "custom_head" {
		own, _ := l.b.EntityData(l.Level, block.Next(p, geom.Up)).String("note_block_sound")
		if own == "" {
			return true
		}
		sound, pitch = own, 1
	}
	l.soundFrom(records, block.Middle(p), l.b.soundNamed(sound), noteReach, float32(pitch), 0)
	return true
}

func attackNote(l *level, p pos, s state, by Player) {
	l.b.env.Count.Once(by.Body(), "minecraft:play_noteblock")
	l.playNote(p, s)
}

// countBehind adds to a statistic of the player who is to blame for what a being does.
func (l *level) countBehind(by being, name key.Key) {
	if by == nil || l.b.env.Count == nil {
		return
	}
	if id := l.b.env.Beings.PlayerBehind(by); id != 0 {
		l.b.env.Count.Once(l.Ents.ByID(id), name)
	}
}

func ringBell(l *level, p pos, s state, side face, by being) {
	if !l.b.env.Listener.Ringing(l.place(p, s), side, by) || l.get(p) != s {
		return
	}
	l.countBehind(by, "minecraft:bell_ring")
	l.swing(p)
	l.announce(p, s, 1, uint8(side))
	l.sound(p, l.b.sounds.BellUse, 2, 1, 0)
	l.noiseAt(noise.BlockChange, p, l.b.deed.by, 0)
}

func updateBell(l *level, p pos, s state, _ registry.ID, _ bool) {
	on := l.powered(p)
	if on == l.b.table.Is(s, block.Powered) {
		return
	}
	if on {
		ringBell(l, p, s, l.b.table.Facing(s), nil)
		if l.b.table.Block(l.get(p)) != l.b.table.Block(s) {
			return
		}
	}
	l.set(p, l.b.table.Put(s, block.Powered, on), notify)
}

func useBell(l *level, p pos, s state, c *Click) result {
	if !l.bellHit(s, c.Side, c.Cursor.Y) {
		return passed
	}
	ringBell(l, p, s, c.Side, c.By.Body())
	return done
}

func struckBell(l *level, p pos, s state, by being, side face, at geom.Vec3) {
	if l.bellHit(s, side, at.Y-float64(p.Y)) {
		ringBell(l, p, s, side, by)
	}
}

// bellHit reports whether the bell itself was hit, not what carries it.
func (l *level) bellHit(s state, side face, y float64) bool {
	if !block.Horizontal(side) || y > 0.8124 {
		return false
	}
	along := block.AxisOf(side) == block.AxisOf(l.b.table.Facing(s))
	switch l.b.table.Get(s, block.Attachment) {
	case block.BellFloor:
		return along
	case block.BellCeiling:
		return true
	}
	return !along
}

func targetPower(l *level, _ pos, s state, _ face) int { return l.b.table.Get(s, block.Power) }

// struckTarget counts every hit, but one that comes while the block still gives power changes nothing of it.
func struckTarget(l *level, p pos, s state, by being, side face, at geom.Vec3) {
	// The closer to the middle, the stronger.
	x, y, z := frac(at.X)-0.5, frac(at.Y)-0.5, frac(at.Z)-0.5
	off := 0.0
	switch block.AxisOf(side) {
	case block.AxisX:
		off = max(abs(y), abs(z))
	case block.AxisY:
		off = max(abs(x), abs(z))
	default:
		off = max(abs(x), abs(y))
	}
	power := max(1, ceil(15*min(max((0.5-off)/0.5, 0), 1)))
	if !l.b.env.Listener.Aiming(l.place(p, s), side, by, &power) || l.get(p) != s {
		return
	}
	power = min(max(power, 0), 15)
	delay := int32(8)
	if l.isArrow(by) {
		delay = 20
	}
	if !l.b.table.Is(s, block.Power) && !l.waits(p, s) {
		l.set(p, l.b.table.With(s, block.Power, power), notify)
		l.schedule(p, s, delay)
	}
	l.countBehind(by, "minecraft:target_hit")
	l.feat(p, s, TargetHit, "", power, nil)
}

// placedTarget takes the power off a target that has come from elsewhere, where the tick stays that would have done it. Nobody is told.
func placedTarget(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) && l.b.table.Is(s, block.Power) {
		l.set(p, l.b.table.With(s, block.Power, 0), rigid)
	}
}

func tickTarget(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Power) {
		l.set(p, l.b.table.With(s, block.Power, 0), notify)
	}
}

const rodPulse = 8 // ticks

func tickRod(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Powered) {
		s = l.b.table.Put(s, block.Powered, false)
		l.set(p, s, notify)
		l.around(block.Next(p, block.Opposite(l.b.table.Facing(s))), l.b.table.Block(s), noFace)
	}
}

func placedRod(l *level, p pos, s, old state, _ bool) {
	if l.kind(old) != l.kind(s) && l.b.table.Is(s, block.Powered) {
		l.schedule(p, s, rodPulse)
	}
}

func rodStrong(l *level, p pos, s state, side face) int {
	if side == block.Opposite(l.b.table.Facing(s)) {
		return whenPowered(l, p, s, side)
	}
	return 0
}

// StrikeRod gives power to a lightning rod that was hit.
func (b *Blocks) StrikeRod(at Place) {
	l := b.of(at.Level)
	if s := l.get(at.Pos); b.table.Has(s, block.Powered) && b.table.Has(s, block.Facing) {
		s = b.table.Put(s, block.Powered, true)
		l.set(at.Pos, s, notify)
		l.around(block.Next(at.Pos, block.Opposite(b.table.Facing(s))), b.table.Block(s), noFace)
		l.schedule(at.Pos, s, rodPulse)
		l.happen(at.Pos, "PARTICLES_ELECTRIC_SPARK", int32(block.AxisOf(b.table.Facing(s))), 0)
	}
}

func useDaylight(l *level, p pos, s state, c *Click) result {
	if !c.By.Builds(p, s) {
		return passed
	}
	s = l.b.table.Put(s, block.Inverted, !l.b.table.Is(s, block.Inverted))
	l.set(p, s, 0)
	l.measureDay(p, s)
	return done
}

func daylightPower(l *level, _ pos, s state, _ face) int { return l.b.table.Get(s, block.Power) }

func runDaylight(l *level, p pos, s state, _ blockEntity) {
	l.waitForCheck(20, 0)
	if l.world.Time%20 == 0 && l.Dim.SkyLight {
		l.measureDay(p, s)
	}
}

func (l *level) measureDay(p pos, s state) {
	t := l.b.table
	n := 0
	if c := l.world.Column(p.Chunk()); c != nil {
		n = int(c.LightAt(world.Sky, p.X, p.Y, p.Z)) - int(l.b.env.Sky.Darkness(l.Level))
	}
	if t.Is(s, block.Inverted) {
		n = 15 - n
	} else if n > 0 && l.sunMoves() {
		// Around noon it counts most.
		angle := sunAngle(l.b.env.Sky.DayTime(l.Level))
		top := 0.0
		if angle >= halfTurn {
			top = 2 * halfTurn
		}
		n = round(float64(n) * cos(angle+(top-angle)*0.2))
	}
	n = min(max(n, 0), fullPower)
	if n != t.Get(s, block.Power) {
		if n = l.current(p, s, t.Get(s, block.Power), n); l.get(p) == s {
			l.set(p, t.With(s, block.Power, n), notify)
		}
	}
}

const (
	honeyTop  = 0.9375 // height up to which somebody can slide down at its side
	honeySide = 0.4375
	skids     = -0.12 // speed from which on it can be heard, a little less than what everything slides with
)

// slideDown keeps somebody from falling who slides down the side of honey.
func slideDown(l *level, p pos, s state, e being) {
	b := &e.Body
	if b.OnGround || b.Pos.Y > float64(p.Y)+honeyTop-1e-7 {
		return
	}
	far, reach := max(abs(float64(p.X)+0.5-b.Pos.X), abs(float64(p.Z)+0.5-b.Pos.Z)), honeySide+float64(b.Size.Width)/2
	if far+1e-7 <= reach {
		return
	}
	if b.Vel.Y < skids && (float64(p.Y+1) >= b.Box().Max.Y-1e-5 || l.get(block.Next(p, geom.Up)) != s) {
		l.b.env.Beings.Skid(e)
	}
	switch g := e.Logic.(type) {
	case *Falling:
		g.fallen = 0
		l.setSpeed(e, entity.Slide(b.Vel))
	case *Primed:
		l.setSpeed(e, entity.Slide(b.Vel))
	default: // it has slowed itself down
		l.b.env.Beings.Catch(e)
	}
	l.b.env.Feats.Tell(e, feat.Feat{Kind: "minecraft:slide_down_block", At: &p, State: &s})
}
