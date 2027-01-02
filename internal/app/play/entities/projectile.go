package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Pickup says who may take an arrow that is stuck.
type Pickup uint8

const (
	Nobody Pickup = iota
	Anybody
	CreativeOnly
)

// Projectile is the logic of what somebody shoots or throws.
type Projectile struct {
	Item   item.Stack  // what it was before it flew
	Owner  entity.UUID // zero when nobody shot it
	Damage float64     // of arrows, for each block per tick
	Crit   bool
	Pickup Pickup
	Pierce int8       // beings that an arrow goes through
	Weapon item.Stack // it was shot with
	Thud   key.Key    // the sound of an arrow when it hits something
	Fire   int32      // ticks it still burns
	Power  float32    // of the explosion of a fireball
	Kindle bool       // that explosion leaves fire
	Push   float64    // speed that a fireball gains in every tick
	Drag   float64    // share of its speed that it keeps in the air, 0 for the usual one

	guided
	rocket    *rocket // nil for everything but fireworks
	carried   bool    // the file of the player who threw it has it, not that of its chunk
	flight    *flight
	shooter   entity.ID
	sent      entity.ID // who has sent it back last, and does not meet it again
	away      bool      // it is no longer inside of who shot it
	told      bool      // sculk has heard that it was shot
	start     geom.Vec3 // of its last move
	wet       bool
	stuck     bool
	dealt     bool // it has hit, and hurts nobody any more
	loyalty   int32
	returning bool           // to its owner, through everything
	rested    int32          // ticks in a row that it has been stuck
	in        geom.BlockPos  // that it is stuck in
	held      registry.State // of that block
	spot      geom.Vec3      // where it got stuck
	shake     int32
	life      int32 // ticks since it got stuck
	struck    []entity.ID
	killed    []*entity.Entity // by an arrow of a crossbow that goes through several
	deeds     []impact
	dice      dice
	work      func(*tick.Tick)
	landing   Impact           // what it has hit last
	flew      geom.Vec3        // its speed while it hurts somebody by hitting him, for the push
	passes    func(*tick.Tick) // lets the portal it is in work
}

// impact is something that a projectile ran into, for the tick goroutine.
type impact struct {
	other entity.ID // 0 for a block
	hit   entity.Strike
	speed geom.Vec3
	high  bool // it met nothing, but is too far above its level
	ends  bool // the projectile does not fly on
	tired bool // it does no harm any more, after it has gone through as many as it can
}

// lasts is how long the settings let a stuck arrow lie around.
func (x *Projectile) lasts(set *Settings) int32 {
	switch {
	case x.Pickup == CreativeOnly:
		return set.FreeArrowLife
	case x.Pickup == Nobody:
		return set.MobArrows
	case x.flight.kept:
		return set.TridentLife
	}
	return set.ArrowLife
}

// flight is how a kind of projectile flies and what it does when it hits something.
type flight struct {
	gravity, drag, wetDrag float64
	arrow                  bool                                                        // gets stuck, and falls after it moved
	whole                  bool                                                        // no pieces of it fly around where it hits
	breaks                 bool                                                        // spills over everybody around instead of hitting somebody
	kept                   bool                                                        // only who threw it can take it back
	burns, large           bool                                                        // is a fireball, and one that others can hit
	aloof                  bool                                                        // honey does not slow it down, and neither fire nor water does anything to it
	cold                   bool                                                        // it does not keep the fire that it flew through
	piercing               bool                                                        // flies on through everybody it hits
	late                   bool                                                        // slows down and falls after it moved
	push                   float64                                                     // blocks per tick that it gains in every tick
	harm                   key.Key                                                     // damage type when that is not the one of thrown things
	fallback               key.Key                                                     // item when the saved form names none
	taints                 func(s *Entities, x *Projectile, victim, by *entity.Entity) // what an arrow does besides its damage; may be nil
	lands                  func(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity)

	course
}

const (
	arrowHook    = float64(float32(0.05)) // blocks that a stuck arrow stands out
	arrowShake   = 7                      // ticks
	arrowLife    = 1200
	flyingArrows = 200
	arrowSlack   = 0.06
	turnShare    = 0.2 // of the way to its direction that a projectile turns
	widestHit    = float64(float32(0.3))
	fireOnHit    = 100
	ballFire     = 20 // ticks that a fireball would burn on
	shotSpread   = 0.0172275
	leastSpeed   = 1e-7
	bounceShare  = 0.1  // of its speed that an arrow keeps on its way back
	tridentShare = 0.01 // the same of a trident to the side
	arrowDamage  = 2.0

	BlueDrag = 0.73 // of a blue skull, as a Drag
)

