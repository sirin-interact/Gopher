package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Cells are the states of a whole section.
type Cells = [world.Volume]uint16

// Edit gives a section new blocks, like Set without physics does for each of them. It reports false when nothing has changed.
func (b *Blocks) Edit(l *tick.Level, c *world.Column, section int, cells *Cells) bool {
	lvl := b.of(l)
	before := &b.before
	c.Blocks(section).Unpack(before[:])
	b.owners = b.owners[:0]
	old, now, owner := state(0), state(0), false
	for i, v := range cells {
		if s := state(before[i]); s != state(v) {
			if s != old || state(v) != now {
				old, now = s, state(v)
				owner = int(v) < len(b.data.States) && (lvl.kind(old).entity != nil || lvl.kind(now).entity != nil)
			}
			if owner {
				b.owners = append(b.owners, uint16(i))
			}
		}
	}
	if n, ok := c.Replace(section, cells); n == 0 || !ok {
		return false
	}
	if lvl.sleepers.near(c.Spot(section, 0)) {
		for i, v := range cells {
			if before[i] != v {
				lvl.wakeAt(c.Spot(section, i))
			}
		}
	}
	for _, i := range b.owners {
		p := c.Spot(section, int(i))
		if after := lvl.kind(state(cells[i])); after.entity != nil {
			if loses(lvl.kind(state(before[i])), after) {
				lvl.dropEntity(p)
			}
			lvl.ensureEntity(p, state(cells[i]))
		} else {
			lvl.dropEntity(p)
		}
	}
	return true
}

// reaction tells what a state has to do with changes.
type reaction uint8

const (
	answers  reaction = 1 << iota // to a change next to it
	settles                       // when it is placed
	measured                      // by comparators
)

func (b *Blocks) learnReactions() {
	b.reactions = make([]reaction, len(b.data.States))
	for i := range b.reactions {
		s := state(i)
		k := &b.kinds[b.table.Block(s)]
		if k.update != nil || k.shape != nil || k.stands != nil || b.table.Liquid(s) != block.Dry {
			b.reactions[i] |= answers
		}
		if k.placed != nil {
			b.reactions[i] |= settles
		}
		if b.table.Any(s, registry.AnalogOutput) {
			b.reactions[i] |= measured
		}
	}
}

// reactionsIn joins what the blocks of a section do. Some of them may be gone already.
func (b *Blocks) reactionsIn(c *world.Column, section int) (r reaction) {
	if c == nil || section < 1 || section > len(c.Sec)-2 {
		return 0
	}
	switch p := c.Blocks(section); {
	case p.Bits == 0:
		return b.reactions[p.Single]
	case p.Palette == nil:
		return answers | settles | measured
	default:
		for _, s := range p.Palette {
			r |= b.reactions[s]
		}
		return r
	}
}

// React does what Edit has left out, for the cells of a section and the states they had. The new blocks settle, and their neighbours answer.
// Plugins do not hear of it.
func (b *Blocks) React(l *tick.Level, c *world.Column, section int, cells *world.Cells, olds *Cells, settle, neighbours bool) {
	lvl := b.of(l)
	own := b.reactionsIn(c, section)
	around := own
	for _, side := range [...]geom.ChunkPos{{X: -1}, {X: 1}, {Z: -1}, {Z: 1}} {
		around |= b.reactionsIn(l.Blocks.Column(geom.ChunkPos{X: c.Pos.X + side.X, Z: c.Pos.Z + side.Z}), section)
	}
	around |= b.reactionsIn(c, section-1) | b.reactionsIn(c, section+1)
	settle = settle && own&settles != 0
	neighbours = neighbours && (around&answers != 0 || own&measured != 0)
	if !settle && !neighbours {
		return
	}
	hot := b.hot
	b.hot &^= Updates
	defer func() { b.hot = hot }()
	var news Cells // what an earlier reaction has changed has been announced by it
	c.Blocks(section).Unpack(news[:])
	cells.Each(func(i int) {
		p, old, now := c.Spot(section, i), state(olds[i]), state(news[i])
		if now == old || lvl.get(p) != now {
			return
		}
		if k := lvl.kind(now); settle && k.placed != nil {
			k.placed(lvl, p, now, old, false)
			if lvl.get(p) != now {
				return
			}
		}
		if neighbours && (b.reactions[now]&measured != 0 || lvl.answered(p)) {
			lvl.announceChange(p, old, now)
		}
	})
}

// answered reports whether any neighbour of p may answer to a change there.
func (l *level) answered(p pos) bool {
	for _, side := range updateOrder {
		if l.b.reactions[l.get(block.Next(p, side))]&answers != 0 {
			return true
		}
	}
	return false
}

// quiet reports whether no block next to p takes notice of a change there, so that they need not be asked one after the other. Plugins that listen hear of each of them all the
// same, and while other updates wait their turn nobody knows yet what will be there by then.
func (l *level) quiet(p pos) bool {
	return l.b.hot&Updates == 0 && l.updates.count == 0 && !l.answered(p)
}

// Unsettled reports whether updates wait their turn, which is so when somebody is asked in the middle of a chain. They will reach what he puts beside them.
func (b *Blocks) Unsettled() bool {
	return slices.ContainsFunc(b.levels, func(l *level) bool { return l != nil && l.updates.count > 0 })
}

// Fit returns what a block turns into at a place because of its neighbours.
func (b *Blocks) Fit(l *tick.Level, at geom.BlockPos, s registry.State) registry.State {
	return b.of(l).settle(at, s)
}
