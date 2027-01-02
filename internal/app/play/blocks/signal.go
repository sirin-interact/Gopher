package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const fullPower = 15

// charge returns the strongest power put into a solid block.
func (l *level) charge(p pos) int {
	n := 0
	for side := geom.Down; side <= geom.East && n < fullPower; side++ {
		n = max(n, l.strong(block.Next(p, side), block.Opposite(side)))
	}
	return n
}

// supply returns the strongest power that arrives at p.
func (l *level) supply(p pos) int { return l.arrives(p, 0) }

func (l *level) powered(p pos) bool { return l.supply(p) > 0 }

// current asks the listener about a new power.
func (l *level) current(p pos, s state, old, now int) int {
	if l.b.hot&Currents != 0 && old != now {
		changed := now
		l.b.env.Listener.Powering(l.place(p, s), old, &changed)
		now = changed
	}
	return min(max(now, 0), fullPower)
}

func (l *level) currentOn(p pos, s state, on bool) bool {
	now, old := 0, fullPower
	if on {
		now, old = fullPower, 0
	}
	return l.current(p, s, old, now) > 0
}

func always(*level, pos, state, face) int { return fullPower }

// whenPowered gives full power to all sides while the block is on.
func whenPowered(l *level, _ pos, s state, _ face) int {
	if l.b.table.Is(s, block.Powered) {
		return fullPower
	}
	return 0
}

func aroundWithBelow(l *level, p pos, s state) {
	l.around(p, l.b.table.Block(s), noFace)
	l.around(block.Next(p, geom.Down), l.b.table.Block(s), noFace)
}

// --- levers, buttons and plates -------------------------------------------------------------------------------------

func strongMount(l *level, p pos, s state, side face) int {
	if side == l.mount(s) {
		return whenPowered(l, p, s, side)
	}
	return 0
}

func (l *level) aroundMount(p pos, s state) {
	mount, lean := l.mount(s), block.Opposite(l.b.table.Facing(s))
	if mount == geom.Down {
		lean = block.Opposite(lean)
	}
	l.around(p, l.b.table.Block(s), noFace)
	l.aroundLeaning(block.Next(p, mount), l.b.table.Block(s), noFace, lean)
}

func removedMounted(l *level, p pos, s state, moved bool) {
	if !moved && l.b.table.Is(s, block.Powered) {
		l.aroundMount(p, s)
	}
}

func useLever(l *level, p pos, s state, _ *Click) result {
	on := l.currentOn(p, s, !l.b.table.Is(s, block.Powered))
	if on == l.b.table.Is(s, block.Powered) || l.get(p) != s {
		return refused
	}
	s = l.b.table.Put(s, block.Powered, on)
	l.set(p, s, notify)
	l.aroundMount(p, s)
	pitch := float32(0.5)
	if on {
		pitch = 0.6
	}
	l.sound(p, l.b.sounds.LeverClick, 0.3, pitch, 0)
	return done
}

func useButton(l *level, p pos, s state, c *Click) result {
	if l.b.table.Is(s, block.Powered) {
		return done
	}
	l.press(p, s)
	return done
}

func (l *level) press(p pos, s state) {
	if !l.currentOn(p, s, true) || l.get(p) != s {
		return
	}
	k := l.kind(s)
	s = l.b.table.Put(s, block.Powered, true)
	l.set(p, s, notify)
	l.aroundMount(p, s)
	l.schedule(p, s, k.delay)
	l.sound(p, k.wood.buttonOn, 1, 1, 0)
}

func tickButton(l *level, p pos, s state) {
	if !l.b.table.Is(s, block.Powered) {
		return
	}
	k := l.kind(s)
	if k.wood.byArrow && l.arrowIn(p, s) {
		l.schedule(p, s, k.delay)
		return
	}
	if l.currentOn(p, s, false) {
		l.schedule(p, s, k.delay)
		return
	}
	if l.get(p) != s {
		return
	}
	s = l.b.table.Put(s, block.Powered, false)
	l.set(p, s, notify)
	l.aroundMount(p, s)
	l.sound(p, k.wood.buttonOff, 1, 1, 0)
}

func plateStrength(l *level, _ pos, s state) int {
	if l.b.table.Has(s, block.Power) {
		return l.b.table.Get(s, block.Power)
	}
	return fullPower * l.b.table.Get(s, block.Powered)
}

func platePower(l *level, p pos, s state, _ face) int { return plateStrength(l, p, s) }

func plateStrong(l *level, p pos, s state, side face) int {
	if side == geom.Down {
		return plateStrength(l, p, s)
	}
	return 0
}