func newFlights() map[string]*flight {
	thrown := func(gravity float64, name key.Key, lands func(*Entities, *entity.Entity, *Projectile, *entity.Entity)) *flight {
		return &flight{gravity: gravity, drag: float64(float32(0.99)), wetDrag: float64(float32(0.8)), fallback: name, lands: lands}
	}
	arrow := func(name key.Key) *flight {
		return &flight{gravity: 0.05, drag: float64(float32(0.99)), wetDrag: float64(float32(0.6)), arrow: true, fallback: name}
	}
	trident := arrow("minecraft:trident")
	trident.wetDrag, trident.kept = trident.drag, true
	pearl := thrown(0.03, "minecraft:ender_pearl", carries)
	pearl.whole = true
	plain, spectral := arrow("minecraft:arrow"), arrow("minecraft:spectral_arrow")
	plain.taints, spectral.taints = poisons, marks
	flask := func(gravity float64, name key.Key, lands func(*Entities, *entity.Entity, *Projectile, *entity.Entity)) *flight {
		f := thrown(gravity, name, lands)
		f.breaks = true
		return f
	}
	return map[string]*flight{
		"Arrow": plain, "SpectralArrow": spectral, "ThrownTrident": trident,
		"Snowball": thrown(0.03, "minecraft:snowball", nil), "IceBall": thrown(0.03, "minecraft:ice_ball", shatters), "ThrownEgg": thrown(0.03, "minecraft:egg", hatches), "ThrownEnderpearl": pearl,
		"ThrownExperienceBottle": flask(0.07, "minecraft:experience_bottle", teaches), "ThrownSplashPotion": flask(0.05, "minecraft:splash_potion", splashes),
		"ThrownLingeringPotion": flask(0.05, "minecraft:lingering_potion", lingers),
		"SmallFireball":         {drag: ballDrag, wetDrag: wetBallDrag, push: ballPush, burns: true, harm: "minecraft:fireball", fallback: "minecraft:fire_charge", lands: scorches},
		"LargeFireball":         {drag: ballDrag, wetDrag: wetBallDrag, push: ballPush, burns: true, large: true, harm: "minecraft:fireball", fallback: "minecraft:fire_charge", lands: blazes},
		"WitherSkull":           {drag: ballDrag, wetDrag: wetBallDrag, push: ballPush, cold: true, harm: "minecraft:wither_skull", lands: withers},
		"WindCharge":            {drag: 1, wetDrag: 1, harm: "minecraft:wind_charge", lands: blows, course: course{gusts: true}},
		"BreezeWindCharge":      {drag: 1, wetDrag: 1, harm: "minecraft:wind_charge", lands: blows, course: course{gusts: true}},
		"FireworkRocketEntity":  {drag: 1, wetDrag: 1, fallback: rocketItem},
	}
}

func (x *Projectile) from() entity.ID { return x.shooter }

func (x *Projectile) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.work = func(*tick.Tick) { s.impacts(l, id) }
	x.passes = func(*tick.Tick) { s.isInside(l, id) }
}

const (
	flightStep = 0.4   // blocks between two looks for a portal
	snowStep   = 0.001 // blocks into the snow that puts out a shot
)

// gateAhead returns the place where a projectile gets into a portal in this tick.
func (w *worker) gateAhead(from, speed geom.Vec3, height float64) (at geom.Vec3, ok bool) {
	steps := math.Ceil(math.Sqrt(speed.Squared()) / flightStep)
	last := blockAt(from)
	state, _ := w.room.Blocks.Get(last)
	flat := w.s.touches[w.s.data.States[state].Block].flat
	for i := 1.0; i <= steps; i++ {
		at = plus(from, overlay(speed, i/steps, i/steps, i/steps))
		if p := blockAt(at); p != last {
			last = p
			state, _ := w.room.Blocks.Get(p)
			t := &w.s.touches[w.s.data.States[state].Block]
			if flat = t.flat; t.gate && !flat {
				return at, true
			} else if w.s.data.States[state].Collision != 0 {
				return at, false
			}
		}
		if flat && inEndPortal(last, at.Y, at.Y+height) {
			return at, true
		}
	}
	return at, false
}

