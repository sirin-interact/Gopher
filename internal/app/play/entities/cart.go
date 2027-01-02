package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/cage"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Cart is the logic of all minecarts.
type Cart struct {
	Hull
	Seat bool      // somebody can sit in it
	Fuel int32     // ticks that its furnace still pushes
	Push geom.Vec3 // direction in which it does

	burner bool
	force  float64          // how strong its push is, which looks weaker while it is slow
	aimed  geom.Vec3        // the push that its last move left
	drag   float64          // share of its speed that it keeps without a rider and without cargo
	lamp   entity.Slot      // shows that its furnace burns
	order  *machine.Machine // nil for one without a command
	ran    int32            // its age when the command ran
	bomb   *bomb            // nil for one without TNT
	sucks  bool             // has a hopper
	halted bool             // an activator rail has stopped the hopper
	turned bool             // looks backwards
	pulse  pulse
	bumped float64    // squared speed that is left after it ran into something, 0 while it did not
	landed float64    // blocks that it fell until this tick
	jolt   float64    // the same for its riders
	railed bool       // is on rails
	pace   float64    // the most that it could move in this tick, on each axis
	wet    bool       // it was in water after its last move
	cage   *cage.Cage // nil for one without a spawner
	tuning *tuning    // nil for the motion of the game
	*glide            // nil without the experiment
}

// pulse is what the activator rail below a minecart says.
type pulse uint8

const (
	noRail pulse = iota
	railOff
	railOn
)

// track is a piece of rail: its two ends, seen from the middle of the block, and how much higher the second one is.
type track struct {
	from, to geom.BlockPos // X and Z are -1, 0 or 1
	rise     int32
	kind     trackKind
	on       bool
	straight bool
}

type trackKind uint8

const (
	plainTrack trackKind = iota
	powered
	activator
)

var trackShapes = map[string]track{
	"north_south":     {from: geom.BlockPos{Z: -1}, to: geom.BlockPos{Z: 1}, straight: true},
	"east_west":       {from: geom.BlockPos{X: -1}, to: geom.BlockPos{X: 1}, straight: true},
	"ascending_east":  {from: geom.BlockPos{X: -1}, to: geom.BlockPos{X: 1}, rise: 1},
	"ascending_west":  {from: geom.BlockPos{X: -1}, to: geom.BlockPos{X: 1}, rise: -1},
	"ascending_north": {from: geom.BlockPos{Z: -1}, to: geom.BlockPos{Z: 1}, rise: -1},
	"ascending_south": {from: geom.BlockPos{Z: -1}, to: geom.BlockPos{Z: 1}, rise: 1},
	"south_east":      {from: geom.BlockPos{Z: 1}, to: geom.BlockPos{X: 1}},
	"south_west":      {from: geom.BlockPos{Z: 1}, to: geom.BlockPos{X: -1}},
	"north_west":      {from: geom.BlockPos{Z: -1}, to: geom.BlockPos{X: -1}},
	"north_east":      {from: geom.BlockPos{Z: -1}, to: geom.BlockPos{X: 1}},
}

const (
	cartWeight  = 0.04
	wetWeight   = 0.005
	cartPace    = 0.4 // blocks per tick
	wetPace     = 0.2
	furnacePace = 0.2
	wetBurner   = 0.15 // the pace of one with a furnace
	mostPace    = 2.0
	railHeight  = 0.0625
	downhill    = 0.0078125 // speed gained per tick on a slope
	wetDownhill = 0.2       // share of it in water
	climbCost   = 0.05      // speed for each block of height
	loadShare   = 0.75      // of the way that a cart with a rider makes
	loadDrag    = 0.997
	freeDrag    = 0.96
	fullDrag    = float32(0.98)  // of a cart with a full chest
	emptyBonus  = float32(0.001) // for each of 15 steps in which it is not full
	wetCartDrag = 0.95
	brake       = 0.5
	brakeStop   = 0.03
	railPush    = 0.06
	kickOff     = 0.02
	groundDrag  = 0.5
	flyDrag     = 0.95
	footPush    = 0.001 // of a rider who wants to get on
	furnaceDrag = 0.8
	aimsAbove   = 1e-3 // squared speed
	leastSlide  = 0.01
	turnsAt     = 0.001
	flipsAbove  = 170
)

