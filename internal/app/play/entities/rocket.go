package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// rocket is what only firework rockets have.
type rocket struct {
	life, lasts int32 // ticks it has flown, and after how many it explodes
	aimed       bool  // it flies straight on instead of up
	blocked     bool  // something was in its way to the side in the last tick
	grip        geom.Vec3
	pulls       entity.ID
}

const (
	rocketItem  key.Key = "minecraft:firework_rocket"
	rocketClass         = "FireworkRocketEntity"
	savedRocket         = "FireworksItem"

	rocketSide  = 1.15 // it gets faster to the sides, unless something is in the way
	rocketRise  = 0.04
	rocketStart = 0.05
	rocketShake = 0.002297
	stageTicks  = 10 // for each gunpowder, and one more

	bangReach  = 5.0
	bangDamage = 5 // and two points for each star
	starDamage = 2

	rocketForce  = 1.6 // of a crossbow that shoots rockets
	rocketWear   = 3
	rocketOffset = 0.15
)

func (s *Entities) isRocket(kind registry.ID) bool { return s.Types.Info(kind).Class == rocketClass }

// rocketLife returns how long a rocket flies.
func (s *Entities) rocketLife(st item.Stack) int32 {
	return stageTicks*(1+max(number(s.compoundPart(st, rocketPart), "flight_duration", 0), 0)) + s.rand.Int32N(6) + s.rand.Int32N(7)
}

func (s *Entities) newRocket(st item.Stack) *rocket {
	return &rocket{lasts: s.rocketLife(st), aimed: true}
}

func (x *Projectile) loadRocket(s *Entities, c *nbt.Compound) {
	r := s.newRocket(x.Item)
	r.life, r.lasts = number(c, "Life", 0), number(c, "LifeTime", r.lasts)
	r.aimed, _ = c.Bool("ShotAtAngle")
	x.rocket = r
}

func (r *rocket) save(s *Entities, x *Projectile, c *nbt.Compound) {
	c.Put("Life", r.life).Put("LifeTime", r.lasts).PutBool("ShotAtAngle", r.aimed)
	if x.Item.Count > 0 {
		c.Put(savedRocket, s.env.Items.Encode(x.Item))
	}
}

// soar moves a rocket. One that pulls somebody along stays with it.
func (x *Projectile) soar(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b, r := &e.Next, x.rocket
	before := len(x.deeds)
	if o := w.room.ents.ByID(r.pulls); r.pulls != 0 {
		if o == nil {
			return append(dst, removeLater(e.ID, Despawned))
		}
		b.Pos, b.Vel = o.Body.Pos, geom.Vec3{}
		if p, ok := o.Logic.(*Player); ok {
			b.Vel = p.went
		}
	} else {
		if _, ok := w.room.Blocks.Get(blockAt(plus(b.Pos, b.Vel))); !ok || !x.glides(w, e, b) {
			e.Next, x.deeds = e.Body, x.deeds[:before]
			return dst // it waits for the chunk
		}
		x.fades()
		f := w.s.feel(w.space, newWay(b.Size, e.Body.Pos, b.Pos, b.Vel), 0)
		if dst = x.heats(w, e, &f, dst); f.noticed {
			dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.passes})
		}
		if f.strung {
			dst = append(dst, w.flies(e, b.Vel))
		}
		r.grip = f.grip
		x.struck = x.struck[:0]
	}
	if r.life++; r.life > r.lasts || r.life == 1 || len(x.deeds) > before {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.work})
	}
	return dst
}

