package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Hanging is the logic of item frames and paintings. What one can see of them is only in their metadata.
type Hanging struct {
	At    geom.BlockPos // the block they are in
	Side  geom.Face     // they look to
	Fixed bool          // nobody can change or break the frame
	Odds  float32       // chance that the item of a frame is left when it comes out

	frame bool
	wait  int32 // ticks until it looks for its wall again
	fall  func(*tick.Tick)
}

// Unhanging says what takes something off its wall, in the order of the constants of the plugin API.
type Unhanging uint8

const (
	ByBeing Unhanging = iota
	ByBlast
	ByObstacle
	ByLoss // of what it hung on
	ByNobody
)

// FrameDeed is what a player does with an item frame, in the order of the constants of the plugin API.
type FrameDeed uint8

const (
	FramePlace FrameDeed = iota
	FrameRemove
	FrameTurn
)

// BySomebody is the reason of what a player puts up.
const BySomebody Reason = "DEFAULT"

// hangings are the metadata fields of what hangs, NoSlot where the version has none.
type hangings struct {
	side, item, turns, variant entity.Slot
	sizes                      [][2]float64 // width and height of paintings, by variant
}

const (
	paintings    key.Key = "minecraft:painting_variant"
	hungOut              = 0.46875 // blocks from the middle of its block to the wall
	thin                 = 0.0625
	frameSide            = 0.75
	mapSide              = 1.0
	looksEvery           = 100 // ticks
	frameTurns           = 8
	leavesAt             = 0.15 // blocks in front of the middle where the drops appear
	leavesUnder          = 0.25 // and under a ceiling, after 26.3
	farFromSaved         = 16
)

func (s *Entities) readHangings() {
	t := s.Types
	s.hangings = hangings{
		side: t.Slot("HangingEntity", "DATA_DIRECTION"), item: t.Slot("ItemFrame", "DATA_ITEM"), turns: t.Slot("ItemFrame", "DATA_ROTATION"),
		variant: t.Slot("Painting", "DATA_PAINTING_VARIANT_ID"),
	}
	r := s.data.Reg[paintings]
	if r == nil {
		return
	}
	s.hangings.sizes = make([][2]float64, len(r.Keys))
	for i := range s.hangings.sizes {
		size := &s.hangings.sizes[i]
		*size = [2]float64{1, 1}
		if i < len(r.Values) {
			for side, name := range [...]string{"width", "height"} {
				size[side] = min(max(decimal(r.Values[i], name, 1), 1), 16)
			}
		}
	}
}

// framed returns the item in a frame.
func (s *Entities) framed(e *entity.Entity) item.Stack {
	if slot := s.hangings.item; int(slot) < len(e.Meta) {
		st, _ := e.Meta[slot].(item.Stack)
		return st
	}
	return item.Stack{}
}

func (s *Entities) frameTurned(e *entity.Entity) int32 {
	n, _ := e.Meta[s.hangings.turns].(int32)
	return ((n % frameTurns) + frameTurns) % frameTurns
}

func (s *Entities) loadHanging(e *entity.Entity, c *nbt.Compound) {
	s.dressUp(e)
	h := &Hanging{At: blockAt(e.Body.Pos), Side: geom.South, Odds: float32(decimal(c, "ItemDropChance", 1)), frame: s.Types.Info(e.Type).Is("ItemFrame")}
	h.Fixed, _ = c.Bool("Fixed")
	if side, ok := e.Meta[s.hangings.side].(geom.Face); ok {
		h.Side = side
	} else if _, said := c.Get("Facing"); !said && h.frame {
		h.Side = geom.Down // as the game reads it
	}
	v, _ := c.Get("block_pos")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		p := geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		if between(middle(p), middle(h.At)) < farFromSaved*farFromSaved {
			h.At = p
		}
	}
	e.Logic = h
	s.hang(e, h)
}

func (h *Hanging) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	c.Put("block_pos", []int32{h.At.X, h.At.Y, h.At.Z})
	if !h.frame {
		c.Put("facing", int8(turnsTo(h.Side)))
		if id, ok := e.Meta[s.hangings.variant].(registry.ID); ok {
			c.Put("variant", string(s.data.Reg[paintings].Key(id)))
		}
		return
	}
	c.Put("Facing", int8(h.Side)).Put("ItemRotation", int8(s.frameTurned(e))).Put("ItemDropChance", h.Odds).PutBool("Fixed", h.Fixed)
	c.PutBool("Invisible", e.Flag(s.known.flags, flagInvisible))
	if st := s.framed(e); st.Count > 0 {
		c.Put("Item", s.env.Items.Encode(st)) // one that cannot be read stays as it came
	}
}

