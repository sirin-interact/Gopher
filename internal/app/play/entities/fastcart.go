package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The experiment for minecarts, in which they follow the rails exactly at any speed.
const cartFeature = "minecraft:minecart_improvements"

const (
	cartPush       = 0.05
	glideHeight    = 0.1 // of the wheels above the block of the rail
	glideDrag      = 0.975
	coldDrag       = 0.98   // more for a furnace that does not burn
	steepness      = 0.02   // share of the speed that a slope takes or gives, if that is more than downhill
	glideKick      = 0.2    // from a block at the end of a powered rail
	crossing       = 1e-5   // how far a cart gets into the next block when it goes to the end of a rail
	calmValley     = 0.1    // speed on the way down with which it stays between two slopes
	mostTilt       = 45     // degrees
	tiltFades      = 0.8    // in a straight fall
	wetPush        = 0.1    // share of its speed that a burning furnace leaves a cart in water
	nudgeKeeps     = 0.7    // share of its speed that a cart keeps when another one runs into it
	mostPieces     = 1 << 7 // of the way in one tick
	touches        = 0.1    // blocks that two of them can be inside of each other and still stop
	comesNear      = 1      // blocks from the way in which others are that may come into it in the same tick
	leastTurn      = 1e-5   // squared blocks that a cart has to move to turn
	steepTurn      = 0.005  // or blocks up or down
	halfTurn       = 180
	pressed        = 0.02 // blocks that somebody has to be inside of a cart to push it
	paceOfTheGame  = "minecraft:max_minecart_speed"
	usualPace      = 8
	ticksPerSecond = 20
)

// glide is what a cart remembers in the experiment.
type glide struct {
	path    []out.CartStep // of the last tick
	nudge   []entity.ID    // those that it has run into, one entry for each time
	felt    []entity.ID    // those inside of it, that push it
	near    []entity.ID    // those in the way of the next piece
	boxes   []geom.AABB    // of the same
	taking  entity.ID
	met     []entity.ID
	canTake bool
}

// TakePath hands over the pieces of the way that a cart went in the last tick, once. ok is false when it does not move like that.
func (x *Cart) TakePath() (path []out.CartStep, ok bool) {
	if x.glide == nil {
		return nil, false
	}
	path, x.path = x.path, x.path[:0]
	return path, true
}

// step adds a piece that began at from to the path.
func (x *Cart) step(b *entity.Body, from geom.Vec3) {
	if b.Pos == from {
		return
	}
	d := minus(b.Pos, from)
	x.path = append(x.path, out.CartStep{Pos: b.Pos, Vel: b.Vel, Rot: b.Rot, Weight: float32(min(math.Sqrt(squared(d)), x.pace))})
}

// ends returns the direction in which a cart leaves a rail when it moves with a speed, and how much higher that end is.
func (t *track) ends(v geom.Vec3) (out geom.BlockPos, rise int32) {
	if v.X*float64(t.to.X-t.from.X)+v.Z*float64(t.to.Z-t.from.Z) > 0 {
		return t.to, t.rise
	}
	return t.from, -t.rise
}

// gate is the place at which a cart leaves a rail, just beyond the edge of the block.
func (t *track) gate(at, out geom.BlockPos, rise int32) geom.Vec3 {
	p := geom.Vec3{X: float64(at.X) + 0.5 + float64(out.X)*(0.5+crossing), Y: float64(at.Y) + glideHeight, Z: float64(at.Z) + 0.5 + float64(out.Z)*(0.5+crossing)}
	if rise > 0 {
		p.Y++
	}
	return p
}

// face turns a cart into the direction in which it goes, up or down as well. Its back can be in front.
func (x *Cart) face(b *entity.Body, d geom.Vec3) {
	if flatSquare(d) <= leastTurn && math.Abs(d.Y) < steepTurn || d.X == 0 && d.Z == 0 {
		return
	}
	yaw := headingOf(d)
	if x.turned {
		yaw -= halfTurn
	}
	if turn := float64(between180(float32(yaw) - b.Rot.Yaw)); math.Abs(turn) >= flipsAbove {
		if x.turned = !x.turned; x.turned {
			yaw -= halfTurn
		} else {
			yaw += halfTurn
		}
	}
	b.Rot.Yaw = float32(yaw)
	b.HeadYaw = b.Rot.Yaw
	tilt := limitedTo(math.Atan2(d.Y, math.Hypot(d.X, d.Z))*180/math.Pi, mostTilt)
	if x.turned {
		tilt = -tilt
	}
	b.Rot.Pitch = float32(tilt)
}