func (x *Projectile) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b, r := &e.Next, w.room
	if x.flight.warlike && r.difficulty == peaceful {
		return append(dst, removeLater(e.ID, Despawned))
	}
	e.Next, x.start = e.Body, e.Body.Pos
	dst = append(dst, moved(e))
	if r.void(b.Pos.Y) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	if x.shake > 0 {
		x.shake--
	}
	if x.rocket != nil {
		return x.soar(w, e, dst)
	}
	if x.tooHigh(w, b.Pos.Y) {
		x.deeds = append(x.deeds, impact{high: true})
		return append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	if x.flight.kept && x.stuck && x.rested > restsFor {
		x.dealt = true // it hurts nobody when it gets loose
	}
	if x.loyalty > 0 && x.dealt {
		var gone bool
		if dst, gone = x.comeBack(w, e, dst); gone {
			return dst
		}
	}
	if x.returning {
		x.drift(w, e)
		return dst
	}
	if x.flight.arrow {
		if x.stuck {
			if x.loose(w, b) {
				return dst // it begins to fall in the next tick
			}
			f := w.s.feel(w.space, newWay(b.Size, b.Pos, b.Pos, geom.Vec3{}), 0)
			dst = x.heats(w, e, &f, dst)
			if x.rested++; x.waits() {
				return dst
			}
			if x.life++; x.life >= x.lasts(&r.set) {
				dst = append(dst, removeLater(e.ID, Despawned))
			} else if x.life == dipLasts {
				dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.wipes(e, x) }})
			}
			return dst
		}
		x.rested = 0
		if limit := r.set.FlyingArrows; limit >= 0 && e.Age > limit && !x.waits() {
			if x.life++; x.life >= x.lasts(&r.set) {
				return append(dst, removeLater(e.ID, Despawned))
			}
		}
		if x.buried(w, b.Pos) {
			b.Vel, x.stuck, x.in, x.held, x.spot = geom.Vec3{}, true, blockAt(b.Pos), unknownState, b.Pos
			return dst
		}
	}
	drag, weight := x.slows(w.s, e)
	if x.flight.dries != nil && x.flight.dries(w, e, x) {
		return append(dst, removeLater(e.ID, Dropped))
	}
	if x.flight.steers != nil {
		x.flight.steers(w, e, x)
	}
	speed := b.Vel
	if !x.flight.arrow && !x.flight.late {
		if n := math.Sqrt(b.Vel.Squared()); x.Push != 0 && n > tiny {
			b.Vel = overlay(b.Vel, 1+x.Push/n, 1+x.Push/n, 1+x.Push/n)
		}
		b.Vel.Y -= weight
		b.Vel = overlay(b.Vel, drag, drag, drag)
		speed = b.Vel
	}
	if _, ok := r.Blocks.Get(blockAt(plus(b.Pos, speed))); !ok {
		e.Next = e.Body
		return dst // it waits for the chunk
	}
	x.turn(b, speed)
	if gate, ok := w.gateAhead(b.Pos, speed, float64(b.Size.Height)); ok {
		b.Pos = gate
		return append(dst, tick.Intent{Kind: tick.Custom, Do: x.passes})
	}
	before, harm := len(x.deeds), key.Key("")
	if x.flight.melts != nil && x.Fire > 0 {
		if x.Fire%burnEvery == 0 {
			harm = onFire
		}
		x.Fire = 0
	}
	stops := x.fly(w, e, b, speed)
	f := w.s.feel(w.space, newWay(b.Size, e.Body.Pos, b.Pos, speed), 0)
	if f.noticed { // such as a plate, or a cauldron that puts it out
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.passes})
	}
	if f.strung || w.slants(b.Size, e.Body.Pos, b.Pos) {
		dst = append(dst, w.flies(e, speed))
	}
	dst = x.heats(w, e, &f, dst)
	x.fades()
	if x.flight.arrow {
		if stops {
			b.Vel = geom.Vec3{}
		} else {
			f.brake(b)
			b.Vel = overlay(b.Vel, drag, drag, drag)
			b.Vel.Y -= weight
		}
	}
	if x.flight.late {
		b.Vel = overlay(b.Vel, drag, drag, drag)
		b.Vel.Y -= weight
	}
	im, dry := w.space.Immerse(b, 0), !x.wet
	im.Push(&b.Vel, r.fastLava, false)
	x.wet = im.Water > 0
	if im.Lava > 0 {
		harm = inLava
	} else if f.flames > 0 {
		harm = inFire
	}
	if harm != "" && x.flight.melts != nil {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) {
			if alive(e) {
				x.flight.melts(w.s, e, x, harm)
			}
		}})
	}
	if !x.flight.arrow && !stops && !x.flight.aloof {
		f.brake(b)
	}
	if x.flight.harm != "minecraft:wind_charge" {
		b.Vel.Y = f.carry(b.Vel.Y)
		dst = w.foams(&f, dst)
	}
	if x.wet && dry && e.Age > 0 {
		loud := splashOf(b.Vel)
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.plops(e, loud) }})
	}
	if len(x.deeds) > before {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	return dst
}

