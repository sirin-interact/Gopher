package entities

import (
	"iter"
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// touch is what a block does to entities inside of its space.
type touch struct {
	kind   touchKind
	damage float32
	only   int // property that decides whether it hurts, or -1

	gate bool // it leads somewhere else
	flat bool // it is an end portal, which does not fill its block
	lid  bool // a trapdoor, which goes on where a ladder ends
	airy bool // one can climb it, but also glide through it
	bars bool // no being appears in it by itself

	climbs bool // it holds who stands in it
	stops  bool // it ends the fall of who rushes through
	always bool // it does so at any speed, as on Paper since 26.4

	inside, under, hit bool // it wants to hear of entities, see Feeling
}

type touchKind uint8

const (
	harmless touchKind = iota
	web
	bush
	snow
	flame
	embers
	spines
	hold    // ends a fall
	hot     // under the feet
	honey   // slows down what falls along it
	bubbles // carry up or down
	wilts   // whoever appears there would wither
	twine   // is pressed by what flies through it
)

// How much of its way a thing gets on inside of a block. It stops afterwards.
var (
	bushGrip = geom.Vec3{X: float64(float32(0.8)), Y: 0.75, Z: float64(float32(0.8))}
	webGrip  = geom.Vec3{X: 0.25, Y: float64(float32(0.05)), Z: 0.25}
	loomGrip = geom.Vec3{X: 0.5, Y: 0.25, Z: 0.5} // the same for those with Weaving
	snowGrip = geom.Vec3{X: float64(float32(0.9)), Y: 1.5, Z: float64(float32(0.9))}
)

func (s *Entities) readTouches() {
	s.touches, s.chokes = make([]touch, len(s.data.Blocks)), make([]bool, len(s.data.States))
	chokes := s.data.Knows(blocks, "minecraft:causes_suffocation")
	for i := range s.data.States {
		info := &s.data.States[i]
		s.chokes[i] = info.Flags&registry.Suffocates != 0 && (!chokes || s.data.Tagged(blocks, "minecraft:causes_suffocation", info.Block))
	}
	for i := range s.touches {
		b := &s.data.Blocks[i]
		t := touch{only: -1}
		damage := func() float32 {
			if n, ok := nbt.AsFloat64(b.Extra["fireDamage"]); ok {
				return float32(n)
			}
			return 1
		}
		switch b.Class {
		case "WebBlock":
			t.kind = web
		case "SweetBerryBushBlock":
			t.kind, t.damage, t.only = bush, 1, b.Property("age")
		case "PowderSnowBlock":
			t.kind = snow
		case "FireBlock", "SoulFireBlock":
			t.kind, t.damage = flame, damage()
		case "CampfireBlock":
			t.kind, t.damage, t.only = embers, damage(), b.Property("lit")
		case "CactusBlock":
			t.kind, t.damage = spines, 1
		case "BubbleColumnBlock":
			t.kind, t.only = bubbles, b.Property("drag")
		case "HoneyBlock":
			t.kind = honey
		case "NetherPortalBlock", "EndPortalBlock", "EndGatewayBlock":
			t.gate, t.flat = true, b.Class == "EndPortalBlock"
		case "MagmaBlock":
			t.kind, t.damage = hot, 1
		case "WitherRoseBlock":
			t.kind = wilts
		case "TripWireBlock":
			t.kind, t.only = twine, b.Property("powered")
		default:
			if t.climbs = s.data.Tagged(blocks, "minecraft:climbable", registry.ID(i)); t.climbs {
				t.kind, t.airy = hold, s.data.Tagged(blocks, "minecraft:can_glide_through", registry.ID(i))
			}
		}
		t.stops = s.data.Tagged(blocks, "minecraft:fall_damage_resetting", registry.ID(i))
		t.always = s.data.Version.Protocol >= protocol26_4
		t.bars = s.data.Tagged(blocks, "minecraft:prevent_mob_spawning_inside", registry.ID(i))
		t.lid = b.Class == "TrapDoorBlock" || b.Class == "WeatheringCopperTrapDoorBlock"
		s.touches[i] = t
	}
}

// felt sums up the touches of all blocks that an entity was in.
type felt struct {
	noticed                       bool      // a block wants to hear of it
	strung                        bool      // it went along a string that nobody presses
	sinks                         bool      // it has met an end portal
	portal                        int32     // y of that
	grip                          geom.Vec3 // zero when nothing holds it
	flame, embers, spines, thorns float32
	flames, prickles, lavas       int // blocks that hurt
	ember, spine, thorn           geom.BlockPos
	fire, lava                    geom.BlockPos
	wet                           bool // was in water
	snowed                        bool // is in powder snow
	snow                          geom.BlockPos
	caught                        bool // does not fall any longer
	held                          bool // the same for vessels, which fall through bushes, but also stop with their upper end at a ladder
	bushed                        bool // is in a bush, which holds only the living
	slides                        bool // along the side of a honey block
	up, down                      lift
	foam                          geom.BlockPos // the upper end of the column that it is in
}

// clutch is the grip of the blocks on somebody who lives. Bushes let some through.
func (s *Entities) clutch(l *Living, f *felt, slips bool) geom.Vec3 {
	switch {
	case f.bushed && !slips && f.grip == (geom.Vec3{}):
		return bushGrip
	case f.grip == webGrip && len(l.ailments) > 0 && l.Effect(s.known.weaving) > 0:
		return loomGrip
	}
	return f.grip
}

func inWeb(grip geom.Vec3) bool { return grip == webGrip || grip == loomGrip }

// lift counts the blocks of a bubble column that a thing is in.
type lift struct {
	inside, top int
	surface     cells // around those at the top
}

// carry changes how fast something goes up or down in bubble columns.
func (f *felt) carry(speed float64) float64 {
	for range f.up.inside {
		speed = min(0.7, speed+0.06)
	}
	for range f.up.top {
		speed = min(1.8, speed+0.1)
	}
	for range f.down.top {
		speed = max(-0.9, speed-0.03)
	}
	for range f.down.inside {
		speed = max(-0.3, speed-0.03)
	}
	return speed
}

// foams shows the splashes at the top of a bubble column that carries a being up.
func (t *thought) foams(up *lift) {
	for p := range up.surface.all() {
		state, _ := t.w.space.Blocks.Get(p)
		if above, _ := t.w.space.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}); t.w.s.touches[t.w.s.data.States[state].Block].kind == bubbles && t.w.s.open(above) {
			t.plan(deed{do: foam, at: geom.Vec3{X: float64(p.X), Y: float64(p.Y) + 1, Z: float64(p.Z)}})
		}
	}
}

