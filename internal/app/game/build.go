package game

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	extraReach   = 1  // blocks beyond the range that the client keeps to
	effectReach  = 64 // blocks within which others see a block break
	soundReach   = 16
	blockSounds  = 4 // among the sound sources
	fastDigging  = 30.0
	slowDigging  = 100.0 // for blocks that need a tool
	airborneDrag = 5.0
	nearlyDone   = 0.7 // of the work, at which a client that is a little ahead is believed
	digCost      = 0.005
)

// builder digs and places blocks that look the same wherever they stand and need nothing around them.
type builder struct {
	tool, blockReach registry.ID
	broken           registry.LevelEvent
	roll             loot.Context
	drops            []item.Stack
}

// digging is the block a player works on.
type digging struct {
	at       geom.BlockPos
	state    registry.State
	since    uint64
	working  bool
	finished bool // on the side of the client
}

func (b *builder) prepare(g *Game) (err error) {
	b.tool, b.blockReach = g.data.ID("minecraft:data_component_type", "minecraft:tool"), g.data.ID("minecraft:attribute", "minecraft:block_interaction_range")
	if b.tool == registry.None || b.blockReach == registry.None {
		return errors.New("the version data has no tools or no reach")
	}
	b.roll.Rand = g.rand
	b.broken, err = g.data.LevelEvent("PARTICLES_AND_SOUND_DESTROY_BLOCK")
	return err
}

// thisTick is for the input phase, which comes before the simulation counts the tick.
func (g *Game) thisTick() uint64 { return g.now + 1 }

func center(p geom.BlockPos) geom.Vec3 {
	return geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.5, Z: float64(p.Z) + 0.5}
}

// canReach measures from the eyes to the nearest point of the block.
func (g *Game) canReach(p *person, at geom.BlockPos) bool {
	b := &p.body.Body
	_, eye := g.entities.Types.Size(p.body.Type, b.Pose, false)
	gap := func(v float64, low int32) float64 { return max(float64(low)-v, v-float64(low)-1, 0) }
	x, y, z := gap(b.Pos.X, at.X), gap(b.Pos.Y+float64(eye), at.Y), gap(b.Pos.Z, at.Z)
	reach := p.body.Value(g.blockReach) + extraReach
	return x*x+y*y+z*z < reach*reach
}

func (g *Game) isAir(s registry.State) bool { return g.data.States[s].Flags&registry.Air != 0 }

func (g *Game) hasTool(p *person) bool { return g.items.Has(p.screen.Inv.Get(p.body.Held), g.tool) }

func (g *Game) dig(p *person, m in.Dig) {
	switch m.Action {
	case in.DropOne, in.DropStack:
		p.screen.DropHeld(m.Action == in.DropStack)
	case in.SwapHands:
		p.screen.SwapHands()
	case in.StartDig:
		g.startDigging(p, m.Pos)
	case in.AbortDig:
		p.digging = digging{}
	case in.FinishDig:
		if p.digging.working && p.digging.at == m.Pos {
			p.digging.finished = true
			g.finishDigging(p, g.thisTick())
		}
	}
}

func (g *Game) startDigging(p *person, at geom.BlockPos) {
	p.digging = digging{}
	l := p.session.Level()
	state, ok := l.Blocks.Get(at)
	if !ok || g.isAir(state) || !p.body.Abilities.MayBuild || !g.canReach(p, at) {
		return
	}
	switch hardness := g.data.States[state].Hardness; {
	case p.body.Abilities.Instabuild:
		g.breakBlock(l, at, nil, p)
	case hardness < 0:
	case g.workOn(p, state) >= 1:
		g.breakBlock(l, at, p, p)
	default:
		p.digging = digging{at: at, state: state, since: g.thisTick(), working: true}
	}
}

// workOn returns the part of a block that the bare hand breaks in a tick.
func (g *Game) workOn(p *person, state registry.State) float64 {
	info := &g.data.States[state]
	if info.Hardness <= 0 {
		return 1
	}
	work := 1 / float64(info.Hardness) / fastDigging
	if info.Flags&registry.NeedsTool != 0 {
		work = 1 / float64(info.Hardness) / slowDigging
	}
	if !p.body.Body.OnGround {
		work /= airborneDrag
	}
	return work
}