// headingOf is the yaw of a cart that goes in a direction.
func headingOf(d geom.Vec3) float64 { return halfTurn - math.Atan2(d.Z, d.X)*180/math.Pi }

// lies returns the direction of a cart that has just come onto a rail with a speed.
func (t *track) lies(v geom.Vec3) geom.Vec3 {
	if !t.straight && t.rise == 0 {
		return minus(whole(t.to), whole(t.from))
	}
	end, rise := t.ends(v)
	if t.rise < 0 && t.to.Z != 0 {
		end, rise = t.to, t.rise
	}
	return geom.Vec3{X: float64(end.X), Y: float64(rise), Z: float64(end.Z)}
}

// land puts a cart on the rail that it has just reached.
func (x *Cart) land(b *entity.Body, at geom.BlockPos, rail *track) {
	from, on := b.Pos, rail.at(at, b.Pos)
	b.Pos = geom.Vec3{X: on.X, Y: float64(at.Y) + glideHeight, Z: on.Z}
	if rail.rise != 0 {
		share := on.Y - railHeight - float64(at.Y)
		if _, rise := rail.ends(b.Vel); rise < 0 || b.Vel.X*float64(rail.to.X)+b.Vel.Z*float64(rail.to.Z) == 0 {
			share = 1 - share
		}
		b.Pos.Y += share
	}
	x.face(b, rail.lies(b.Vel))
	x.step(b, from)
}

// setOn puts a new cart on the rail that it is at.
func (x *Cart) setOn(s *Entities, r *room, e *entity.Entity) {
	at, rail := s.trackAt(r, e.Body.Pos)
	if rail == nil {
		return
	}
	x.land(&e.Body, at, rail)
	e.Next, x.path, x.railed = e.Body, x.path[:0], true
}

// cartsIn reports whether another cart is where a new one shall be.
func (s *Entities) cartsIn(r *room, e *entity.Entity) (found bool) {
	r.ents.InBox(entity.Grow(e.Body.Box(), -pressed, 0, -pressed), func(o *entity.Entity) bool {
		_, found = o.Logic.(*Cart)
		return !found
	})
	return found
}

func whole(p geom.BlockPos) geom.Vec3 {
	return geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
}

func times(v geom.Vec3, f float64) geom.Vec3 { return geom.Vec3{X: v.X * f, Y: v.Y * f, Z: v.Z * f} }

// follow moves a cart along the rails for a tick.
func (x *Cart) follow(w *worker, e *entity.Entity, b *entity.Body, at geom.BlockPos, rail *track, wet, landed bool, dst *[]tick.Intent) bool {
	if landed {
		x.land(b, at, rail)
	}
	foot := x.wish(w, e, b.Vel)
	v := plus(geom.Vec3{X: b.Vel.X, Z: b.Vel.Z}, foot)
	var (
		speed, left             float64 // the second is what is left of the way of this tick
		pulled, braked, boosted bool
	)
	x.bumped = 0
	for n := range mostPieces {
		x.feel(rail)
		if rail.rise != 0 && !pulled {
			pulled = true
			pull := max(downhill, steepness*math.Hypot(v.X, v.Z))
			if wet {
				pull *= wetDownhill
			}
			v = plus(v, times(whole(rail.low()), pull))
		}
		if rail.kind == powered && !rail.on && !braked && foot == (geom.Vec3{}) {
			braked = true
			if math.Hypot(v.X, v.Z) < brakeStop {
				v = geom.Vec3{}
			} else {
				v = times(v, brake)
			}
		}
		if n == 0 {
			v = x.friction(w, e, v, wet)
			if s := math.Hypot(v.X, v.Z); s > x.pace {
				v = times(v, x.pace/s)
			}
		}
		if rail.kind == powered && rail.on && !boosted {
			boosted = true
			v = x.boost(w, v, at, rail)
		}
		was := speed
		speed = math.Hypot(v.X, v.Z)
		if left += speed - was; speed < tiny {
			b.Vel = geom.Vec3{}
			break
		}
		if b.Vel = v; left <= 0 {
			break
		}
		exit, rise := rail.ends(v)
		goal := rail.gate(at, exit, rise)
		d, reach := minus(goal, b.Pos), left
		if rail.rise != 0 {
			reach *= math.Sqrt2
		}
		flat, length := math.Hypot(d.X, d.Z), math.Sqrt(squared(d))
		if flat == 0 {
			break
		}
		way := times(d, min(reach/length, 1))
		b.Vel = times(d, speed/flat)
		left = max(reach-length, 0) * speed / math.Sqrt(squared(b.Vel))
		from := b.Pos
		if !x.roam(w, e, b, way, at, rail) {
			return false
		}
		if rail.rise != 0 {
			b.Pos.Y = max(b.Pos.Y, goal.Y-float64(rise)*math.Hypot(goal.X-b.Pos.X, goal.Z-b.Pos.Z))
		}
		went := minus(b.Pos, from)
		if squared(went) < tiny*tiny {
			b.Pos, b.Vel, x.bumped = from, geom.Vec3{}, 0
			break
		}
		x.face(b, went)
		next, now := w.trackAt(b.Pos)
		if now == nil {
			ok := x.leave(w, e, b)
			x.step(b, from)
			*dst = x.brush(w, e, from, b.Vel, *dst)
			return ok
		}
		if next != at && rise < 0 && now.rise != 0 && now.low() == back(exit) && speed*math.Sqrt2 <= calmValley {
			b.Vel, left = geom.Vec3{}, 0
		}
		x.step(b, from)
		*dst = x.brush(w, e, from, b.Vel, *dst)
		if left <= 0 {
			break
		}
		x.bumped = 0
		v, at, rail = geom.Vec3{X: b.Vel.X, Z: b.Vel.Z}, next, now
	}
	return true
}