func removedPlate(l *level, p pos, s state, moved bool) {
	delete(l.treaders, p)
	if !moved && plateStrength(l, p, s) > 0 {
		aroundWithBelow(l, p, s)
	}
}

const platesTellAll = 775 // protocol from which on plates tell of every change, and not only when they are pressed and when they are free again

func tickPlate(l *level, p pos, s state) {
	if plateStrength(l, p, s) > 0 {
		l.weigh(p, s)
	}
}

// takesAll reports whether things press a plate, and not only the living.
func (l *level) takesAll(plate state) bool {
	return l.b.table.Has(plate, block.Power) || l.kind(plate).wood.everything
}

// weigh looks what lies on a plate and sets its power.
func (l *level) weigh(p pos, s state) {
	t, k := l.b.table, l.kind(s)
	weighted := t.Has(s, block.Power)
	old, now := plateStrength(l, p, s), 0
	if on := l.loadOn(p, s, plateArea, l.takesAll(s)); on > 0 && weighted {
		now = int(ceilDiv(min(on, int(k.number))*fullPower, int(k.number)))
	} else if on > 0 {
		now = fullPower
	}
	if old == 0 || now == 0 || l.b.data.Version.Protocol >= platesTellAll {
		now = l.current(p, s, old, now)
	}
	if l.get(p) != s {
		return
	}
	if now != old {
		next := t.Put(s, block.Powered, now > 0)
		if weighted {
			next = t.With(s, block.Power, now)
		}
		l.set(p, next, 0)
		aroundWithBelow(l, p, s)
		if now == 0 {
			l.sound(p, k.wood.plateOff, 1, 1, 0)
		} else if old == 0 {
			l.sound(p, k.wood.plateOn, 1, 1, 0)
		}
		s = next
	}
	if now > 0 {
		delay := int32(20)
		if weighted {
			delay = 10
		}
		l.schedule(p, s, delay)
	}
}

func ceilDiv(a, b int) int {
	if b <= 0 {
		return 0
	}
	return (a + b - 1) / b
}

// --- torches and lamps ----------------------------------------------------------------------------------------------

// foothold returns the side at which a torch is fixed.
func (l *level) foothold(s state) face {
	if l.b.table.Has(s, block.Facing) {
		return block.Opposite(l.b.table.Facing(s))
	}
	return geom.Down
}

func torchPower(l *level, _ pos, s state, side face) int {
	if l.b.table.Is(s, block.Lit) && side != l.foothold(s) {
		return fullPower
	}
	return 0
}

func torchStrong(l *level, p pos, s state, side face) int {
	if side == geom.Up {
		return torchPower(l, p, s, side)
	}
	return 0
}

// torchFed reports whether the block a torch is fixed at has power.
func (l *level) torchFed(p pos, s state) bool {
	return l.arrives(p, 1<<l.foothold(s)) > 0
}

func (l *level) aroundAll(p pos, s state) {
	for side := geom.Down; side <= geom.East; side++ {
		l.around(block.Next(p, side), l.b.table.Block(s), noFace)
	}
}

func placedTorch(l *level, p pos, s, _ state, _ bool) {
	lean := noFace
	if mount := l.foothold(s); mount != geom.Down {
		lean = mount
	}
	for side := geom.Down; side <= geom.East; side++ {
		l.aroundLeaning(block.Next(p, side), l.b.table.Block(s), noFace, lean)
	}
}

func removedTorch(l *level, p pos, s state, moved bool) {
	if !moved {
		placedTorch(l, p, s, s, false)
	}
}

const torchDelay = 2

func updateTorch(l *level, p pos, s state, _ registry.ID, _ bool) {
	if l.b.table.Is(s, block.Lit) == l.torchFed(p, s) && !l.world.BlockTicks.Running(p, l.b.table.Block(s)) {
		l.schedule(p, s, torchDelay)
	}
}

const (
	burnoutTime  = 60
	burnoutCount = 8
	burnoutRest  = 160
)

// burnout holds when a torch went off the last times, in turns.
type burnout struct {
	when [burnoutCount]int64
	n    int
}

// burnsOut reports whether a torch went off too often lately. count tells that it does so now.
func (l *level) burnsOut(p pos, count bool) bool {
	now := l.world.Time
	if now-l.cooled > burnoutTime {
		l.cooled = now
		for at, b := range l.burnouts {
			if now-b.when[(b.n-1)%burnoutCount] > burnoutTime {
				delete(l.burnouts, at)
			}
		}
	}
	b := l.burnouts[p]
	if count {
		if b == nil {
			b = &burnout{}
			l.burnouts[p] = b
		}
		b.when[b.n%burnoutCount] = now
		b.n++
	}
	return b != nil && b.n >= burnoutCount && now-b.when[b.n%burnoutCount] <= burnoutTime
}