// turnsTo counts the quarter turns from south to a side.
func turnsTo(side geom.Face) int {
	return [...]int{geom.South: 0, geom.West: 1, geom.North: 2, geom.East: 3}[side]
}

// spaceOf returns where something hangs and what it takes up there. A frame with a map in it is larger.
func (s *Entities) spaceOf(e *entity.Entity, h *Hanging, side geom.Face, bare bool) (at geom.Vec3, space geom.AABB) {
	at = middle(h.At)
	at.Y += 0.5
	out := facing(side)
	at = plus(at, geom.Vec3{X: out.X * -hungOut, Y: out.Y * -hungOut, Z: out.Z * -hungOut})
	wide, high := frameSide, frameSide
	switch {
	case !h.frame:
		wide, high = 1, 1
		if id, ok := e.Meta[s.hangings.variant].(registry.ID); ok && int(id) < len(s.hangings.sizes) {
			wide, high = s.hangings.sizes[id][0], s.hangings.sizes[id][1]
		}
		// What is an even number of blocks long has its middle on an edge.
		if math.Mod(wide, 2) == 0 {
			left := facing(counterClockwise(side))
			at.X, at.Z = at.X+left.X*0.5, at.Z+left.Z*0.5
		}
		if math.Mod(high, 2) == 0 {
			at.Y += 0.5
		}
	case !bare && s.carries(s.framed(e), "minecraft:map_id"):
		wide, high = mapSide, mapSide
	}
	half := geom.Vec3{X: wide / 2, Y: high / 2, Z: wide / 2}
	switch side {
	case geom.West, geom.East:
		half.X = thin / 2
	case geom.North, geom.South:
		half.Z = thin / 2
	default:
		half.Y = thin / 2
	}
	return at, geom.AABB{Min: geom.Vec3{X: -half.X, Y: -half.Y, Z: -half.Z}, Max: half}
}

func counterClockwise(side geom.Face) geom.Face {
	return [...]geom.Face{geom.Down: geom.Down, geom.Up: geom.Up, geom.North: geom.West, geom.West: geom.South, geom.South: geom.East, geom.East: geom.North}[side]
}

// hang brings the body of something in line with where it hangs.
func (s *Entities) hang(e *entity.Entity, h *Hanging) {
	at, space := s.spaceOf(e, h, h.Side, false)
	look := geom.Rot{}
	switch h.Side {
	case geom.Up:
		look.Pitch = -90
	case geom.Down:
		look.Pitch = 90
	default:
		look.Yaw = float32(turnsTo(h.Side)) * 90
	}
	hold := &entity.Hold{Block: h.At, Space: space}
	edit(e, func(b *entity.Body) { b.Pos, b.Rot, b.HeadYaw, b.Hold = at, look, look.Yaw, hold })
	e.Replace(s.hangings.side, h.Side) // even the same one, so that clients hear of a new place
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		r.ents.Moved(e)
	}
}

// holds reports whether something can hang where it is. What is not loaded counts as if nothing had changed there.
func (s *Entities) holds(r *room, space *entity.Space, e *entity.Entity, h *Hanging) bool {
	if h.Fixed {
		return true
	}
	at, box := s.spaceOf(e, h, h.Side, true)
	box.Min, box.Max = plus(box.Min, at), plus(box.Max, at)
	if space.Stuck(box, entity.Stance{}) || !h.frame && s.data.Version.Data <= version263 && r.ends.Reaches(box) {
		return false
	}
	wall := box
	if h.frame {
		p := beside(h.At, block.Opposite(h.Side))
		wall.Min = middle(p)
		wall.Min.Y += 0.5
		wall.Max = wall.Min
	} else {
		in := facing(h.Side)
		in = geom.Vec3{X: in.X * -0.5, Y: in.Y * -0.5, Z: in.Z * -0.5}
		wall = entity.Grow(geom.AABB{Min: plus(box.Min, in), Max: plus(box.Max, in)}, -boxMargin, -boxMargin, -boxMargin)
	}
	for p := range cellsIn(wall).all() {
		state, ok := r.Blocks.Get(p)
		if !ok {
			continue
		}
		flat := h.frame && h.Side <= geom.Up
		if info := &s.data.States[state]; info.Flags&registry.Solid == 0 && (flat || !isDiode(s.data.Blocks[info.Block].Class)) {
			return false
		}
	}
	free := true
	r.ents.Around(box, func(o *entity.Entity) bool {
		x, ok := o.Logic.(*Hanging)
		if !ok || o == e || x.Side != h.Side && (h.frame || o.Type != e.Type) {
			return true
		}
		if x.frame { // the edge of a map lies over the next frame
			at, bare := s.spaceOf(o, x, x.Side, true)
			free = !entity.Overlap(geom.AABB{Min: plus(bare.Min, at), Max: plus(bare.Max, at)}, box)
			return free
		}
		free = false
		return false
	})
	return free
}