// readTracks finds the rails among the blocks.
func (s *Entities) readTracks() {
	s.tracks = make([]*track, len(s.data.States))
	for i := range s.data.Blocks {
		b := &s.data.Blocks[i]
		kind := plainTrack
		switch b.Class {
		case "RailBlock", "DetectorRailBlock":
		case "PoweredRailBlock":
			if kind = powered; b.Key == "minecraft:activator_rail" {
				kind = activator
			}
		default:
			continue
		}
		for state := b.First; state < b.First+b.Count(); state++ {
			shape, _ := b.Value(state, "shape")
			t, ok := trackShapes[shape]
			if !ok {
				continue
			}
			on, _ := b.Value(state, "powered")
			t.kind, t.on = kind, on == "true"
			s.tracks[state] = &t
		}
	}
}

func (x *Cart) seats() int {
	if x.Seat {
		return 1
	}
	return 0
}

// at returns the point of the rail that is closest to a place.
func (t *track) at(block geom.BlockPos, p geom.Vec3) geom.Vec3 {
	a := geom.Vec3{X: float64(block.X) + 0.5 + float64(t.from.X)*0.5, Z: float64(block.Z) + 0.5 + float64(t.from.Z)*0.5}
	d := geom.Vec3{X: float64(t.to.X-t.from.X) * 0.5, Z: float64(t.to.Z-t.from.Z) * 0.5}
	var share float64
	switch {
	case d.X == 0:
		share = p.Z - float64(block.Z)
	case d.Z == 0:
		share = p.X - float64(block.X)
	default:
		share = ((p.X-a.X)*d.X + (p.Z-a.Z)*d.Z) * 2
	}
	y := float64(block.Y) + railHeight
	switch t.rise {
	case 1:
		y += share
	case -1:
		y += 1 - share
	}
	return geom.Vec3{X: a.X + d.X*share, Y: y, Z: a.Z + d.Z*share}
}

// trackAt finds the rail that a cart is on, in its block or below it.
func (w *worker) trackAt(p geom.Vec3) (geom.BlockPos, *track) { return w.s.trackAt(w.room, p) }

func (s *Entities) trackAt(r *room, p geom.Vec3) (geom.BlockPos, *track) {
	at := blockAt(p)
	for _, y := range [...]int32{at.Y - 1, at.Y} {
		q := geom.BlockPos{X: at.X, Y: y, Z: at.Z}
		state, _ := r.Blocks.Get(q)
		if t := s.tracks[state]; t != nil {
			return q, t
		}
	}
	return at, nil
}

func (x *Cart) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next, x.was, x.stood = e.Body, e.Body, e.Body
	x.stood.Pos, x.paid, x.acted = plus(e.Body.Pos, x.owed), x.owed, w.s.clock+1
	x.calm()
	dst = append(dst, moved(e))
	if w.room.void(b.Pos.Y) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	wet := x.wet
	switch {
	case w.weightless(e):
	case wet:
		b.Vel.Y -= wetWeight
	default:
		b.Vel.Y -= cartWeight
	}
	pace := cartPace
	if x.tuning != nil {
		pace = x.tuning.pace
	}
	at, rail := w.trackAt(b.Pos)
	switch {
	case x.burner && wet:
		pace *= wetBurner / cartPace
	case x.burner:
		pace *= furnacePace / cartPace
	case wet:
		pace *= wetPace / cartPace
	}
	x.pace = pace
	ok, landed := true, !x.railed
	if x.glide != nil {
		if landed && rail != nil && at.Y != blockAt(b.Pos).Y && (rail.rise == 0 || b.Pos.Y > float64(at.Y)+1+glideHeight) {
			rail = nil // it is still above
		}
		x.begin(w, wet)
		pace = x.pace
	}
	x.pulse, x.bumped, x.landed, x.jolt, x.noticed, x.railed = noRail, 0, 0, 0, false, rail != nil
	if rail != nil {
		x.feel(rail)
		if x.fallen = 0; x.glide != nil {
			ok = x.follow(w, e, b, at, rail, wet, landed, &dst)
		} else {
			ok = x.roll(w, e, b, at, rail, pace, wet)
		}
	} else {
		ok = x.tumble(w, e, b, pace, &dst)
	}
	if !ok {
		if e.Next = e.Body; x.glide != nil {
			x.halt()
		}
		return dst
	}
	if x.glide != nil {
		if rail == nil {
			x.fly(b, e.Body.Pos)
		}
		x.crowd(w, e, b)
	} else {
		x.turnTo(&e.Body, b)
		x.meet(w, e, b, true)
	}
	if rail != nil {
		dst = x.brush(w, e, b.Pos, b.Vel, dst)
	}
	dst = x.brush(w, e, b.Pos, b.Vel, dst)
	x.treads = w.treads(b)
	im := w.space.Immerse(b, 0)
	im.Push(&b.Vel, w.room.fastLava, false)
	x.wet = im.Water > 0
	if im.Lava > 0 {
		x.fire = max(x.fire, lavaFire)
		x.fallen *= lavaCushion
		dst = append(dst, hurtLater(e.ID, w.s.Damage(inLava).Type, lavaDamage))
	}
	if x.Hull.meets || len(x.ahead) > 0 || x.glide != nil && x.taking != 0 || x.noticed || x.treads || x.busy(e) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	if x.burner && x.glide == nil { // in the experiment the friction on rails does it
		x.burn()
	}
	return dst
}