func tickTorch(l *level, p pos, s state) {
	t := l.b.table
	fed := l.torchFed(p, s)
	switch lit := t.Is(s, block.Lit); {
	case lit && fed:
		if l.currentOn(p, s, false) || l.get(p) != s {
			return
		}
		l.set(p, t.Put(s, block.Lit, false), notify)
		if l.burnsOut(p, true) {
			l.happen(p, "REDSTONE_TORCH_BURNOUT", 0, 0)
			l.schedule(p, l.get(p), burnoutRest)
		}
	case !lit && !fed && !l.burnsOut(p, false):
		if l.currentOn(p, s, true) && l.get(p) == s {
			l.set(p, t.Put(s, block.Lit, true), notify)
		}
	}
}

func updateLamp(l *level, p pos, s state, _ registry.ID, _ bool) {
	lit := l.b.table.Is(s, block.Lit)
	switch fed := l.powered(p); {
	case lit && !fed:
		l.schedule(p, s, 4)
	case !lit && fed && l.currentOn(p, s, true) && l.get(p) == s:
		l.set(p, l.b.table.Put(s, block.Lit, true), 0)
	}
}

func tickLamp(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Lit) && !l.powered(p) && !l.currentOn(p, s, false) && l.get(p) == s {
		l.set(p, l.b.table.Put(s, block.Lit, false), 0)
	}
}

// updateHeadPower lets clients open the mouth of a dragon and move the ears of a piglin.
func updateHeadPower(l *level, p pos, s state, _ registry.ID, _ bool) {
	if fed := l.powered(p); fed != l.b.table.Is(s, block.Powered) {
		l.set(p, l.b.table.Put(s, block.Powered, fed), 0)
	}
}

func updateBulb(l *level, p pos, s state, _ registry.ID, _ bool) {
	t := l.b.table
	fed := l.powered(p)
	if fed == t.Is(s, block.Powered) {
		return
	}
	next := t.Put(s, block.Powered, fed)
	if fed {
		on := !t.Is(s, block.Lit)
		next = t.Put(next, block.Lit, on)
		sound := l.b.sounds.BulbOff
		if on {
			sound = l.b.sounds.BulbOn
		}
		l.sound(p, sound, 1, 1, 0)
	}
	l.set(p, next, notify)
}

func placedBulb(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) {
		updateBulb(l, p, s, registry.None, false)
	}
}

func bulbMeasure(l *level, _ pos, s state) int { return fullPower * l.b.table.Get(s, block.Lit) }

// --- observers ------------------------------------------------------------------------------------------------------

func observerPower(l *level, _ pos, s state, side face) int {
	if l.b.table.Is(s, block.Powered) && side == block.Opposite(l.b.table.Facing(s)) {
		return fullPower
	}
	return 0
}

func shapeObserver(l *level, p pos, s state, side face, _ state) state {
	if side == l.b.table.Facing(s) && !l.b.table.Is(s, block.Powered) && !l.waits(p, s) {
		l.schedule(p, s, 2)
	}
	return s
}

func tickObserver(l *level, p pos, s state) {
	on := !l.b.table.Is(s, block.Powered)
	if l.currentOn(p, s, on) != on || l.get(p) != s {
		return
	}
	next := l.b.table.Put(s, block.Powered, on)
	l.set(p, next, 0)
	if on {
		l.schedule(p, next, 2)
	}
	l.aroundBack(p, next)
}

// aroundBack tells what is behind a block that faces its input.
func (l *level) aroundBack(p pos, s state) {
	facing, lean := l.b.table.Facing(s), noFace
	if !l.kind(s).is(observer) {
		lean = block.Opposite(facing)
	}
	back := block.Next(p, block.Opposite(facing))
	l.tell(back, l.b.table.Block(s), p)
	l.aroundLeaning(back, l.b.table.Block(s), facing, lean)
}

func placedObserver(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) && l.b.table.Is(s, block.Powered) && !l.waits(p, s) {
		s = l.b.table.Put(s, block.Powered, false)
		l.set(p, s, rigid)
		l.aroundBack(p, s)
	}
}

func removedObserver(l *level, p pos, s state, _ bool) {
	if l.b.table.Is(s, block.Powered) && l.waits(p, s) {
		l.aroundBack(p, l.b.table.Put(s, block.Powered, false))
	}
}

// --- repeaters and comparators --------------------------------------------------------------------------------------