// finishDigging breaks the block once the work is done. How fast tools are is up to the client for now.
func (g *Game) finishDigging(p *person, now uint64) {
	d := p.digging
	if !d.finished {
		return
	}
	l := p.session.Level()
	if state, ok := l.Blocks.Get(d.at); !ok || state != d.state || !p.alive() || !g.canReach(p, d.at) {
		p.digging = digging{}
		return
	}
	if g.hasTool(p) || float64(now-d.since+1)*g.workOn(p, d.state) >= nearlyDone {
		p.digging = digging{}
		g.breakBlock(l, d.at, p, p)
	}
}

// breakBlock removes a block. For a digger it gives what the hand of the digger gets out of it. by sees the effects already.
func (g *Game) breakBlock(l *tick.Level, at geom.BlockPos, digger, by *person) bool {
	old, ok := l.Blocks.Get(at)
	if !ok || g.isAir(old) {
		return false
	}
	content := g.contentOf(l, at)
	if _, ok := g.setBlock(l, at, 0, nil); !ok {
		return false
	}
	var except entity.ID
	if by != nil {
		except = by.body.ID
	}
	g.publisher.Nearby(l, center(at), effectReach, except, &out.WorldEvent{Code: g.broken, Pos: at, Data: int32(old)})
	for _, s := range content {
		g.entities.Pop(l, at, s)
	}
	if digger == nil {
		return true
	}
	digger.body.Tire(digCost)
	if g.data.States[old].Flags&registry.NeedsTool == 0 || g.hasTool(digger) {
		g.drop(l, at, old, digger.screen.Inv.Get(digger.body.Held))
	}
	return true
}

func (g *Game) drop(l *tick.Level, at geom.BlockPos, old registry.State, tool item.Stack) {
	table := g.data.BlockOf(old).Loot
	if table == "" {
		return
	}
	var err error
	g.roll.State, g.roll.Tool, g.roll.At, g.roll.World = &old, tool, at, terrain{l}
	if g.drops, err = g.loot.Roll(g.drops[:0], table, &g.roll); err != nil {
		g.log.Warnf("Not all items of %s could be dropped: %v", table, err)
	}
	for _, s := range g.drops {
		g.entities.Pop(l, at, s)
	}
	clear(g.drops)
}

// terrain answers what loot asks about a place.
type terrain struct{ *tick.Level }

func (t terrain) Block(p geom.BlockPos) (registry.State, bool) { return t.Blocks.Get(p) }

func (t terrain) Biome(p geom.BlockPos) registry.ID {
	if c := t.Blocks.Column(p.Chunk()); c != nil {
		return registry.ID(c.Biome(p.X, p.Y, p.Z))
	}
	return registry.None
}

// contentOf returns the items inside of a block, such as a chest.
func (g *Game) contentOf(l *tick.Level, at geom.BlockPos) (content []item.Stack) {
	c := l.Blocks.Column(at.Chunk())
	if c == nil {
		return nil
	}
	e := c.Entity(at)
	if e == nil {
		return nil
	}
	list, _ := e.Extra.List("Items")
	for i := range list.Len() {
		if saved, ok := list.Items[i].(*nbt.Compound); ok {
			if s, err := g.items.Decode(saved); err == nil && !s.Empty() {
				content = append(content, s)
			}
		}
	}
	return content
}

// setBlock changes a block together with its data. The rest of the old data goes when the kind of block changes.
func (g *Game) setBlock(l *tick.Level, at geom.BlockPos, state registry.State, data *nbt.Compound) (changed, ok bool) {
	old, ok := l.Blocks.Set(at, state)
	if !ok {
		return false, false
	}
	c, was, is := l.Blocks.Column(at.Chunk()), g.data.BlockOf(old), g.data.BlockOf(state)
	if was != is && c.RemoveEntity(at) != nil {
		changed = true
	}
	if is.Entity != registry.None && (data != nil || c.Entity(at) == nil) {
		if data == nil {
			data = nbt.NewCompound()
		}
		c.PutEntity(&world.BlockEntity{Type: is.Entity, Pos: at, Extra: data})
		changed = true
	}
	return changed || old != state, true
}

func beside(p geom.BlockPos, f geom.Face) geom.BlockPos {
	switch f {
	case geom.Down:
		p.Y--
	case geom.Up:
		p.Y++
	case geom.North:
		p.Z--
	case geom.South:
		p.Z++
	case geom.West:
		p.X--
	case geom.East:
		p.X++
	}
	return p
}