// busy reports whether a minecart does something to others or to itself in this tick.
func (x *Cart) busy(e *entity.Entity) bool {
	switch {
	case x.jolt > 0 && len(e.Riders) > 0, x.glide != nil && len(x.nudge) > 0:
		return true
	case x.bomb != nil:
		return x.bomb.fuse >= 0 || x.pulse == railOn || x.bumped >= pickUpSpeed || x.landed >= bombFalls
	case x.sucks:
		return !x.halted || x.pulse == railOff
	case x.order != nil:
		return x.pulse == railOn && e.Age-x.ran >= orderPause
	case x.cage != nil:
		return true
	}
	return x.Seat && x.pulse == railOn
}

// paced returns how far a minecart gets on rails in a tick.
func (x *Cart) paced(e *entity.Entity, v geom.Vec3) geom.Vec3 {
	share := 1.0
	if len(e.Riders) > 0 {
		share = loadShare
	}
	return geom.Vec3{X: limitedTo(v.X*share, x.pace), Z: limitedTo(v.Z*share, x.pace)}
}

func limitedTo(v, most float64) float64 { return min(max(v, -most), most) }

// offRails returns the shares of its speed that a cart keeps on the ground and in the air.
func (x *Cart) offRails(e *entity.Entity) (derailed, flying geom.Vec3) {
	if e.Friction == entity.Never {
		return geom.Vec3{X: 1, Y: 1, Z: 1}, geom.Vec3{X: 1, Y: 1, Z: 1}
	}
	if x.tuning != nil {
		return x.tuning.derailed, x.tuning.flying
	}
	return geom.Vec3{X: groundDrag, Y: groundDrag, Z: groundDrag}, geom.Vec3{X: flyDrag, Y: flyDrag, Z: flyDrag}
}

// tumble moves a cart without a rail.
func (x *Cart) tumble(w *worker, e *entity.Entity, b *entity.Body, pace float64, dst *[]tick.Intent) bool {
	b.Vel.X, b.Vel.Z = limitedTo(b.Vel.X, pace), limitedTo(b.Vel.Z, pace)
	derailed, flying := x.offRails(e)
	if b.OnGround {
		b.Vel = overlay(b.Vel, derailed.X, derailed.Y, derailed.Z)
	}
	way := b.Vel
	if x.glide != nil {
		x.scout(w, e, b, way)
		w.space.Extra = x.boxes
	}
	traits := entity.Traits{Gravity: cartWeight, Drag: float32(e.Keeps(flyDrag))}
	if x.glide == nil {
		traits.By = e
		x.looksAhead(w, e, b, way)
	}
	hit, ok := w.travel(b, &x.drift, &traits)
	if w.space.Extra = nil; !ok {
		return false
	}
	if x.glide != nil {
		byX, byZ := x.touch(w, b, way, hit)
		x.hits(w, b, way, &entity.Contact{X: hit.X && !byX, Z: hit.Z && !byZ, Being: hit.Being})
		x.pick(w, e, b, way)
	} else if x.hits(w, b, way, &hit) {
		left := way
		if hit.X {
			left.X = 0
		}
		if hit.Z {
			left.Z = 0
		}
		x.bumped = flatSquare(left)
	}
	if b.OnGround {
		x.landed = x.fallen + max(e.Body.Pos.Y-b.Pos.Y, 0)
		if x.jolt = x.landed; w.s.data.Version.Protocol >= protocol26_4 {
			x.jolt = x.fallen // without the last tick
		}
	}
	x.fell(e)
	*dst = x.brush(w, e, b.Pos, way, *dst)
	if !b.OnGround {
		b.Vel = overlay(b.Vel, flying.X, flying.Y, flying.Z)
	}
	return true
}

