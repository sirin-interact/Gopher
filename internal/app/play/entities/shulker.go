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
	shulkerOdds     = 20            // one of so many times that it thinks about it, it opens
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
	shulkerSees     = 8  // blocks to a player that it only looks at now and then
	shulkerPatience = 20 // ticks until it tries again after somebody did not let it go
	shulkerWidest   = 3  // blocks, whatever its scale is

	shulkerCover key.Key = "minecraft:covered"
	shulkerBars  key.Key = "minecraft:shulker_does_not_teleport_to"
)

// shulkerKind has shulkers that hunt monsters only for a team.
func shulkerKind(monsters *[]registry.ID) *species {
	return &species{
		hunts: []goal{strikesBack(1, true), huntsPlayers(2, nil), huntsAny(3, huntOdds, monsters, func(t *thought, _ *entity.Entity, _ *Mob) bool { return t.w.s.team(t.e) != "" })}, act: shulkerHolds,
		goals: []goal{watches(1, shulkerSees), shulkerShoots(4), shulkerPeeks(7), glances(8)},
		voice: "shulker", loud: 1, calls: 120, worth: 5, prowls: true, nature: func() nature { return &Shulker{Color: shulkerPlain} },
		hooks: hooks{moves: shulkerSits, stays: func(*Mob) bool { return true }, wards: shulkerWards, recoils: shulkerWounded, sound: shulkerVoice, eludes: true},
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
}

func (x *Shulker) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Face = geom.Face(min(max(number(c, "AttachFace", 0), 0), int32(geom.East)))
	x.Peek = int8(min(max(number(c, "Peek", 0), 0), shulkerOpen))
	x.Color = int8(min(max(number(c, "Color", shulkerPlain), 0), shulkerPlain))
}

func (x *Shulker) save(_ *Entities, c *nbt.Compound) {
	c.Put("AttachFace", int8(x.Face)).Put("Peek", x.Peek)
	note(c, "Color", x.Color, x.Color == shulkerPlain)
}

func (x *Shulker) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Shulker)
	x.Face, x.Peek, x.Color = f.Face, f.Peek, f.Color
}

func (x *Shulker) show(s *Entities, e *entity.Entity) {
	if s.roomOf(e) == nil && e.Vehicle == 0 { // it comes in the middle of a block
		edit(e, func(b *entity.Body) { b.Pos = middle(blockAt(b.Pos)) })
	}
	s.mark(e, "Shulker", "DATA_ATTACH_FACE_ID", x.Face)
	s.mark(e, "Shulker", "DATA_PEEK_ID", x.Peek)
	s.mark(e, "Shulker", "DATA_COLOR_ID", x.Color)
	x.resize(s, e)
}

// resize makes the box as long as the lid is open, away from the wall.
func (x *Shulker) resize(s *Entities, e *entity.Entity) {
	h := entity.Hold{Block: blockAt(e.Body.Pos), Space: shulkerSpace(geom.Vec3{}, x.Face, float64(s.factor(e)), 0, shulkerLength(x.opened))}
	if was := e.Body.Hold; was != nil && *was == h {
		return
	}
	edit(e, func(b *entity.Body) { b.Hold = &h })
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		r.ents.Moved(e)
	}
}

// shulkerLength returns how much a shulker takes up from its wall on, as a share of its width: 1 when it is closed, 2 when it is open.
func shulkerLength(opened float32) float64 { return 1 + (1-math.Cos(math.Pi*float64(opened)))/2 }