func isDiode(class string) bool { return class == "RepeaterBlock" || class == "ComparatorBlock" }

// WallFor returns the side that a new frame or painting in a block would look to: away from the first wall that carries it, or south.
func (s *Entities) WallFor(l *tick.Level, kind registry.ID, at geom.BlockPos) geom.Face {
	r := s.rooms[l.Index]
	e := s.Types.New(0, entity.UUID{}, kind)
	h := &Hanging{At: at, frame: s.Types.Info(kind).Is("ItemFrame")}
	sides := [...]geom.Face{geom.South, geom.West, geom.North, geom.East, geom.Up, geom.Down}
	for _, side := range sides {
		if h.Side = side; side <= geom.Up && !h.frame {
			break
		}
		if s.holds(r, r.space, e, h) {
			return side
		}
	}
	return geom.South
}

// Rehang lets a frame or painting look to another side, with another variant unless it is None. Without force it stays as it is
// when it could not hang there, and Rehang returns false.
func (s *Entities) Rehang(e *entity.Entity, side geom.Face, variant registry.ID, force bool) bool {
	h, ok := e.Logic.(*Hanging)
	if !ok || side > geom.East || side <= geom.Up && !h.frame {
		return false
	}
	was, before := h.Side, any(nil)
	slot := s.hangings.variant
	if h.frame {
		variant = registry.None
	}
	if variant != registry.None {
		before = e.Meta[slot]
		e.Set(slot, variant)
	}
	h.Side = side
	r := s.roomOf(e)
	if in := r != nil && r.ents.ByID(e.ID) == e; in && !force && !s.holds(r, r.space, e, h) {
		if h.Side = was; variant != registry.None {
			e.Set(slot, before)
		}
		return false
	}
	s.hang(e, h)
	return true
}

// Show changes a field of the metadata that says more than what clients see. It returns false for every other one.
func (s *Entities) Show(e *entity.Entity, slot entity.Slot, v any) bool {
	switch x := e.Logic.(type) {
	case *Hanging:
		switch side, _ := v.(geom.Face); {
		case slot == s.hangings.side:
			return s.Rehang(e, side, registry.None, true)
		case x.frame && slot == s.hangings.item:
			st, _ := v.(item.Stack)
			s.setFramed(e, x, st)
			return true
		case x.frame && slot == s.hangings.turns:
			e.Replace(slot, v)
			s.measured(e, x)
			return true
		case !x.frame && slot == s.hangings.variant:
			e.Replace(slot, v)
			s.hang(e, x)
			return true
		}
	case *Stand:
		if slot == s.stands.flags {
			e.Replace(slot, v)
			s.shape(e, x)
			return true
		}
	case *Mannequin:
		return s.showMannequin(e, x, slot, v)
	case vessel:
		switch h := x.hull(); slot {
		case s.known.cracks:
			h.Damage, _ = v.(float32)
		case s.known.rocking:
			h.rocking, _ = v.(int32)
		case s.known.leaning:
			h.side, _ = v.(int32)
		}
	}
	if s.reacts(e) {
		e.Replace(slot, v)
		if s.spread(e); s.roomOf(e) != nil {
			s.roomOf(e).ents.Moved(e)
		}
		return true
	}
	return false
}

func (s *Entities) setFramed(e *entity.Entity, h *Hanging, st item.Stack) {
	if st.Count <= 0 {
		e.Replace(s.hangings.item, nil)
		if e.Extra != nil {
			e.Extra.Delete("Item")
		}
	} else {
		e.Replace(s.hangings.item, st.WithCount(1))
	}
	s.hang(e, h)
	s.measured(e, h)
	if r := s.roomOf(e); r != nil && r.ents.ByID(e.ID) == e {
		s.framedNow(e)
	}
}