// inputOf returns the power that enters a repeater or comparator from behind.
func (l *level) inputOf(p pos, s state) int {
	side := l.b.table.Facing(s)
	behind := block.Next(p, side)
	n := l.arrives(p, 1<<side)
	if there := l.get(behind); n < fullPower && l.kind(there).is(wire) {
		n = max(n, l.b.table.Get(there, block.Power))
	}
	return n
}

// sideInput returns the power from the left and the right. Repeaters listen only to other repeaters and comparators.
func (l *level) sideInput(p pos, s state, diodes bool) int {
	n := 0
	facing := l.b.table.Facing(s)
	for _, side := range [2]face{block.Right(facing), block.Left(facing)} {
		at := block.Next(p, side)
		there := l.get(at)
		switch k := l.kind(there); {
		case k.is(diode):
			n = max(n, l.strong(at, block.Opposite(side)))
		case diodes:
		case k.is(wire):
			n = max(n, l.b.table.Get(there, block.Power))
		case k.is(powerBlock):
			n = fullPower
		case l.b.table.Any(there, registry.SignalSource):
			n = max(n, l.strong(at, block.Opposite(side)))
		}
	}
	return n
}

func (l *level) locked(p pos, s state) bool {
	return l.b.table.Has(s, block.Locked) && l.sideInput(p, s, true) > 0
}

// beforeDiode reports whether the output goes into the side or back of another diode, which makes it more urgent.
func (l *level) beforeDiode(p pos, s state) bool {
	out := block.Opposite(l.b.table.Facing(s))
	next := l.get(block.Next(p, out))
	return l.kind(next).is(diode) && l.b.table.Facing(next) != out
}

func repeaterPower(l *level, p pos, s state, side face) int {
	if side == block.Opposite(l.b.table.Facing(s)) {
		return whenPowered(l, p, s, side)
	}
	return 0
}

func shapeRepeater(l *level, p pos, s state, side face, _ state) state {
	if block.Horizontal(side) && block.AxisOf(side) != block.AxisOf(l.b.table.Facing(s)) {
		return l.b.table.Put(s, block.Locked, l.locked(p, s))
	}
	return s
}

func updateDiode(l *level, p pos, s state, _ registry.ID, _ bool) {
	switch {
	case !onRigid(l, p, s):
		l.destroy(p, true)
	case l.kind(s).is(comparator):
		l.checkComparator(p, s)
	default:
		l.checkRepeater(p, s)
	}
}

func repeaterDelay(l *level, s state) int32 { return int32(2 * l.b.table.Get(s, block.Delay)) }

func (l *level) checkRepeater(p pos, s state) {
	on := l.b.table.Is(s, block.Powered)
	if on == (l.inputOf(p, s) > 0) || l.locked(p, s) || !onRigid(l, p, s) || l.world.BlockTicks.Running(p, l.b.table.Block(s)) {
		return
	}
	priority := int8(-1)
	if l.beforeDiode(p, s) {
		priority = -3
	} else if on {
		priority = -2
	}
	l.scheduleAs(p, s, repeaterDelay(l, s), priority)
}

func tickRepeater(l *level, p pos, s state) {
	if l.locked(p, s) {
		return
	}
	t := l.b.table
	fed := l.inputOf(p, s) > 0
	switch on := t.Is(s, block.Powered); {
	case on && !fed:
		if !l.currentOn(p, s, false) && l.get(p) == s {
			l.set(p, t.Put(s, block.Powered, false), 0)
		}
	case !on:
		if !l.currentOn(p, s, true) || l.get(p) != s {
			return
		}
		next := t.Put(s, block.Powered, true)
		l.set(p, next, 0)
		if !fed {
			// A pulse shorter than the delay comes out as long as the delay.
			l.scheduleAs(p, next, repeaterDelay(l, s), -2)
		}
	}
}

func placedDiode(l *level, p pos, s, _ state, _ bool) { l.aroundBack(p, s) }

// followDiode looks for power. One that a command puts down keeps its state until something beside it changes.
func followDiode(l *level, p pos, s state, _ *placing) {
	if l.kind(s).is(comparator) {
		l.checkComparator(p, s)
	} else if l.inputOf(p, s) > 0 {
		l.schedule(p, s, 1)
	}
}

func removedDiode(l *level, p pos, s state, moved bool) {
	if !moved {
		l.aroundBack(p, s)
	}
}

func useRepeater(l *level, p pos, s state, c *Click) result {
	if !c.By.Builds(p, s) {
		return passed
	}
	delay := l.b.table.Get(s, block.Delay)%4 + 1
	l.set(p, l.b.table.With(s, block.Delay, delay), notify)
	return done
}

