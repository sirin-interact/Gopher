package blocks

import (
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Set changes a block. Without physics neither the block nor its neighbours react. What a container held vanishes. It reports false when nothing
// changed.
func (b *Blocks) Set(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool {
	return b.replace(l, at, s, physics, sealed)
}

// SetByPlugin is Set for a plugin. From 26.2 on a container drops what it held, also without physics.
func (b *Blocks) SetByPlugin(l *tick.Level, at geom.BlockPos, s registry.State, physics bool) bool {
	if b.data.Version.Protocol >= pluginsSpill {
		return b.replace(l, at, s, physics, 0)
	}
	return b.Set(l, at, s, physics)
}

const pluginsSpill = 776 // that of 26.2

func (b *Blocks) replace(l *tick.Level, at geom.BlockPos, s registry.State, physics bool, how change) bool {
	if physics {
		how |= notify
	} else {
		how |= rigid | unplaced
	}
	return b.of(l).set(at, s, how)
}

// SetAll changes many blocks like Set and lets their neighbours react afterwards. It returns how many blocks changed.
func (b *Blocks) SetAll(l *tick.Level, changes []Change, physics bool) int {
	lvl := b.of(l)
	olds := make([]registry.State, len(changes))
	n := 0
	for i, c := range changes {
		olds[i] = lvl.get(c.Pos)
		if lvl.set(c.Pos, c.State, rigid|unplaced|sealed) {
			n++
		}
	}
	if !physics {
		return n
	}
	for i, c := range changes {
		if now := lvl.get(c.Pos); now == c.State && now != olds[i] {
			lvl.announceChange(c.Pos, olds[i], now)
		}
	}
	return n
}

// announceChange lets the neighbours react to a change that was made without them.
func (l *level) announceChange(p pos, old, now state) {
	t := l.b.table
	l.around(p, t.Block(old), noFace)
	if t.Any(old, registry.AnalogOutput) || t.Any(now, registry.AnalogOutput) {
		l.measured(p, t.Block(now))
	}
	l.reshapeAround(p, now, 0, deepest-1)
}

// Place puts a block with its data down for a command, in the form its neighbours give it unless its properties were
// written out. strict leaves out what blocks do when they come and go.
func (b *Blocks) Place(l *tick.Level, at geom.BlockPos, want command.Block, strict bool) bool {
	lvl := b.of(l)
	if strict {
		return lvl.lay(at, want.State, want.Data, rigid|unplaced|sealed)
	}
	s := want.State
	if fitted := lvl.settle(at, s); !b.table.Any(fitted, registry.Air) { // what cannot stand there stays until its neighbours change
		s = b.keep(fitted, want)
	}
	if b.table.Block(lvl.get(at)) != b.table.Block(s) {
		// What a container held vanishes, commands do not drop it. The same block keeps all, also when it is turned.
		lvl.vacate(at, s)
	}
	return lvl.lay(at, s, want.Data, 0)
}

// Clone puts a block down as it stands elsewhere. It does not fit to its neighbours, but they fit to it, and it does what it does when it is placed.
func (b *Blocks) Clone(l *tick.Level, at geom.BlockPos, s registry.State) bool {
	return b.of(l).set(at, s, 0)
}

// lay sets a block and the data that come with it.
func (l *level) lay(at pos, s state, data *nbt.Compound, how change) bool {
	changed := l.set(at, s, how)
	if data != nil && l.kind(l.get(at)) == l.kind(s) { // a signal can change the state
		was := l.b.EntityData(l.Level, at)
		set := l.describe(at, data)
		changed = changed || set && !nbt.Equal(was, l.b.EntityData(l.Level, at))
	}
	return changed
}

// keep puts the properties back that a command wrote out.
func (b *Blocks) keep(s registry.State, want command.Block) registry.State {
	if b.table.Block(s) != b.table.Block(want.State) {
		return s
	}
	info := &b.data.Blocks[b.table.Block(s)]
	for _, name := range want.Fixed {
		if v, ok := info.Value(want.State, name); ok {
			s, _ = info.With(s, name, v)
		}
	}
	return s
}

// Finish does what the generator of a chunk has left to do at some places: fluids flow, water above magma bubbles at once (all of 42 places in new land on Paper 26.4.1; not measured: soul
// sand), and other blocks fit to their neighbours.
func (b *Blocks) Finish(l *tick.Level, places []geom.BlockPos) {
	lvl := b.of(l)
	for _, p := range places {
		if s := lvl.get(p); b.table.Fluid(s).Amount > 0 {
			lvl.spreadFluid(p, s)
			if bubblesStand(lvl, p, s) {
				lvl.bubble(p, lvl.get(block.Next(p, geom.Down)))
			}
		}
		if s := lvl.get(p); !lvl.kind(s).is(liquid) {
			lvl.set(p, lvl.settle(p, s), rigid|unplaced|sealed)
		}
	}
}

// Break destroys a block for a command, with drops.
func (b *Blocks) Break(l *tick.Level, at geom.BlockPos) bool { return b.of(l).destroy(at, true) }

// Notify lets the neighbours react to a block that was put down by Place. Unlike after other changes they hear of the new block, not of the old one.
func (b *Blocks) Notify(l *tick.Level, at geom.BlockPos, old registry.State) {
	lvl := b.of(l)
	s := lvl.get(at)
	lvl.around(at, b.table.Block(s), noFace)
	if b.table.Any(old, registry.AnalogOutput) || b.table.Any(s, registry.AnalogOutput) {
		lvl.measured(at, b.table.Block(s))
	}
}

// Measured lets the comparators around a place look again at what is there, such as an item frame.
func (b *Blocks) Measured(l *tick.Level, at geom.BlockPos) {
	if lvl := b.of(l); lvl.loaded(at) {
		lvl.measured(at, b.table.Block(lvl.get(at)))
	}
}

// Saved returns the data of the block entity at a place, or nil.
func (b *Blocks) Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound { return b.EntityData(l, at) }

// IsSign reports whether there is a sign at a place.
func (b *Blocks) IsSign(l *tick.Level, at geom.BlockPos) bool { return b.of(l).signAt(at) != nil }

// Reaches reports whether a player is close enough to a block to click it.
func (b *Blocks) Reaches(p Player, at geom.BlockPos) bool { return b.inReach(p, at) }

// Table answers questions about states.
func (b *Blocks) Table() *block.Table { return b.table }

// Harvests tells whether a block drops something when it is broken with a tool.
func (b *Blocks) Harvests(tool item.Stack, s registry.State) bool {
	t := b.env.Items.Tool(tool)
	return b.harvests(&t, s)
}

// Inventories returns what the container at a place holds, after its loot was laid out. Of a large chest it is only the half
// at the place, unless whole is set. Then the half with the first slots comes first.
func (b *Blocks) Inventories(l *tick.Level, at geom.BlockPos, whole bool) (list []Inventory) {
	lvl := b.of(l)
	first, second, double := at, at, false
	if whole {
		first, second, double = lvl.halves(at, lvl.get(at))
	}
	if d := lvl.storageAt(first); d != nil {
		list = append(list, d.Inventory)
	}
	if double {
		if d := lvl.storageAt(second); d != nil {
			list = append(list, d.Inventory)
		}
	}
	return list
}

// Held returns what the container at a place holds, without a look at loot that still waits, or nil.
func (b *Blocks) Held(l *tick.Level, at geom.BlockPos) Inventory {
	if d := b.of(l).peek(at); d != nil {
		return d.Inventory
	}
	return nil
}

// Machine returns what works in a block, or nil.
func (b *Blocks) Machine(l *tick.Level, at geom.BlockPos) Machine {
	if d := b.of(l).storageAt(at); d != nil {
		return d.Machine
	}
	return nil
}

// Power returns the power of a block as Paper tells it to plugins, where only wires have a level and everything else gives all. Without a side it is what
// the block gets from its neighbours, and strong counts only what also goes through solid blocks. At a side it is what the block itself gives to
// the neighbour at the other end, or the level of a wire at that side, unless it is strong.
func (b *Blocks) Power(l *tick.Level, at geom.BlockPos, side geom.Face, strong bool) int {
	lvl := b.of(l)
	gets := func(side geom.Face) (power int, wired bool) {
		p := block.Next(at, side)
		power, wired = lvl.weak(p, block.Opposite(side)), lvl.kind(lvl.get(p)).is(wire)
		if power > 0 && !wired {
			power = fullPower
		}
		return power, wired
	}
	if side > geom.East {
		if strong {
			return lvl.charge(at)
		}
		most := 0
		for side := geom.Down; side <= geom.East; side++ {
			power, _ := gets(side)
			most = max(most, power)
		}
		return most
	}
	if power, wired := gets(side); wired && power > 0 && !strong {
		return power
	}
	if lvl.weak(at, block.Opposite(side)) > 0 {
		return fullPower
	}
	return 0
}

// HoldLid keeps a container open without anybody looking into it, until it is let go. Then it is shut, also for those who look into it, until
// somebody else does. It is false for a block without a lid.
func (b *Blocks) HoldLid(l *tick.Level, at geom.BlockPos, open bool) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	if b.table.In(s, b.enders) {
		lvl.holdEnderLid(at, s, open)
		return true
	}
	d := lvl.peek(at)
	if d == nil || !lvl.hasLid(s) {
		return false
	}
	halves, by, held := []*Storage{d}, 0, false
	if first, second, double := lvl.halves(at, s); double {
		for _, half := range [2]pos{first, second} {
			if other := lvl.peek(half); half != at && other != nil {
				halves = append(halves, other)
			}
		}
	}
	for _, half := range halves {
		if half.held && !open {
			half.held, by = false, -1
		}
		held = held || half.held
	}
	if open && !held {
		d.held, by = true, 1
	}
	if by != 0 || !open && d.lid > 0 {
		for _, half := range halves {
			half.pressed = !open
		}
		lvl.look(at, by)
	}
	return true
}

// hasLid is true for what opens when somebody looks into it. Doors open, too, but hold nothing.
func (l *level) hasLid(s state) bool {
	k := l.kind(s)
	return k.is(chest) || k.is(shulkerBox) || l.b.table.Has(s, block.Open)
}

// LidOpen reports whether a container shows itself open.
func (b *Blocks) LidOpen(l *tick.Level, at geom.BlockPos) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	if b.table.In(s, b.enders) {
		return lvl.lids[at].count() > 0
	}
	d := lvl.peek(at)
	return d != nil && lvl.hasLid(s) && d.lid > 0
}

