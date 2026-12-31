package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Bobber is the logic of what hangs on a fishing rod.
type Bobber struct {
	owner entity.ID
	luck  float32  // of the rod that cast it
	lure  int32    // ticks that the rod saves
	own   *Angling // by a plugin

	on     entity.ID   // what hangs on it, or 0
	spared []entity.ID // what a listener does not want on it
	swims  bool        // it has fallen into water, and floats wherever it is now
	deep   bool        // its place is in water
	wet    bool        // it touches water
	splash float32     // volume of the sound when it falls into water
	jerk   float64     // speed at which a fish pulls it down
	drift
	state HookState // that others know
	met   impact    // what it ran into in this tick
	meets bool      // met is new
	nibble
	work func(*tick.Tick)
}

const (
	bobberGravity = 0.03
	bobberDrag    = 0.92
	bobberSeat    = 0.8  // of the height of what it hangs on
	floatPull     = 0.2  // most of the way to the surface that it gains as speed
	floatStill    = 0.01 // blocks from the surface at which it gets away from it
	floatAway     = 0.1
	fishPull      = 0.1 // most speed that a strong fish gives it in a tick
	fishJerk      = 0.4 // most speed of the first moment
	bobberBounce  = -0.5
)

func (h *Bobber) from() entity.ID { return h.owner }

func (h *Bobber) bind(s *Entities, l *tick.Level, id entity.ID) {
	h.work = func(*tick.Tick) { s.tend(l, id) }
}

func (h *Bobber) settle(s *Entities, e *entity.Entity) {
	s.flame(e, h.fire > 0)
}

// act only moves the bobber. What is up to chance or to a listener happens in tend, on the tick goroutine.
func (h *Bobber) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next, h.meets, h.splash = e.Body, false, 0
	if h.fire > 0 {
		h.fire--
	}
	dst = append(dst, moved(e), tick.Intent{Kind: tick.Custom, Do: h.work})
	if o := w.room.ents.ByID(h.on); w.s.hookable(o) {
		b.Pos, b.Vel, b.OnGround = plus(o.Body.Pos, geom.Vec3{Y: float64(o.Body.Size.Height) * bobberSeat}), geom.Vec3{}, false
		h.swims, h.deep, h.grip = false, false, geom.Vec3{}
		return dst
	}
	h.on = 0
	im := w.space.Immerse(b, 0)
	if im.Water > 0 && !h.wet && e.Age > 0 {
		h.splash = splashOf(b.Vel)
	}
	h.wet = im.Water > 0
	im.Push(&b.Vel, w.room.fastLava, false)
	p := blockAt(b.Pos)
	state, _ := w.room.Blocks.Get(p)
	water, _ := w.space.Fluids(state, p)
	if water > 0 && !h.swims {
		h.swims, b.Vel = true, overlay(b.Vel, 0.3, 0.2, 0.3)
		return dst
	}
	h.deep = water > 0
	h.open = h.open && (h.phase == waiting || w.openWater(p))
	hangs := false
	if h.swims {
		h.float(e, float64(p.Y)+float64(water))
	} else {
		hangs = h.hits(w, e, b.Vel)
	}
	// On the ground it weighs nothing, so it only touches it in every other tick.
	if weightless, _ := e.Meta[w.s.known.noGravity].(bool); !weightless && !h.deep && !b.OnGround {
		b.Vel.Y -= bobberGravity
	}
	way := b.Vel
	c, ok := w.travel(b, &h.drift, &entity.Traits{Gravity: bobberGravity, Drag: bobberDrag})
	stops := c.X || c.Y || c.Z
	if !ok || stops && hangs {
		e.Next, h.meets = e.Body, ok // it waits for the chunk, or for a listener that may let it fly on
		return dst
	}
	f := w.feel(e, &h.drift, way)
	dst = w.harm(e, &h.drift, &im, &f, dst)
	if h.fire > 0 && w.s.soaked(w.room, b) {
		h.fire = 0
	}
	if stops && !h.swims {
		b.Vel = geom.Vec3{}
	}
	b.Vel = overlay(b.Vel, bobberDrag, bobberDrag, bobberDrag)
	return dst
}

// splashOf is how loud something falls into water.
func splashOf(v geom.Vec3) float32 {
	return float32(min(0.2*math.Sqrt(0.2*v.X*v.X+v.Y*v.Y+0.2*v.Z*v.Z), 1))
}

// float pulls a bobber to the surface. How strongly is up to chance, so that it is never quite still. The tests AsMeasured hold it and
// splashOf against recordings of the official server.
func (h *Bobber) float(e *entity.Entity, surface float64) {
	v := &e.Next.Vel
	off := e.Next.Pos.Y + v.Y - surface
	if off != 0 && math.Abs(off) < floatStill {
		off += math.Copysign(floatAway, off)
	}
	v.X, v.Y, v.Z = v.X*0.9, v.Y-off*floatPull*float64(roll(e, 0)), v.Z*0.9
	if h.phase == biting {
		v.Y -= h.pull * float64(roll(e, 1))
	}
	if h.jerk != 0 {
		v.Y, h.jerk = -h.jerk, 0
	}
}

