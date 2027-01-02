package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Boat is the logic of boats and rafts. While a player rows, its client moves the boat.
type Boat struct {
	Hull
	Chest bool
	Raft  bool

	reins
	place  afloat
	storm  storm
	sunken int32 // ticks since it is under water
	alight bool  // it looks as if it burns

	shifted bool        // somebody has put or turned it, of which plugins have not heard yet
	left    entity.Body // before that
}

// storm is what a bubble column does to a boat: it rocks for some time, and then sinks or flies up.
type storm struct {
	left int32 // ticks
	down bool
}

// afloat says where a boat is.
type afloat uint8

const (
	nowhere afloat = iota // it has just appeared
	inAir
	onLand
	onWater
	underWater
	underStream
)

// statuses are the names that the plugin API has for these places.
var statuses = [...]string{
	nowhere: "NOT_IN_WORLD", inAir: "IN_AIR", onLand: "ON_LAND", onWater: "IN_WATER", underWater: "UNDER_WATER", underStream: "UNDER_FLOWING_WATER",
}

// StatusOf returns where a boat is, or "" for anything else.
func StatusOf(e *entity.Entity) string {
	if x, ok := e.Logic.(*Boat); ok {
		return statuses[x.place]
	}
	return ""
}

const (
	boatWeight  = 0.04
	streamPull  = 7e-4
	upwards     = 0.75        // share of the speed upwards that is left on water
	buoyant     = 0.04 / 0.65 // speed for a boat that is completely under the surface
	splashDepth = 0.101
	rowedFor    = 20 // ticks without word from the client until the boat moves by itself
	heldFor     = 60 // ticks for which it keeps its riders under water
	surfaceGap  = 0.001

	stormLasts = 60 // ticks
	stormSinks = 0.7
	stormLifts = 0.6
	stormFlies = 2.7 // with a player
)

var (
	boatDrag = float64(float32(0.9))
	deepDrag = float64(float32(0.45))
	deepLift = float64(float32(0.01))
)

func (x *Boat) seats() int {
	if x.Chest {
		return 1
	}
	return 2
}

// seat returns where somebody sits, seen from the boat.
func (x *Boat) seat(e *entity.Entity, place int, _ bool) geom.Vec3 {
	at := geom.Vec3{Y: float64(e.Body.Size.Height) / 3}
	if x.Raft {
		at.Y = float64(e.Body.Size.Height) * float64(float32(0.8888889))
	}
	switch {
	case x.Chest:
		at.Z = float64(float32(0.15))
	case len(e.Riders) > 1 && place == 0:
		at.Z = float64(float32(0.2))
	case len(e.Riders) > 1:
		at.Z = float64(float32(-0.6))
	}
	return at
}

// shifts remembers how a boat was before somebody else puts or turns it. Plugins hear of that as of its own moves.
func (s *Entities) shifts(e *entity.Entity) {
	if x, ok := e.Logic.(*Boat); ok && !x.shifted && s.env.Listener.Rolls() {
		x.shifted, x.left = true, e.Body
	}
}

func (x *Boat) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next, x.was, x.stood, x.acted = e.Body, e.Body, e.Body, w.s.clock+1
	x.calm()
	dst = append(dst, moved(e))
	if w.room.void(b.Pos.Y) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	if x.shaken(w, e, b) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { w.s.toss(e, x.storm.down) }})
	}
	im := w.space.Immerse(b, w.s.Types.Info(e.Type).Eye)
	dst = w.smoulder(e, &x.drift, &im, dst)
	x.alight, x.noticed, x.treads = x.fire > 0, false, false
	if e.Vehicle != 0 { // a minecart carries it
		b.Vel, x.meets = geom.Vec3{}, false
		return x.arrive(w, e, e.Body.Pos, e.Body.Pos, dst)
	}
	if x.rowed(w, e) {
		b.Vel = geom.Vec3{}
		x.meet(w, e, b, false)
		x.place, _, _ = w.shipAt(b)
		dst = x.arrive(w, e, x.cameFrom(e), b.Pos, dst)
		b.Vel = geom.Vec3{}
		return dst
	}
	im.Push(&b.Vel, w.room.fastLava, false)
	x.float(w, b, w.weightless(e))
	speed := b.Vel
	hit, ok := w.travel(b, &x.drift, &entity.Traits{Stance: entity.Stance{By: e}, Gravity: boatWeight, Drag: 1})
	if !ok {
		e.Next = e.Body
		return dst
	}
	x.hits(w, b, speed, &hit)
	x.fell(e)
	if im.Lava > 0 {
		x.fallen *= lavaCushion
	}
	steered := x.steered(w, e)
	x.meet(w, e, b, !im.EyesWet && !steered)
	x.treads = !steered && w.treads(b)
	return x.arrive(w, e, e.Body.Pos, e.Body.Pos, dst)
}