func foam(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r := s.roomOf(e)
	for range 2 {
		s.sprinkle(r, "minecraft:splash", plus(d.at, geom.Vec3{X: s.rand.Float64(), Z: s.rand.Float64()}), [3]float32{}, 1, 1)
		s.sprinkle(r, "minecraft:bubble", plus(d.at, geom.Vec3{X: s.rand.Float64(), Z: s.rand.Float64()}), [3]float32{0, 0.01, 0}, 0.2, 1)
	}
}

const (
	touchMargin = 1e-5
	snowCatches = 2.5
	snowHeight  = 0.9 - touchMargin
	farStep     = 0.99999 // blocks from which on bubbles act on what only passes through them
	honeyTop    = 0.9375 - boxMargin
	honeySide   = 0.4375 - boxMargin

	// An end portal begins above the ground, so what lies there stays.
	endPortalFoot = 0.375
	endPortalTop  = 0.75
)

// way is how an entity moves in one tick: first up or down, then along the longer side, then along the other one.
type way struct {
	size     entity.Size
	from, to geom.Vec3
	begun    cells // where it was before
	legs     [3]leg
	n        int // legs that lead anywhere, at least one
}

type leg struct {
	blocks, last cells // on the way and at its end
	low, high    float64
	far          bool
}

// bends returns where each leg of a way ends.
func bends(from, to, speed geom.Vec3) [3]geom.Vec3 {
	first, second := geom.Vec3{X: from.X, Y: to.Y, Z: from.Z}, geom.Vec3{X: to.X, Y: to.Y, Z: from.Z}
	if math.Abs(speed.X) < math.Abs(speed.Z) {
		second.X, second.Z = from.X, to.Z
	}
	return [...]geom.Vec3{first, second, to}
}