// heats lets what a projectile was in during this tick set it on fire or put it out. Rain does that too, for arrows without a sound.
func (x *Projectile) heats(w *worker, e *entity.Entity, f *felt, dst []tick.Intent) []tick.Intent {
	if x.flight.aloof {
		return dst
	}
	if x.flight.cold {
		x.Fire = min(x.Fire, 0)
	}
	burned := x.Fire > 0
	if f.flames > 0 {
		x.Fire = max(x.Fire, flameFire)
	}
	if f.lavas > 0 {
		x.Fire = max(x.Fire, lavaFire)
	}
	sinks := f.wet || f.snowed
	if x.Fire <= 0 || !sinks && !w.s.soaked(w.room, &e.Next) {
		return dst
	}
	x.Fire = 0
	from, to, loud := x.start, e.Next.Pos, burned && !x.flight.burns && (sinks || !x.flight.arrow)
	if !loud && !f.snowed {
		return dst
	}
	return append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.goesOut(e, from, to, loud) }})
}

// goesOut ends the fire of a shot. It melts all of the powder snow that it is in when it first meets some on its way, and no more.
func (s *Entities) goesOut(e *entity.Entity, from, to geom.Vec3, loud bool) {
	r := s.roomOf(e)
	if r == nil || !alive(e) {
		return
	}
	if loud {
		s.play(e, "minecraft:entity.generic.extinguish_fire", 0.7, 1.6+(s.rand.Float32()-s.rand.Float32())*0.4, true)
	}
	snowy := func(p geom.BlockPos) bool {
		state, _ := r.Blocks.Get(p)
		return s.touches[s.data.States[state].Block].kind == snow
	}
	first, soonest := geom.BlockPos{}, math.Inf(1)
	size, half := e.Body.Size, float64(e.Body.Size.Width/2)
	start := entity.Grow(size.At(from), tiny, tiny, tiny)
	for p := range Crossed(size, from, to) {
		if !snowy(p) {
			continue
		}
		box, share := block.Placed(block.Cube, p), 0.0
		if !entity.Overlap(start, box) {
			box = entity.Grow(box, half, 0, half)
			box.Min.Y -= float64(size.Height)
			share, _, _ = entity.Clip(box, from, to)
		}
		if share < soonest {
			first, soonest = p, share
		}
	}
	if soonest > 1 {
		return // somebody else was faster
	}
	s.melts(e, first)
	way := geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	share := min(soonest+snowStep/max(math.Sqrt(way.Squared()), snowStep), 1)
	at := plus(from, overlay(way, share, share, share))
	for p := range Crossed(size, at, at) {
		if p != first && s.in(r, e) && snowy(p) {
			s.melts(e, p)
		}
	}
}

// fades lets the fire of a projectile burn down by a tick. That of a fireball never goes out.
func (x *Projectile) fades() {
	if x.Fire > 0 {
		x.Fire--
	}
	if x.flight.burns {
		x.Fire = max(x.Fire, ballFire)
	}
}

// slows returns the share of its speed that a projectile keeps in a tick, and how much faster it falls after that.
func (x *Projectile) slows(s *Entities, e *entity.Entity) (drag, weight float64) {
	drag, weight = x.flight.drag, x.flight.gravity
	if weightless, _ := e.Meta[s.known.noGravity].(bool); weightless {
		weight = 0
	}
	if x.Drag > 0 {
		drag = x.Drag
	}
	if x.wet {
		drag = x.flight.wetDrag
	}
	return drag, weight
}

// recoils sends an arrow back from somebody in the middle of its tick.
func (x *Projectile) recoils(s *Entities, e *entity.Entity, speed geom.Vec3, side, up float64) {
	drag, weight := x.slows(s, e)
	edit(e, func(b *entity.Body) {
		b.Vel = overlay(speed, -side*drag, -up*drag, -side*drag)
		b.Vel.Y -= weight
		b.Rot.Yaw = between180(b.Rot.Yaw + 170 + 20*s.rand.Float32())
	})
	x.struck = x.struck[:0]
}

// plops lets something be heard that falls into water.
func (s *Entities) plops(e *entity.Entity, loud float32) {
	if alive(e) {
		s.play(e, "minecraft:entity.generic.splash", loud, 1+(s.rand.Float32()-s.rand.Float32())*0.4, true)
	}
}

// loose reports whether an arrow falls out of its block, because that has changed or the arrow was moved, and nothing else holds it.
func (x *Projectile) loose(w *worker, b *entity.Body) bool {
	if state, _ := w.room.Blocks.Get(x.in); state == x.held && b.Pos == x.spot {
		return false
	}
	return x.falls(w.space, w.room.ents, b)
}