// roll moves a cart along a rail.
func (x *Cart) roll(w *worker, e *entity.Entity, b *entity.Body, at geom.BlockPos, rail *track, pace float64, wet bool) bool {
	before := rail.at(at, b.Pos)
	b.Pos.Y = float64(at.Y)
	if rail.rise != 0 {
		b.Pos.Y++
		pull := downhill
		if wet {
			pull *= wetDownhill
		}
		b.Vel.X -= pull * float64(rail.rise*rail.to.X)
		b.Vel.Z -= pull * float64(rail.rise*rail.to.Z)
	}
	x.align(b, rail)
	x.pushOff(w, e, b)
	if rail.kind == powered && !rail.on {
		if math.Hypot(b.Vel.X, b.Vel.Z) < brakeStop {
			b.Vel = geom.Vec3{}
		} else {
			b.Vel = geom.Vec3{X: b.Vel.X * brake, Z: b.Vel.Z * brake}
		}
	}
	on := rail.at(at, b.Pos)
	b.Pos.X, b.Pos.Z = on.X, on.Z
	way := x.paced(e, b.Vel)
	if rail.straight {
		way.X += x.owed.X * math.Abs(float64(rail.to.X))
		way.Z += x.owed.Z * math.Abs(float64(rail.to.Z))
	}
	speed := b.Vel
	x.looksAhead(w, e, b, way)
	hit, ok := w.travelBy(b, way, &x.drift, &entity.Traits{Stance: entity.Stance{By: e}, Gravity: cartWeight, Drag: 1})
	if !ok {
		return false
	}
	bumps := x.hits(w, b, speed, &hit)
	if b.Vel.X != 0 {
		b.Vel.X = speed.X
	}
	if b.Vel.Z != 0 {
		b.Vel.Z = speed.Z
	}
	if bumps {
		x.bumped = flatSquare(b.Vel)
	}
	x.leaveSlope(b, at, rail)
	x.slow(w, e, b, speed.Y, wet)
	if p, now := w.trackAt(b.Pos); now != nil {
		// Height turns into speed and back.
		after := now.at(p, b.Pos)
		gain := (before.Y - after.Y) * climbCost
		if n := math.Hypot(b.Vel.X, b.Vel.Z); n > 0 {
			b.Vel = overlay(b.Vel, (n+gain)/n, 1, (n+gain)/n)
		}
		b.Pos.Y = after.Y
	}
	if dx, dz := blockAt(b.Pos).X-at.X, blockAt(b.Pos).Z-at.Z; dx != 0 || dz != 0 {
		n := math.Hypot(b.Vel.X, b.Vel.Z)
		b.Vel.X, b.Vel.Z = n*float64(dx), n*float64(dz)
	}
	if rail.kind == powered && rail.on {
		x.drive(w, b, at, rail)
	}
	return true
}

// align turns the speed into the direction of the rail.
func (x *Cart) align(b *entity.Body, rail *track) {
	d := geom.Vec3{X: float64(rail.to.X - rail.from.X), Z: float64(rail.to.Z - rail.from.Z)}
	n := math.Hypot(d.X, d.Z)
	if b.Vel.X*d.X+b.Vel.Z*d.Z < 0 {
		d.X, d.Z = -d.X, -d.Z
	}
	speed := min(math.Hypot(b.Vel.X, b.Vel.Z), mostPace)
	b.Vel.X, b.Vel.Z = speed*d.X/n, speed*d.Z/n
}