func newWay(size entity.Size, from, to, speed geom.Vec3) (w way) {
	w.size, w.from, w.to = size, from, to
	box := entity.Grow(size.At(from), -touchMargin, -touchMargin, -touchMargin)
	at, blocks, low, high := from, cellsIn(box), box.Min.Y, box.Max.Y
	w.begun = blocks
	for _, next := range bends(from, to, speed) {
		if next == at {
			continue
		}
		box = entity.Grow(size.At(next), -touchMargin, -touchMargin, -touchMargin)
		last := cellsIn(box)
		w.legs[w.n] = leg{blocks.and(last), last, min(low, box.Min.Y), max(high, box.Max.Y), between(at, next) > farStep*farStep}
		at, blocks, low, high = next, last, box.Min.Y, box.Max.Y
		w.n++
	}
	if w.n == 0 {
		w.legs[0], w.n = leg{blocks: blocks, last: blocks, low: low, high: high}, 1
	}
	return w
}

// rushes reports whether the way is at least a block long.
func (w *way) rushes() bool { return between(w.from, w.to) >= 1 }

// passes reports whether the feet go through a block.
func (w *way) passes(p geom.BlockPos) bool {
	from, to := blockAt(w.from), blockAt(w.to)
	return p.Y >= min(from.Y, to.Y) && p.Y <= max(from.Y, to.Y) && (p.X == to.X && p.Z == to.Z || p.X == from.X && p.Z == from.Z)
}

// Crossed yields every block that something is in on its way to a place, that place included.
func Crossed(size entity.Size, from, to geom.Vec3) iter.Seq[geom.BlockPos] {
	return func(yield func(geom.BlockPos) bool) {
		w := newWay(size, from, to, geom.Vec3{X: to.X - from.X, Z: to.Z - from.Z})
		for i := range w.legs[:w.n] {
			for p := range w.legs[i].blocks.all() {
				if i > 0 && w.legs[0].blocks.has(p) || i > 1 && w.legs[1].blocks.has(p) {
					continue
				}
				if !yield(p) {
					return
				}
			}
		}
	}
}

func (s *Entities) feel(sp *entity.Space, w way, fallen float64) (f felt) {
	for i := range w.legs[:w.n] {
		l := &w.legs[i]
		for p := range l.blocks.all() {
			if i > 0 && w.legs[0].blocks.has(p) || i > 1 && w.legs[1].blocks.has(p) {
				continue
			}
			s.meet(sp, &w, l, p, fallen, &f)
		}
	}
	return f
}

// inEndPortal reports whether something meets the portal in a block, which does not fill it.
func inEndPortal(p geom.BlockPos, low, high float64) bool {
	return low < float64(p.Y)+endPortalTop && high > float64(p.Y)+endPortalFoot
}