// Fertilize uses bone meal on a block. It reports false when that does nothing there.
func (b *Blocks) Fertilize(l *tick.Level, at geom.BlockPos) bool {
	return b.of(l).fertilize(at, feeder{})
}

// Tree plans a tree of a species, or nothing where it has no room. It changes nothing, and is false for a species that cannot grow in this version.
func (b *Blocks) Tree(l *tick.Level, at geom.BlockPos, species int, r *rand.Rand) (changes []Change, known bool) {
	if b.env.Flora == nil || species >= len(Species) {
		return nil, false
	}
	for _, feature := range Species[species] {
		if b.env.Flora.Knows(key.MC(string(feature))) {
			changes, _ = b.env.Flora.Grow(l, key.MC(string(feature)), at, r)
			return changes, true
		}
	}
	return nil, false
}

// EditSign lets a player write on a sign unless a listener refuses. It is false when there is none.
func (b *Blocks) EditSign(p Player, at geom.BlockPos, front bool) bool {
	l := b.of(p.Level())
	d := l.signAt(at)
	if d == nil {
		return false
	}
	if !l.b.env.Listener.Signing(p, l.place(at, l.get(at)), front, signByPlugin) || l.signAt(at) != d {
		return true
	}
	l.lend(at, p.Body().UUID)
	p.Open(l.place(at, l.get(at)), Window{Kind: SignText, Front: front})
	return true
}

