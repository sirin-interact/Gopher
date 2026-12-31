package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	shulkerPlain    = 16 // number of the color of those without one
	shulkerPeek     = 30 // percent that it opens to look around
	shulkerOpen     = 100
	shulkerArmor    = 20            // points of a closed one
	shulkerOdds     = 40            // one of so many times that it thinks about it, it opens
	shulkerLooks    = 3             // most seconds that it looks around
	shulkerPace     = float32(0.05) // share of its way that the lid gets on in a tick
	shulkerFirst    = 20            // ticks until its first shot
	shulkerPause    = 20            // ticks between two shots, at least
	shulkerSteps    = 10            // more of them, each a pause of its own
	shulkerStep     = 10            // ticks
	shulkerTries    = 5
	shulkerSide     = 8 // blocks on each axis that it teleports
	shulkerFlees    = 4 // one of so many hits below half of its health makes it leave
	shulkerNear     = 8 // blocks in which others keep it from doubling
	shulkerCrowd    = 0.2
	shulkerPatience = 20 // ticks until it tries again after somebody did not let it go

	shulkerCover key.Key = "minecraft:covered"
	shulkerBars  key.Key = "minecraft:shulker_does_not_teleport_to"
)

func shulkerKind() *species {
	return &species{
		hunts: []goal{strikesBack(1, true), huntsPlayers(2, nil)}, goals: []goal{shulkerShoots(4), shulkerPeeks(7)}, act: shulkerHolds,
		voice: "shulker", loud: 1, calls: 80, worth: 5, prowls: true, nature: func() nature { return &Shulker{Color: shulkerPlain} },
		hooks: hooks{moves: shulkerSits, stays: func(*Mob) bool { return true }, wards: shulkerWards, wounded: shulkerWounded, sound: shulkerVoice, eludes: true},
	}
}

// Shulker is what only shulkers have.
type Shulker struct {
	Face  geom.Face // the side of its block that it holds on to
	Peek  int8      // percent that its lid opens
	Color int8

	opened float32 // share that the lid is open, which follows Peek
	ticks  int32   // until it closes, or shoots
	wait   int32   // until it may try to teleport again
	flees  bool
	splits bool // and leaves another one behind
}

func (x *Shulker) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Face = geom.Face(min(max(number(c, "AttachFace", 0), 0), int32(geom.East)))
	x.Peek = int8(min(max(number(c, "Peek", 0), 0), shulkerOpen))
	x.Color = int8(min(max(number(c, "Color", shulkerPlain), 0), shulkerPlain))
}

func (x *Shulker) save(_ *Entities, c *nbt.Compound) {
	note(c, "AttachFace", int8(x.Face), x.Face == geom.Down)
	note(c, "Peek", x.Peek, x.Peek == 0)
	note(c, "Color", x.Color, x.Color == shulkerPlain)
}

func (x *Shulker) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Shulker", "DATA_ATTACH_FACE_ID", x.Face)
	s.mark(e, "Shulker", "DATA_PEEK_ID", x.Peek)
	s.mark(e, "Shulker", "DATA_COLOR_ID", x.Color)
	m := e.Logic.(*Mob)
	if x.Peek == 0 {
		m.Modify(s.known.armor, out.Modifier{Key: shulkerCover, Amount: shulkerArmor, Op: addValue}, true)
	} else {
		m.Unmodify(s.known.armor, shulkerCover)
	}
	x.resize(s, e)
}

// resize makes the box as long as the lid is open, away from the wall.
func (x *Shulker) resize(s *Entities, e *entity.Entity) {
	h := entity.Hold{Block: blockAt(e.Body.Pos), Space: shulkerSpace(geom.Vec3{}, x.Face, 0, shulkerLength(x.opened))}
	if was := e.Body.Hold; was != nil && *was == h {
		return
	}
	edit(e, func(b *entity.Body) { b.Hold = &h })
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		r.ents.Moved(e)
	}
}

// shulkerLength returns the blocks that a shulker takes up from its wall on: 1 when it is closed, 2 when it is open.
func shulkerLength(opened float32) float64 { return 1 + (1-math.Cos(math.Pi*float64(opened)))/2 }

// shulkerSpace returns what is between two distances from the wall of a shulker that stands at some place.
func shulkerSpace(at geom.Vec3, wall geom.Face, from, to float64) geom.AABB {
	low := plus(at, geom.Vec3{X: -0.5, Z: -0.5})
	b := geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}
	switch wall {
	case geom.Down:
		b.Min.Y, b.Max.Y = low.Y+from, low.Y+to
	case geom.Up:
		b.Min.Y, b.Max.Y = low.Y+1-to, low.Y+1-from
	case geom.North:
		b.Min.Z, b.Max.Z = low.Z+from, low.Z+to
	case geom.South:
		b.Min.Z, b.Max.Z = low.Z+1-to, low.Z+1-from
	case geom.West:
		b.Min.X, b.Max.X = low.X+from, low.X+to
	default:
		b.Min.X, b.Max.X = low.X+1-to, low.X+1-from
	}
	return b
}