// falls lets an arrow lose its hold unless something solid is around it.
func (x *Projectile) falls(sp *entity.Space, ents *entity.Index, b *entity.Body) bool {
	box := entity.Grow(geom.AABB{Min: b.Pos, Max: b.Pos}, arrowSlack, arrowSlack, arrowSlack)
	if !sp.Free(box, entity.Stance{}) || lidded(ents, box) {
		return false
	}
	x.stuck, x.life = false, 0
	b.Vel = overlay(b.Vel, x.dice.share()*0.2, x.dice.share()*0.2, x.dice.share()*0.2)
	return true
}

// Budged lets an arrow lose its hold where a piston has moved it to.
func (x *Projectile) Budged(e *entity.Entity, sp *entity.Space) {
	if x.flight.arrow && x.stuck && x.falls(sp, sp.Beings, &e.Body) {
		e.Next.Vel = e.Body.Vel
	}
}

// lidded reports whether the lid of an open shulker box is in a box.
func lidded(ents *entity.Index, box geom.AABB) bool {
	return ents != nil && slices.ContainsFunc(ents.Lids, func(lid geom.AABB) bool { return entity.Overlap(lid, box) })
}

// buried reports whether a point is inside of something solid.
func (x *Projectile) buried(w *worker, p geom.Vec3) bool {
	if lidded(w.room.ents, geom.AABB{Min: p, Max: p}) {
		return true
	}
	hit, ok := w.space.Trace(p, plus(p, geom.Vec3{Y: 1e-6}))
	return ok && hit.Block == blockAt(p)
}

// turn lets a projectile look a little more to where it flies. Those that fall little or not at all look the other way round.
func (x *Projectile) turn(b *entity.Body, speed geom.Vec3) {
	to, share := heading(speed), float32(turnShare)
	if x.flight.push > 0 || x.flight.gusts || x.flight.steers != nil {
		if speed.Squared() == 0 {
			return
		}
		to = geom.Rot{Yaw: 180 - to.Yaw, Pitch: -to.Pitch}
	}
	if x.flight.steers != nil {
		share = shulkerBulletTurns
	}
	b.Rot.Yaw = lerpAngle(b.Rot.Yaw, to.Yaw, share)
	b.Rot.Pitch = lerpAngle(b.Rot.Pitch, to.Pitch, share)
}

// heading is how shots look that fly with a speed, which is not how beings look.
func heading(speed geom.Vec3) geom.Rot {
	return geom.Rot{Yaw: float32(math.Atan2(speed.X, speed.Z) * 180 / math.Pi), Pitch: float32(math.Atan2(speed.Y, math.Hypot(speed.X, speed.Z)) * 180 / math.Pi)}
}

func lerpAngle(from, to, share float32) float32 {
	return between180(to - (1-share)*between180(to-from))
}

// fly moves a projectile until it runs into something that stops it.
func (x *Projectile) fly(w *worker, e *entity.Entity, b *entity.Body, speed geom.Vec3) (stops bool) {
	from, to := b.Pos, plus(b.Pos, speed)
	block, blocked := w.space.Trace(from, to)
	if blocked {
		to = block.At
	}
	share, side, ends := w.room.border.meets(from, to)
	if ends {
		to = geom.Vec3{X: from.X + (to.X-from.X)*share, Y: from.Y + (to.Y-from.Y)*share, Z: from.Z + (to.Z-from.Z)*share}
		block, blocked = entity.Strike{At: to, Block: blockAt(plus(to, overlay(speed, -tiny, -tiny, -tiny))), Face: side}, true
	}
	shooter := x.shooterIn(w.room)
	if !x.away {
		x.away = shooter == nil || !entity.Overlap(entity.Grow(sweptBox(e.Body.Box(), speed), 1, 1, 1), shooter.Body.Box())
	}
	for {
		victim, share := x.first(w, e, from, to, shooter)
		if victim == nil {
			break
		}
		at := geom.Vec3{X: from.X + (to.X-from.X)*share, Y: from.Y + (to.Y-from.Y)*share, Z: from.Z + (to.Z-from.Z)*share}
		d := x.strikes(victim.ID, at, speed)
		if x.deeds = append(x.deeds, d); d.ends {
			b.Pos = at
			return false
		}
	}
	b.Pos = to
	if !blocked {
		return false
	}
	if ends && x.flight.arrow {
		b.Pos, b.Vel = w.room.border.bounces(speed, plus(from, speed))
		return false
	}
	x.deeds = append(x.deeds, impact{hit: block, speed: speed})
	if x.flight.arrow {
		x.stuck, x.shake, x.Crit, x.Pierce, x.struck = true, arrowShake, false, 0, x.struck[:0]
		x.in = block.Block
		x.held, _ = w.room.Blocks.Get(x.in)
		b.Pos = geom.Vec3{X: b.Pos.X - sign(speed.X)*arrowHook, Y: b.Pos.Y - sign(speed.Y)*arrowHook, Z: b.Pos.Z - sign(speed.Z)*arrowHook}
		x.spot = b.Pos
	}
	return true
}

