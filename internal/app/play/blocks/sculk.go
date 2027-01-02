package blocks

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// savedEar is how far a plugin lets a sensor hear. Paper saves it under this name.
const savedEar = "Paper.ListenerRange"

const (
	sensorReach     = 8 // blocks
	calibratedReach = 16
	farthestEar     = 16

	sensorActive     = 30 // ticks
	calibratedActive = 10
	sensorCooling    = 10
)

// vibration is something that a sculk block has heard.
type vibration struct {
	what      registry.ID
	frequency uint8
	at        geom.Vec3
	far       float64
	whole     float64 // the same from block to block
	by        entity.ID
	player    entity.ID // who is behind it, 0 for nobody
	tick      int64
}

// sculk is the data of sensors and shriekers.
type sculk struct {
	ear       bool  // shriekers hear something else
	reach     int32 // blocks, 0 for the usual ones
	frequency int32
	warning   int32

	heard *vibration // the best one since the last look
	comes *vibration // on its way
	left  int32      // ticks until it arrives
}

func (d *sculk) Save(into *nbt.Compound) {
	if d.ear {
		into.Put("last_vibration_frequency", d.frequency)
	} else {
		into.Put("warning_level", d.warning)
	}
	if !into.Has("listener") {
		into.Put("listener", nbt.NewCompound().Put("event_delay", int32(0)).Put("selector", nbt.NewCompound().Put("tick", int64(-1))))
	}
}

func newSensor(*level, pos, state) entityData   { return &sculk{ear: true} }
func newShrieker(*level, pos, state) entityData { return &sculk{} }

func readSensor(_ *Blocks, c *nbt.Compound) entityData {
	n, _ := c.Int32("last_vibration_frequency")
	reach, _ := c.Int32(savedEar)
	return &sculk{ear: true, frequency: n, reach: max(reach, 0)}
}

func readShrieker(_ *Blocks, c *nbt.Compound) entityData {
	n, _ := c.Int32("warning_level")
	return &sculk{warning: n}
}

// ear is a block that listens.
type ear struct {
	at     pos
	reach  float64
	entity *world.BlockEntity
	listed bool // among those that something is on its way to
}

// hearsAt lets a block entity listen when its block does.
func (l *level) hearsAt(e *world.BlockEntity, k *kind) {
	if k.hears > 0 {
		at := e.Pos.Chunk()
		l.audience.old = l.audience.old || len(l.ears[at]) == 0
		x := &ear{at: e.Pos, reach: float64(k.hears), entity: e}
		if d, ok := e.Data.(*sculk); ok {
			x.stretch(d, k)
		}
		l.ears[at] = append(l.ears[at], x)
		if d, ok := e.Data.(*catalyst); ok {
			l.seethe(e.Pos, e, d)
		}
	}
}

func (x *ear) stretch(d *sculk, k *kind) {
	if x.reach = float64(k.hears); d.reach > 0 {
		x.reach = float64(d.reach)
	}
}

// earAt returns what listens at a place, or nil.
func (l *level) earAt(p pos) *ear {
	for _, x := range l.ears[p.Chunk()] {
		if x.at == p && l.listens(x) {
			return x
		}
	}
	return nil
}

// noises answers whether anybody wants to hear of a level at all.
func (l *level) noises() bool {
	return len(l.ears) > 0 || l.b.hot&Noises != 0 || len(l.b.env.Beings.Keen(l.Level)) > 0
}

// noise tells everything near that something happens. by and on may be missing.
func (l *level) noise(what noise.Event, at geom.Vec3, by being, on state) {
	if l.noises() {
		l.spread(l.b.noises[what], at, by, on)
	}
}

func (l *level) noiseAt(what noise.Event, p pos, by being, on state) {
	if l.noises() {
		l.spread(l.b.noises[what], block.Middle(p), by, on)
	}
}

func (l *level) spread(what registry.ID, at geom.Vec3, by being, on state) {
	if what == registry.None || int(what) >= len(l.b.data.GameEvents) {
		return
	}
	about := &l.b.data.GameEvents[what]
	radius := about.Radius
	if l.b.hot&Noises != 0 && !l.b.env.Listener.Noising(l.Level, what, at, by, &radius) {
		return
	}
	l.overhear(what, radius, at, by, on)
	if len(l.ears) == 0 || radius <= 0 {
		return
	}
	reach := min(float64(radius), farthestEar)
	from, to := block.At(geom.Vec3{X: at.X - reach, Z: at.Z - reach}).Chunk(), block.At(geom.Vec3{X: at.X + reach, Z: at.Z + reach}).Chunk()
	here := block.At(at)
	low, high := (here.Y-int32(reach))>>4, (here.Y+int32(reach))>>4 // as in the game, whole sections are near enough
	for z := from.Z; z <= to.Z; z++ {
		for x := from.X; x <= to.X; x++ {
			chunk := geom.ChunkPos{X: x, Z: z}
			list, gone := l.ears[chunk], false
			for _, e := range list {
				if !l.listens(e) {
					gone = true
				} else if y := e.at.Y >> 4; y >= low && y <= high && gap(e.at, here) <= e.reach*e.reach {
					l.listen(e, what, about.Frequency, at, by, on)
				}
			}
			if gone {
				l.forgetEars(chunk)
			}
		}
	}
}

