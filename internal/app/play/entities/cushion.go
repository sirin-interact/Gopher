package entities

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Cushion is the logic of cushions, on which one player can sit. Their color is only in their metadata.
type Cushion struct {
	At geom.BlockPos // the block they are in

	wait int32 // ticks until it looks for its ground again
	fire int32 // ticks in flames
	fall func(*tick.Tick)
}

const (
	cushionClass = "Cushion"
	cushionBurns = 40       // ticks in flames or lava after which one is gone
	cushionSlack = 1.0 / 64 // blocks between a cushion and its ground
	usualColor   = "white"
)

func (s *Entities) loadCushion(e *entity.Entity, c *nbt.Compound) {
	x := &Cushion{At: blockAt(e.Body.Pos)}
	v, _ := c.Get("block_pos")
	if at, ok := v.([]int32); ok && len(at) == 3 {
		p := geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		if between(middle(p), middle(x.At)) < farFromSaved*farFromSaved {
			x.At = p
		}
	}
	e.Logic = x
	s.dressUp(e)
}

func (x *Cushion) save(s *Entities, e *entity.Entity, c *nbt.Compound) {
	color, _ := e.Meta[s.Types.Slot(cushionClass, "DATA_COLOR")].(uint8)
	c.Put("block_pos", []int32{x.At.X, x.At.Y, x.At.Z}).Put("color", s.dye(color))
}

// colored reads the name of a color.
func colored(s *Entities, v any) any {
	name, _ := v.(string)
	if i := slices.IndexFunc(s.data.Enums["DyeColor"], func(color string) bool { return strings.EqualFold(color, name) }); i > 0 {
		return uint8(i)
	}
	return nil
}

func uncolored(s *Entities, v any) any {
	names := s.data.Enums["DyeColor"]
	if i, ok := v.(uint8); ok && int(i) < len(names) {
		return strings.ToLower(names[i])
	}
	return nil
}

func (x *Cushion) bind(s *Entities, l *tick.Level, id entity.ID) {
	x.wait = 1 + int32(id)%s.rooms[l.Index].set.HangingCheck
	x.fall = func(*tick.Tick) {
		e := l.Ents.ByID(id)
		if !alive(e) {
			return
		}
		why := ByNobody
		if x.fire < cushionBurns {
			why = ByLoss
		}
		if !s.breakCushion(e, why, nil, nil) {
			x.fire = 0
		}
	}
}

func (x *Cushion) act(w *worker, e *entity.Entity, dst []tick.Intent) []tick.Intent {
	state, _ := w.room.Blocks.Get(blockAt(e.Body.Pos))
	info := &w.s.data.States[state]
	if t := &w.s.touches[info.Block]; t.kind == flame || info.Fluid != 0 && !w.s.data.Tagged("minecraft:fluid", "minecraft:water", w.s.data.Fluids[info.Fluid].Fluid) {
		if x.fire++; x.fire >= cushionBurns {
			return append(dst, tick.Intent{Kind: tick.Custom, Do: x.fall})
		}
	} else {
		x.fire = 0
	}
	if x.wait--; x.wait > 0 {
		return dst
	}
	if x.wait = w.room.set.HangingCheck; e.Body.Pos.Y < float64(w.room.Dim.MinY-voidDepth) {
		return append(dst, removeLater(e.ID, LostInVoid))
	}
	if !w.s.lies(w.room, &e.Body) {
		dst = append(dst, tick.Intent{Kind: tick.Custom, Do: x.fall})
	}
	return dst
}

func (*Cushion) settle(*Entities, *entity.Entity) {}

// softShape is what holds a cushion in a block, and whether that is not what one sees there.
func (s *Entities) softShape(state registry.State) (boxes []geom.AABB, hollow bool) {
	info := &s.data.States[state]
	if s.data.Tagged(blocks, "minecraft:cushion_uses_collision_shape", info.Block) {
		return s.data.Shapes[info.Collision], true
	}
	return s.data.Shapes[info.Outline], false
}

// lies reports whether a cushion is at the height of something below it or beside it, and not with its whole height where one would suffocate.
// What is not loaded counts as ground.
func (s *Entities) lies(r *room, b *entity.Body) bool {
	in := blockAt(b.Pos)
	chokes := func(p geom.BlockPos) bool {
		state, ok := r.Blocks.Get(p)
		return ok && s.data.States[state].Flags&registry.Suffocates != 0
	}
	if chokes(in) && chokes(blockAt(geom.Vec3{X: b.Pos.X, Y: b.Box().Max.Y - wallMargin, Z: b.Pos.Z})) {
		return false
	}
	for _, p := range [...]geom.BlockPos{in, beside(in, geom.Down)} {
		state, loaded := r.Blocks.Get(p)
		if !loaded {
			return true
		}
		boxes, _ := s.softShape(state)
		under := moveBox(b.Box(), overlay(p.Corner(), -1, -1, -1))
		if slices.ContainsFunc(boxes, func(box geom.AABB) bool {
			return box.Min.Y <= under.Min.Y && box.Max.Y >= under.Min.Y-cushionSlack && box.Min.X < under.Max.X && box.Max.X > under.Min.X && box.Min.Z < under.Max.Z && box.Max.Z > under.Min.Z
		}) {
			return true
		}
	}
	return false
}