func isShulker(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return false
	}
	_, ok = m.Nature.(*Shulker)
	return ok
}

// shulkerFits reports whether a shulker can hold on to a side of a place and open there.
func (s *Entities) shulkerFits(r *room, sp *entity.Space, e *entity.Entity, p geom.BlockPos, side geom.Face) bool {
	own, here := r.Blocks.Get(p)
	wall, there := r.Blocks.Get(beside(p, side))
	if !here || !there || s.data.States[own].Flags&registry.Air == 0 || s.data.States[wall].Sturdy>>(3*uint(block.Opposite(side)))&1 == 0 {
		return false
	}
	box := entity.Grow(shulkerSpace(middle(p), side, 0, shulkerLength(1)), -boxMargin, -boxMargin, -boxMargin)
	if !sp.Free(box, entity.Stance{}) {
		return false
	}
	free := true
	r.ents.Around(box, func(o *entity.Entity) bool {
		_, boat := o.Logic.(*Boat)
		free = o == e || !boat && !isShulker(o)
		return free
	})
	return free
}

// shulkerGrip finds a side of a place that a shulker can hold on to. Not all of them are good for one that has just come.
func (s *Entities) shulkerGrip(r *room, sp *entity.Space, e *entity.Entity, p geom.BlockPos, comes bool) (geom.Face, bool) {
	for side := geom.Down; side <= geom.East; side++ {
		if !s.shulkerFits(r, sp, e, p, side) {
			continue
		}
		wall, _ := r.Blocks.Get(beside(p, side))
		if !comes || !s.data.Tagged(blocks, shulkerBars, s.data.States[wall].Block) {
			return side, true
		}
	}
	return geom.Down, false
}

// shulkerHolds is what shulkers do besides their goals: they move their lid, and leave when nothing holds them any more.
func shulkerHolds(t *thought) {
	x, s := t.m.Nature.(*Shulker), t.w.s
	if goal := float32(x.Peek) / shulkerOpen; x.opened != goal {
		t.plan(deed{do: shulkerStretches, n: x.opened})
		x.opened = min(max(goal, x.opened-shulkerPace), x.opened+shulkerPace)
	}
	if x.wait > 0 {
		x.wait--
		return
	}
	if x.flees {
		t.shulkerLeaves(x)
		return
	}
	at := blockAt(t.b.Pos)
	if t.e.Vehicle != 0 || s.shulkerFits(t.w.room, t.w.space, t.e, at, x.Face) || !t.shulkerKnows(at) {
		return
	}
	if side, ok := s.shulkerGrip(t.w.room, t.w.space, t.e, at, false); ok {
		x.Face = side
		t.plan(deed{do: shulkerShows})
		return
	}
	t.shulkerLeaves(x)
}

// shulkerKnows reports whether all blocks next to a place are loaded.
func (t *thought) shulkerKnows(p geom.BlockPos) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if _, ok := t.w.room.Blocks.Get(beside(p, side)); !ok {
			return false
		}
	}
	return true
}

// shulkerLeaves looks for another place close by, where a shulker can teleport to.
func (t *thought) shulkerLeaves(x *Shulker) {
	m, s, r, here := &t.m.mind, t.w.s, t.w.room, blockAt(t.b.Pos)
	jump := deed{do: shulkerJumps}
	if x.splits {
		jump.n = 1
	}
	x.flees, x.splits = false, false
	for range shulkerTries {
		p := geom.BlockPos{X: here.X + m.dice.spread(shulkerSide), Y: here.Y + m.dice.spread(shulkerSide), Z: here.Z + m.dice.spread(shulkerSide)}
		if _, ok := s.shulkerGrip(r, t.w.space, t.e, p, true); ok && p.Y > r.Dim.MinY {
			jump.at = middle(p)
			t.plan(jump)
			return
		}
	}
}

func shulkerJumps(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r, from := m.Nature.(*Shulker), s.roomOf(e), e.Body.Pos
	side, ok := s.shulkerGrip(r, r.space, e, blockAt(d.at), true)
	if !ok {
		return
	}
	there := s.Teleport(e, Place{Level: r.Level, Pos: d.at, Rot: e.Body.Rot}, byItself)
	if there == nil {
		x.wait = shulkerPatience
		return
	}
	was := x.Face
	x.Face = side
	x.show(s, there)
	s.play(there, "minecraft:entity.shulker.teleport", 1, 1, true)
	s.noise(there, noise.Teleport)
	s.happen(r.Level, blockAt(from), "PARTICLES_SHULKER_TELEPORT", 0)
	if d.n > 0 {
		s.shulkerDoubles(r.Level, there, x.Color, from, was)
	}
}

// shulkerDoubles lets another shulker appear where one was, unless there are many around.
func (s *Entities) shulkerDoubles(l *tick.Level, e *entity.Entity, color int8, at geom.Vec3, side geom.Face) {
	others := 0.0
	l.Ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(at), shulkerNear, shulkerNear, shulkerNear), func(o *entity.Entity) bool {
		if o != e && isShulker(o) {
			others++
		}
		return true
	})
	if s.rand.Float64() >= 1-others*shulkerCrowd {
		return
	}
	child := s.newMob(e.Type, at)
	x := child.Logic.(*Mob).Nature.(*Shulker)
	x.Color, x.Face = color, side
	s.finish(child, l, Bred)
	if child.Dim = l.Dim.Key; s.env.Listener.Doubling(e, child) && alive(child) {
		s.appear(child, l, Bred)
	}
}