// hits looks for what is first on the way of a bobber, and reports whether it can hang on that. Blocks slow it down, and breezes send it back.
func (h *Bobber) hits(w *worker, e *entity.Entity, way geom.Vec3) (hangs bool) {
	by := w.room.ents.ByID(h.owner)
	if by == nil {
		return false
	}
	from, to := e.Body.Pos, plus(e.Body.Pos, way)
	block, blocked := w.space.Trace(from, to)
	if blocked {
		to = block.At
	}
	share := math.Inf(1)
	w.room.ents.Around(entity.Grow(sweptBox(e.Body.Box(), way), 1, 1, 1), func(o *entity.Entity) bool {
		if o == e || o == by || o.ID == by.Vehicle || o.Vehicle != 0 && (o.Vehicle == by.Vehicle || o.Vehicle == by.ID) || !w.s.hookable(o) || slices.Contains(h.spared, o.ID) {
			return true
		}
		if t, ok := Meets(o, from, to, widestHit); ok && t < share {
			h.met.other, share, h.meets = o.ID, t, true
		}
		return true
	})
	h.met.speed = way
	switch {
	case h.meets:
		h.met.hit = entity.Strike{At: geom.Vec3{X: from.X + (to.X-from.X)*share, Y: from.Y + (to.Y-from.Y)*share, Z: from.Z + (to.Z-from.Z)*share}}
		if hangs = !w.s.turnsBack(w.room.ents.ByID(h.met.other)); !hangs {
			e.Next.Vel = overlay(way, bobberBounce, bobberBounce, bobberBounce)
		}
	case blocked && way != geom.Vec3{}:
		h.met.other, h.met.hit, h.meets = 0, block, true
		near := between(from, to) / math.Sqrt(way.Squared()) // its speed becomes the square of the distance
		e.Next.Vel = overlay(way, near, near, near)
	}
	return hangs
}

// turnsBack reports whether shots bounce off a being.
func (s *Entities) turnsBack(o *entity.Entity) bool {
	return s.data.Tagged(entityTypes, "minecraft:deflects_projectiles", o.Type)
}

// snags are the classes that a rod gets hold of besides beings and vehicles.
var snags = []string{"ItemEntity", "BlockAttachedEntity", "EndCrystal", "AbstractHurtingProjectile", "ShulkerBullet", "PrimedTnt", "FallingBlockEntity"}

func (s *Entities) hookable(e *entity.Entity) bool {
	return alive(e) && (hittable(e) || slices.ContainsFunc(snags, s.Types.Info(e.Type).Is))
}

// tend is what happens to a bobber after it has moved.
func (s *Entities) tend(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	h, ok := entityLogic[*Bobber](e)
	if !ok {
		return
	}
	r := s.roomOf(e)
	p, _ := s.playerOf(r.ents.ByID(h.owner))
	if p == nil || r.void(e.Body.Pos.Y) || !s.holdsRod(p, e) {
		s.exit(e, entity.Discarded)
		return
	}
	if h.splash > 0 {
		s.play(e, "minecraft:entity.generic.splash", h.splash, 1+(s.rand.Float32()-s.rand.Float32())*0.4, true)
		s.noise(e, noise.Splash)
	}
	if h.meets {
		h.meets = false
		s.hook(r, e, h)
	}
	if h.on == 0 && h.deep && s.in(r, e) {
		s.wait(r, p, e, h)
	}
	if now := h.holds(); now != h.state {
		if s.env.Listener.Bobbing(e, now); !s.in(r, e) {
			return
		}
		h.state = h.holds()
	}
	on := int32(0)
	if h.on != 0 {
		on = int32(h.on) + 1
	}
	e.SetInt(s.Types.Slot("FishingHook", "DATA_HOOKED_ENTITY"), on)
	e.Set(s.Types.Slot("FishingHook", "DATA_BITING"), h.phase == biting)
}

func (h *Bobber) holds() HookState {
	switch {
	case h.on != 0:
		return OnSomebody
	case h.swims:
		return OnWater
	}
	return InTheAir
}

// hook lets a bobber act on what it ran into.
func (s *Entities) hook(r *room, e *entity.Entity, h *Bobber) {
	x := Impact{Entity: r.ents.ByID(h.met.other), Block: h.met.hit.Block, Face: h.met.hit.Face, At: h.met.hit.At}
	if h.met.other != 0 && x.Entity == nil {
		return
	}
	agreed, turned := s.env.Listener.Striking(e, &x), x.Entity != nil && s.turnsBack(x.Entity)
	switch {
	case !s.in(r, e) || x.Entity != nil && !s.in(r, x.Entity):
	case !agreed:
		if h.spared = append(h.spared, h.met.other); turned {
			s.SetVelocity(e, h.met.speed)
		}
	case turned:
		s.play(x.Entity, "minecraft:entity.breeze.deflect", 1, 1, true)
	case x.Entity != nil:
		h.on, h.nibble = x.Entity.ID, nibble{}
		s.noise(e, noise.Land)
	case s.feeling != nil:
		s.feeling.Strike(r.Level, x.Block, x.Face, x.At, e)
	}
}