// heightOf returns how high in a block a cushion gets by a click on top of it. Into hollow ones that is as far as its player can look.
func (s *Entities) heightOf(p *Player, on geom.BlockPos, side geom.Face, cursor [3]float32) (high float64, ok bool) {
	r, at := s.roomOf(p.Entity), geom.Vec3{X: float64(cursor[0]), Y: float64(cursor[1]), Z: float64(cursor[2])}
	for _, v := range [...]float64{at.X, at.Y, at.Z} {
		if !(v >= 0 && v <= 1) { // also for what is no number
			return 0, false
		}
	}
	state, _ := r.Blocks.Get(on)
	if _, hollow := s.softShape(state); hollow {
		eye := p.Body.Pos
		eye.Y += float64(s.eye(p.Entity))
		if hit, met := r.space.Trace(eye, plus(on.Corner(), at)); met {
			return hit.At.Y - float64(on.Y), hit.Block == on && hit.Face == geom.Up
		}
	}
	for _, b := range s.data.Shapes[s.data.States[state].Collision] {
		if b.Min.X <= 0 && b.Min.Z <= 0 && b.Max.X >= 1 && b.Max.Z >= 1 && b.Min.Y < at.Y && b.Max.Y > at.Y+cushionSlack {
			return 1, side == geom.Up && b.Max.Y == 1 // the game refuses this, which only clients that are not its own say
		}
	}
	return at.Y, side == geom.Up
}

// putCushion lets a player put a cushion on top of a block, as high as it clicks there.
func (s *Entities) putCushion(p *Player, slot int, off bool, st item.Stack, on geom.BlockPos, side geom.Face, cursor [3]float32) bool {
	kind := s.Types.ID("minecraft:cushion")
	if kind == registry.None {
		return false
	}
	high, ok := s.heightOf(p, on, side, cursor)
	if !ok {
		return false
	}
	r, spot := s.roomOf(p.Entity), middle(on)
	spot.Y = float64(on.Y) + high
	at := blockAt(spot)
	color := usualColor
	if own, ok := s.part(st, cushionPart).(string); ok {
		color = own
	}
	e := s.unpack(r, kind, st, spot, nbt.NewCompound().Put("block_pos", []int32{at.X, at.Y, at.Z}).Put("color", color))
	if e == nil || !s.lies(r, &e.Body) {
		return false
	}
	may := func() bool {
		free := true
		r.ents.InBox(entity.Grow(e.Body.Box(), -boxMargin, -boxMargin, -boxMargin), func(o *entity.Entity) bool {
			_, other := o.Logic.(*Cushion)
			free = !other
			return free
		})
		return free && s.in(r, p.Entity) && !p.Dead() && p.Inventory.Get(slot) == st
	}
	e.Dim = r.Dim.Key
	if !may() || !s.env.Listener.Setting(p, e, on, side, off) || !may() || !s.bring(&price{p, slot, st}, e, r.Level, ByDefault) {
		return false
	}
	s.play(e, "minecraft:entity.cushion.place", 1, 1, true)
	s.noise(e, noise.Place)
	return true
}

// sitDown lets a player use a cushion.
func (s *Entities) sitDown(p *Player, e *entity.Entity, t Touch) bool {
	if t.Sneaks || len(e.Riders) > 0 || !s.Mount(p.Entity, e) {
		return false
	}
	s.play(e, "minecraft:entity.cushion.sit", 1, 1, true)
	return true
}

func (s *Entities) hurtCushion(e *entity.Entity, src Source, amount float32) bool {
	about := s.hurtOf(src.Type)
	p, _ := s.playerOf(src.By)
	lasts, _ := e.Extra.Bool("Invulnerable")
	if lasts && !about.ignoresInvulnerable && (p == nil || !p.Abilities.Instabuild) || p != nil && !p.Abilities.MayBuild || s.spares(s.Level(e), src.By) {
		return false
	}
	h := Hit{Source: src, Amount: amount}
	if !s.env.Listener.Hurting(e, &h) || !alive(e) {
		return false
	}
	return s.breakCushion(e, s.wrecker(src), src.By, p)
}

// breakCushion breaks a cushion, which leaves itself, unless somebody objects. p is the player who does it, or nil.
func (s *Entities) breakCushion(e *entity.Entity, why Unhanging, by *entity.Entity, p *Player) bool {
	if !s.env.Listener.Unhanging(e, by, why) || !alive(e) {
		return false
	}
	l, at := s.Level(e), e.Body.Pos
	color, _ := e.Meta[s.Types.Slot(cushionClass, "DATA_COLOR")].(uint8)
	st := s.one(key.Key("minecraft:" + s.dye(color) + "_cushion"))
	if name, _ := e.Meta[s.known.customName].(*text.Text); name != nil && st.Count > 0 {
		st = s.env.Items.With(st, s.data.ID(components, "minecraft:custom_name"), name.Value)
	}
	s.play(e, "minecraft:entity.cushion.break", 1, 1, true)
	s.exit(e, entity.Killed)
	if s.rule(l, "minecraft:entity_drops") && (p == nil || !p.Abilities.Instabuild) {
		s.DropItem(l, at, s.hopping(), st, pickedAfter)
	}
	return true
}