// shulkerSits keeps a shulker in the middle of its block. It is a moves hook.
func shulkerSits(t *thought, _ gait) bool {
	b, at := t.b, blockAt(t.b.Pos)
	b.Pos, b.Vel, b.Rot.Yaw, b.OnGround = middle(at), geom.Vec3{}, 0, false
	if b.Hold != nil && b.Hold.Block != at {
		b.Hold = &entity.Hold{Block: at, Space: b.Hold.Space}
	}
	return true
}

func shulkerShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.show(s, e) }

func shulkerOpens(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, to, sound := m.Nature.(*Shulker), int8(d.n), key.Key("minecraft:entity.shulker.open")
	if x.Peek == to {
		return
	}
	if x.Peek = to; to == 0 {
		sound = "minecraft:entity.shulker.close"
	}
	x.show(s, e)
	s.play(e, sound, 1, 1, true)
}

// shulkerStretches follows the lid of a shulker, which pushes away what is in front of it.
func shulkerStretches(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r := m.Nature.(*Shulker), s.roomOf(e)
	x.resize(s, e)
	was, now := shulkerLength(d.n), shulkerLength(x.opened)
	if now <= was {
		return
	}
	var pushed []*entity.Entity
	r.ents.InBox(shulkerSpace(e.Body.Pos, x.Face, was, now), func(o *entity.Entity) bool {
		// The client of a player does this itself.
		if o != e && !isPlayer(o) && !isShulker(o) && o.Vehicle == 0 && o.Body.Hold == nil && o.Body.Size != (entity.Size{}) {
			pushed = append(pushed, o)
		}
		return true
	})
	way := overlay(facing(block.Opposite(x.Face)), now-was, now-was, now-was)
	for _, o := range pushed {
		b := o.Body
		if _, ok := r.space.MoveBy(&b, way, &entity.Traits{}); ok {
			edit(o, func(to *entity.Body) { to.Pos = b.Pos })
			r.ents.Moved(o)
		}
	}
}

func shulkerHunts(t *thought) bool { return t.prey() != nil && t.w.room.difficulty != peaceful }

// shulkerPeeks opens the lid of a shulker for some seconds now and then.
func shulkerPeeks(rank int8) goal {
	return goal{name: "shulker_peek", rank: rank, begin: func(t *thought) bool {
		if shulkerHunts(t) || t.m.mind.dice.below(shulkerOdds) != 0 {
			return false
		}
		t.m.Nature.(*Shulker).ticks = perSecond * (1 + t.m.mind.dice.below(shulkerLooks))
		t.plan(deed{do: shulkerOpens, n: shulkerPeek})
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Shulker)
		x.ticks -= 2
		return x.ticks > 0 && !shulkerHunts(t)
	}, end: func(t *thought) {
		if !shulkerHunts(t) {
			t.plan(deed{do: shulkerOpens})
		}
	}}
}

// shulkerShoots makes a shulker open and shoot at its target.
func shulkerShoots(rank int8) goal {
	return goal{name: "shulker_attack", rank: rank, uses: looks, each: true, begin: func(t *thought) bool {
		if !shulkerHunts(t) {
			return false
		}
		t.m.Nature.(*Shulker).ticks = shulkerFirst
		t.plan(deed{do: shulkerOpens, n: shulkerOpen})
		return true
	}, stay: shulkerHunts, run: func(t *thought) {
		x, o := t.m.Nature.(*Shulker), t.prey()
		if o == nil {
			return
		}
		t.lookAtEntity(o, 180)
		if x.ticks--; x.ticks <= 0 {
			x.ticks = shulkerPause + shulkerStep*t.m.mind.dice.below(shulkerSteps)
			t.plan(deed{do: shulkerFires, other: o.ID})
		}
	}, end: func(t *thought) { t.plan(deed{do: shulkerOpens}) }}
}

// shulkerWards lets arrows do nothing to a closed shulker.
func shulkerWards(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
	return m.Nature.(*Shulker).Peek == 0 && h.Direct != nil && s.Types.Info(h.Direct.Type).Is("AbstractArrow")
}

func shulkerWounded(s *Entities, _ *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Shulker)
	switch {
	case float64(m.Health) < m.Value(s.known.maxHealth)/2 && s.rand.IntN(shulkerFlees) == 0:
		x.flees = true
	case x.Peek > 0 && h.Direct != nil && s.Types.Info(h.Direct.Type).Class == "ShulkerBullet":
		x.flees, x.splits = true, true
	}
}

func shulkerVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "hurt" && m.Nature.(*Shulker).Peek == 0 {
		sound = "hurt_closed"
	}
	return key.Key("minecraft:entity.shulker." + sound), 1, 1
}