// pushOff lets a player in the cart start it.
func (x *Cart) pushOff(w *worker, e *entity.Entity, b *entity.Body) {
	if len(e.Riders) == 0 {
		return
	}
	o := w.room.ents.ByID(e.Riders[0])
	if o == nil {
		return
	}
	p, ok := o.Logic.(*Player)
	if !ok || p.wants&WantsAhead == 0 || b.Vel.X*b.Vel.X+b.Vel.Z*b.Vel.Z >= leastSlide {
		return
	}
	sin, cos := math.Sincos(float64(p.Body.Rot.Yaw) * math.Pi / 180)
	b.Vel.X, b.Vel.Z = b.Vel.X-sin*footPush, b.Vel.Z+cos*footPush
}

// leaveSlope lowers a cart that has left its rail at the lower end.
func (x *Cart) leaveSlope(b *entity.Body, at geom.BlockPos, rail *track) {
	low := rail.from
	switch rail.rise {
	case 0:
		return
	case -1:
		low = rail.to
	}
	if now := blockAt(b.Pos); now.X-at.X == low.X && now.Z-at.Z == low.Z {
		b.Pos.Y--
	}
}

// slow is the friction of the wheels, and the push of a furnace. fall is how far the cart wanted to fall.
func (x *Cart) slow(w *worker, e *entity.Entity, b *entity.Body, fall float64, wet bool) {
	drag := x.drag
	if c := x.cargo; c != nil {
		if drag = float64(fullDrag); c.table == "" {
			drag = float64(fullDrag + emptyBonus*float32(fullest-c.count(w.s)))
		}
	}
	if len(e.Riders) > 0 || x.tuning != nil && x.tuning.steady {
		drag = loadDrag
	}
	if x.burner {
		if flatSquare(x.Push) > boxMargin {
			x.aim(geom.Vec3{X: b.Vel.X, Y: fall, Z: b.Vel.Z})
			keeps := e.Keeps(furnaceDrag)
			b.Vel = geom.Vec3{X: b.Vel.X*keeps + x.Push.X, Z: b.Vel.Z*keeps + x.Push.Z}
			if wet {
				b.Vel = times(b.Vel, wetPush)
			}
		} else {
			drag = float64(float32(0.98)) * freeDrag
		}
	}
	if e.Friction == entity.Never { // only its way is limited, not its speed
		b.Vel, _ = limited(b.Vel)
	}
	drag = e.Keeps(drag)
	b.Vel = geom.Vec3{X: b.Vel.X * drag, Z: b.Vel.Z * drag}
	if wet {
		b.Vel.X, b.Vel.Z = b.Vel.X*wetCartDrag, b.Vel.Z*wetCartDrag
	}
}

// aim turns the push of a furnace to where its cart rolls, or straight against that if it pushed back. One across the rails does nothing, and
// one of a cart that hardly rolls stays as it is.
func (x *Cart) aim(v geom.Vec3) {
	if x.Push != x.aimed {
		x.force = math.Hypot(x.Push.X, x.Push.Z)
	}
	if flatSquare(v) > aimsAbove {
		share := x.force / math.Sqrt(flatSquare(v)+v.Y*v.Y)
		switch to := x.Push.X*v.X + x.Push.Z*v.Z; {
		case to < 0:
			share = -share
		case to == 0:
			share = 0
		}
		x.Push = geom.Vec3{X: v.X * share, Z: v.Z * share}
	}
	x.aimed = x.Push
}

// burn uses up the fuel of a furnace, wherever its cart is.
func (x *Cart) burn() {
	if x.Fuel--; x.Fuel <= 0 {
		x.Fuel, x.Push = 0, geom.Vec3{}
	}
}

// drive is what a powered rail does.
func (x *Cart) drive(w *worker, b *entity.Body, at geom.BlockPos, rail *track) {
	if n := math.Hypot(b.Vel.X, b.Vel.Z); n > leastSlide {
		b.Vel.X, b.Vel.Z = b.Vel.X+b.Vel.X/n*railPush, b.Vel.Z+b.Vel.Z/n*railPush
		return
	}
	if !rail.straight {
		return
	}
	// A block at one end gives the first push.
	for _, end := range [...][2]geom.BlockPos{{rail.from, rail.to}, {rail.to, rail.from}} {
		state, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X + end[0].X, Y: at.Y, Z: at.Z + end[0].Z})
		if w.s.data.States[state].Flags&registry.Conducts != 0 {
			if end[1].X != 0 {
				b.Vel.X = float64(end[1].X) * kickOff
			} else {
				b.Vel.Z = float64(end[1].Z) * kickOff
			}
			return
		}
	}
}