func (l *level) comparatorOutput(p pos) int {
	if e := l.entity(p); e != nil {
		if d, ok := e.Data.(*signalData); ok {
			return int(d.power)
		}
	}
	return 0
}

func comparatorPower(l *level, p pos, s state, side face) int {
	if l.b.table.Is(s, block.Powered) && side == block.Opposite(l.b.table.Facing(s)) {
		return l.comparatorOutput(p)
	}
	return 0
}

// measuredInput is the input of a comparator: how full a container is counts instead of power, also through a block. steady tells
// that another look would find the same.
func (l *level) measuredInput(p pos, s state) (n int, steady bool) {
	t := l.b.table
	n, steady = l.inputOf(p, s), true
	side := t.Facing(s)
	at := block.Next(p, side)
	there := l.get(at)
	if k := l.kind(there); k.measure != nil {
		steady = l.steady(at, there)
		return l.measureFrom(at, there, side), steady
	}
	if n < fullPower && t.Any(there, registry.Conducts) {
		at = block.Next(at, side)
		there = l.get(at)
		framed := l.b.env.Beings.Signal(l.Level, at, side)
		if k := l.kind(there); k.measure != nil {
			steady = l.steady(at, there)
			framed = max(framed, l.measureFrom(at, there, side))
		}
		if framed >= 0 {
			n = framed
		}
	}
	return n, steady
}

// measureFrom measures a block for a comparator that looks at it in a direction.
func (l *level) measureFrom(p pos, s state, way face) int {
	k := l.kind(s)
	if k.backed && way != l.b.table.Facing(s) {
		return 0
	}
	return k.measure(l, p, s)
}

// steady reports whether a block can be measured twice with the same result: not a rail, which draws lots among the minecarts on it, and
// not a container that gets its loot now.
func (l *level) steady(p pos, s state) bool {
	first, second, double := l.halves(p, s)
	return !l.kind(s).is(rail) && !l.unrolled(first) && !(double && l.unrolled(second))
}

// comparison is what a comparator makes of its inputs.
type comparison struct {
	result     int
	on, steady bool
}

func (l *level) compare(p pos, s state) (x comparison) {
	in, steady := l.measuredInput(p, s)
	if x.steady = steady; in == 0 {
		return x
	}
	beside, mode := l.sideInput(p, s, false), l.b.table.Get(s, block.Mode)
	x.on = in > beside || in == beside && mode == block.Compare
	switch {
	case beside > in:
	case mode == block.Subtract:
		x.result = in - beside
	default:
		x.result = in
	}
	return x
}

const comparatorDelay = 2

func (l *level) checkComparator(p pos, s state) {
	if l.world.BlockTicks.Running(p, l.b.table.Block(s)) {
		return
	}
	if x := l.compare(p, s); x.result == l.comparatorOutput(p) {
		if !x.steady {
			x = l.compare(p, s)
		}
		if l.b.table.Is(s, block.Powered) == x.on {
			return
		}
	}
	priority := int8(0)
	if l.beforeDiode(p, s) {
		priority = -1
	}
	l.scheduleAs(p, s, comparatorDelay, priority)
}

func tickComparator(l *level, p pos, s state) {
	e := l.entity(p)
	if e == nil {
		return
	}
	d, ok := e.Data.(*signalData)
	if !ok {
		return
	}
	x := l.compare(p, s)
	old, now := int(d.power), l.current(p, s, int(d.power), x.result)
	if l.get(p) != s {
		return
	}
	if d.power = int32(now); old != now {
		x := &l.b.signals[s]
		l.recharge(p, x.weak, x.strong)
	}
	l.world.Column(p.Chunk()).Dirty = true
	if old == now && l.b.table.Get(s, block.Mode) != block.Compare {
		return
	}
	if !x.steady || l.b.hot&Currents != 0 { // a listener may have changed what is around it
		x = l.compare(p, s)
	}
	if x.on != l.b.table.Is(s, block.Powered) {
		s = l.b.table.Put(s, block.Powered, x.on)
		l.set(p, s, 0)
	}
	l.aroundBack(p, s)
}

func useComparator(l *level, p pos, s state, c *Click) result {
	if !c.By.Builds(p, s) {
		return passed
	}
	mode := 1 - l.b.table.Get(s, block.Mode)
	pitch := float32(0.5)
	if mode == block.Subtract {
		pitch = 0.55
	}
	l.sound(p, l.b.sounds.ComparatorClick, 0.3, pitch, c.By.Body().ID)
	s = l.b.table.With(s, block.Mode, mode)
	l.set(p, s, 0)
	if l.get(p) == s {
		tickComparator(l, p, s)
	}
	return done
}