// wish is how a player in a cart that hardly moves pushes it, to whatever side it wants to go.
func (x *Cart) wish(w *worker, e *entity.Entity, v geom.Vec3) geom.Vec3 {
	if len(e.Riders) == 0 || flatSquare(v) >= leastSlide {
		return geom.Vec3{}
	}
	o := w.room.ents.ByID(e.Riders[0])
	if o == nil {
		return geom.Vec3{}
	}
	p, ok := o.Logic.(*Player)
	if !ok {
		return geom.Vec3{}
	}
	axis := func(one, other uint8) float64 {
		return float64(p.wants&one/one) - float64(p.wants&other/other)
	}
	on, left := axis(WantsAhead, WantsBack), axis(WantsLeft, WantsRight)
	if on == 0 && left == 0 {
		return geom.Vec3{}
	}
	f := footPush / math.Hypot(on, left)
	sin, cos := math.Sincos(math.Mod(float64(p.Body.Rot.Yaw)+360, 360) * math.Pi / 180) // 180 and -180 are the same, also across a rail
	return geom.Vec3{X: (left*cos - on*sin) * f, Z: (on*cos + left*sin) * f}
}

// passes lets the blocks that a cart has gone over in one tick notice it, each while it was there.
func (s *Entities) passes(l *tick.Level, e *entity.Entity, x *Cart) {
	r, last := s.roomOf(e), e.Body.Pos
	for _, step := range slices.Clone(x.path) {
		if !alive(e) || s.roomOf(e) != r || e.Body.Pos != last {
			return
		}
		if step.Pos == last {
			continue
		}
		e.Body.Pos = step.Pos
		r.ents.Moved(e)
		s.isInside(l, e.ID)
		if e.Body.Pos == step.Pos {
			e.Body.Pos = last
		}
		if alive(e) && s.roomOf(e) == r {
			r.ents.Moved(e)
		}
	}
}

// feel lets an activator rail work on a cart, however fast it goes over it.
func (x *Cart) feel(rail *track) {
	switch {
	case rail.kind != activator:
	case rail.on:
		x.pulse = railOn
	case x.pulse == noRail:
		x.pulse = railOff
	}
}

// low is the direction in which a rail goes down.
func (t *track) low() geom.BlockPos {
	if t.rise > 0 {
		return t.from
	}
	return t.to
}

func back(p geom.BlockPos) geom.BlockPos { return geom.BlockPos{X: -p.X, Y: -p.Y, Z: -p.Z} }

