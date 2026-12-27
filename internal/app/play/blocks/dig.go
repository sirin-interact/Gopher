package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// digger is a player at work on a block.
type digger struct {
	player Player
	level  *level
	at     pos
	state  state
	done   float32
	stage  int8
	// alone is true once the client believes that the block is broken, while the server still has to finish it.
	alone bool
}

const (
	uncracked = int8(-1)
	// The client counts for itself and may be ahead by this much.
	goodEnough = 0.7
)

// Speed returns the share of a block a player digs in one tick. From 1 on it breaks at once.
func (b *Blocks) Speed(p Player, s registry.State) float32 {
	hardness := b.table.Info(s).Hardness
	if hardness < 0 {
		return 0
	}
	tool, d := b.env.Items.Tool(p.Held(false)), p.Digging()
	speed := b.toolSpeed(&tool, s)
	if speed > 1 {
		speed += d.Efficiency
	}
	if d.Haste > 0 {
		speed *= 1 + 0.2*float32(d.Haste)
	}
	if d.Fatigue > 0 {
		speed *= [4]float32{0.3, 0.09, 0.0027, 0.00081}[min(d.Fatigue, 4)-1]
	}
	speed *= d.Speed
	if d.UnderWater {
		speed *= d.Submerged
	}
	if !d.OnGround {
		speed /= 5
	}
	if hardness == 0 {
		return max(speed, 1)
	}
	if b.harvests(&tool, s) {
		return speed / hardness / 30
	}
	return speed / hardness / 100
}

// Dig handles what a client says about the block it works on.
func (b *Blocks) Dig(p Player, m *in.Dig) {
	switch m.Action {
	case in.StartDig:
		b.startDigging(p, m.Pos, m.Face)
	case in.AbortDig:
		b.StopDigging(p)
	case in.FinishDig:
		b.finishDigging(p, m.Pos)
	}
}

func (b *Blocks) startDigging(p Player, at pos, side face) {
	b.StopDigging(p)
	l := b.of(p.Level())
	if side > geom.East || !b.inReach(p, at) || !l.loaded(at) || p.Spectator() {
		b.correct(p, at)
		return
	}
	s := l.get(at)
	if b.table.Any(s, registry.Air) || !p.Builds(at, block.Air) {
		b.correct(p, at)
		return
	}
	if p.Creative() {
		if !b.breakBy(p, at) {
			b.correct(p, at)
		}
		return
	}
	share := b.Speed(p, s)
	instant := share >= 1
	if !b.env.Listener.Damaging(p, l.place(at, s), side, &instant) || l.get(at) != s {
		b.correct(p, at)
		return
	}
	if l.attack(p, at, s); l.get(at) != s && share < 1 {
		s = l.get(at)
	}
	if instant {
		if !b.breakBy(p, at) {
			b.correct(p, at)
		}
		return
	}
	d := &digger{player: p, level: l, at: at, state: s, stage: uncracked}
	b.diggers[p.Body().ID] = d
	d.advance(b)
}

// StopDigging forgets what a player was digging. Players who leave must be stopped too.
func (b *Blocks) StopDigging(p Player) {
	if d := b.diggers[p.Body().ID]; d != nil {
		d.show(b, uncracked)
		delete(b.diggers, p.Body().ID)
	}
}

func (b *Blocks) finishDigging(p Player, at pos) {
	d := b.diggers[p.Body().ID]
	if d == nil || d.at != at || d.level != b.of(p.Level()) {
		b.correct(p, at)
		return
	}
	if d.done+b.Speed(p, d.state) < goodEnough {
		d.alone = true
		return
	}
	d.finish(b)
}

func (d *digger) finish(b *Blocks) {
	b.StopDigging(d.player)
	if !b.breakBy(d.player, d.at) {
		b.correct(d.player, d.at)
	}
}