// strikes notes that a projectile hits somebody, and whether it ends there.
func (x *Projectile) strikes(o entity.ID, at, speed geom.Vec3) impact {
	x.struck = append(x.struck, o)
	tired := x.Pierce > 0 && len(x.struck) > int(x.Pierce)+1
	return impact{other: o, hit: entity.Strike{At: at}, speed: speed, ends: x.Pierce <= 0 && !x.flight.piercing || tired, tired: tired}
}

func sign(v float64) float64 {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	}
	return 0
}

func sweptBox(b geom.AABB, d geom.Vec3) geom.AABB {
	b.Min = geom.Vec3{X: b.Min.X + min(d.X, 0), Y: b.Min.Y + min(d.Y, 0), Z: b.Min.Z + min(d.Z, 0)}
	b.Max = geom.Vec3{X: b.Max.X + max(d.X, 0), Y: b.Max.Y + max(d.Y, 0), Z: b.Max.Z + max(d.Z, 0)}
	return b
}

func (x *Projectile) shooterIn(r *room) *entity.Entity {
	if x.shooter == 0 {
		return nil
	}
	return r.ents.ByID(x.shooter)
}

// hitMargin is how much farther than its box a projectile reaches, which grows with its age.
func hitMargin(age int32) float64 { return min(max(float64(age-1)/20, 0), widestHit) }

// first finds the being that a projectile meets first on its way. An arrow hits those that it passes only when nobody is right in front of it.
func (x *Projectile) first(w *worker, e *entity.Entity, from, to geom.Vec3, shooter *entity.Entity) (victim *entity.Entity, share float64) {
	if x.dealt {
		return nil, 0
	}
	if x.flight.arrow && !x.flight.kept {
		if victim, share = x.firstWithin(0, w, e, from, to, shooter); victim != nil {
			return victim, share
		}
	}
	return x.firstWithin(hitMargin(e.Age), w, e, from, to, shooter)
}

func (x *Projectile) firstWithin(margin float64, w *worker, e *entity.Entity, from, to geom.Vec3, shooter *entity.Entity) (victim *entity.Entity, share float64) {
	area := reachable(e.Body.Box(), geom.Vec3{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z})
	share = math.Inf(1)
	try := func(o *entity.Entity) bool {
		if o == e || !x.away && shooter != nil && (o == shooter || o.Vehicle != 0 && o.Vehicle == shooter.Vehicle || o.Vehicle == shooter.ID) || !x.stopsAt(w.s, o) {
			return true
		}
		if t, ok := Meets(o, from, to, margin); ok && t < share {
			victim, share = o, t
		}
		return true
	}
	if w.room.ents.Around(area, try); victim == nil || len(victim.Riders) == 0 {
		return victim, share
	}
	if _, ok := victim.Logic.(vessel); ok { // whoever sits in it is hit instead if he is in the way as well
		at, far := victim, share
		share = math.Inf(1)
		for _, id := range at.Riders {
			if o := w.room.ents.ByID(id); o != nil {
				try(o)
			}
		}
		if victim == at {
			share = far
		}
	}
	return victim, share
}

// stopsAt reports whether a projectile does not fly through an entity that it meets.
func (x *Projectile) stopsAt(s *Entities, o *entity.Entity) bool {
	return o.ID != x.sent && (hittable(o) || slices.ContainsFunc(obstacles, s.Types.Info(o.Type).Is)) && !x.flight.clears(o) && !slices.Contains(x.struck, o.ID)
}

// obstacles are the classes that stop projectiles besides beings and vehicles.
var obstacles = []string{"PrimedTnt", "FallingBlockEntity"}

// hittable reports whether projectiles do not fly through an entity.
func hittable(e *entity.Entity) bool {
	switch l := e.Logic.(type) {
	case *Player:
		return l.Mode != Spectator && !l.Dead()
	case *Mob:
		return !l.Dead()
	case *Mannequin:
		return !l.Dead()
	case *Stand:
		return !l.Dead() && l.eyes > 0 // no marker
	case *Cart, *Boat, *Hanging, *Knot, *Crystal, *Cushion:
		return true
	case *Projectile:
		return l.flight.large || l.flight.struck != nil
	}
	return false
}

func (x *Projectile) settle(s *Entities, e *entity.Entity) {
	s.flame(e, x.Fire > 0 || x.flight.burns)
	if x.flight.arrow {
		e.SetFlag(s.known.arrowFlags, arrowCrit, x.Crit)
		e.SetFlag(s.known.arrowFlags, arrowFree, x.returning)
		e.Set(s.known.inGround, x.stuck)
	}
}