// friction is what the wheels take and a furnace adds.
func (x *Cart) friction(w *worker, e *entity.Entity, v geom.Vec3, wet bool) geom.Vec3 {
	drag := glideDrag
	if x.drag != freeDrag {
		drag = x.drag
	}
	if c := x.cargo; c != nil {
		if drag = float64(fullDrag); c.table == "" {
			drag = float64(fullDrag + emptyBonus*float32(fullest-c.count(w.s)))
		}
	}
	if len(e.Riders) > 0 || x.tuning != nil && x.tuning.steady {
		drag = loadDrag
	}
	if x.burner {
		if x.Fuel > 0 {
			x.Fuel--
		} else {
			x.Push = geom.Vec3{}
		}
		if n := x.Push.X*x.Push.X + x.Push.Z*x.Push.Z; n > boxMargin {
			x.Push = onward(x.Push, v)
			if v = plus(times(v, furnaceDrag), x.Push); wet {
				v = times(v, wetPush)
			}
		} else {
			drag *= coldDrag
		}
	}
	if wet {
		drag *= wetCartDrag
	}
	return times(v, drag)
}

// onward turns a push into the direction of v, unless that is across.
func onward(push, v geom.Vec3) geom.Vec3 {
	n := math.Hypot(v.X, v.Z)
	if n < tiny {
		return push
	}
	along := (push.X*v.X + push.Z*v.Z) / n
	if math.Abs(along) < tiny {
		return geom.Vec3{}
	}
	return times(v, math.Copysign(math.Hypot(push.X, push.Z)/n, along))
}

// boost is what a powered rail does.
func (x *Cart) boost(w *worker, v geom.Vec3, at geom.BlockPos, rail *track) geom.Vec3 {
	n := math.Hypot(v.X, v.Z)
	if n > leastSlide {
		return times(v, (n+railPush)/n)
	}
	if !rail.straight {
		return v
	}
	for _, end := range [...]geom.BlockPos{rail.from, rail.to} {
		state, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X + end.X, Y: at.Y, Z: at.Z + end.Z})
		if w.s.data.States[state].Flags&registry.Conducts != 0 {
			return times(whole(back(end)), n+glideKick)
		}
	}
	return v
}

// roam goes one piece of the way as far as nothing stops it. A block that carries the upper end of the rail does not.
func (x *Cart) roam(w *worker, e *entity.Entity, b *entity.Body, d geom.Vec3, at geom.BlockPos, rail *track) bool {
	speed := b.Vel
	if rail != nil && rail.rise != 0 {
		up := back(rail.low())
		w.space.Spared = &geom.BlockPos{X: at.X + up.X, Y: at.Y, Z: at.Z + up.Z}
	}
	x.scout(w, e, b, d)
	w.space.Extra = x.boxes
	hit, ok := w.travelBy(b, d, &x.drift, &entity.Traits{Gravity: cartWeight, Drag: 1})
	w.space.Extra, w.space.Spared = nil, nil
	if !ok {
		return false
	}
	if b.Vel = speed; rail == nil && hit.X {
		b.Vel.X = 0
	}
	if rail == nil && hit.Z {
		b.Vel.Z = 0
	}
	if hit.X || hit.Z {
		if rail != nil {
			x.bumped = flatSquare(speed)
		}
		byX, byZ := x.touch(w, b, d, hit)
		x.hits(w, b, speed, &entity.Contact{X: hit.X && !byX, Z: hit.Z && !byZ, Being: hit.Being})
	}
	x.pick(w, e, b, d)
	return true
}

// leave is the rest of a tick in which a cart comes to the end of the rails.
func (x *Cart) leave(w *worker, e *entity.Entity, b *entity.Body) bool {
	x.railed = false
	b.Vel.X, b.Vel.Z = limitedTo(b.Vel.X, x.pace), limitedTo(b.Vel.Z, x.pace)
	from := b.Pos
	if !x.roam(w, e, b, b.Vel, geom.BlockPos{}, nil) {
		return false
	}
	if x.face(b, minus(b.Pos, from)); b.OnGround {
		b.Vel.Y, b.Rot.Pitch = 0, 0
		return true
	}
	flying := geom.Vec3{X: flyDrag, Y: flyDrag, Z: flyDrag}
	if x.tuning != nil {
		flying = x.tuning.flying
	}
	b.Vel = overlay(b.Vel, flying.X, flying.Y, flying.Z)
	return true
}