// turnTo turns a cart the way it has moved.
func (x *Cart) turnTo(was, b *entity.Body) {
	b.Rot.Pitch = 0
	dx, dz := was.Pos.X-b.Pos.X, was.Pos.Z-b.Pos.Z
	if dx*dx+dz*dz > turnsAt {
		b.Rot.Yaw = float32(math.Atan2(dz, dx) * 180 / math.Pi)
		if x.turned {
			b.Rot.Yaw += 180
		}
	}
	if turn := between180(b.Rot.Yaw - was.Rot.Yaw); turn < -flipsAbove || turn >= flipsAbove {
		b.Rot.Yaw += 180
		x.turned = !x.turned
	}
	b.Rot.Yaw = between180(b.Rot.Yaw)
	b.HeadYaw = b.Rot.Yaw
}

func (x *Cart) settle(s *Entities, e *entity.Entity) {
	x.owed, x.paid = x.due(), geom.Vec3{}
	if x.show(s, e); x.burner {
		e.Set(x.lamp, x.Fuel > 0)
	}
}

func (x *Cart) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	note(c, "FlippedRotation", switched(x.turned), !x.turned)
	x.keep(c)
	if x.cage != nil {
		x.cage.Save(c)
	}
	if x.burner {
		c.Put("Fuel", short(x.Fuel)).Put("PushX", x.Push.X).Put("PushZ", x.Push.Z)
	}
	if x.sucks {
		c.PutBool("Enabled", !x.halted)
	}
	if x.order != nil {
		s.readOrder(e, x)
		x.order.Save(c)
	}
	if b := x.bomb; b != nil {
		c.Put("fuse", b.fuse)
		note(c, "explosion_power", float32(b.power), b.power == bombPower)
		note(c, "explosion_speed_factor", float32(b.factor), b.factor == 1)
	}
}

// bomb is the TNT on a minecart.
type bomb struct {
	fuse          int32 // ticks until it explodes, below 0 while it does not burn
	power, factor float64
}

const (
	unlit     = -1
	bombPower = 4
	bombFuse  = 80
	shortFuse = 20
	bombFalls = 3 // blocks from which on a fall sets it off
	mostBump  = 5
	bombSwing = 1.5
	fuelTicks = 3600 // for each piece of coal
	mostFuel  = 32000
	shakes    = 50 // cracks of an empty minecart over an activator rail
)

// runCart does what a minecart has to do on the tick goroutine. It reports whether the minecart is still there.
func (s *Entities) runCart(l *tick.Level, e *entity.Entity, x *Cart) bool {
	if x.jolt > 0 {
		if s.jolt(e, e, x.jolt); !alive(e) {
			return false
		}
	}
	if x.glide != nil && s.hears&EntityBumps == 0 {
		s.nudgeOthers(l, e, x)
	}
	switch {
	case x.bomb != nil:
		switch b := x.bomb; {
		case x.bumped >= pickUpSpeed:
			s.burst(e, x, x.bumped)
		case x.landed >= bombFalls:
			s.burst(e, x, x.landed/10*x.landed/10)
		case b.fuse > 0:
			b.fuse--
		case b.fuse == 0:
			s.burst(e, x, flatSquare(e.Body.Vel))
		case x.pulse == railOn:
			s.light(e, x, bombFuse)
		}
	case x.sucks:
		if x.pulse != noRail {
			x.halted = x.pulse == railOn
		}
		if !x.halted && s.feeling != nil {
			s.feeling.Siphon(l, e)
		}
	case x.order != nil:
		if x.pulse == railOn && e.Age-x.ran >= orderPause {
			x.ran = e.Age
			s.runOrder(l, e, x)
		}
	case x.cage != nil:
		s.runCage(l, e, x)
	case x.pulse == railOn:
		if x.rocking == 0 {
			x.side, x.rocking, x.Damage = -x.side, rocksFor, shakes
		}
		for _, id := range e.Riders {
			if o := l.Ents.ByID(id); o != nil {
				s.Dismount(o)
				x.Hull.meets = x.Hull.meets || x.glide == nil // it may take the same one along at once
			}
		}
	}
	return alive(e)
}

