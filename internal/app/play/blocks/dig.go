package blocks

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// digger is a player at work on a block.
type digger struct {
	player Player
	level  *level
	at     pos
	state  state
	ticks  int32 // since the first one, which counts too
	stage  int8
	side   face // that the client digs at
	// alone is true once the client believes that the block is broken, while the server still has to finish it.
	alone bool
}

const (
	uncracked = int8(-1)
	dugUp     = int8(10)
	// The client counts for itself and may be ahead by this much.
	goodEnough = 0.7
	heardEvery = 4
	// Since this protocol crumbs fall no more from a block that is done while the client goes on.
	crumblesLess = 779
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
	if hardness == 0 && speed > 0 {
		return 1
	}
	if speed == 0 {
		return 0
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
	case in.ChangeDigDirection:
		if d := b.diggers[p.Body().ID]; d != nil {
			d.side = m.Face
		}
	case in.AbortDig:
		l := b.of(p.Level())
		if b.StopDigging(p); l.hosts(p) && l.loaded(m.Pos) && b.inReach(p, m.Pos) {
			b.env.Listener.Aborting(p, l.place(m.Pos, l.get(m.Pos)))
		}
	case in.FinishDig:
		b.finishDigging(p, m.Pos)
	}
}

func (b *Blocks) startDigging(p Player, at pos, side face) {
	l := b.of(p.Level())
	if b.StopDigging(p); !l.hosts(p) {
		return
	}
	if side > geom.East || !b.inReach(p, at) || !l.loaded(at) || p.Spectator() {
		b.correct(p, at)
		return
	}
	s := l.get(at)
	if b.table.Any(s, registry.Air) || !p.Digs(at) {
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
	if !b.env.Listener.Damaging(p, l.place(at, s), side, &instant) || l.get(at) != s || !l.hosts(p) {
		b.correct(p, at)
		return
	}
	if l.attack(p, at, s); !l.hosts(p) {
		return
	}
	if l.get(at) != s && share < 1 {
		s = l.get(at)
	}
	if instant {
		if !b.breakBy(p, at) {
			b.correct(p, at)
		}
		return
	}
	d := &digger{player: p, level: l, at: at, state: s, stage: uncracked, side: side}
	b.diggers[p.Body().ID] = d
	d.show(b, cracks(share))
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
	if d == nil || d.at != at || !d.goesOn() {
		b.correct(p, at)
		return
	}
	if d.done(b) < goodEnough {
		d.alone = true
		return
	}
	d.finish(b)
}

// done is how much of the block is dug by now. All ticks count as if its state and the tool had always been those of now.
func (d *digger) done(b *Blocks) float32 { return b.Speed(d.player, d.state) * float32(d.ticks+1) }

// goesOn reports whether the player and some block are still there.
func (d *digger) goesOn() bool {
	s := d.level.get(d.at)
	if d.player.Body().Removed != entity.Alive || d.player.Level() != d.level.Level || d.level.b.table.Any(s, registry.Air) {
		return false
	}
	d.state = s
	return true
}

func (d *digger) finish(b *Blocks) {
	b.StopDigging(d.player)
	if !d.goesOn() || !b.inReach(d.player, d.at) || !b.breakBy(d.player, d.at) {
		b.correct(d.player, d.at)
	}
}

// advance digs for one tick.
func (d *digger) advance(b *Blocks) {
	if !d.goesOn() {
		b.StopDigging(d.player)
		return
	}
	d.ticks++
	done := d.done(b)
	d.show(b, cracks(done))
	switch {
	case b.diggers[d.player.Body().ID] != d:
	case d.alone && done >= 1:
		d.finish(b)
	case !d.alone && (done <= 1 || b.data.Version.Protocol < crumblesLess):
		d.crumble()
	}
}

// crumble lets everybody see crumbs and hear the hits, the digger too. Versions before 26.3 have no such events.
func (d *digger) crumble() {
	what := "PARTICLES_DESTROY_PROGRESS"
	if d.ticks%heardEvery == 0 {
		what = "PARTICLES_AND_SOUND_DESTROY_PROGRESS"
	}
	d.level.happen(d.at, what, int32(d.side), 0)
}

func cracks(done float32) int8 { return int8(min(done*10, math.MaxInt8)) }

// show lets the other players see the cracks.
func (d *digger) show(b *Blocks, stage int8) {
	if stage == d.stage {
		return
	}
	was := d.stage
	d.stage = stage
	id := d.player.Body().ID
	m := &b.messages.cracks
	*m = out.BreakProgress{Entity: int32(id), Pos: d.at, Stage: stage}
	b.env.Audience.Nearby(d.level.Level, block.Middle(d.at), 32, id, m)
	if stage <= dugUp || was < dugUp { // plugins hear only once that it is done
		b.env.Listener.Cracking(d.player, d.level.place(d.at, d.level.get(d.at)), min(max(stage, 0), dugUp))
	}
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

// Mine lets a player destroy a block without digging, however far it is.
func (b *Blocks) Mine(p Player, at geom.BlockPos) bool {
	return b.of(p.Level()).loaded(at) && b.breakBy(p, at)
}

// Worth returns the experience that somebody gets for a block who breaks it with a tool, or with one that suits.
func (b *Blocks) Worth(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) int32 {
	lvl := b.of(l)
	s := lvl.get(at)
	if b.table.Any(s, registry.Air) || b.env.Spoils == nil || !suits && !b.Harvests(tool, s) {
		return 0
	}
	return lvl.experience(s, tool)
}

// breakBy lets a player destroy a block, with everything that follows from it.
func (b *Blocks) breakBy(p Player, at pos) bool {
	l := b.of(p.Level())
	s := l.get(at)
	k := l.kind(s)
	tool := b.env.Items.Tool(p.Held(false))
	if b.table.Any(s, registry.Air) || !p.Digs(at) || p.Creative() && tool.Gentle || k.is(liquid) {
		return false
	}
	harvests := !p.Creative() && b.harvests(&tool, s)
	br := &Break{Place: l.place(at, s), Drops: true}
	if harvests {
		br.Experience = l.experience(s, p.Held(false))
	}
	if !b.env.Listener.Breaking(p, br) {
		return false
	}
	if l.get(at) != s {
		return true
	}
	defer b.Barren(b.Barren(!br.Drops)) // a listener may have given the player already what is inside
	br.Drops = br.Drops && !p.Creative()
	if !br.Drops || b.hot&Yields == 0 {
		return b.takeApart(p, br, tool, harvests)
	}
	var gone bool
	items := b.env.Beings.Withhold(l.Level, func() { gone = b.takeApart(p, br, tool, harvests) })
	if gone {
		items = b.env.Listener.Yielding(p, br.Place, items)
	}
	b.env.Beings.Let(l.Level, items)
	return gone
}

// takeApart is what happens to a block when nobody objects.
func (b *Blocks) takeApart(p Player, br *Break, tool Tool, harvests bool) bool {
	l, at, s := b.of(br.Level), br.Pos, br.State
	k := l.kind(s)
	broken := Broken{Pos: at, State: s, Entity: l.entity(at), Tool: p.Held(false), By: p.Body()}
	if k.cabinet == pottery && b.shatters(broken.Tool) {
		broken.State = b.table.Put(s, block.Cracked, true)
	}
	if p.Creative() {
		l.removeHalf(at, s)
	}
	var loot []item.Stack
	if br.Drops && harvests || p.Creative() && k.is(shulkerBox) && !l.isVacant(at) {
		loot = l.loot(&broken)
	} else if p.Creative() && k.is(hive) && b.env.Spoils != nil && l.flag("minecraft:block_drops") && (b.table.Get(s, block.Honey) > 0 || len(beesIn(broken.Entity)) > 0) {
		loot = append(loot, b.env.Spoils.Entire(&broken))
	}
	b.showBreak(l, at, s, p.Body().ID)
	if k.is(tripwire) && broken.Tool.Item == b.known.shears && !empty(broken.Tool) {
		if l.set(at, b.table.Put(s, block.Disarmed, true), rigid) {
			s = l.get(at)
			l.noiseAt(noise.Shear, at, p.Body(), 0)
		}
	}
	if !l.remove(at, notify) && l.get(at) == s {
		return false
	}
	l.noiseAt(noise.BlockDestroy, at, p.Body(), s)
	if k.is(hive) && broken.Entity != nil {
		bees, _ := broken.Entity.Extra.List("bees")
		b.env.Feats.Tell(p.Body(), feat.Feat{Kind: "minecraft:bee_nest_destroyed", At: &at, State: &s, Item: broken.Tool, Number: feat.Num(float64(bees.Len()))})
	}
	if k.dug != nil {
		k.dug(l, at, s, &broken, p)
	}
	if p.Creative() {
		l.scatter(at, loot)
		return true
	}
	if tool.Wear > 0 || len(tool.Rules) > 0 {
		b.env.Count.Add(p.Body(), feat.Used, b.data.Items[broken.Tool.Item].Key, 1)
	}
	if held := p.Held(false); (b.table.Info(s).Hardness != 0 || b.cuts(held, s)) && tool.Wear > 0 && item.Equal(held, broken.Tool) {
		b.wear(p, false, held, tool.Wear)
	}
	if !harvests {
		return true
	}
	p.Tire(0.005)
	l.scatter(at, loot)
	if br.Experience > 0 { // which is no item
		b.env.Beings.Award(l.Level, block.Middle(at), br.Experience)
	}
	return true
}

// cuts reports whether a tool wears off on a block that breaks at once.
func (b *Blocks) cuts(tool item.Stack, s state) bool {
	return tool.Item > 0 && b.data.Items[tool.Item].Key == "minecraft:shears" && !b.data.Tagged("minecraft:block", "minecraft:fire", b.table.Block(s))
}

// removeHalf takes the half that would drop something away first, because in creative mode nothing drops.
func (l *level) removeHalf(at pos, s state) {
	k, side, fits := l.kind(s), l.otherHalf(s), (*level).completes
	switch {
	case k.is(door|tall) && side == geom.Down, k.is(bed) && l.b.table.Get(s, block.Part) == block.Foot:
	case k.is(pistonHead):
		side, fits = block.Opposite(l.b.table.Facing(s)), (*level).fitsBase
	default:
		return
	}
	other := block.Next(at, side)
	if half := l.get(other); fits(l, s, half) {
		l.remove(other, notify)
		l.b.showBreak(l, other, half, 0)
	}
}

// experience returns what is in a block, before the tool has its say.
func (l *level) experience(s state, tool item.Stack) int32 {
	info := &l.b.data.Blocks[l.b.table.Block(s)]
	low, high := info.XPMin, info.XPMax
	if info.Class == "SpawnerBlock" { // whatever the tool is
		return 15 + l.b.rand.Int32N(15) + l.b.rand.Int32N(15)
	}
	// Some ores have nothing but what enchantments add. The heart of a creaking has nothing when somebody has placed it.
	natural, heart := info.Value(s, "natural")
	if high <= 0 && info.Class != "DropExperienceBlock" || natural == "false" {
		return 0
	}
	points := low + l.b.rand.Int32N(high-low+1)
	if heart { // silk touch takes nothing away
		return points
	}
	return l.b.env.Spoils.Experience(tool, points)
}

// BreakAt destroys a block for a being, or for nobody when by is nil.
func (b *Blocks) BreakAt(l *tick.Level, at geom.BlockPos, drops bool, by *entity.Entity) bool {
	return b.of(l).wreck(at, drops, by, deepest)
}

// BreakWith lets nobody break a block with a tool, which leaves what a player would get with it, or with one that suits. It is false when the
// block stays or the tool gets nothing.
func (b *Blocks) BreakWith(l *tick.Level, at geom.BlockPos, tool item.Stack, suits bool) bool {
	lvl := b.of(l)
	suits = suits || b.Harvests(tool, lvl.get(at))
	return lvl.wreckWith(at, suits, tool, nil, deepest) && suits
}
