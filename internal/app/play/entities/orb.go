package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	orbGravity = 0.03
	orbHealth  = 5
	orbBounce  = -0.4
	orbReach   = 8.0 // blocks from which a player attracts orbs
	orbPull    = 0.1
	orbScan    = 20 // ticks between looks for equal orbs
	orbGroups  = 40 // orbs of different groups never flow together
	orbMerge   = 0.5
	orbPause   = 2 // ticks between two orbs a player takes
	lavaJump   = float64(float32(0.2))
)

// orbSizes are the points an orb can hold.
var orbSizes = [...]int32{2477, 1237, 617, 307, 149, 73, 37, 17, 7, 3, 1}

// Orb is the logic of an experience orb. Orbs of the same size at the same place are one entity.
type Orb struct {
	Value, Count int32
	Health       int32

	drift
	target entity.ID // player it flies to
	next   orbMotion
	merge  func(*tick.Tick)
}

type orbMotion struct {
	drift
	target entity.ID
}

// Award drops experience points as orbs.
func (s *Entities) Award(l *tick.Level, at geom.Vec3, points int32) {
	for points > 0 {
		size := orbSize(points)
		points -= size
		if !s.growOrb(l, at, size) {
			s.enter(s.newOrb(at, size), l)
		}
	}
}

func orbSize(points int32) int32 {
	for _, size := range orbSizes {
		if points >= size {
			return size
		}
	}
	return 0
}

func (s *Entities) newOrb(at geom.Vec3, value int32) *entity.Entity {
	e := s.Types.New(s.NewID(), s.newUUID(), s.known.orb)
	e.Body.Pos, e.Body.Rot.Yaw = at, s.rand.Float32()*360
	e.Body.Vel = geom.Vec3{X: s.rand.Float64()*0.4 - 0.2, Y: s.rand.Float64() * 0.4, Z: s.rand.Float64()*0.4 - 0.2}
	e.Next = e.Body
	e.Logic = &Orb{Value: value, Count: 1, Health: orbHealth}
	e.SetInt(s.known.value, value)
	return e
}

// growOrb adds one more to an orb of the same size close by.
func (s *Entities) growOrb(l *tick.Level, at geom.Vec3, value int32) bool {
	group, grown := s.rand.Int32N(orbGroups), false
	l.Ents.InBox(entity.Grow(geom.AABB{Min: at, Max: at}, 0.5, 0.5, 0.5), func(e *entity.Entity) bool {
		if o, ok := e.Logic.(*Orb); ok && o.Value == value && int32(e.ID)%orbGroups == group {
			o.Count++
			o.age, o.next.age, grown = 0, 0, true
		}
		return !grown
	})
	return grown
}

func (o *Orb) bind(s *Entities, l *tick.Level, id entity.ID) {
	o.merge = func(*tick.Tick) { s.mergeOrbs(l, id) }
}

func (o *Orb) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	s, n, b := w.s, &o.next, &e.Next
	e.Next, n.drift, n.target = e.Body, o.drift, o.target
	dst = append(dst, moved(e))
	if b.Pos.Y < float64(w.room.Dim.MinY-voidDepth) {
		return append(dst, removeLater(e.ID))
	}
	im := w.fluidsAround(b, s.Types.Info(e.Type).Eye)
	dst = w.smoulder(e, &n.drift, &im, dst)
	stuck := w.space.Stuck(b.Box(), entity.Stance{})
	if im.EyesWet {
		b.Vel = geom.Vec3{X: b.Vel.X * waterDrag, Y: min(b.Vel.Y+buoyancy, floatSpeed), Z: b.Vel.Z * waterDrag}
	} else if !stuck {
		b.Vel.Y -= orbGravity
	}
	if w.inLava(b.Pos) {
		spread := func(i uint64) float64 { return float64((roll(e, i) - roll(e, i+1)) * 0.2) }
		b.Vel = geom.Vec3{X: spread(1), Y: lavaJump, Z: spread(3)}
	}
	if (e.Age+1)%orbScan == 1 && w.twin(e, o) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: o.merge})
	}
	w.follow(e, b, n)
	if n.target == 0 && stuck {
		next := b.Box()
		next.Min, next.Max = plus(next.Min, b.Vel), plus(next.Max, b.Vel)
		if w.space.Stuck(next, entity.Stance{}) {
			w.escape(e, b)
		}
	}
	falling := b.Vel.Y
	c, ok := w.travel(b, &n.drift, &entity.Traits{Gravity: orbGravity, Drag: thingDrag})
	if !ok {
		e.Next = e.Body
		return dst
	}
	f := w.feel(e, &n.drift)
	friction := thingDrag
	if b.OnGround {
		friction *= w.space.Friction(b, &c)
	}
	b.Vel = overlay(b.Vel, float64(friction), float64(friction), float64(friction))
	if b.OnGround && falling < -orbGravity {
		b.Vel.Y = falling * orbBounce
	}
	im = w.space.Immerse(b, s.Types.Info(e.Type).Eye)
	dst = w.harm(e, &n.drift, &im, &f, dst)
	if n.age++; n.age >= thingLife {
		dst = append(dst, removeLater(e.ID))
	}
	return dst
}