// meet adds what one block does.
func (s *Entities) meet(sp *entity.Space, w *way, l *leg, p geom.BlockPos, fallen float64, f *felt) {
	state, _ := sp.Blocks.Get(p)
	info := &s.data.States[state]
	if info.Fluid != 0 {
		water, lava := sp.Fluids(state, p)
		f.wet = f.wet || water > 0 && l.low < float64(p.Y)+float64(water)
		if lava > 0 && l.low < float64(p.Y)+float64(lava) {
			f.lavas++
			f.lava = p
		}
	}
	t := &s.touches[info.Block]
	if t.inside && t.flat && inEndPortal(p, l.low, l.high) {
		f.noticed, f.sinks, f.portal = true, true, p.Y
	}
	f.noticed = f.noticed || t.inside && !t.flat
	if t.stops && (t.always || w.rushes()) && w.passes(p) {
		f.caught = true
	}
	switch t.kind {
	case web:
		f.grip, f.caught, f.held = webGrip, true, true
	case bush:
		f.caught, f.bushed = true, true
		if s.value(state, t.only) != "0" {
			f.thorns, f.thorn = t.damage, p
		}
	case snow:
		f.snowed, f.snow = true, p
		// It carries what falls onto it until the next tick.
		if fallen <= snowCatches || l.low < float64(p.Y)+snowHeight {
			if f.caught, f.held = true, true; !w.begun.has(p) || w.legs[w.n-1].last.has(p) { // whoever gets out of it is free at once
				f.grip = snowGrip
			}
		}
	case flame:
		f.flame = max(f.flame, t.damage)
		f.flames++
		f.fire = p
	case embers:
		if s.value(state, t.only) != "false" {
			f.embers, f.ember = t.damage, p
		}
	case spines:
		f.spines, f.spine = t.damage, p
		f.prickles++
	case hold:
		x, z := float64(p.X), float64(p.Z)
		if math.Floor(w.to.X) == x && math.Floor(w.to.Z) == z || math.Floor(w.from.X) == x && math.Floor(w.from.Z) == z {
			f.held = true
			f.caught = f.caught || blockAt(w.to) == p || blockAt(w.from) == p
		}
	case twine:
		f.strung = f.strung || w.from != w.to && s.value(state, t.only) == "false"
	case honey:
		reach := honeySide + float64(w.size.Width/2)
		f.slides = f.slides || w.to.Y <= float64(p.Y)+honeyTop &&
			max(math.Abs(float64(p.X)+0.5-w.to.X), math.Abs(float64(p.Z)+0.5-w.to.Z)) > reach
	case bubbles:
		if !l.far && !l.last.has(p) {
			return
		}
		column := &f.up
		if s.value(state, t.only) == "true" {
			column = &f.down
		}
		if above, _ := sp.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}); s.open(above) {
			if column.top++; column.top == 1 {
				column.surface = cells{p, p}
			}
			column.surface = column.surface.and(cells{p, p})
			f.foam = p
		} else {
			column.inside++
		}
	}
}

// foams lets everybody see that something is at the upper end of a bubble column.
func (w *worker) foams(f *felt, dst []tick.Intent) []tick.Intent {
	if f.up.top+f.down.top == 0 {
		return dst
	}
	s, r, at := w.s, w.room, f.foam
	return append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) {
		for range 2 {
			s.sprays(r, at, "minecraft:splash", 0, 1)
			s.sprays(r, at, "minecraft:bubble", 0.01, 0.2)
		}
	}})
}

func (s *Entities) sprays(r *room, p geom.BlockPos, particle key.Key, rise, speed float32) {
	at := geom.Vec3{X: float64(p.X) + s.rand.Float64(), Y: float64(p.Y) + 1, Z: float64(p.Z) + s.rand.Float64()}
	s.env.Audience.Near(r.Level, at, particleReach, nil, &out.Particles{Type: s.data.ID(particleTypes, particle), At: at, Spread: [3]float32{0, rise, 0}, Speed: speed, Count: 1})
}

// open reports whether a state is neither solid nor fluid.
func (s *Entities) open(state registry.State) bool {
	info := &s.data.States[state]
	return len(s.data.Shapes[info.Collision]) == 0 && s.data.Fluids[info.Fluid].Amount == 0
}

func (s *Entities) value(state registry.State, prop int) string {
	b := s.data.BlockOf(state)
	if prop < 0 {
		return ""
	}
	return b.Props[prop].Values[b.Index(state, prop)]
}