// advance digs for one tick.
func (d *digger) advance(b *Blocks) {
	s := d.level.get(d.at)
	if b.table.Any(s, registry.Air) || d.level.kind(s) != d.level.kind(d.state) {
		b.StopDigging(d.player)
		return
	}
	d.state = s
	d.done += b.Speed(d.player, s)
	if d.alone && d.done >= 1 {
		d.finish(b)
		return
	}
	d.show(b, min(int8(min(d.done, 1)*10), 9))
}

// show lets the other players see the cracks.
func (d *digger) show(b *Blocks, stage int8) {
	if stage == d.stage {
		return
	}
	d.stage = stage
	id := d.player.Body().ID
	m := &b.messages.cracks
	*m = out.BreakProgress{Entity: int32(id), Pos: d.at, Stage: stage}
	b.env.Audience.Nearby(d.level.Level, block.Middle(d.at), 32, id, m)
}

func (b *Blocks) advanceDigging(*tick.Tick) {
	b.turn = b.turn[:0]
	for id := range b.diggers {
		b.turn = append(b.turn, id)
	}
	sortIDs(b.turn)
	for _, id := range b.turn {
		if d := b.diggers[id]; d != nil {
			d.advance(b)
		}
	}
}

// breakBy lets a player destroy a block, with everything that follows from it.
func (b *Blocks) breakBy(p Player, at pos) bool {
	l := b.of(p.Level())
	s := l.get(at)
	k := l.kind(s)
	tool := b.env.Items.Tool(p.Held(false))
	if b.table.Any(s, registry.Air) || !p.Builds(at, block.Air) || p.Creative() && tool.Gentle || k.is(liquid) {
		return false
	}
	harvests := !p.Creative() && b.harvests(&tool, s)
	br := &Break{Place: l.place(at, s), Drops: !p.Creative()}
	if harvests {
		br.Experience = l.experience(s, p)
	}
	if !b.env.Listener.Breaking(p, br) {
		return false
	}
	if l.get(at) != s {
		return true
	}
	broken := Broken{Pos: at, State: s, Entity: l.entity(at), Tool: p.Held(false), By: p.Body()}
	if p.Creative() {
		l.removeHalf(at, s)
	}
	b.showBreak(l, at, s, p.Body().ID)
	if !l.remove(at, notify) && l.get(at) == s {
		return false
	}
	if k.dug != nil {
		k.dug(l, at, s, &broken, p)
	}
	if p.Creative() {
		return true
	}
	if b.table.Info(s).Hardness != 0 && tool.Wear > 0 {
		p.SetHeld(false, b.env.Items.Wear(broken.Tool, tool.Wear))
	}
	if !harvests {
		return true
	}
	p.Tire(0.005)
	if br.Drops {
		l.spoil(&broken)
		if br.Experience > 0 {
			b.env.Beings.Award(l.Level, block.Middle(at), br.Experience)
		}
	}
	return true
}

// removeHalf takes the lower half of a door or plant away first, so that it leaves nothing in creative mode.
func (l *level) removeHalf(at pos, s state) {
	t := l.b.table
	other := pos{}
	switch {
	case t.Has(s, block.Half) && l.kind(s).is(door|tall) && t.Get(s, block.Half) == block.Upper:
		other = block.Next(at, geom.Down)
	case t.Has(s, block.Part) && t.Get(s, block.Part) == block.Foot:
		other = block.Next(at, t.Facing(s))
	default:
		return
	}
	if half := l.get(other); l.kind(half) == l.kind(s) {
		l.remove(other, notify)
		l.b.showBreak(l, other, half, 0)
	}
}

// experience returns what is in a block, before the tool has its say.
func (l *level) experience(s state, p Player) int32 {
	info := &l.b.data.Blocks[l.b.table.Block(s)]
	low, high := info.XPMin, info.XPMax
	if high <= 0 {
		return 0
	}
	return l.b.env.Spoils.Experience(p.Held(false), low+l.b.rand.Int32N(high-low+1))
}

// BreakAt destroys a block for a being, or for nobody when by is nil.
func (b *Blocks) BreakAt(l *tick.Level, at geom.BlockPos, drops bool, by *entity.Entity) bool {
	return b.of(l).wreck(at, drops, by, deepest)
}