// listens reports whether a block is still there and in a loaded chunk.
func (l *level) listens(e *ear) bool { return l.entity(e.at) == e.entity }

// forgetEars takes those off the list that are gone. The list is a new one, because somebody may walk through the old one.
func (l *level) forgetEars(chunk geom.ChunkPos) {
	left := slices.DeleteFunc(slices.Clone(l.ears[chunk]), func(e *ear) bool { return !l.listens(e) })
	if len(left) == 0 {
		delete(l.ears, chunk)
		l.audience.old = true
	} else {
		l.ears[chunk] = left
	}
}

// wants reports whether a sensor is set to a frequency: a calibrated one by the signal at its back, all others hear every one.
func (l *level) wants(p pos, s state, frequency uint8) bool {
	if l.kind(s).hears != calibratedReach {
		return true
	}
	back := block.Opposite(l.b.table.Facing(s))
	wanted := l.weak(block.Next(p, back), block.Opposite(back))
	return wanted == 0 || wanted == int(frequency)
}

const earsEvery = 1200 // ticks between two looks for those whose chunks are gone

// listen lets one block judge what it hears.
func (l *level) listen(e *ear, what registry.ID, frequency uint8, at geom.Vec3, by being, on state) {
	d, ok := e.entity.Data.(*sculk)
	if !ok || d.comes != nil {
		return
	}
	s := l.get(e.at)
	b := l.b
	if !b.audible[what] && d.ear || !d.ear && !b.shrill[what] || by != nil && b.quiet(by, what) || b.table.In(on, b.tags.Muffles) {
		return
	}
	v := vibration{what: what, frequency: frequency, at: at, tick: l.world.Time}
	if by != nil {
		v.by, v.player = by.ID, b.env.Beings.PlayerBehind(by)
	}
	if d.ear {
		own := block.At(at) == e.at && (what == b.noises[noise.BlockDestroy] || what == b.noises[noise.BlockPlace])
		if own || frequency == 0 || b.table.Get(s, block.Phase) != block.PhaseInactive {
			return
		}
		if !l.wants(e.at, s, frequency) {
			return
		}
	} else if v.player == 0 || b.table.Is(s, block.Shrieking) {
		return
	}
	v.measure(e.at)
	if !v.beats(d.heard) || l.muffled(at, e.at) {
		return
	}
	if b.hot&Hearings != 0 && !b.env.Listener.Hearing(l.place(e.at, s), what, by) {
		return
	}
	l.arouse(e, d, v)
}

func (v *vibration) measure(to pos) {
	middle := block.Middle(to)
	v.far, v.whole = math.Sqrt(squared(v.at.X-middle.X, v.at.Y-middle.Y, v.at.Z-middle.Z)), math.Sqrt(gap(block.At(v.at), to))
}

// beats reports whether a block rather listens to v than to what it has heard before. That of an earlier tick is on its way already.
func (v *vibration) beats(was *vibration) bool {
	return was == nil || was.tick == v.tick && (was.far > v.far || was.far == v.far && was.frequency < v.frequency)
}

// arouse sends a vibration on its way to a block, unless a better one comes in this tick.
func (l *level) arouse(e *ear, d *sculk, v vibration) {
	d.heard = &v
	if !e.listed {
		e.listed = true
		l.stirred = append(l.stirred, e)
	}
}

// quiet reports whether somebody makes no noise with what it does.
func (b *Blocks) quiet(by being, what registry.ID) bool {
	about := b.env.Beings.Describe(by)
	if about.Sneaking && b.stealthy[what] {
		b.env.Feats.Tell(by, feat.Feat{Kind: "minecraft:avoid_vibration"})
	}
	return !about.Noisy || about.Soft || about.Sneaking && b.stealthy[what]
}