// expected is where something in the way of a cart is after this tick, in which both of them move at once. Of what comes nearer it has
// half of the gap.
func expected(b, o *entity.Body) geom.AABB {
	mine, box := b.Box(), o.Box()
	return geom.AABB{
		Min: geom.Vec3{X: box.Min.X + yields(box.Min.X-mine.Max.X, mine.Min.X-box.Max.X, o.Vel.X), Y: box.Min.Y, Z: box.Min.Z + yields(box.Min.Z-mine.Max.Z, mine.Min.Z-box.Max.Z, o.Vel.Z)},
		Max: geom.Vec3{X: box.Max.X + yields(box.Min.X-mine.Max.X, mine.Min.X-box.Max.X, o.Vel.X), Y: box.Max.Y, Z: box.Max.Z + yields(box.Min.Z-mine.Max.Z, mine.Min.Z-box.Max.Z, o.Vel.Z)},
	}
}

// yields returns how far something moves on an axis, when it is some blocks after a cart, or some before it.
func yields(after, before, v float64) float64 {
	switch {
	case after > -touches:
		return max(v, min(-after/2, 0))
	case before > -touches:
		return min(v, max(before/2, 0))
	}
	return 0
}

// begin forgets what a cart has met in the last tick, and says how fast it may be in this one.
func (x *Cart) begin(w *worker, wet bool) {
	x.path, x.nudge, x.felt = x.path[:0], x.nudge[:0], x.felt[:0]
	x.taking, x.met, x.canTake = 0, x.met[:0], false
	x.pace = w.room.cartPace
	if x.tuning != nil && x.tuning.pace != cartPace {
		x.pace = x.tuning.pace
	}
	if wet || x.burner {
		x.pace *= wetPace / cartPace
	}
}

// halt is for a cart that stays where it was after all, because chunks are missing.
func (x *Cart) halt() {
	x.path, x.nudge, x.felt, x.met = x.path[:0], x.nudge[:0], x.felt[:0], x.met[:0]
	x.bumps.wall = nil
}

// scout finds what stands in the way of a cart that moves by d. What it is deep inside of does not stop it.
func (x *Cart) scout(w *worker, e *entity.Entity, b *entity.Body, d geom.Vec3) {
	x.near, x.boxes = x.near[:0], x.boxes[:0]
	box := b.Box()
	way, deep, inside := box, entity.Grow(box, -touches, -touches, -touches), 0
	way.Min = geom.Vec3{X: way.Min.X + min(d.X, 0), Y: way.Min.Y + min(d.Y, 0), Z: way.Min.Z + min(d.Z, 0)}
	way.Max = geom.Vec3{X: way.Max.X + max(d.X, 0), Y: way.Max.Y + max(d.Y, 0), Z: way.Max.Z + max(d.Z, 0)}
	way = entity.Grow(way, pressed, pressed, pressed)
	around := way
	if flatSquare(d) >= tiny*tiny {
		around = entity.Grow(way, comesNear, comesNear, comesNear)
	}
	w.room.ents.Around(around, func(o *entity.Entity) bool {
		if o == e || o.Vehicle == e.ID || e.Vehicle == o.ID || o.ID == x.taking || !isVessel(o) && !pushes(o) {
			return true
		}
		if there := expected(&e.Body, &o.Body); entity.Overlap(deep, there) {
			inside++
		} else if entity.Overlap(way, there) {
			x.near, x.boxes = append(x.near, o.ID), append(x.boxes, there)
		}
		return inside < mostShoving
	})
}

// touch notes those that have stopped a cart on its way. It reports on which axis they did.
func (x *Cart) touch(w *worker, b *entity.Body, d geom.Vec3, hit entity.Contact) (byX, byZ bool) {
	box := b.Box()
	ahead := func(dx, dz float64) (found bool) {
		next := box
		next.Min.X, next.Max.X, next.Min.Z, next.Max.Z = box.Min.X+dx, box.Max.X+dx, box.Min.Z+dz, box.Max.Z+dz
		for i, id := range x.near {
			if o := x.boxes[i]; !entity.Overlap(next, o) || entity.Overlap(box, o) {
				continue
			}
			if found = true; len(x.nudge) < mostShoving {
				x.nudge = append(x.nudge, id)
				x.tells(w, id)
			}
		}
		return found
	}
	return hit.X && ahead(math.Copysign(crossing, d.X), 0), hit.Z && ahead(0, math.Copysign(crossing, d.Z))
}