func (s *Entities) framedNow(e *entity.Entity) {
	if s.env.Framed != nil {
		s.env.Framed(e, s.framed(e))
	}
}

// measured lets the comparators behind a frame look again.
func (s *Entities) measured(e *entity.Entity, h *Hanging) {
	if l := s.Level(e); l != nil && s.env.Ground != nil && l.Ents.ByID(e.ID) == e {
		s.env.Ground.Measured(l, h.At)
	}
}

// Signal returns what a comparator reads from the frame in a block that looks to a side, or -1 without exactly one.
func (s *Entities) Signal(l *tick.Level, at geom.BlockPos, side geom.Face) int {
	low := middle(at)
	low.X, low.Z = low.X-0.5, low.Z-0.5
	n, signal := 0, 0
	l.Ents.InBox(geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}, func(e *entity.Entity) bool {
		if h, ok := e.Logic.(*Hanging); ok && h.frame && h.Side == side {
			if n++; s.framed(e).Count > 0 {
				signal = int(s.frameTurned(e)) + 1
			}
		}
		return true
	})
	if n != 1 {
		return -1
	}
	return signal
}

// --- the wall it hangs on -----------------------------------------------------------------------------------------------

func (h *Hanging) bind(s *Entities, l *tick.Level, id entity.ID) {
	if h.wait == 0 {
		h.wait = 1 + int32(id)%s.rooms[l.Index].set.HangingCheck
	}
	h.fall = func(*tick.Tick) { s.comeDown(l, id) }
}

func (h *Hanging) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	if h.wait--; h.wait > 0 {
		return dst
	}
	if h.wait = w.room.set.HangingCheck; e.Body.Pos.Y < float64(w.room.Dim.MinY-voidDepth) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	if !w.s.holds(w.room, w.space, e, h) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: h.fall})
	}
	return dst
}

func (h *Hanging) settle(*Entities, *entity.Entity) {}

// comeDown takes something off a wall that does not carry it any more.
func (s *Entities) comeDown(l *tick.Level, id entity.ID) {
	e := l.Ents.ByID(id)
	if e == nil {
		return
	}
	h, ok := e.Logic.(*Hanging)
	r := s.roomOf(e)
	if !ok || s.holds(r, r.space, e, h) {
		return
	}
	why := ByObstacle
	if state, _ := l.Blocks.Get(h.At); s.data.States[state].Flags&registry.Air != 0 {
		why = ByLoss
	}
	s.unhang(e, h, why, nil)
}

// wrecker says what kind of damage takes something down.
func (s *Entities) wrecker(src Source) Unhanging {
	switch {
	case s.data.Tagged(damageTypes, "minecraft:is_explosion", src.Type):
		return ByBlast
	case src.By != nil:
		return ByBeing
	}
	return ByNobody
}

// unhang takes something down with what it leaves, unless somebody objects.
func (s *Entities) unhang(e *entity.Entity, h *Hanging, why Unhanging, by *entity.Entity) bool {
	if !s.env.Listener.Unhanging(e, by, why) || !alive(e) {
		return false
	}
	l := s.Level(e)
	left := s.framed(e)
	s.exit(e, entity.Killed)
	if s.env.Ground != nil && h.frame {
		s.env.Ground.Measured(l, h.At)
	}
	if h.frame {
		s.noiseBy(e, noise.BlockChange, by)
	}
	drops := s.rule(l, "minecraft:entity_drops")
	name := s.Types.Info(e.Type).Key
	if h.frame || drops {
		s.sound(l, e.Body.Pos, "minecraft:entity."+name[len("minecraft:"):]+".break", sourceNeutral, 1, 1)
	}
	if p, ok := s.playerOf(by); !drops || ok && p.Abilities.Instabuild {
		return true
	}
	s.leaveBefore(l, e, h, s.one(name))
	if h.frame {
		s.leaveFramed(l, e, h, left)
	}
	return true
}

// unmoved are the classes of beings that stay where they are, whatever pushes them.
var unmoved = [...]string{"AreaEffectCloud", "Interaction", "OminousItemSpawner"}