const (
	arrowCrit = 1
	arrowFree = 2          // flies through blocks
	arrowTint = 0xFF000000 // the color of an arrow covers all of it
)

// impacts lets a projectile act on what it ran into.
func (s *Entities) impacts(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	x, ok := e.Logic.(*Projectile)
	if !ok {
		return
	}
	if x.rocket != nil {
		s.ignites(e, x)
		return
	}
	for i := 0; i < len(x.deeds) && alive(e); i++ {
		if x.deeds[i].high {
			s.bursts(e, x)
			return
		}
		s.strikesAt(e, x, x.deeds[i])
	}
	x.deeds = x.deeds[:0]
}

func (s *Entities) strikesAt(e *entity.Entity, x *Projectile, d impact) {
	r := s.roomOf(e)
	h := Impact{Block: d.hit.Block, Face: d.hit.Face, At: d.hit.At}
	if d.other != 0 {
		if h.Entity = r.ents.ByID(d.other); h.Entity == nil {
			return
		}
	}
	if !s.env.Listener.Striking(e, &h) || !s.in(r, e) || h.Entity != nil && (!s.in(r, h.Entity) || s.dodges(h.Entity, e, x)) {
		return
	}
	if x.landing = h; !x.flight.breaks {
		x.flew = d.speed
		defer func() { x.flew = geom.Vec3{} }()
	}
	if !x.flight.arrow {
		if h.Entity != nil && x.flight.harm == "" && !x.flight.breaks {
			points := float32(0)
			if s.Types.Info(e.Type).Class == "Snowball" && s.Types.Info(h.Entity.Type).Class == "Blaze" {
				points = snowOnBlaze
			} else if s.Types.Info(e.Type).Class == "IceBall" {
				points = float32(math.Ceil(math.Sqrt(d.speed.Squared()) * iceHurts))
			}
			s.Hurt(h.Entity, Source{Type: s.Damage(thrown).Type, By: s.shooterOf(e, x), Direct: e}, points)
		}
		if !s.in(r, e) {
			return
		}
		if x.flight.lands != nil {
			x.dealt = !x.flight.piercing // nobody who hears of it can let it go off once more
			x.flight.lands(s, e, x, h.Entity)
		}
		if h.Entity == nil && s.in(r, e) && s.feeling != nil {
			s.feeling.Strike(r.Level, h.Block, h.Face, h.At, e)
		}
		if s.in(r, e) && (h.Entity == nil || !x.flight.piercing) {
			if x.flight.harm == "" && !x.flight.breaks && !x.flight.whole {
				s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.death})
			}
			s.exitAs(e, entity.Discarded, HitTarget)
		}
		return
	}
	if h.Entity == nil {
		s.thud(r, e, x, true)
		if s.feeling != nil {
			rest := e.Body.Vel
			e.Body.Vel = d.speed // some blocks break only when it is fast
			if s.feeling.Strike(r.Level, h.Block, h.Face, h.At, e); e.Body.Vel == d.speed {
				e.Body.Vel = rest
			}
		}
		s.grounded(r, e, x, &h)
		return
	}
	s.noise(e, noise.Land)
	s.pierce(r, e, x, h.Entity, d)
}

// grounded lets the enchantments of a weapon do what they do to a block.
func (s *Entities) grounded(r *room, e *entity.Entity, x *Projectile, h *Impact) {
	if x.Weapon.Patch == nil || !s.in(r, e) {
		return
	}
	keep := func(v float64, low int32) float64 { return min(max(v, float64(low)+1e-5), float64(low)+1-1e-5) }
	at := geom.Vec3{X: keep(h.At.X, h.Block.X), Y: keep(h.At.Y, h.Block.Y), Z: keep(h.At.Z, h.Block.Z)}
	c := s.context(e, Occasion{})
	c.At = h.Block
	for _, d := range s.env.Spells.Grounded(nil, x.Weapon, c) {
		s.conjure(r.Level, at, &d, x.Weapon, e, s.shooterOf(e, x))
	}
}

// tellKill is for the advancements that count the beings of one arrow, whatever it was shot with.
func (s *Entities) tellKill(x *Projectile, o, by *entity.Entity) {
	if by == nil {
		return
	}
	if l := LivingOf(o); l != nil && l.Dead() {
		x.killed = append(x.killed, o)
	} else if x.Pierce <= 0 {
		return
	}
	if len(x.killed) == 0 {
		return
	}
	kinds := map[registry.ID]bool{}
	for _, k := range x.killed {
		kinds[k.Type] = true
	}
	s.env.Feats.Tell(by, feat.Feat{Kind: "minecraft:killed_by_arrow", Item: x.Weapon, Victims: slices.Clone(x.killed), Number: feat.Num(float64(len(kinds)))})
}