// tells notes somebody that a cart has met for those who listen, once in a tick. It reports whether there are any.
func (x *Cart) tells(w *worker, id entity.ID) bool {
	if w.s.hears&Bumps == 0 {
		return false
	}
	if !slices.Contains(x.met, id) {
		x.met = append(x.met, id)
	}
	return true
}

// pick finds a mob beside a cart that it takes along.
func (x *Cart) pick(w *worker, e *entity.Entity, b *entity.Body, d geom.Vec3) {
	if !x.Seat || len(e.Riders) > 0 || x.taking != 0 || x.pulse == railOn || d.X == 0 && d.Z == 0 {
		return
	}
	w.room.ents.Around(entity.Grow(b.Box(), shipReach, -0.01, shipReach), func(o *entity.Entity) bool {
		if o == e || !pushes(o) {
			return true
		}
		if m := bodyOf(o); m != nil && o.Vehicle == 0 && len(o.Riders) == 0 && o.Body.Size.Width < b.Size.Width && w.s.seats(e, o, m) {
			if x.tells(w, o.ID) {
				x.canTake = true
				return len(x.met) < mostShoving
			}
			x.taking = o.ID
		}
		return x.taking == 0
	})
}

// crowd lets those who are inside of a cart push it, all with the same force.
func (x *Cart) crowd(w *worker, e *entity.Entity, b *entity.Body) {
	others := 0
	w.room.ents.AroundOf(&w.s.living, entity.Grow(b.Box(), -pressed, 0, -pressed), func(o *entity.Entity) bool {
		if stand, ok := o.Logic.(*Stand); o == e || o.Vehicle == e.ID || e.Vehicle == o.ID || o.ID == x.taking || !pushes(o) && (!ok || stand.fixed) {
			return true
		}
		if others++; x.tells(w, o.ID) {
			x.felt = append(x.felt, o.ID)
		} else if !w.room.set.FreeVessels || !w.room.set.OnlyPlayersPush || isPlayer(o) {
			b.Vel = plus(b.Vel, evenly(b.Pos, o.Body.Pos))
		}
		return others < mostShoving
	})
}

// evenly returns the push that a cart at a gets from a being at b, however near it is.
func evenly(a, b geom.Vec3) geom.Vec3 {
	x, z := a.X-b.X, a.Z-b.Z
	n := math.Hypot(x, z)
	if n < leastApart {
		return geom.Vec3{}
	}
	return geom.Vec3{X: x / n * cartPush, Z: z / n * cartPush}
}

// nudgeOthers lets those that a cart has run into feel it.
func (s *Entities) nudgeOthers(l *tick.Level, e *entity.Entity, x *Cart) {
	for _, id := range slices.Clone(x.nudge) {
		if o := l.Ents.ByID(id); alive(e) && alive(o) {
			x.nudges(e, o)
		}
	}
}

// nudges lets somebody feel that a cart has run into it.
func (x *Cart) nudges(e, o *entity.Entity) {
	push, keeps := evenly(o.Body.Pos, e.Body.Pos), 1.0
	switch l := o.Logic.(type) {
	case *Cart:
		if keeps = nudgeKeeps; l.burner && !x.burner {
			return
		}
	case *Mob:
		if l.Still || rooted(l) {
			return
		}
	default:
		return // clients move their players themselves
	}
	edit(o, func(b *entity.Body) {
		b.Vel = geom.Vec3{X: b.Vel.X*keeps + push.X, Y: b.Vel.Y, Z: b.Vel.Z*keeps + push.Z}
	})
}

// meets does what a cart and somebody that it has met do to each other, once a listener has allowed that.
func (x *Cart) meets(e, o *entity.Entity) {
	for _, id := range x.nudge {
		if id == o.ID {
			x.nudges(e, o)
		}
	}
	if slices.Contains(x.felt, o.ID) {
		push := evenly(e.Body.Pos, o.Body.Pos)
		edit(e, func(b *entity.Body) { b.Vel = plus(b.Vel, push) })
	}
}

// fly turns a cart in the air into the direction in which it goes.
func (x *Cart) fly(b *entity.Body, from geom.Vec3) {
	d := minus(b.Pos, from)
	x.face(b, d)
	switch {
	case b.OnGround:
		b.Rot.Pitch = 0
	case flatSquare(d) <= leastTurn:
		b.Rot.Pitch *= tiltFades
	}
	x.step(b, from)
}

func minus(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X - b.X, Y: a.Y - b.Y, Z: a.Z - b.Z} }