// Dislodge takes something off its wall that a piston or a lid pushes. It returns false for everything that has to move instead.
func (s *Entities) Dislodge(e *entity.Entity) bool {
	switch x := e.Logic.(type) {
	case *Player:
		return x.Mode == Spectator
	case *Hanging:
		if !x.Fixed && s.unhang(e, x, ByLoss, nil) {
			s.noise(e, noise.Die)
		}
	case *Knot:
		s.exit(e, entity.Killed)
	case *Cushion:
		if s.breakCushion(e, ByLoss, nil, nil) {
			s.noise(e, noise.Die)
		}
	default:
		return slices.Contains(unmoved[:], s.Types.Info(e.Type).Class)
	}
	return true
}

func (s *Entities) leaveFramed(l *tick.Level, e *entity.Entity, h *Hanging, st item.Stack) {
	if st.Count > 0 && s.rand.Float32() < h.Odds {
		s.leaveBefore(l, e, h, st)
	}
}

// leaveBefore drops something in front of a wall.
func (s *Entities) leaveBefore(l *tick.Level, e *entity.Entity, h *Hanging, st item.Stack) {
	if st.Count <= 0 {
		return
	}
	out := facing(h.Side)
	at := plus(e.Body.Pos, geom.Vec3{X: out.X * leavesAt, Z: out.Z * leavesAt})
	if h.Side == geom.Down && s.data.Version.Data > version263 {
		at.Y -= leavesUnder
	}
	s.shed(e, l, at, s.hopping(), st)
}

// --- what players and others do with them -------------------------------------------------------------------------------

// spares reports whether a mob is to blame that may not change the world.
func (s *Entities) spares(l *tick.Level, by *entity.Entity) bool {
	if by == nil {
		return false
	}
	_, mob := by.Logic.(*Mob)
	return mob && !s.rule(l, "minecraft:mob_griefing")
}

func (s *Entities) hurtHanging(e *entity.Entity, h *Hanging, src Source, amount float32) bool {
	about := s.hurtOf(src.Type)
	p, _ := s.playerOf(src.By)
	lasts, _ := e.Extra.Bool("Invulnerable")
	if (lasts || h.Fixed) && !about.ignoresInvulnerable && (p == nil || !p.Abilities.Instabuild) || p != nil && p.Mode == Spectator || s.spares(s.Level(e), src.By) {
		return false
	}
	blast := s.data.Tagged(damageTypes, "minecraft:is_explosion", src.Type)
	st := s.framed(e)
	if blast || st.Count <= 0 {
		why := ByNobody
		by := src.By
		if by == nil {
			by = src.Direct
		}
		if blast {
			why = ByBlast
		} else if by != nil {
			why = ByBeing
		}
		if !s.unhang(e, h, why, by) {
			return false
		}
		s.broken(e, by)
		return true
	}
	hit, was := Hit{Source: src, Amount: amount}, st
	if !s.env.Listener.Hurting(e, &hit) || !alive(e) || p != nil && !s.env.Listener.Framing(p, e, &st, FrameRemove) || !alive(e) || !item.Equal(s.framed(e), was) {
		return false
	}
	s.setFramed(e, h, item.Stack{})
	s.play(e, s.frameSound(e, "remove_item"), 1, 1, true)
	s.noiseBy(e, noise.BlockChange, src.By)
	if l := s.Level(e); s.rule(l, "minecraft:entity_drops") && (p == nil || !p.Abilities.Instabuild) {
		s.leaveFramed(l, e, h, st)
	}
	return true
}

func (s *Entities) frameSound(e *entity.Entity, what key.Key) key.Key {
	return "minecraft:entity." + s.Types.Info(e.Type).Key[len("minecraft:"):] + "." + what
}

// useFrame puts what a player holds into a frame, or turns what is in it.
func (s *Entities) useFrame(p *Player, e *entity.Entity, h *Hanging, off bool) bool {
	if h.Fixed || !h.frame {
		return false
	}
	r, slot, now := s.roomOf(e), p.slot(off), s.framed(e)
	if now.Count > 0 {
		was := now
		if !s.env.Listener.Framing(p, e, &now, FrameTurn) || !s.in(r, e) || s.framed(e) != was {
			return false
		}
		if now != was {
			s.setFramed(e, h, now)
		}
		s.play(e, s.frameSound(e, "rotate_item"), 1, 1, true)
		e.Set(s.hangings.turns, (s.frameTurned(e)+1)%frameTurns)
		s.measured(e, h)
		s.noiseBy(e, noise.BlockChange, p.Entity)
		return true
	}
	st := p.Inventory.Get(slot)
	if st.Count <= 0 {
		return false
	}
	one := st.WithCount(1)
	if !s.env.Listener.Framing(p, e, &one, FramePlace) || !s.in(r, e) || !s.in(r, p.Entity) || p.Dead() || p.Inventory.Get(slot) != st || s.framed(e).Count > 0 {
		return false
	}
	p.use(slot, st) // before anybody hears of it
	s.setFramed(e, h, one)
	if one.Count > 0 {
		s.play(e, s.frameSound(e, "add_item"), 1, 1, true)
		s.noiseBy(e, noise.BlockChange, p.Entity)
	}
	return true
}