// arrive is what the place does to a boat that it has got to. The blocks since it was at from act first, then those since it was at
// again.
func (x *Boat) arrive(w *worker, e *entity.Entity, from, again geom.Vec3, dst []tick.Intent) []tick.Intent {
	dst = x.brush(w, e, from, e.Next.Vel, dst)
	dst = x.brush(w, e, again, e.Next.Vel, dst)
	if x.place != underWater && x.place != underStream {
		x.sunken = 0
	} else if x.sunken++; x.sunken >= heldFor && len(e.Riders) > 0 {
		s := w.s
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: func(*tick.Tick) { s.expel(e) }})
	}
	if x.meets || x.noticed || x.treads {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	return dst
}

// cameFrom returns where a boat was before its client moved it in this tick.
func (x *Boat) cameFrom(e *entity.Entity) geom.Vec3 {
	if x.driven == e.Age {
		return x.start
	}
	return e.Body.Pos
}

// expel takes everybody off a vessel who may leave it.
func (s *Entities) expel(e *entity.Entity) {
	for _, id := range slices.Clone(e.Riders) {
		if !alive(e) || s.roomOf(e) == nil {
			return
		}
		if rider := s.roomOf(e).ents.ByID(id); rider != nil {
			s.Dismount(rider)
		}
	}
}

// drowned reports whether a boat is too deep in the water for anybody to get in.
func (s *Entities) drowned(e *entity.Entity) bool {
	r := s.roomOf(e)
	if _, ok := e.Logic.(*Boat); !ok || r == nil {
		return false
	}
	im := r.space.Immerse(&e.Body, s.Types.Info(e.Type).Eye)
	return im.EyesWet
}

// shaken counts the time in a bubble column, and is true when that is over.
func (x *Boat) shaken(w *worker, e *entity.Entity, b *entity.Body) bool {
	in, down := false, false
	if x.place == onWater || x.place == underWater || len(e.Riders) > 0 {
		for p := range within(b.Box()).all() {
			state, _ := w.room.Blocks.Get(p)
			t := &w.s.touches[w.s.data.States[state].Block]
			if t.kind != bubbles {
				continue
			}
			if above, _ := w.room.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y + 1, Z: p.Z}); w.s.open(above) {
				in, down = true, w.s.value(state, t.only) == "true"
			}
		}
	}
	if !in {
		x.storm = storm{}
		return false
	}
	if x.storm.left == 0 {
		x.storm.left = stormLasts
	}
	x.storm.left--
	x.storm.down = down
	return x.storm.left == 0
}

// toss ends the storm around a boat.
func (s *Entities) toss(e *entity.Entity, down bool) {
	if !alive(e) || s.roomOf(e) == nil {
		return
	}
	v := e.Body.Vel
	if down {
		v.Y -= stormSinks
		s.expel(e)
	} else if v.Y = stormLifts; slices.ContainsFunc(e.Riders, func(id entity.ID) bool { return isPlayerEntity(s.roomOf(e).ents.ByID(id)) }) {
		v.Y = stormFlies
	}
	if alive(e) {
		s.SetVelocity(e, v)
	}
}

// rowed reports whether the client of a player moves the boat.
func (x *Boat) rowed(w *worker, e *entity.Entity) bool {
	return e.Age-x.driven <= rowedFor && x.steered(w, e)
}

// steered reports whether a player sits in front.
func (x *Boat) steered(w *worker, e *entity.Entity) bool {
	return len(e.Riders) > 0 && isPlayerEntity(w.room.ents.ByID(e.Riders[0]))
}

// float works out the speed of a boat from the place it is in.
func (x *Boat) float(w *worker, b *entity.Body, weightless bool) {
	was := x.place
	var level, slip float64
	x.place, level, slip = w.shipAt(b)
	if was == inAir && x.place > onLand {
		// It dips into the water instead of sinking.
		to := b.Pos
		to.Y = w.waterAbove(b) - float64(b.Size.Height) + splashDepth
		if w.space.Free(b.Size.At(to), entity.Stance{}) {
			b.Pos, b.Vel.Y = to, 0
		}
		x.place = onWater
		return
	}
	weight, lift, drag := boatWeight, 0.0, boatDrag
	switch x.place {
	case onWater:
		lift = (level - b.Pos.Y) / float64(b.Size.Height)
	case underStream:
		weight = streamPull
	case underWater:
		lift, drag = deepLift, deepDrag
	case onLand:
		drag = slip
	}
	if weightless && x.place != underStream {
		weight = 0
	}
	b.Vel = geom.Vec3{X: b.Vel.X * drag, Y: b.Vel.Y - weight, Z: b.Vel.Z * drag}
	if lift > 0 {
		b.Vel.Y = (b.Vel.Y + lift*buoyant) * upwards
	}
}