// touch lets the blocks around a being do what they do.
func (s *Entities) touch(r *room, e *entity.Entity, l *Living) {
	f := s.feel(r.space, newWay(e.Body.Size, e.Body.Pos, e.Body.Pos, geom.Vec3{}), l.Fallen)
	if f.caught {
		l.Fallen = 0
	}
	was, burned := l.Fire, l.Fire > 0
	if f.lavas == 0 { // it has just left the lava that still burns it
		f.lava = blockAt(e.Body.Pos)
	}
	if l.fluids.Lava > 0 {
		s.IgniteBy(e, lavaFire, Spark{Block: &f.lava})
	}
	if f.flame > 0 && !s.Types.Info(e.Type).FireImmune {
		if _, ok := e.Logic.(*Player); l.Fire < 0 {
			l.Fire++
		} else if ok && l.Fire > 0 {
			l.Fire += 1 + s.rand.Int32N(2)
		}
		if l.Fire >= 0 {
			s.IgniteBy(e, flameFire, Spark{Block: &f.fire})
		}
	}
	var lava, floor float32
	if l.fluids.Lava > 0 {
		lava = lavaDamage
	}
	if e.Body.OnGround && !e.Flag(s.known.flags, flagSneaking) {
		floor = s.heat(r.space, e.Body.Pos)
	}
	if p, ok := e.Logic.(*Player); ok && max(math.Abs(p.went.X), math.Abs(p.went.Z)) < scratches {
		f.thorns = 0
	}
	ground := soleAt(e.Body.Pos)
	for _, x := range [...]struct {
		name   key.Key
		amount float32
		block  *geom.BlockPos
	}{{inFire, f.flame, &f.fire}, {campfire, f.embers, &f.ember}, {cactus, f.spines, &f.spine}, {berryBush, f.thorns, &f.thorn}, {hotFloor, floor, &ground}, {inLava, lava, &f.lava}} {
		if x.amount <= 0 || !s.in(r, e) {
			continue
		}
		src := s.Damage(x.name)
		if x.block != nil {
			src = src.touching(*x.block)
		}
		if s.Hurt(e, src, x.amount) && alive(e) {
			s.hiss(e, src.Type)
		}
	}
	if !s.in(r, e) {
		return
	}
	if s.chilly(e, l, f.snowed) {
		if burned && f.snowed {
			s.melts(e, f.snow)
		}
		if !s.in(r, e) || l.Dead() {
			return
		}
		if s.chill(e, l, f.snowed); !s.in(r, e) {
			return
		}
	}
	if l.fluids.Water > 0 || l.Fire > 0 && (f.snowed || s.soaked(r, &e.Body)) {
		l.Fire = min(l.Fire, 0)
		if burned {
			s.fizzle(e, l)
		}
	}
	if _, ok := e.Logic.(*Player); ok && l.Fire <= 0 && l.Fire <= was {
		l.Fire = -playerFirePause
	}
}

// fizzle lets everybody hear that the flames on a being go out.
func (s *Entities) fizzle(e *entity.Entity, l *Living) {
	if s.clock >= l.hisses {
		l.hisses = s.clock + hissEvery
		s.play(e, "minecraft:entity.generic.extinguish_fire", 0.7, 1.6+(s.rand.Float32()-s.rand.Float32())*0.4, true)
	}
}

// Douse puts out the flames on a being, and reports false when there were none.
func (s *Entities) Douse(e *entity.Entity) bool {
	if x, ok := e.Logic.(*Projectile); ok && x.Fire > 0 {
		x.Fire = 0
		return true
	}
	l := LivingOf(e)
	if l == nil || l.Fire <= 0 {
		return false
	}
	l.Fire = 0
	s.fizzle(e, l)
	return true
}

func fizzles(s *Entities, e *entity.Entity, m *Mob, _ *deed) { s.fizzle(e, &m.Living) }

const (
	playerFirePause = 20                      // ticks in flames before a player catches fire
	scratches       = float64(float32(0.003)) // slower movements inside of a bush do not hurt
)

// heat returns the damage of the block below somebody's feet.
func (s *Entities) heat(sp *entity.Space, feet geom.Vec3) float32 {
	state, _ := sp.Blocks.Get(soleAt(feet))
	if t := &s.touches[s.data.States[state].Block]; t.kind == hot {
		return t.damage
	}
	return 0
}

// cells is a range of blocks. Both ends belong to it.
type cells struct{ from, to geom.BlockPos }

func cellsIn(b geom.AABB) cells { return cells{blockAt(b.Min), blockAt(b.Max)} }

func (c *cells) has(p geom.BlockPos) bool {
	return p.X >= c.from.X && p.X <= c.to.X && p.Y >= c.from.Y && p.Y <= c.to.Y && p.Z >= c.from.Z && p.Z <= c.to.Z
}

// and returns the range around both.
func (c cells) and(o cells) cells {
	return cells{
		geom.BlockPos{X: min(c.from.X, o.from.X), Y: min(c.from.Y, o.from.Y), Z: min(c.from.Z, o.from.Z)},
		geom.BlockPos{X: max(c.to.X, o.to.X), Y: max(c.to.Y, o.to.Y), Z: max(c.to.Z, o.to.Z)},
	}
}

const widest = 64 // blocks, more than any entity is wide or gets in a tick