// putUp lets a player hang a frame or painting on the side of a block. It returns false when nothing happens.
func (s *Entities) putUp(p *Player, slot int, off bool, kind registry.ID, st item.Stack, on geom.BlockPos, side geom.Face) bool {
	r, at := s.roomOf(p.Entity), beside(on, side)
	frame := s.Types.Info(kind).Is("ItemFrame")
	if !frame && side <= geom.Up || at.Y < r.Dim.MinY || at.Y >= r.Dim.MinY+r.Dim.Height() || !r.ends.Holds(at) {
		return false
	}
	c := nbt.NewCompound().Put("block_pos", []int32{at.X, at.Y, at.Z})
	if frame {
		c.Put("Facing", int8(side))
	} else {
		c.Put("facing", int8(turnsTo(side)))
		if own, _ := s.component(st, "minecraft:painting/variant"); own != nil {
			c.Put("variant", own)
		}
	}
	e := s.unpack(s.roomOf(p.Entity), kind, st, middle(at), c)
	if e == nil {
		return false
	}
	h := e.Logic.(*Hanging)
	if h.At, h.Side = at, side; !frame && e.Meta[s.hangings.variant] == nil {
		s.choosePainting(r, e, h)
	}
	s.hang(e, h)
	e.Dim = r.Dim.Key
	may := func() bool {
		return s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == st && s.holds(r, r.space, e, h)
	}
	if !may() || !s.env.Listener.Placing(p, e, on, side, off, st) || !may() || !s.bring(&price{p, slot, st}, e, r.Level, BySomebody) {
		return false
	}
	name := s.Types.Info(kind).Key
	s.sound(r.Level, e.Body.Pos, "minecraft:entity."+name[len("minecraft:"):]+".place", sourceNeutral, 1, 1)
	s.noiseBy(e, noise.Place, p.Entity)
	return true
}

// choosePainting picks one of the largest paintings that fit.
func (s *Entities) choosePainting(r *room, e *entity.Entity, h *Hanging) {
	var fit []registry.ID
	most := 0.0
	for _, id := range s.data.TagsOf(paintings)["minecraft:placeable"] {
		if int(id) >= len(s.hangings.sizes) {
			continue
		}
		size := s.hangings.sizes[id]
		area := size[0] * size[1]
		if area < most {
			continue
		}
		if e.Set(s.hangings.variant, id); !s.holds(r, r.space, e, h) {
			continue
		}
		if area > most {
			most, fit = area, fit[:0]
		}
		fit = append(fit, id)
	}
	e.Set(s.hangings.variant, nil)
	if len(fit) > 0 {
		e.Set(s.hangings.variant, fit[s.rand.IntN(len(fit))])
	}
}

// unpack makes the entity that an item turns into, with the data that the item has for it. It is in no level yet.
func (s *Entities) unpack(r *room, kind registry.ID, st item.Stack, at geom.Vec3, c *nbt.Compound) *entity.Entity {
	name := s.Types.Info(kind).Key
	own, _ := s.component(st, "minecraft:entity_data")
	if data, ok := own.(*nbt.Compound); ok {
		if id, _ := data.String("id"); key.Full(id) == name {
			for part, v := range r.harmless(data).All() {
				if _, taken := c.Get(part); !taken && part != "UUID" && part != passengers {
					c.Put(part, v)
				}
			}
		}
	}
	if called, _ := s.component(st, "minecraft:custom_name"); called != nil {
		c.Put("CustomName", called)
	}
	c.Put("id", string(name)).Put("Pos", doubles(at))
	e, err := s.Load(c.Clone())
	if err != nil {
		s.warn(err)
		return nil
	}
	return e
}
