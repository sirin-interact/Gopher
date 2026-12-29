package entities

import (
	"math"
	"slices"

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
	swims  bool
	lain   int32  // ticks on the ground
	met    impact // what it ran into in this tick
	meets  bool   // met is new
	nibble
	work func(*tick.Tick)
}

const (
	bobberGravity = 0.03
	bobberDrag    = 0.92
	bobberLife    = 1200 // ticks on the ground
	bobberSeat    = 0.8  // of the height of what it hangs on
	floatDepth    = 0.1  // blocks below the surface
	bittenDepth   = 0.5
	floatPull     = 0.1
)

func (h *Bobber) from() entity.ID { return h.owner }

func (h *Bobber) bind(s *Entities, l *tick.Level, id entity.ID) {
	h.work = func(*tick.Tick) { s.tend(l, id) }
}

func (h *Bobber) settle(*Entities, *entity.Entity) {}

// act only moves the bobber. What is up to chance or to a listener happens in tend, on the tick goroutine.
func (h *Bobber) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next, h.meets = e.Body, false
	dst = append(dst, moved(e), tick.Intent{Kind: tick.Custom, Do: h.work})
	if o := w.room.ents.ByID(h.on); w.s.hookable(o) {
		b.Pos, b.Vel, b.OnGround = plus(o.Body.Pos, geom.Vec3{Y: float64(o.Body.Size.Height) * bobberSeat}), geom.Vec3{}, false
		h.swims, h.lain = false, 0
		return dst
	}
	h.on = 0
	im, swam := w.space.Immerse(b, 0), h.swims
	im.Push(&b.Vel, w.room.fastLava, false)
	if h.swims = im.Water > 0; h.swims {
		if !swam {
			b.Vel = overlay(b.Vel, 0.3, 0.2, 0.3)
		}
		depth := floatDepth
		if h.phase == biting {
			depth = bittenDepth
		}
		b.Vel.Y += (im.Water - depth) * floatPull
	} else if weightless, _ := e.Meta[w.s.known.noGravity].(bool); !weightless {
		b.Vel.Y -= bobberGravity
	}
	h.open = h.open && (h.phase == waiting || w.openWater(blockAt(b.Pos)))
	if !swam {
		h.hits(w, e, b.Vel)
	}
	way := b.Vel
	c, ok := w.space.MoveBy(b, way, &entity.Traits{Gravity: bobberGravity, Drag: bobberDrag})
	stops := c.X || c.Y || c.Z
	switch {
	case !ok || stops && h.meets:
		e.Next, h.swims, h.meets = e.Body, swam, ok // it waits for the chunk, or for a listener that may let it fly on
	case h.swims:
		b.Vel = overlay(b.Vel, 0.9, 0.8, 0.9)
	case stops:
		if b.Vel = (geom.Vec3{}); !e.Body.OnGround {
			// Its box may stop a little before its middle would.
			long := 1 + float64(b.Size.Width)/math.Sqrt(between(way, b.Vel))
			h.met.other = 0
			h.met.hit, h.meets = w.space.Trace(e.Body.Pos, plus(e.Body.Pos, overlay(way, long, long, long)))
		}
	default:
		b.Vel = overlay(b.Vel, bobberDrag, bobberDrag, bobberDrag)
	}
	if h.lain++; !h.lies(b) {
		h.lain = 0
	}
	return dst
}

func (h *Bobber) lies(b *entity.Body) bool { return b.OnGround && !h.swims }

// hits looks for the first being or thing on the way of a bobber.
func (h *Bobber) hits(w *worker, e *entity.Entity, way geom.Vec3) {
	by := w.room.ents.ByID(h.owner)
	if by == nil {
		return
	}
	from, to := e.Body.Pos, plus(e.Body.Pos, way)
	if block, ok := w.space.Trace(from, to); ok {
		to = block.At
	}
	share := math.Inf(1)
	w.room.ents.Around(entity.Grow(sweptBox(e.Body.Box(), way), 1, 1, 1), func(o *entity.Entity) bool {
		if o == e || o == by || o.ID == by.Vehicle || o.Vehicle != 0 && (o.Vehicle == by.Vehicle || o.Vehicle == by.ID) || !w.s.hookable(o) || slices.Contains(h.spared, o.ID) {
			return true
		}
		if t, _, ok := entity.Clip(entity.Grow(o.Body.Box(), widestHit, widestHit, widestHit), from, to); ok && t < share {
			h.met.other, share, h.meets = o.ID, t, true
		}
		return true
	})
	if h.meets {
		h.met.hit = entity.Strike{At: geom.Vec3{X: from.X + (to.X-from.X)*share, Y: from.Y + (to.Y-from.Y)*share, Z: from.Z + (to.Z-from.Z)*share}}
	}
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
	if p == nil || h.lain >= bobberLife || r.void(e.Body.Pos.Y) || !s.holdsRod(p, e) {
		s.exit(e, entity.Discarded)
		return
	}
	if h.meets {
		h.meets = false
		s.hook(r, e, h)
	}
	if h.on == 0 && (h.swims || h.phase == biting) && s.in(r, e) {
		s.wait(r, p, e, h)
	}
	on := int32(0)
	if h.on != 0 {
		on = int32(h.on) + 1
	}
	e.SetInt(s.Types.Slot("FishingHook", "DATA_HOOKED_ENTITY"), on)
	e.Set(s.Types.Slot("FishingHook", "DATA_BITING"), h.phase == biting)
}

// hook lets a bobber act on what it ran into.
func (s *Entities) hook(r *room, e *entity.Entity, h *Bobber) {
	x := Impact{Entity: r.ents.ByID(h.met.other), Block: h.met.hit.Block, Face: h.met.hit.Face, At: h.met.hit.At}
	if h.met.other != 0 && x.Entity == nil {
		return
	}
	agreed := s.env.Listener.Striking(e, &x)
	switch {
	case !s.in(r, e) || x.Entity != nil && !s.in(r, x.Entity):
	case !agreed:
		h.spared = append(h.spared, h.met.other)
	case x.Entity != nil:
		h.on, h.nibble = x.Entity.ID, nibble{}
	case s.feeling != nil:
		s.feeling.Strike(r.Level, x.Block, x.Face, x.At, e)
	}
}
