package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Eye is the logic of an eye of ender on its way.
type Eye struct {
	To    *geom.Vec3 // where it flies, nil for one that stays where it is
	Life  int32      // ticks since it was thrown
	Drops bool       // it can be picked up in the end

	ends func(*tick.Tick)
}

const (
	eyeItem   key.Key = "minecraft:ender_eye"
	eyeEntity key.Key = "minecraft:eye_of_ender"
	eyeClass          = "EyeOfEnder"
	eyeGoals  key.Key = "minecraft:eye_of_ender_located" // a tag of structures

	eyeLasts   = 80 // ticks
	eyeBreaks  = 5  // one of so many
	eyeFar     = 12 // blocks that one gets
	eyeUp      = 8  // blocks it rises when its goal is farther away than that
	eyeGain    = 0.0025
	eyeNear    = 0.8 // of its speed is left close to its goal
	eyeLift    = 0.015
	savedLife  = "life"
	savedDrops = "surviveAfterDeath"
	savedGoal  = "target_location"
)

func (s *Entities) loadEye(e *entity.Entity, c *nbt.Compound) {
	x := &Eye{Life: number(c, savedLife, 0)}
	drops, said := c.Bool(savedDrops)
	x.Drops = drops || !said
	if to, ok := vector(c, savedGoal); ok {
		x.To = &to
	}
	e.Logic = x
	st := s.savedStack(c, "Item")
	if st.Count <= 0 {
		st = s.one(eyeItem)
	}
	e.Set(s.Types.Slot(eyeClass, "DATA_ITEM_STACK"), st)
}

func (x *Eye) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	if st, ok := e.Meta[s.Types.Slot(eyeClass, "DATA_ITEM_STACK")].(item.Stack); ok && st.Count > 0 {
		c.Put("Item", s.env.Items.Encode(st))
	}
	c.Put(savedLife, x.Life).PutBool(savedDrops, x.Drops).Delete(savedGoal)
	if x.To != nil {
		c.Put(savedGoal, doubles(*x.To))
	}
}

func (x *Eye) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.ends = func(*tick.Tick) { s.eyeEnds(l, id) }
}

func (x *Eye) act(_ *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	b := &e.Next
	e.Next = e.Body
	b.Pos = plus(b.Pos, b.Vel)
	if x.To != nil {
		d := geom.Vec3{X: x.To.X - b.Pos.X, Z: x.To.Z - b.Pos.Z}
		far, was := math.Hypot(d.X, d.Z), math.Hypot(b.Vel.X, b.Vel.Z)
		pace, up := was+(far-was)*eyeGain, -1.0
		if e.Body.Pos.Y < x.To.Y {
			up = 1
		}
		if far < 1 {
			pace, b.Vel.Y = pace*eyeNear, b.Vel.Y*eyeNear
		}
		b.Vel = geom.Vec3{X: d.X * pace / max(far, tiny), Y: b.Vel.Y + (up-b.Vel.Y)*eyeLift, Z: d.Z * pace / max(far, tiny)}
	}
	dst = append(dst, moved(e))
	if x.Life++; x.Life > eyeLasts {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.ends})
	}
	return dst
}

func (*Eye) settle(*Entities, *entity.Entity) {}

// eyeEnds lets an eye fall down or break.
func (s *Entities) eyeEnds(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if !alive(e) {
		return
	}
	x, ok := e.Logic.(*Eye)
	if !ok || x.Life <= eyeLasts {
		return
	}
	st, _ := e.Meta[s.Types.Slot(eyeClass, "DATA_ITEM_STACK")].(item.Stack)
	s.play(e, "minecraft:entity.ender_eye.death", 1, 1, true)
	s.exit(e, entity.Discarded)
	if x.Drops {
		s.DropItem(l, e.Body.Pos, geom.Vec3{}, st, 0)
	} else {
		s.happen(l, blockAt(e.Body.Pos), "PARTICLES_EYE_OF_ENDER_DEATH", 0)
	}
}

// PointEye sends an eye towards a place. It only shows the way to one that is far. fresh lets its time begin again.
func (s *Entities) PointEye(e *entity.Entity, to geom.Vec3, fresh bool) bool {
	x, ok := e.Logic.(*Eye)
	if !ok {
		return false
	}
	at := e.Body.Pos
	if far := math.Hypot(to.X-at.X, to.Z-at.Z); far > eyeFar {
		to = geom.Vec3{X: at.X + (to.X-at.X)/far*eyeFar, Y: at.Y + eyeUp, Z: at.Z + (to.Z-at.Z)/far*eyeFar}
	}
	if x.To = &to; fresh {
		x.Life, x.Drops = 0, s.rand.IntN(eyeBreaks) > 0
	}
	return true
}

// throwEye asks for the nearest stronghold and lets an eye fly there as soon as that is known.
func (s *Entities) throwEye(p *Player, off bool, st item.Stack) bool {
	kind := s.Types.ID(eyeEntity)
	if kind == registry.None || s.env.Seek == nil || p.seeks {
		return false
	}
	r, eyes, way := s.roomOf(p.Entity), p.Body.Pos, direction(p.Body.Rot)
	eyes.Y += float64(s.eye(p.Entity))
	reach := p.Value(s.known.blockReach)
	if hit, ok := r.space.Trace(eyes, plus(eyes, overlay(way, reach, reach, reach))); ok {
		if state, _ := r.Blocks.Get(hit.Block); s.data.BlockOf(state).Class == "EndPortalFrameBlock" {
			return false
		}
	}
	p.seeks = true
	s.env.Seek(r.Level, blockAt(p.Body.Pos), eyeGoals, func(to *geom.BlockPos) {
		p.seeks = false
		slot := p.slot(off)
		if to != nil && s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == st {
			s.launchEye(p, slot, kind, st, *to)
		}
	})
	return true
}

func (s *Entities) launchEye(p *Player, slot int, kind registry.ID, st item.Stack, to geom.BlockPos) {
	e := s.Types.New(s.NewID(), s.newUUID(), kind)
	e.Extra = nbt.NewCompound()
	e.Body.Pos = p.Body.Pos
	e.Body.Pos.Y += float64(p.Body.Size.Height) / 2
	e.Next = e.Body
	s.loadEye(e, nbt.NewCompound().Put("Item", s.env.Items.Encode(st.WithCount(1))))
	s.PointEye(e, geom.Vec3{X: float64(to.X), Y: float64(to.Y), Z: float64(to.Z)}, true)
	if !s.bring(&price{p, slot, st}, e, s.Level(p.Entity), ByDefault) {
		return
	}
	s.noise(p.Entity, noise.Shoot)
	way := math.Hypot(float64(to.X)-p.Body.Pos.X, float64(to.Z)-p.Body.Pos.Z)
	s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:used_ender_eye", Number: feat.Num(way)})
	s.play(p.Entity, "minecraft:entity.ender_eye.launch", 1, 0.33+s.rand.Float32()*0.17, true)
}