func plus(a, b geom.Vec3) geom.Vec3 { return geom.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

func between(a, b geom.Vec3) float64 {
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return x*x + y*y + z*z
}

func (w *worker) inLava(p geom.Vec3) bool {
	state, _ := w.room.Blocks.Get(blockAt(p))
	d := w.s.data
	f := d.Fluids[d.States[state].Fluid]
	return f.Amount > 0 && d.Tagged("minecraft:fluid", "minecraft:lava", f.Fluid)
}

// follow pulls an orb to the player it flies to, or to the nearest one.
func (w *worker) follow(e *entity.Entity, b *entity.Body, n *orbMotion) {
	to := w.room.ents.ByID(n.target)
	if !w.attracts(to) || between(to.Body.Pos, b.Pos) > orbReach*orbReach {
		to, n.target = nil, 0
		nearest := orbReach * orbReach
		for _, p := range w.room.players {
			if d := between(p.Body.Pos, b.Pos); d < nearest && w.attracts(p.Entity) && !p.Dead() {
				to, n.target, nearest = p.Entity, p.ID, d
			}
		}
	}
	if to == nil {
		return
	}
	way := geom.Vec3{X: to.Body.Pos.X - b.Pos.X, Y: to.Body.Pos.Y + float64(w.s.eye(to))/2 - b.Pos.Y, Z: to.Body.Pos.Z - b.Pos.Z}
	n2 := math.Sqrt(way.X*way.X + way.Y*way.Y + way.Z*way.Z)
	if pull := 1 - n2/orbReach; n2 > tiny {
		f := pull * pull * orbPull / n2
		b.Vel = plus(b.Vel, overlay(way, f, f, f))
	}
}

func (w *worker) attracts(e *entity.Entity) bool {
	if !alive(e) {
		return false
	}
	p, ok := e.Logic.(*Player)
	return ok && p.Mode != Spectator
}

func (o *Orb) settle(s *Entities, e *entity.Entity) {
	o.drift, o.target = o.next.drift, o.next.target
	e.SetFlag(s.known.flags, flagBurning, o.fire > 0)
}

func (o *Orb) survives(*Entities, registry.ID) bool { return false }

func (o *Orb) wear(_ *entity.Entity, amount float32) int32 {
	o.Health = int32(float32(o.Health) - amount)
	return o.Health
}

func twins(e *entity.Entity, o *Orb, x *entity.Entity) (*Orb, bool) {
	other, ok := x.Logic.(*Orb)
	return other, ok && x != e && other.Value == o.Value && (x.ID-e.ID)%orbGroups == 0
}

func (w *worker) twin(e *entity.Entity, o *Orb) bool {
	found := false
	w.room.ents.InBox(entity.Grow(e.Body.Box(), orbMerge, orbMerge, orbMerge), func(x *entity.Entity) bool {
		_, found = twins(e, o, x)
		return !found
	})
	return found
}

func (s *Entities) mergeOrbs(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) {
		return
	}
	o := e.Logic.(*Orb)
	var near []*entity.Entity
	l.Ents.InBox(entity.Grow(e.Body.Box(), orbMerge, orbMerge, orbMerge), func(x *entity.Entity) bool {
		if _, ok := twins(e, o, x); ok {
			near = append(near, x)
		}
		return true
	})
	for _, x := range near {
		other := x.Logic.(*Orb)
		o.Count += other.Count
		o.age, o.next.age = min(o.age, other.age), min(o.next.age, other.next.age)
		l.Ents.Remove(x.ID, entity.Discarded)
	}
}

// takeOrb gives a player the points of one orb.
func (s *Entities) takeOrb(p *Player, e *entity.Entity, o *Orb) {
	if p.orbPause > 0 {
		return
	}
	p.orbPause = orbPause
	s.env.Audience.Watchers(e, &out.Pickup{Item: int32(e.ID), By: int32(p.ID), Count: 1})
	o.Count--
	if o.Count <= 0 {
		s.roomOf(e).ents.Remove(e.ID, entity.Killed)
	}
	s.AddExperience(p, o.Value)
}