// muffled reports whether wool is in every way from a place to a block.
func (l *level) muffled(from geom.Vec3, to pos) bool {
	const beside = 1e-5
	start, end := block.Middle(block.At(from)), block.Middle(to)
	for side := geom.Down; side <= geom.East; side++ {
		way := block.Toward(side)
		blocked := false
		block.Walk(geom.Vec3{X: start.X + way.X*beside, Y: start.Y + way.Y*beside, Z: start.Z + way.Z*beside}, end, func(p pos) bool {
			blocked = l.b.table.In(l.get(p), l.b.tags.StopsNoise)
			return !blocked
		})
		if !blocked {
			return false
		}
	}
	return true
}

// runVibrations lets what sculk has heard come closer.
func (b *Blocks) runVibrations(*tick.Tick) {
	b.each(func(l *level) {
		l.runCatalysts()
		if len(l.ears) > 0 && l.world.Time%earsEvery == 0 {
			for chunk := range l.ears {
				l.forgetEars(chunk)
			}
		}
		if len(l.stirred) == 0 {
			return
		}
		list := l.stirred
		l.stirred = l.calm[:0]
		for _, e := range list {
			if !l.listens(e) {
				continue
			}
			if d, ok := e.entity.Data.(*sculk); ok && (!b.works(l.Level, e.at.Chunk()) || !l.ends.Holds(e.at) || l.approach(e, d)) {
				l.stirred = append(l.stirred, e)
			} else {
				e.listed = false
			}
		}
		clear(list)
		l.calm = list
	})
}

// approach is one tick of a vibration. It reports whether there is more to come.
func (l *level) approach(e *ear, d *sculk) bool {
	if d.comes == nil && d.heard != nil {
		if d.heard.tick >= l.world.Time {
			return true
		}
		d.comes, d.heard = d.heard, nil
		d.left = int32(d.comes.far)
		l.showWay(d.comes.at, e.at, d.left)
	}
	v := d.comes
	if v == nil {
		return false
	}
	if d.left--; d.left > 0 {
		return true
	}
	d.comes = nil
	s := l.get(e.at)
	if by := l.Ents.ByID(v.by); d.ear {
		l.sense(e, s, d, v, by)
	} else {
		l.shriek(e.at, s, d, l.Ents.ByID(v.player))
	}
	return d.heard != nil
}

// showWay draws a vibration.
func (l *level) showWay(from geom.Vec3, to pos, ticks int32) {
	id := l.b.data.ID("minecraft:particle_type", "minecraft:vibration")
	if id == registry.None {
		return
	}
	target := nbt.NewCompound().Put("type", "minecraft:block").Put("pos", []int32{to.X, to.Y, to.Z})
	m := &out.Particles{Type: id, At: from, Count: 1, Options: nbt.NewCompound().Put("destination", target).Put("arrival_in_ticks", ticks)}
	l.b.env.Audience.Nearby(l.Level, from, near*2, 0, m)
}

// --- sensors --------------------------------------------------------------------------------------------------------

func (l *level) sense(e *ear, s state, d *sculk, v *vibration, by being) {
	if l.b.table.Get(s, block.Phase) != block.PhaseInactive {
		return
	}
	d.frequency = int32(v.frequency)
	l.activate(e.at, s, max(1, fullPower-int(fullPower/e.reach*v.whole)), v.frequency, by)
}

func (l *level) activate(p pos, s state, power int, frequency uint8, by being) {
	t := l.b.table
	if power = l.current(p, s, t.Get(s, block.Power), power); power == 0 || l.get(p) != s {
		return
	}
	s = t.With(t.With(s, block.Phase, block.PhaseActive), block.Power, power)
	l.set(p, s, notify)
	lasts := int32(sensorActive)
	if l.kind(s).hears == calibratedReach {
		lasts = calibratedActive
	}
	l.schedule(p, s, lasts)
	aroundWithBelow(l, p, s)
	l.touched(p)
	for side := geom.Down; side <= geom.East; side++ {
		at := block.Next(p, side)
		if beside := l.get(at); frequency > 0 && int(frequency) <= len(l.b.echoes) && t.In(beside, l.b.tags.Resonates) {
			l.spread(l.b.echoes[frequency-1], block.Middle(at), by, beside)
			l.sound(at, l.b.sounds.Resonate, 1, echoPitch(frequency), 0)
		}
	}
	l.noiseAt(noise.SensorClicks, p, by, 0)
	if !t.Is(s, block.Waterlogged) {
		l.sound(p, l.b.sounds.SensorClicks, 1, l.b.rand.Float32()*0.2+0.8, 0)
	}
}