// pierce is an arrow that hits a being.
func (s *Entities) pierce(r *room, e *entity.Entity, x *Projectile, o *entity.Entity, d impact) {
	if d.tired {
		s.exitAs(e, entity.Discarded, HitTarget)
		return
	}
	speed := d.speed
	immune := false // endermen that find no place to jump to
	if m, ok := o.Logic.(*Mob); ok && o.Vehicle == 0 {
		if _, immune = m.Nature.(*Enderman); immune && s.evades(o, m) {
			return
		}
	}
	pace := math.Sqrt(speed.X*speed.X + speed.Y*speed.Y + speed.Z*speed.Z)
	by := s.shooterOf(e, x)
	src := Source{Type: s.Damage(arrowHit).Type, By: by, Direct: e, alone: by == nil}
	if x.flight.kept {
		src.Type = s.Damage(tridentHit).Type
	}
	power := x.Damage
	if x.Weapon.Patch != nil {
		power = float64(s.sharpened(x.Weapon, o, src, float32(power)))
	}
	damage := min(power, math.MaxInt32)
	if !x.flight.kept {
		damage = math.Ceil(min(pace*power, math.MaxInt32))
	}
	if !(damage > 0) {
		damage = 0
	}
	if src.Critical = x.Crit; x.Crit {
		damage += float64(s.rand.Int64N(int64(damage)/2 + 2))
	}
	if kindles := x.Fire > 0 && !x.flight.kept; kindles && LivingOf(o) != nil {
		src.kindles = fireOnHit
	} else if _, rides := o.Logic.(vessel); kindles && rides {
		if s.inflame(o, fireOnHit, Spark{By: e}); !s.in(r, o) || !s.in(r, e) {
			return
		}
	}
	hit := !immune && s.Hurt(o, src, float32(damage))
	if ball, ok := o.Logic.(*Projectile); ok && ball.flight.steers == nil {
		hit = false // it only turns that one
	}
	if hit && !x.flight.kept {
		s.tellKill(x, o, by)
	}
	if !hit {
		if s.in(r, e) {
			// It falls to the ground.
			side := bounceShare
			if x.flight.kept {
				side = tridentShare
			}
			if x.recoils(s, e, speed, side, bounceShare); pace*bounceShare*pace*bounceShare < leastSpeed {
				s.exit(e, entity.Discarded)
			}
		}
		return
	}
	if l := LivingOf(o); l != nil && s.in(r, o) {
		if x.Pierce <= 0 {
			n, _ := o.Meta[s.known.arrows].(int32)
			s.lodge(o, n+1, false)
		}
		if flat, push := math.Hypot(speed.X, speed.Z), s.punch(x.Weapon, o, src, 0); push > 0 && flat > 0 && !s.Rooted(o) {
			f := float64(push) * 0.6 * max(1-l.Value(s.known.steadiness), 0) / flat
			s.SetVelocity(o, plus(o.Body.Vel, geom.Vec3{X: speed.X * f, Y: 0.1, Z: speed.Z * f}))
		}
		if p, ok := s.playerOf(by); ok && isPlayer(o) && o != by {
			p.send(&out.Event{Code: eventArrowHit})
		}
	}
	s.aftermath(o, src, x.Weapon)
	if s.in(r, o) && x.flight.taints != nil {
		s.doser = e
		x.flight.taints(s, x, o, cmp.Or(by, e))
		s.doser = nil
	}
	if !s.in(r, e) {
		return
	}
	if x.flight.kept {
		s.play(e, "minecraft:item.trident.hit", 1, 1, true)
		x.dealt = true
		x.recoils(s, e, speed, tridentShare, bounceShare)
		return
	}
	s.thud(r, e, x, false)
	if d.ends {
		s.exitAs(e, entity.Discarded, HitTarget)
	}
}

// thud is the sound of an arrow that hits something. On the ground it gets the usual one for the next time, whatever it had before.
func (s *Entities) thud(r *room, e *entity.Entity, x *Projectile, ground bool) {
	name := x.Thud
	if ground {
		x.Thud = arrowThud
	}
	s.sound(r.Level, e.Body.Pos, name, sourceNeutral, 1, 1.2/(s.rand.Float32()*0.2+0.9))
}

const arrowThud key.Key = "minecraft:entity.arrow.hit"

// usualThud is the sound of an arrow of which nobody has said how it sounds.
func (x *Projectile) usualThud() key.Key {
	if x.flight.kept {
		return "minecraft:item.trident.hit_ground"
	}
	return arrowThud
}

// LandingOf returns what a projectile has hit last.
func LandingOf(e *entity.Entity) (h Impact, ok bool) {
	if x, is := e.Logic.(*Projectile); is {
		return x.landing, x.landing != Impact{}
	}
	return h, false
}