// shipAt looks where a boat is. level is the surface of the water, slip the friction of the ground below.
func (w *worker) shipAt(b *entity.Body) (place afloat, level, slip float64) {
	box := b.Box()
	// The upper side.
	top := box
	top.Min.Y, top.Max.Y = box.Max.Y, box.Max.Y+surfaceGap
	under := false
	for p := range within(top).all() {
		state, _ := w.room.Blocks.Get(p)
		water, _ := w.space.Fluids(state, p)
		if water > 0 && top.Max.Y < float64(p.Y)+float64(water) {
			if !w.s.data.Fluids[w.s.data.States[state].Fluid].Source {
				return underStream, 0, 0
			}
			under = true
		}
	}
	if under {
		return underWater, 0, 0
	}
	// The lower side.
	low := box
	low.Max.Y = box.Min.Y + surfaceGap
	level = math.Inf(-1)
	for p := range within(low).all() {
		state, _ := w.room.Blocks.Get(p)
		if water, _ := w.space.Fluids(state, p); water > 0 {
			surface := float64(float32(p.Y) + water)
			level = max(level, surface)
			if box.Min.Y < surface {
				place = onWater
			}
		}
	}
	if place == onWater {
		return onWater, level, 0
	}
	if slip = float64(w.space.Ground(box)); slip > 0 {
		return onLand, 0, slip
	}
	return inAir, 0, 0
}

// within returns the blocks that a box reaches into.
func within(b geom.AABB) cells {
	last := func(v float64) int32 { return int32(math.Ceil(v)) - 1 }
	return cells{blockAt(b.Min), geom.BlockPos{X: last(b.Max.X), Y: last(b.Max.Y), Z: last(b.Max.Z)}}
}

// waterAbove returns the height of the surface at the upper side of a boat that has fallen into water.
func (w *worker) waterAbove(b *entity.Body) float64 {
	c, top := within(b.Box()), b.Pos.Y+float64(b.Size.Height)
	c.from.Y, c.to.Y = int32(math.Floor(top)), int32(math.Ceil(top-b.Vel.Y))
	for y := c.from.Y; y <= c.to.Y; y++ {
		most := float32(0)
		for x := c.from.X; x <= c.to.X; x++ {
			for z := c.from.Z; z <= c.to.Z; z++ {
				p := geom.BlockPos{X: x, Y: y, Z: z}
				state, _ := w.room.Blocks.Get(p)
				water, _ := w.space.Fluids(state, p)
				most = max(most, water)
			}
		}
		if most < 1 {
			return float64(y) + float64(most)
		}
	}
	return float64(c.to.Y) + 1
}

func (x *Boat) paddle(s *Entities, e *entity.Entity, left, right bool) {
	e.Set(s.known.paddleLeft, left)
	e.Set(s.known.paddleRight, right)
}

func (x *Boat) save(_ *Entities, _ *entity.Entity, c *nbt.Compound) { x.keep(c) }

func (x *Boat) settle(s *Entities, e *entity.Entity) {
	x.show(s, e)
	s.flame(e, x.alight)
	if s.known.storm != entity.NoSlot {
		e.SetInt(s.known.storm, x.storm.left)
	}
	if len(e.Riders) == 0 {
		x.paddle(s, e, false, false)
	}
}

const (
	boatTurn  = 105 // degrees from the bow that a body turns to where it may turn
	boatNeck  = 15  // degrees that a goat turns its head there, and everybody who wants to walk
	boatTurns = "minecraft:can_turn_in_boats"
)

// facesAhead keeps whoever is in a boat with its body to the bow and lets it look around. An animal that fills the boat sits across. Before
// 26.3 the body may turn halfway around, and the head does not turn.
func (t *thought) facesAhead() {
	v := t.w.room.ents.ByID(t.e.Vehicle)
	x, ok := entityLogic[*Boat](v)
	if !ok || t.m.kind.lifeless || t.w.s.data.Tagged(entityTypes, boatTurns, t.e.Type) {
		return
	}
	b, bow, across, neck := t.b, v.Body.Rot.Yaw, float32(0), t.m.kind.firm
	if _, ok := t.m.Nature.(*Goat); ok {
		neck = boatNeck
	}
	if t.w.s.Types.Info(t.e.Type).Is("Animal") && len(v.Riders) >= x.seats() {
		across = 90 - 180*float32(t.e.ID&1)
	}
	if t.w.s.data.Version.Data >= version263 {
		if t.walking() {
			b.HeadYaw, neck = b.Rot.Yaw, boatNeck
		}
		b.Rot.Yaw = between180(bow + across)
		b.HeadYaw = nearYaw(b.HeadYaw, b.Rot.Yaw, cmp.Or(neck, mostHeadTurn))
		return
	}
	b.Rot.Yaw = nearYaw(b.Rot.Yaw, bow, boatTurn)
	if b.HeadYaw = between180(b.Rot.Yaw + across); neck > 0 {
		b.HeadYaw = nearYaw(b.HeadYaw, bow, neck)
	}
}

// nearYaw returns the yaw that is at most so many degrees from another one.
func nearYaw(yaw, to, most float32) float32 {
	return between180(to + min(max(between180(yaw-to), -most), most))
}