// echoPitch gets two octaves higher from the lowest frequency to the highest.
func echoPitch(frequency uint8) float32 {
	return float32(math.Exp2(float64(frequency-1)/7 - 1))
}

func tickSensor(l *level, p pos, s state) {
	t := l.b.table
	switch t.Get(s, block.Phase) {
	case block.PhaseActive:
		now := l.current(p, s, t.Get(s, block.Power), 0)
		if l.get(p) != s {
			return
		}
		if now > 0 { // it stays active for good
			l.set(p, t.With(s, block.Power, now), notify)
			aroundWithBelow(l, p, s)
			return
		}
		s = t.With(t.With(s, block.Phase, block.PhaseCooldown), block.Power, 0)
		l.set(p, s, notify)
		l.schedule(p, s, sensorCooling)
		aroundWithBelow(l, p, s)
		l.touched(p)
	case block.PhaseCooldown:
		l.set(p, t.With(s, block.Phase, block.PhaseInactive), notify)
		if !t.Is(s, block.Waterlogged) {
			l.sound(p, l.b.sounds.SensorStops, 1, l.b.rand.Float32()*0.2+0.8, 0)
		}
	}
}

func placedSensor(l *level, p pos, s, old state, _ bool) {
	if l.b.table.Block(old) != l.b.table.Block(s) && l.b.table.Is(s, block.Power) && !l.waits(p, s) {
		l.set(p, l.b.table.With(s, block.Power, 0), notify)
	}
}

func removedSensor(l *level, p pos, s state, _ bool) {
	if l.b.table.Get(s, block.Phase) == block.PhaseActive {
		aroundWithBelow(l, p, s)
	}
}

// steppedSensor hears everybody who stands on it, also those who sneak.
func steppedSensor(l *level, p pos, s state, e *entity.Entity) {
	at := e.Body.Pos // a listener may send it elsewhere
	if l.b.table.Get(s, block.Phase) != block.PhaseInactive || !l.b.env.Listener.Triggering(e, l.place(p, s)) || l.get(p) != s {
		return
	}
	what := l.b.noises[noise.Step]
	if what == registry.None || !l.b.env.Beings.Describe(e).Noisy {
		return
	}
	d, ok := l.dataAt(p).(*sculk)
	v := vibration{what: what, frequency: l.b.data.GameEvents[what].Frequency, at: at, tick: l.world.Time, by: e.ID}
	x := l.earAt(p)
	if !ok || d.comes != nil || x == nil || !l.wants(p, s, v.frequency) {
		return
	}
	if v.measure(p); v.beats(d.heard) {
		v.whole = 0
		l.arouse(x, d, v)
	}
}

func (l *level) dataAt(p pos) any {
	if e := l.entity(p); e != nil {
		return e.Data
	}
	return nil
}

func sensorPower(l *level, _ pos, s state, side face) int {
	if l.kind(s).hears == calibratedReach && side == l.b.table.Facing(s) {
		return 0
	}
	return l.b.table.Get(s, block.Power)
}

func sensorStrong(l *level, p pos, s state, side face) int {
	if side == geom.Up {
		return sensorPower(l, p, s, side)
	}
	return 0
}

func sensorMeasure(l *level, p pos, s state) int {
	if d, ok := l.dataAt(p).(*sculk); ok && l.b.table.Get(s, block.Phase) == block.PhaseActive {
		return int(d.frequency)
	}
	return 0
}

// --- shriekers ------------------------------------------------------------------------------------------------------

const (
	shriekFor  = 90 // ticks
	mostWarned = 4
)

// shriek lets a shrieker complain about a player.
func (l *level) shriek(p pos, s state, d *sculk, who being) {
	t := l.b.table
	if who == nil || t.Is(s, block.Shrieking) {
		return
	}
	d.warning = 0
	if l.callsWarden(s) {
		level, ok := l.b.env.Beings.Warn(l.Level, p, who)
		if !ok {
			return
		}
		d.warning = level
	}
	l.set(p, t.Put(s, block.Shrieking, true), notify)
	l.schedule(p, s, shriekFor)
	l.happen(p, "PARTICLES_SCULK_SHRIEK", 0, 0)
	l.noiseAt(noise.Shriek, p, who, 0)
	l.touched(p)
}

func (l *level) callsWarden(s state) bool {
	return l.b.table.Is(s, block.CanSummon) && l.b.env.Rules.Difficulty(l.Level) != 0 && l.flag("minecraft:spawn_wardens")
}

func tickShrieker(l *level, p pos, s state) {
	if !l.b.table.Is(s, block.Shrieking) {
		return
	}
	l.set(p, l.b.table.Put(s, block.Shrieking, false), notify)
	l.answer(p, s, l.entity(p))
}