// shulkerSpace returns what is between two shares of the width of a shulker, seen from its wall. It stands at some place.
func shulkerSpace(at geom.Vec3, wall geom.Face, width, from, to float64) geom.AABB {
	low := plus(at, geom.Vec3{X: -width / 2, Z: -width / 2})
	b := geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: width, Y: width, Z: width})}
	from, to = from*width, to*width
	switch wall {
	case geom.Down:
		b.Min.Y, b.Max.Y = low.Y+from, low.Y+to
	case geom.Up:
		b.Min.Y, b.Max.Y = low.Y+width-to, low.Y+width-from
	case geom.North:
		b.Min.Z, b.Max.Z = low.Z+from, low.Z+to
	case geom.South:
		b.Min.Z, b.Max.Z = low.Z+width-to, low.Z+width-from
	case geom.West:
		b.Min.X, b.Max.X = low.X+from, low.X+to
	default:
		b.Min.X, b.Max.X = low.X+width-to, low.X+width-from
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

// livesInShell reports whether something is a shulker that is not dying.
func livesInShell(e *entity.Entity) bool { return isShulker(e) && !LivingOf(e).Dead() }

// shulkerFits reports whether a shulker can hold on to a side of a place and open there.
func (s *Entities) shulkerFits(r *room, sp *entity.Space, e *entity.Entity, p geom.BlockPos, side geom.Face) bool {
	own, here := r.Blocks.Get(p)
	wall, there := r.Blocks.Get(beside(p, side))
	if !here || !there || s.data.States[own].Flags&registry.Air == 0 || s.data.States[wall].Sturdy>>(3*uint(block.Opposite(side)))&1 == 0 {
		return false
	}
	box := entity.Grow(shulkerSpace(middle(p), side, float64(s.factor(e)), 0, shulkerLength(1)), -boxMargin, -boxMargin, -boxMargin)
	if !sp.Free(box, entity.Stance{}) {
		return false
	}
	free := true
	r.ents.Around(box, func(o *entity.Entity) bool {
		_, boat := o.Logic.(*Boat)
		free = o == e || !boat && !livesInShell(o)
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
	at := blockAt(t.b.Pos)
	if t.e.Vehicle != 0 || s.shulkerFits(t.w.room, t.w.space, t.e, at, x.Face) || !t.shulkerKnows(at) {
		return
	}
	if side, ok := s.shulkerGrip(t.w.room, t.w.space, t.e, at, false); ok {
		x.Face = side
		t.plan(deed{do: showsItself})
		return
	}
	if p, side, ok := s.shulkerSeeks(t.w.room, t.w.space, t.e, at, t.m.mind.dice.spread); ok {
		t.plan(deed{do: shulkerJumps, at: middle(p), n: float32(side)})
	}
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

// shulkerSeeks looks for another place close by, where a shulker can teleport to. spread returns a number from -n to n.
func (s *Entities) shulkerSeeks(r *room, sp *entity.Space, e *entity.Entity, here geom.BlockPos, spread func(n int32) int32) (geom.BlockPos, geom.Face, bool) {
	for range shulkerTries {
		p := geom.BlockPos{X: here.X + spread(shulkerSide), Y: here.Y + spread(shulkerSide), Z: here.Z + spread(shulkerSide)}
		if side, ok := s.shulkerGrip(r, sp, e, p, true); ok && p.Y > r.Dim.MinY {
			return p, side, true
		}
	}
	return geom.BlockPos{}, geom.Down, false
}

func shulkerJumps(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if r, p, side := s.roomOf(e), blockAt(d.at), geom.Face(d.n); s.shulkerFits(r, r.space, e, p, side) {
		s.shulkerLeaves(e, m, p, side)
	}
}

// shulkerLeaves teleports a shulker, which shuts its lid without a sound and forgets whom it hunts. It returns what stands there then, nil
// when somebody objects.
func (s *Entities) shulkerLeaves(e *entity.Entity, m *Mob, p geom.BlockPos, side geom.Face) *entity.Entity {
	x, r, from := m.Nature.(*Shulker), s.roomOf(e), e.Body.Pos
	there := s.Teleport(e, Place{Level: r.Level, Pos: middle(p), Rot: e.Body.Rot}, byItself)
	if there == nil {
		x.wait = shulkerPatience
		return nil
	}
	if x.Face, x.Peek = side, 0; there.Meta[s.known.silent] != true {
		s.sound(r.Level, from, "minecraft:entity.shulker.teleport", s.sourceOf(there), 1, 1)
	}
	x.show(s, there)
	if m.mind.target != 0 {
		m.mind.target = 0
		forgetsTarget(s, there, m, nil)
	}
	s.noise(there, noise.Teleport)
	s.happen(r.Level, blockAt(from), "PARTICLES_SHULKER_TELEPORT", shulkerTrail(blockAt(from), p))
	return there
}

// shulkerTrail tells clients where to draw the particles between two places.
func shulkerTrail(from, to geom.BlockPos) int32 {
	return (to.X-from.X+shulkerSide)<<16 | (to.Y-from.Y+shulkerSide)<<8 | (to.Z - from.Z + shulkerSide)
}

// shulkerDoubles lets another shulker appear where one was, unless there are many around.
func (s *Entities) shulkerDoubles(l *tick.Level, e *entity.Entity, color int8, at geom.Vec3, side geom.Face) {
	others := 0.0
	l.Ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(at), shulkerNear, shulkerNear, shulkerNear), func(o *entity.Entity) bool {
		if o != e && livesInShell(o) {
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

func shulkerOpens(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, to, sound := m.Nature.(*Shulker), int8(d.n), key.Key("minecraft:entity.shulker.open")
	if x.Peek = to; to == 0 {
		sound = "minecraft:entity.shulker.close"
		m.Modify(s.known.armor, out.Modifier{Key: shulkerCover, Amount: shulkerArmor, Op: addValue}, false)
	} else {
		m.Unmodify(s.known.armor, shulkerCover)
	}
	x.show(s, e)
	s.play(e, sound, 1, 1, true)
}

// shulkerStretches follows the lid of a shulker, which pushes away what is in front of it.
func shulkerStretches(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, r := m.Nature.(*Shulker), s.roomOf(e)
	x.resize(s, e)
	was, now, width := shulkerLength(d.n), shulkerLength(x.opened), float64(s.factor(e))
	if now <= was {
		return
	}
	var pushed []*entity.Entity
	r.ents.InBox(shulkerSpace(e.Body.Pos, x.Face, width, was, now), func(o *entity.Entity) bool {
		// The client of a player does this itself.
		if o != e && !isPlayer(o) && !isShulker(o) && o.Vehicle == 0 && o.Body.Hold == nil && o.Body.Size != (entity.Size{}) {
			pushed = append(pushed, o)
		}
		return true
	})
	far := (now - was) * width
	way := overlay(facing(block.Opposite(x.Face)), far, far, far)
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

func shulkerWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x, splits := m.Nature.(*Shulker), false
	switch {
	case m.Still || h.vain:
		return
	case float64(m.Health) < m.Value(s.known.maxHealth)/2 && s.rand.IntN(shulkerFlees) == 0:
	case x.Peek > 0 && h.Direct != nil && s.Types.Info(h.Direct.Type).Class == "ShulkerBullet":
		splits = true
	default:
		return
	}
	r, from, face := s.roomOf(e), e.Body.Pos, x.Face
	spread := func(n int32) int32 { return s.rand.Int32N(2*n+1) - n }
	if p, side, ok := s.shulkerSeeks(r, r.space, e, blockAt(from), spread); ok {
		if there := s.shulkerLeaves(e, m, p, side); there != nil && splits {
			s.shulkerDoubles(r.Level, there, x.Color, from, face)
		}
	}
}

// shulkerVoice lets a closed shulker sound different when it is hurt. It never calls.
func shulkerVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if m.Nature.(*Shulker).Peek == 0 {
		switch sound {
		case "ambient":
			return "", 0, 0
		case "hurt":
			sound = "hurt_closed"
		}
	}
	return key.Key("minecraft:entity.shulker." + sound), 1, 1
}