// all yields every block, or none when there are too many.
func (c cells) all() iter.Seq[geom.BlockPos] {
	return func(yield func(geom.BlockPos) bool) {
		x, y, z := c.to.X-c.from.X, c.to.Y-c.from.Y, c.to.Z-c.from.Z
		if max(x, y, z) > widest {
			return
		}
		for dx := range x + 1 {
			for dy := range y + 1 {
				for dz := range z + 1 {
					if !yield(geom.BlockPos{X: c.from.X + dx, Y: c.from.Y + dy, Z: c.from.Z + dz}) {
						return
					}
				}
			}
		}
	}
}

func blockAt(p geom.Vec3) geom.BlockPos { return p.Block() }

// isInside tells the blocks around an entity that it is there.
func (s *Entities) isInside(l *tick.Level, id entity.ID) {
	if e := l.Ents.ByID(id); alive(e) && s.feeling != nil {
		s.feeling.Inside(l, e)
	}
}

// standsOn tells the block that carries a thing of it. Mobs and players do that by themselves.
func (s *Entities) standsOn(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) || !e.Body.OnGround || s.feeling == nil {
		return
	}
	at := soleAt(e.Body.Pos)
	if state, _ := l.Blocks.Get(at); s.touches[s.data.States[state].Block].under {
		s.feeling.Step(l, at, e)
	}
}

// treads reports whether the block that carries a thing wants to hear of it.
func (w *worker) treads(b *entity.Body) bool {
	if !b.OnGround {
		return false
	}
	state, _ := w.space.Blocks.Get(soleAt(b.Pos))
	return w.s.touches[w.s.data.States[state].Block].under
}

// weighsOn is isInside and standsOn.
func (s *Entities) weighsOn(l *tick.Level, id entity.ID) {
	s.isInside(l, id)
	s.standsOn(l, id)
}

// flewBy tells the strings between two places that an entity went through them in this tick. A listener may have sent it elsewhere since.
func (s *Entities) flewBy(l *tick.Level, id entity.ID, from, to, speed geom.Vec3) {
	e := l.Ents.ByID(id)
	if !alive(e) || s.feeling == nil || e.Body.Pos != to {
		return
	}
	legs := bends(from, to, speed)
	if x, flies := e.Logic.(*Projectile); flies && x.rocket == nil {
		legs[0], legs[1] = from, from
	}
	for _, next := range legs {
		if next != from && alive(e) && e.Body.Pos == to {
			s.feeling.Through(l, e, from, next)
		}
		from = next
	}
}

// slants reports whether an unpressed string lies near a way that leads north or south and east or west at once. Projectiles take no legs.
func (w *worker) slants(size entity.Size, from, to geom.Vec3) bool {
	if from.X == to.X || from.Z == to.Z {
		return false
	}
	for p := range block.Along(size.At(from), geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}) {
		state, _ := w.space.Blocks.Get(p)
		if t := &w.s.touches[w.s.data.States[state].Block]; t.kind == twine && w.s.value(state, t.only) == "false" {
			return true
		}
	}
	return false
}

// flies returns what flewBy has to do after a move of this tick.
func (w *worker) flies(e *entity.Entity, speed geom.Vec3) tick.Intent {
	s, l, id, from, to := w.s, w.room.Level, e.ID, e.Body.Pos, e.Next.Pos
	return tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.flewBy(l, id, from, to, speed) }}
}

const skidOdds = 5 // one of so many ticks that something slides

// Skid lets those around hear and see now and then that something slides down honey.
func (s *Entities) Skid(e *entity.Entity) {
	if b := LivingOf(e); b != nil && b.Dead() {
		return
	}
	switch e.Logic.(type) {
	case *Mob, *Stand, *Cart, *Boat:
	default:
		if s.Types.Info(e.Type).Class != "PrimedTnt" {
			return
		}
	}
	if s.rand.IntN(skidOdds) == 0 {
		s.play(e, "minecraft:block.honey_block.slide", 1, 1, true)
	}
	if s.rand.IntN(skidOdds) == 0 {
		s.emit(e, "HONEY_SLIDE")
	}
}

func feelsBlocks(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.isInside(s.Level(e), e.ID) }

func stepsOn(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.feeling.Step(s.Level(e), blockAt(d.at), e)
}

func fallsOn(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.feeling.Land(s.Level(e), blockAt(d.at), e, float64(d.n))
}