// answer is what the deep sends when a shrieker has ended or is broken.
func (l *level) answer(p pos, s state, e *world.BlockEntity) {
	if e == nil {
		return
	}
	if d, ok := e.Data.(*sculk); ok && l.b.table.Is(s, block.Shrieking) && d.warning > 0 && l.callsWarden(s) {
		l.b.env.Beings.Darken(l.Level, p, d.warning)
	}
}

func dugShrieker(l *level, p pos, s state, broken *Broken, _ Player) { l.answer(p, s, broken.Entity) }

func steppedShrieker(l *level, p pos, s state, e *entity.Entity) {
	who := l.Ents.ByID(l.b.env.Beings.PlayerBehind(e))
	if who == nil || !l.b.env.Listener.Triggering(who, l.place(p, s)) || l.get(p) != s {
		return
	}
	if d, ok := l.dataAt(p).(*sculk); ok {
		l.shriek(p, s, d, who)
	}
}

// --- the names of the version ----------------------------------------------------------------------------------------

func (b *Blocks) learnNoises() {
	b.noises = noise.Table(b.data)
	b.audible, b.stealthy = make([]bool, len(b.data.GameEvents)), make([]bool, len(b.data.GameEvents))
	b.alarming, b.shrill = make([]bool, len(b.data.GameEvents)), make([]bool, len(b.data.GameEvents))
	for i := range b.data.GameEvents {
		b.audible[i] = b.data.Tagged(gameEvents, "minecraft:vibrations", registry.ID(i))
		b.stealthy[i] = b.data.Tagged(gameEvents, "minecraft:ignore_vibrations_sneaking", registry.ID(i))
		b.alarming[i] = b.data.Tagged(gameEvents, "minecraft:warden_can_listen", registry.ID(i))
		b.shrill[i] = b.data.Tagged(gameEvents, "minecraft:shrieker_can_listen", registry.ID(i))
	}
	for i := range b.echoes {
		b.echoes[i] = b.data.ID(gameEvents, key.Key("minecraft:resonate_"+string(appendNumber(nil, i+1))))
	}
}

const gameEvents = "minecraft:game_event"

func appendNumber(dst []byte, n int) []byte {
	if n >= 10 {
		dst = appendNumber(dst, n/10)
	}
	return append(dst, byte('0'+n%10))
}

// Noise tells sculk and plugins that somebody does something. on is the block that has to do with it, or 0.
func (b *Blocks) Noise(l *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity, on registry.State) {
	b.of(l).noise(what, at, by, on)
}

// Listens reports whether anything in a level hears noises. Without that nobody has to look for them.
func (b *Blocks) Listens(l *tick.Level) bool { return b.of(l).noises() }

// Within calls f with the chunks around everything that hears noises, or with none and all set when somebody wants to hear them all.
func (b *Blocks) Within(l *tick.Level, f func(geom.ChunkPos)) (all bool) {
	lvl := b.of(l)
	if b.hot&Noises != 0 {
		return true
	}
	for _, p := range lvl.heardIn() {
		f(p)
	}
	return false
}

// audience remembers the chunks around everything that hears noises, which nearly always are those of the last tick.
type audience struct {
	chunks []geom.ChunkPos
	old    bool            // there are ears in another chunk than before, or in one less
	keen   []geom.ChunkPos // where the beings were that hear
	was    []geom.ChunkPos // buffer
	known  map[geom.ChunkPos]bool
}

func (l *level) heardIn() []geom.ChunkPos {
	a := &l.audience
	a.keen, a.was = a.was[:0], a.keen
	for _, e := range l.b.env.Beings.Keen(l.Level) {
		a.keen = append(a.keen, block.At(e.Body.Pos).Chunk())
	}
	if !a.old && slices.Equal(a.keen, a.was) {
		return a.chunks
	}
	if a.old, a.chunks = false, a.chunks[:0]; a.known == nil {
		a.known = map[geom.ChunkPos]bool{}
	}
	clear(a.known)
	for at := range l.ears {
		a.surround(at)
	}
	for _, at := range a.keen {
		a.surround(at)
	}
	return a.chunks
}

func (a *audience) surround(at geom.ChunkPos) {
	for x := at.X - 1; x <= at.X+1; x++ {
		for z := at.Z - 1; z <= at.Z+1; z++ {
			if p := (geom.ChunkPos{X: x, Z: z}); !a.known[p] {
				a.known[p] = true
				a.chunks = append(a.chunks, p)
			}
		}
	}
}