// stateFor returns how a block stands after it was placed against a face. Blocks that depend on more are left alone.
func stateFor(b *registry.Block, f geom.Face) (registry.State, bool) {
	state := b.Default
	for _, p := range b.Props {
		switch p.Name {
		case "snowy":
		case "axis":
			axis := [...]string{"y", "y", "z", "z", "x", "x"}[f]
			turned, ok := b.With(state, "axis", axis)
			if !ok {
				return 0, false
			}
			state = turned
		default:
			return 0, false
		}
	}
	return state, true
}

func (g *Game) place(p *person, m in.UseOn) {
	slot := p.body.Held
	if m.Off {
		slot = inventory.Offhand
	}
	held := p.screen.Inv.Get(slot)
	if held.Empty() || p.Spectator() {
		return
	}
	block := g.data.Items[held.Item].Block
	if block <= 0 {
		return
	}
	if !g.putBlock(p, m, &g.data.Blocks[block]) {
		p.screen.Resend() // the client has already used the item up
		return
	}
	g.used(p, m.Off)
	if !p.body.Abilities.Instabuild {
		p.screen.Inv.Take(slot, 1)
	}
}

func (g *Game) putBlock(p *person, m in.UseOn, b *registry.Block) bool {
	l := p.session.Level()
	clicked, ok := l.Blocks.Get(m.Pos)
	if !ok || m.Face > geom.East || !p.body.Abilities.MayBuild || !g.canReach(p, m.Pos) {
		return false
	}
	at := m.Pos
	if g.data.States[clicked].Flags&registry.Replaceable == 0 {
		at = beside(at, m.Face)
	}
	old, ok := l.Blocks.Get(at)
	bottom := l.Dim.MinY
	if !ok || at.Y < bottom || at.Y >= bottom+l.Dim.Height() || g.data.States[old].Flags&registry.Replaceable == 0 {
		return false
	}
	state, ok := stateFor(b, m.Face)
	if !ok || g.occupied(l, at, state) {
		return false
	}
	if changed, _ := g.setBlock(l, at, state, nil); !changed {
		return false
	}
	if s := g.data.Sounds[g.data.States[state].Sound]; s.Place != registry.None {
		g.publisher.Nearby(l, center(at), soundReach, p.body.ID, &out.Sound{ID: s.Place, Range: -1, Source: blockSounds, At: center(at), Entity: -1,
			Volume: (s.Volume + 1) / 2, Pitch: s.Pitch * 0.8, Seed: g.rand.Int64()})
	}
	return true
}

// occupied reports whether somebody stands where a block should be.
func (g *Game) occupied(l *tick.Level, at geom.BlockPos, state registry.State) (found bool) {
	offset := geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
	for _, box := range g.data.Shapes[g.data.States[state].Collision] {
		box.Min.X, box.Min.Y, box.Min.Z = box.Min.X+offset.X, box.Min.Y+offset.Y, box.Min.Z+offset.Z
		box.Max.X, box.Max.Y, box.Max.Z = box.Max.X+offset.X, box.Max.Y+offset.Y, box.Max.Z+offset.Z
		l.Ents.InBox(box, func(e *entity.Entity) bool {
			p, isPlayer := e.Logic.(*entities.Player)
			found = found || entities.LivingOf(e) != nil && (!isPlayer || p.Mode != entities.Spectator)
			return !found
		})
	}
	return found
}

// blocks is what commands do to blocks.
type blocks struct{ *Game }

func (b blocks) Place(l *tick.Level, at geom.BlockPos, to command.Block, _ bool) bool {
	changed, _ := b.setBlock(l, at, to.State, to.Data)
	return changed
}

func (b blocks) Break(l *tick.Level, at geom.BlockPos) bool {
	old, ok := l.Blocks.Get(at)
	if !ok || !b.breakBlock(l, at, nil, nil) {
		return false
	}
	b.drop(l, at, old, item.Stack{})
	return true
}

func (b blocks) Notify(*tick.Level, geom.BlockPos, registry.State) {}

func (b blocks) Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound {
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		if e := c.Entity(at); e != nil {
			return e.Extra
		}
	}
	return nil
}