// jolt lets those on e, and those on them, feel that a minecart has come to the ground.
func (s *Entities) jolt(cart, e *entity.Entity, fallen float64) {
	for _, id := range slices.Clone(e.Riders) {
		r := s.roomOf(cart)
		if r == nil {
			return
		}
		o := r.ents.ByID(id)
		if o == nil {
			continue
		}
		s.jolt(cart, o, fallen)
		if l := LivingOf(o); l != nil && alive(o) {
			l.Fallen = fallen
			s.land(r, o, &cart.Body, l, geom.Vec3{Y: -fallen}, true)
			l.Fallen = 0
		}
	}
}

// light makes the TNT on a minecart burn unless somebody objects.
func (s *Entities) light(e *entity.Entity, x *Cart, ticks int32) {
	if !s.rule(s.Level(e), "minecraft:tnt_explodes") {
		return
	}
	x.bomb.fuse = ticks
	if !s.env.Listener.Igniting(e, &x.bomb.fuse) || !alive(e) {
		x.bomb.fuse = unlit
		return
	}
	x.bomb.fuse = max(x.bomb.fuse, 0)
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.eatGrass}) // the number is the same
	s.play(e, "minecraft:entity.tnt.primed", 1, 1, true)
}

// burst lets the TNT on a minecart explode, stronger the faster it is.
func (s *Entities) burst(e *entity.Entity, x *Cart, speed float64) {
	l := s.Level(e)
	if !s.rule(l, "minecraft:tnt_explodes") {
		if x.bomb.fuse >= 0 {
			s.exitAs(e, entity.Discarded, Exploded)
		}
		return
	}
	power, fire := float32(x.bomb.power+x.bomb.factor*s.rand.Float64()*bombSwing*min(math.Sqrt(speed), mostBump)), false
	if !s.env.Listener.Priming(e, &power, &fire) || !alive(e) {
		x.bomb.fuse = unlit
		return
	}
	if s.env.Blasts != nil {
		s.env.Blasts.Explode(l, Blast{At: e.Body.Pos, Power: power, Fire: fire, Source: e})
	}
	if alive(e) {
		s.exitAs(e, entity.Discarded, Exploded)
	}
}

// SparesRails reports whether an explosion of this minecart leaves rails and what they lie on: that of lit TNT does, that of a crash does not.
func (x *Cart) SparesRails() bool { return x.bomb != nil && x.bomb.fuse >= 0 }

// stoke puts fuel into the furnace of a minecart, which then pushes away from the player. Without fuel in the hand it goes on as before.
func (s *Entities) stoke(p *Player, e *entity.Entity, x *Cart, off bool) bool {
	slot := p.slot(off)
	if st := p.Inventory.Get(slot); st.Count > 0 && x.Fuel+fuelTicks <= mostFuel && s.data.Tagged(itemTypes, "minecraft:furnace_minecart_fuel", st.Item) {
		p.use(slot, st)
		x.Fuel += fuelTicks
		x.Push = geom.Vec3{X: e.Body.Pos.X - p.Body.Pos.X, Z: e.Body.Pos.Z - p.Body.Pos.Z}
	}
	return true
}

// tuning is what a plugin has decided about the motion of a minecart.
type tuning struct {
	pace             float64 // most blocks per tick
	steady           bool    // an empty one rolls as far as a full one
	derailed, flying geom.Vec3
}

// Keys of the saved form for a tuning.
const (
	savedPace     = "maxSpeed"
	savedEases    = "slowWhenEmpty"
	savedDerailed = "derailedVelocity"
	savedFlying   = "flyingVelocity"
)

// readTuning returns nil for the motion of the game.
func readTuning(c *nbt.Compound) *tuning {
	if !c.Has(savedPace) && !c.Has(savedEases) && !c.Has(savedDerailed) && !c.Has(savedFlying) {
		return nil
	}
	t := &tuning{
		pace: min(max(decimal(c, savedPace, cartPace), 0), mostPace), derailed: geom.Vec3{X: groundDrag, Y: groundDrag, Z: groundDrag},
		flying: geom.Vec3{X: flyDrag, Y: flyDrag, Z: flyDrag},
	}
	if eases, said := c.Bool(savedEases); said {
		t.steady = !eases
	}
	if v, ok := vector(c, savedDerailed); ok {
		t.derailed = v
	}
	if v, ok := vector(c, savedFlying); ok {
		t.flying = v
	}
	return t
}