// glides moves a rocket along what is in its way, which never takes its speed. It fails while blocks are missing.
func (x *Projectile) glides(w *worker, e *entity.Entity, b *entity.Body) bool {
	r, im := x.rocket, w.space.Immerse(b, 0)
	im.Push(&b.Vel, w.room.fastLava, false)
	if !r.aimed {
		if !r.blocked {
			b.Vel.X, b.Vel.Z = b.Vel.X*rocketSide, b.Vel.Z*rocketSide
		}
		b.Vel.Y += rocketRise
	}
	x.turn(b, b.Vel)
	line, before := *b, len(x.deeds)
	if x.fly(w, e, &line, b.Vel); len(x.deeds) > before && x.deeds[len(x.deeds)-1].other != 0 {
		b.Pos = line.Pos // somebody stops it
		return true
	}
	speed, way := b.Vel, b.Vel
	if r.grip != (geom.Vec3{}) {
		way = geom.Vec3{X: way.X * r.grip.X, Y: way.Y * r.grip.Y, Z: way.Z * r.grip.Z}
	}
	c, ok := w.space.MoveBy(b, way, &entity.Traits{Stance: entity.Stance{By: e}})
	b.Vel, r.blocked = speed, c.X || c.Z
	return ok
}

// ignites lets a rocket do in this tick what others notice.
func (s *Entities) ignites(e *entity.Entity, x *Projectile) {
	r := s.roomOf(e)
	if x.rocket.life == 1 {
		s.sound(r.Level, e.Body.Pos, "minecraft:entity.firework_rocket.launch", sourceAmbient, 3, 1)
	}
	for i := 0; i < len(x.deeds) && s.in(r, e); i++ {
		s.rocketMeets(r, e, x, x.deeds[i])
	}
	if x.deeds = x.deeds[:0]; alive(e) && x.rocket.life > x.rocket.lasts {
		s.bang(e, x)
	}
}

// rocketMeets is what a rocket does to something in its way.
func (s *Entities) rocketMeets(r *room, e *entity.Entity, x *Projectile, d impact) {
	h := Impact{Block: d.hit.Block, Face: d.hit.Face, At: d.hit.At}
	if d.other != 0 {
		if h.Entity = r.ents.ByID(d.other); h.Entity == nil {
			return
		}
	}
	if !s.env.Listener.Striking(e, &h) || !s.in(r, e) {
		return
	}
	if h.Entity != nil {
		if edit(e, func(b *entity.Body) { b.Vel = d.speed }); s.dodges(h.Entity, e, x) {
			return
		}
	}
	if h.Entity == nil && s.feeling != nil {
		if s.feeling.Strike(r.Level, h.Block, h.Face, h.At, e); !s.in(r, e) {
			return
		}
	}
	if h.Entity != nil || s.stars(x.Item) > 0 {
		s.bang(e, x)
	}
}

// stars returns how many explosions a rocket has.
func (s *Entities) stars(st item.Stack) int {
	return first(s.compoundPart(st, rocketPart).List("explosions")).Len()
}

// bang is the end of a rocket. Clients draw its stars.
func (s *Entities) bang(e *entity.Entity, x *Projectile) {
	if !s.env.Listener.Blasting(e) || !alive(e) {
		if alive(e) {
			s.exitAs(e, entity.Discarded, Exploded)
		}
		return
	}
	s.show(e, &out.EntityStatus{ID: int32(e.ID), Code: s.known.fireworks})
	if n := s.stars(x.Item); n > 0 {
		s.singe(e, x, float32(bangDamage+starDamage*n))
	}
	if alive(e) {
		s.exitAs(e, entity.Discarded, Exploded)
	}
}

func (s *Entities) singe(e *entity.Entity, x *Projectile, most float32) {
	r, at := s.roomOf(e), e.Body.Pos
	src := Source{Type: s.Damage("minecraft:fireworks").Type, By: s.shooterOf(e, x), Direct: e}
	pulled := r.ents.ByID(x.rocket.pulls)
	if alive(pulled) {
		s.Hurt(pulled, src, most)
	}
	var near []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), bangReach, bangReach, bangReach), func(o *entity.Entity) bool {
		if LivingOf(o) != nil && o != pulled && between(o.Body.Pos, at) <= bangReach*bangReach {
			near = append(near, o)
		}
		return true
	})
	for _, o := range near {
		if !s.in(r, o) || !s.in(r, e) {
			continue
		}
		for _, share := range [...]float64{0, 0.5} {
			to := o.Body.Pos
			to.Y += float64(o.Body.Size.Height) * share
			if _, blocked := r.space.Trace(at, to); !blocked {
				far := math.Sqrt(between(o.Body.Pos, at))
				s.Hurt(o, src, most*float32(math.Sqrt((bangReach-far)/bangReach)))
				break
			}
		}
	}
}

