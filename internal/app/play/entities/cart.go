package entities

import (
	"math"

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
	drag   float64 // share of its speed that it keeps without a rider
	turned bool    // looks backwards
	ejects bool    // over a powered activator rail
}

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
	cartPush    = 0.05
	furnaceDrag = 0.8
	leastSlide  = 0.01
	turnsAt     = 0.001
	flipsAbove  = 170
)

// readTracks finds the rails among the blocks.
func (s *Entities) readTracks() {
	s.tracks = map[registry.State]*track{}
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
func (w *worker) trackAt(p geom.Vec3) (geom.BlockPos, *track) {
	at := blockAt(p)
	for _, y := range [...]int32{at.Y - 1, at.Y} {
		q := geom.BlockPos{X: at.X, Y: y, Z: at.Z}
		state, _ := w.room.Blocks.Get(q)
		if t := w.s.tracks[state]; t != nil {
			return q, t
		}
	}
	return at, nil
}

func (x *Cart) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next, x.was = e.Body, e.Body
	x.calm()
	dst = append(dst, moved(e))
	if b.Pos.Y < float64(w.room.Dim.MinY-voidDepth) {
		return append(dst, removeLater(e.ID))
	}
	im := w.space.Immerse(b, 0)
	im.Push(&b.Vel, w.room.fastLava, false)
	wet := im.Water > 0
	if weightless, _ := e.Meta[w.s.known.noGravity].(bool); weightless {
	} else if wet {
		b.Vel.Y -= wetWeight
	} else {
		b.Vel.Y -= cartWeight
	}
	pace := cartPace
	if wet {
		pace = wetPace
	}
	at, rail := w.trackAt(b.Pos)
	ok := true
	if x.ejects = false; rail != nil {
		ok = x.roll(w, e, b, at, rail, pace, wet)
		x.ejects = rail.kind == activator && rail.on
	} else {
		ok = x.tumble(w, b, pace)
	}
	if !ok {
		e.Next = e.Body
		return dst
	}
	x.turnTo(&e.Body, b)
	fast := b.Vel.X*b.Vel.X+b.Vel.Z*b.Vel.Z > pickUpSpeed
	x.meet(w, e, b, cartPush, x.Seat && len(e.Riders) == 0 && fast && !x.ejects)
	b.Vel = plus(b.Vel, x.pushed)
	if x.taking != 0 || x.ejects && len(e.Riders) > 0 {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	return dst
}

func limitedTo(v, most float64) float64 { return min(max(v, -most), most) }

// tumble moves a cart without a rail.
func (x *Cart) tumble(w *worker, b *entity.Body, pace float64) bool {
	b.Vel.X, b.Vel.Z = limitedTo(b.Vel.X, pace), limitedTo(b.Vel.Z, pace)
	if b.OnGround {
		b.Vel = overlay(b.Vel, groundDrag, groundDrag, groundDrag)
	}
	if _, ok := w.space.Move(b, &entity.Traits{Gravity: cartWeight, Drag: float32(flyDrag)}); !ok {
		return false
	}
	if !b.OnGround {
		b.Vel = overlay(b.Vel, flyDrag, flyDrag, flyDrag)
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
	share := 1.0
	if len(e.Riders) > 0 {
		share = loadShare
	}
	way := geom.Vec3{X: limitedTo(b.Vel.X*share, pace), Z: limitedTo(b.Vel.Z*share, pace)}
	speed := b.Vel
	if _, ok := w.space.MoveBy(b, way, &entity.Traits{Gravity: cartWeight, Drag: 1}); !ok {
		return false
	}
	if b.Vel.X != 0 {
		b.Vel.X = speed.X
	}
	if b.Vel.Z != 0 {
		b.Vel.Z = speed.Z
	}
	x.leaveSlope(b, at, rail)
	x.slow(e, b, wet)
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

// slow is the friction of the wheels, and the push of a furnace.
func (x *Cart) slow(e *entity.Entity, b *entity.Body, wet bool) {
	drag := x.drag
	if len(e.Riders) > 0 {
		drag = loadDrag
	}
	if x.burner {
		if x.Fuel > 0 {
			x.Fuel--
		} else {
			x.Push = geom.Vec3{}
		}
		if n := x.Push.X*x.Push.X + x.Push.Z*x.Push.Z; n > boxMargin {
			// It pushes in the direction in which the cart rolls.
			x.Push = along(x.Push, b.Vel)
			b.Vel = geom.Vec3{X: b.Vel.X*furnaceDrag + x.Push.X, Z: b.Vel.Z*furnaceDrag + x.Push.Z}
		} else {
			drag = float64(float32(0.98)) * freeDrag
		}
	}
	b.Vel = geom.Vec3{X: b.Vel.X * drag, Z: b.Vel.Z * drag}
	if wet {
		b.Vel.X, b.Vel.Z = b.Vel.X*wetCartDrag, b.Vel.Z*wetCartDrag
	}
}

// along gives push the direction of v and keeps its strength.
func along(push, v geom.Vec3) geom.Vec3 {
	n, k := math.Hypot(v.X, v.Z), math.Hypot(push.X, push.Z)
	if n < tiny {
		return push
	}
	return geom.Vec3{X: v.X / n * k, Z: v.Z / n * k}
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

func (x *Cart) settle(s *Entities, e *entity.Entity) { x.show(s, e) }

func (x *Cart) save(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	note(c, "FlippedRotation", switched(x.turned), !x.turned)
	if x.burner {
		c.Put("Fuel", short(x.Fuel)).Put("PushX", x.Push.X).Put("PushZ", x.Push.Z)
	}
}
