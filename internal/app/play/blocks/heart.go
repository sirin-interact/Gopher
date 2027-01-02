package blocks

import (
	"math"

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

// Hearts is what creaking hearts do with their creakings.
type Hearts interface {
	// CreakingAt lets a creaking appear that belongs to a heart. It returns nil when there is no room, or somebody objects.
	CreakingAt(l *tick.Level, heart geom.BlockPos) *entity.Entity
	// CreakingHolds reports whether a creaking can stay with its heart.
	CreakingHolds(e *entity.Entity, night bool) bool
	// CreakingFalls takes a creaking away. CreakingBreaks does that slowly, because somebody has broken its heart.
	CreakingFalls(e *entity.Entity)
	CreakingBreaks(e, by *entity.Entity)
}

const (
	heartEvery   = 21 // ticks between two looks, and up to so many more
	heartLag     = 5
	heartForgets = 30   // ticks after its creaking has gone
	heartCalls   = 32.0 // blocks to a player
	heartAches   = 100  // ticks after a hit
	heartBeats   = 10   // ticks between two sounds of that
	heartWeeps   = 50   // ticks in which one sees it
	heartSap     = 20   // particles at once
	heartShows   = 512  // blocks from which one sees that
	heartRoots   = 2    // logs that resin runs along
	heartNear    = 0.2  // where the sound begins on the way from the creaking to the heart

	sapOfHeart    = int32(0xFC7812) // red, green and blue
	sapOfCreaking = int32(0x5F5F5F)

	heartState = "creaking_heart_state"
	uprooted   = "uprooted"
	dormant    = "dormant"
	awake      = "awake"

	resinClump key.Key = "minecraft:resin_clump"
)

// heart is the data of a creaking heart.
type heart struct {
	creaking entity.UUID // zero without one
	lost     int32       // ticks since it has gone
	wait     int32       // ticks until the next look
	aches    int32       // ticks left after a hit
	signal   int         // for comparators
}

func newHeart(*level, pos, state) entityData { return &heart{wait: 1} }

func readHeart(_ *Blocks, c *nbt.Compound) entityData {
	d := &heart{wait: 1}
	v, _ := c.Get("creaking")
	d.creaking, _ = entity.ReadUUID(v)
	return d
}

func (d *heart) Save(into *nbt.Compound) {
	into.Delete("creaking")
	if d.creaking != (entity.UUID{}) {
		into.Put("creaking", d.creaking.Ints())
	}
}

// ClientData is empty: clients only learn that there is a heart.
func (d *heart) ClientData() *nbt.Compound { return nbt.NewCompound() }

func (l *level) heartIs(s state, what string) bool {
	v, _ := l.b.data.BlockOf(s).Value(s, heartState)
	return v == what
}

// heartFits returns the state that a heart has now. linked tells that it has a creaking.
func (l *level) heartFits(p pos, s state, linked bool) state {
	what := uprooted
	if linked || l.rooted(p, s) {
		if what = dormant; l.creaks(p) {
			what = awake
		}
	}
	s, _ = l.b.data.BlockOf(s).With(s, heartState, what)
	return s
}

// rooted reports whether a heart is between two logs of pale oak that lie as it does.
func (l *level) rooted(p pos, s state) bool {
	t := l.b.table
	for side := geom.Down; side <= geom.East; side++ {
		if beside := l.get(block.Next(p, side)); block.AxisOf(side) == t.Get(s, block.Axis) && (!l.paleLog(beside) || t.Get(beside, block.Axis) != t.Get(s, block.Axis)) {
			return false
		}
	}
	return true
}

func (l *level) paleLog(s state) bool {
	return l.b.data.Tagged("minecraft:block", "minecraft:pale_oak_logs", l.b.table.Block(s))
}

// creaks reports whether creakings are about at a place.
func (l *level) creaks(p pos) bool { return l.grants(l.b.says.creaks, p) }

func placeHeart(l *level, c *placing, s state) (state, bool) {
	s, ok := placeAxis(l, c, s)
	return l.heartFits(c.at, s, false), ok
}

func placedHeart(l *level, p pos, s, _ state, _ bool) { l.schedule(p, s, 1) }

func shapeHeart(l *level, p pos, s state, _ face, _ state) state {
	l.schedule(p, s, 1)
	return s
}

func tickHeart(l *level, p pos, s state) {
	if l.heartIs(s, uprooted) {
		l.set(p, l.heartFits(p, s, false), notify)
	}
}

func runHeart(l *level, p pos, s state, e *world.BlockEntity) {
	d, ok := e.Data.(*heart)
	if !ok {
		return
	}
	being := l.creakingOf(p, d)
	if d.aches > 0 && being != nil {
		l.hurtHeart(p, d, being)
	}
	d.aches = max(d.aches-1, 0)
	if n := heartSignal(p, being); n != d.signal {
		d.signal = n
		l.measured(p, l.b.table.Block(s))
	}
	if l.heartIs(s, uprooted) {
		d.wait = 1
		return
	}
	if d.wait--; d.wait >= 0 {
		return
	}
	d.wait = heartEvery + int32(l.b.rand.IntN(heartLag))
	falls := being != nil && !l.b.env.Beings.CreakingHolds(being, l.creaks(p))
	if falls {
		l.link(p, d, entity.UUID{})
		l.b.env.Beings.CreakingFalls(being)
	}
	if fits := l.heartFits(p, s, d.creaking != entity.UUID{}); fits != s {
		s = fits
		l.set(p, s, notify)
	}
	if falls || d.creaking != (entity.UUID{}) || !l.heartIs(s, awake) || l.b.env.Rules.Difficulty(l.Level) == 0 ||
		!l.flag("minecraft:spawn_mobs") || !l.flag("minecraft:spawn_monsters") || !l.b.env.Beings.PlayerNear(l.Level, block.Middle(p), heartCalls) {
		return
	}
	l.callCreaking(p, d)
}

// callCreaking lets a creaking appear for a heart. It is nil when there is no room for one.
func (l *level) callCreaking(p pos, d *heart) *entity.Entity {
	being := l.b.env.Beings.CreakingAt(l.Level, p)
	if being != nil {
		l.link(p, d, being.UUID)
		l.sound(p, l.b.data.ID("minecraft:sound_event", "minecraft:block.creaking_heart.spawn"), 1, 1, 0)
	}
	return being
}

// orderHeart does what a plugin wants. It answers the number of the new creaking, or the place where resin has come out.
func (l *level) orderHeart(p pos, d *heart, what string) any {
	if what == "resin" {
		if at, found := l.ooze(p, 1, true); found {
			return []int32{at.X, at.Y, at.Z}
		}
		return nil
	}
	if being := l.Ents.ByUUID(d.creaking); being != nil && being.Removed == entity.Alive {
		return nil
	}
	if being := l.callCreaking(p, d); being != nil {
		return int32(being.ID)
	}
	return nil
}

func (l *level) link(p pos, d *heart, creaking entity.UUID) {
	d.creaking, d.lost = creaking, 0
	l.touched(p)
}

// creakingOf returns the creaking of a heart, which forgets it a little after it has gone.
func (l *level) creakingOf(p pos, d *heart) *entity.Entity {
	if d.creaking == (entity.UUID{}) {
		return nil
	}
	if e := l.Ents.ByUUID(d.creaking); e != nil && e.Removed == entity.Alive {
		d.lost = 0
		return e
	}
	if d.lost++; d.lost >= heartForgets {
		l.link(p, d, entity.UUID{})
	}
	return nil
}

func heartSignal(p pos, being *entity.Entity) int {
	if being == nil {
		return 0
	}
	at := being.Body.Pos
	far := math.Sqrt(squared(at.X-float64(p.X)-0.5, at.Y-float64(p.Y), at.Z-float64(p.Z)-0.5))
	return max(15-int(far/32*15), 0)
}

func heartMeasure(l *level, p pos, _ state) int {
	if d, ok := l.dataAt(p).(*heart); ok {
		return d.signal
	}
	return 0
}

// hurtHeart lets one see and hear that the hit goes on to the heart.
func (l *level) hurtHeart(p pos, d *heart, being *entity.Entity) {
	if d.aches%heartBeats == 0 {
		from, to, share := being.Body.Pos, block.Middle(p), float64(d.aches)/heartAches*(1-heartNear)
		from.Y += float64(being.Body.Size.Height) / 2
		at := geom.Vec3{X: to.X + (from.X-to.X)*share, Y: to.Y + (from.Y-to.Y)*share, Z: to.Z + (from.Z-to.Z)*share}
		l.sound(block.At(at), l.b.data.ID("minecraft:sound_event", "minecraft:block.creaking_heart.hurt"), 0.5+float32(d.aches)/200, 1, 0)
	}
	if d.aches > heartAches-heartWeeps {
		l.weep(p, being, 1, sapOfHeart)
		l.weep(p, being, 1, sapOfCreaking)
	}
}

// weep shows sap that flies from a heart, or from its creaking, to the other.
func (l *level) weep(p pos, being *entity.Entity, n int, color int32) {
	within := func(b geom.AABB) geom.Vec3 {
		r := l.b.rand
		return geom.Vec3{X: b.Min.X + r.Float64()*(b.Max.X-b.Min.X), Y: b.Min.Y + r.Float64()*(b.Max.Y-b.Min.Y), Z: b.Min.Z + r.Float64()*(b.Max.Z-b.Min.Z)}
	}
	low := p.Corner()
	from, to := being.Body.Box(), geom.AABB{Min: low, Max: geom.Vec3{X: low.X + 1, Y: low.Y + 1, Z: low.Z + 1}}
	if color == sapOfHeart {
		from, to = to, from
	}
	for range n {
		at, target := within(from), within(to)
		l.flies(at, target, color, 10+l.b.rand.Int32N(40), heartShows, true)
	}
}

// Beats reports whether a heart belongs to a creaking.
func (b *Blocks) Beats(l *tick.Level, at geom.BlockPos, e *entity.Entity) bool {
	d, ok := b.of(l).dataAt(at).(*heart)
	return ok && d.creaking == e.UUID
}

// Bleed is what a heart does when somebody has hit its creaking.
func (b *Blocks) Bleed(l *tick.Level, at geom.BlockPos, e *entity.Entity) {
	lvl := b.of(l)
	d, ok := lvl.dataAt(at).(*heart)
	if !ok || d.creaking != e.UUID || d.aches > 0 {
		return
	}
	d.aches = heartAches
	lvl.weep(at, e, heartSap, sapOfCreaking)
	if lvl.heartIs(lvl.get(at), awake) {
		lvl.resin(at)
	}
}

// resin runs out of the logs around a heart.
func (l *level) resin(from pos) { l.ooze(from, 2+l.b.rand.IntN(2), false) }

// ooze lets some clumps of resin come out of the logs around a heart, out of the closest first, and returns the place of the last one. With asks,
// listeners may refuse each of them.
func (l *level) ooze(from pos, left int, asks bool) (last pos, found bool) {
	type log struct {
		at  pos
		far int
	}
	logs, seen := []log{{at: from}}, map[pos]bool{from: true}
	var sides [6]int
	for i := 0; i < len(logs); i++ {
		x := logs[i]
		for _, side := range shuffled(l.b.rand, sides[:]) {
			at := block.Next(x.at, face(side))
			if x.far > 0 && l.clump(at, block.Opposite(face(side)), from, asks) {
				last, found = at, true
				if left--; left == 0 {
					return last, found
				}
			}
			if x.far < heartRoots && !seen[at] && l.paleLog(l.get(at)) {
				seen[at] = true
				logs = append(logs, log{at, x.far + 1})
			}
		}
	}
	return last, found
}

// clump puts resin on one side of a place that is empty, or that has some already.
func (l *level) clump(p pos, side face, heart pos, asks bool) bool {
	t, there := l.b.table, l.get(p)
	s := t.Default(l.b.data.ID("minecraft:block", resinClump))
	switch {
	case t.Block(there) == t.Block(s):
		if s = there; t.Is(s, block.SideProperty(side)) {
			return false
		}
	case t.Any(there, registry.Air), l.kind(there).is(liquid) && t.Liquid(there) == block.Water:
		s = l.soaked(p, s)
	default:
		return false
	}
	s = t.Put(s, block.SideProperty(side), true)
	if !asks {
		l.set(p, s, notify)
	} else if !l.turn(p, there, s, Spreads, heart) {
		return false
	}
	l.sound(p, l.b.data.ID("minecraft:sound_event", "minecraft:block.resin.place"), 1, 1, 0)
	l.noiseAt(noise.BlockPlace, p, nil, s)
	return true
}

func dugHeart(l *level, _ pos, _ state, broken *Broken, _ Player) { l.bereave(broken) }

// bereave lets a creaking fall apart whose heart somebody has broken.
func (l *level) bereave(broken *Broken) {
	if broken.Entity == nil {
		return
	}
	if d, ok := broken.Entity.Data.(*heart); ok {
		if e := l.Ents.ByUUID(d.creaking); e != nil && e.Removed == entity.Alive {
			l.b.env.Beings.CreakingBreaks(e, broken.By)
		}
	}
}