// pull lets a rocket carry a player along who glides. It returns false when nobody glides, or somebody objects.
func (s *Entities) pull(p *Player, off bool, st item.Stack) bool {
	if !p.Flag(s.known.flags, flagGliding) {
		return false
	}
	e := s.rocketAt(st, p.Body.Pos)
	if e == nil {
		return false
	}
	x, uses, slot := e.Logic.(*Projectile), true, p.slot(off)
	x.shooter, x.Owner, x.rocket.pulls, e.Dim = p.ID, p.UUID, p.ID, p.Dim
	e.SetInt(s.Types.Slot(rocketClass, "DATA_ATTACHED_TO_TARGET"), int32(p.ID))
	if !s.env.Listener.Boosting(p, e, st, off, &uses) || !alive(p.Entity) || !s.env.Listener.Launching(e, p.Entity) || !alive(e) || p.gone() {
		return false
	}
	r := s.roomOf(p.Entity)
	for _, t := range slices.Clone(r.tied) {
		if t.holder == p.Entity {
			s.snapLead(r, t.e, ByRocket)
		}
	}
	if p.gone() || !s.in(r, p.Entity) || uses && !p.use(slot, st) {
		return false
	}
	s.enter(e, r.Level)
	return true
}

// Fasten lets a rocket pull somebody along when x is the number of a being and s the field for it.
func (s *Entities) Fasten(e *entity.Entity, slot entity.Slot, x any) {
	p, ok := e.Logic.(*Projectile)
	if bits, isFlags := x.(int8); ok && isFlags && p.flight.arrow {
		switch slot {
		case s.known.arrowFlags:
			p.Crit = uint8(bits)&arrowCrit != 0
		case s.Types.Slot("AbstractArrow", "PIERCE_LEVEL"):
			p.Pierce = bits
		}
	}
	if id, isID := x.(int32); ok && p.rocket != nil && slot == s.Types.Slot(rocketClass, "DATA_ATTACHED_TO_TARGET") {
		if p.rocket.pulls = 0; isID {
			p.rocket.pulls = entity.ID(id)
		}
	}
}

// rocketAt makes a rocket that is about to rise.
func (s *Entities) rocketAt(st item.Stack, at geom.Vec3) *entity.Entity {
	kind := s.Types.ID(rocketItem)
	if kind == registry.None {
		return nil
	}
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	x := &Projectile{Item: st.WithCount(1), flight: s.flights[kind], dice: dice(s.rand.Uint64()), rocket: s.newRocket(st)}
	x.rocket.aimed, e.Logic = false, x
	shake := func() float64 { return (s.rand.Float64() - s.rand.Float64()) * rocketShake }
	e.Body.Pos, e.Body.Vel = bounded(at), geom.Vec3{X: shake(), Y: rocketStart, Z: shake()}
	e.Next = e.Body
	s.wrap(e, x)
	return e
}

// setOff lets a player start a rocket from the side of a block.
func (s *Entities) setOff(p *Player, slot int, st item.Stack, at geom.Vec3, side geom.Face) bool {
	if p.Flag(s.known.flags, flagGliding) {
		return false
	}
	way := facing(side)
	e := s.rocketAt(st, plus(at, overlay(way, rocketOffset, rocketOffset, rocketOffset)))
	if e == nil {
		return false
	}
	x, thrown := e.Logic.(*Projectile), Throw{Item: st, Uses: true}
	x.shooter, x.Owner, e.Dim = p.ID, p.UUID, p.Dim
	if !s.env.Listener.Throwing(p, e, &thrown) || !s.env.Listener.Launching(e, p.Entity) || !alive(e) || p.gone() || thrown.Uses && !p.use(slot, st) {
		return false
	}
	s.enter(e, s.Level(p.Entity))
	return true
}