// Writer returns which player may write on a sign now. It is zero when nobody may.
func (b *Blocks) Writer(l *tick.Level, at geom.BlockPos) entity.UUID { return b.of(l).writer(at) }

// Lend lets a player write on a sign, who still needs its window for that, or nobody when who is zero. It is false where no sign is.
func (b *Blocks) Lend(l *tick.Level, at geom.BlockPos, who entity.UUID) bool {
	lvl := b.of(l)
	if lvl.signAt(at) == nil {
		return false
	}
	if delete(lvl.pens, at); who != (entity.UUID{}) {
		lvl.lend(at, who)
	}
	return true
}

// Describe changes what a block entity of a class knows and shows it to everybody. It reports false when there is no such block.
func (b *Blocks) Describe(l *tick.Level, at geom.BlockPos, class string, properties map[string]string, change func(*nbt.Compound)) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	info := &b.data.Blocks[b.table.Block(s)]
	if info.Class != class {
		return false
	}
	now := s
	for name, v := range properties {
		if with, ok := info.With(now, name, v); ok {
			now = with
		}
	}
	if lvl.ensureEntity(at, now); now != s && !lvl.set(at, now, notify) {
		return false
	}
	data := b.EntityData(l, at)
	if data == nil {
		return false
	}
	change(data)
	return b.SetEntityData(l, at, data)
}
