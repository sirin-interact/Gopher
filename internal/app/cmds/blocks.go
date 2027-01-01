package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Blocks changes blocks with everything that belongs to it, except for the updates of neighbours.
type Blocks interface {
	// Place reports false when nothing changed. strict skips what blocks do when they are placed or removed.
	Place(l *tick.Level, at geom.BlockPos, b command.Block, strict bool) bool
	// Clone puts a block down as it stands elsewhere. It does not fit to its neighbours, but they fit to it, and it does what it does when it is placed.
	Clone(l *tick.Level, at geom.BlockPos, s registry.State) bool
	// Break destroys a block like a player would, with drops.
	Break(l *tick.Level, at geom.BlockPos) bool
	// Notify updates the neighbours of a block that was changed from old.
	Notify(l *tick.Level, at geom.BlockPos, old registry.State)
	// Saved returns the data of a block entity, or nil.
	Saved(l *tick.Level, at geom.BlockPos) *nbt.Compound
}

func (c *Commands) addBlocks() {
	if c.env.Blocks == nil {
		return
	}
	d := c.env.Data
	set, fill := c.do(c.setblock), c.do(c.fill)
	block := func(run command.Run) *command.Node { return command.Arg("block", command.BlockStates(d)).Do(run) }
	c.add(
		builtin("setblock", command.Gamemaster).Then(command.Arg("pos", command.BlockPos()).Then(
			block(set).Then(words(set, "destroy", "keep", "replace", "strict")...))),
		builtin("fill", command.Gamemaster).Then(command.Arg("from", command.BlockPos()).Then(command.Arg("to", command.BlockPos()).Then(
			block(fill).Then(words(fill, "outline", "hollow", "destroy", "strict")...).Then(
				command.Word("replace").Do(fill).Then(
					command.Arg("filter", command.BlockTests(d)).Do(fill).Then(words(fill, "outline", "hollow", "destroy", "strict")...)),
				command.Word("keep").Do(fill))))))
}

// words makes one node for each name, all running the same command.
func words(run command.Run, names ...string) []*command.Node {
	nodes := make([]*command.Node, len(names))
	for i, name := range names {
		nodes[i] = command.Word(name).Do(run)
	}
	return nodes
}

func placingOf(line *command.Context) placing {
	return placing{destroy: line.Has("destroy"), keep: line.Has("keep"), strict: line.Has("strict")}
}

type placing struct{ destroy, keep, strict bool }

// loaded checks a block position a command wants to change.
func (c *Commands) loaded(src *Source, line *command.Context, name string) (geom.BlockPos, error) {
	at := command.Value[command.Position](line, name).Block(src.origin())
	switch {
	case src.Level == nil || src.Level.Blocks.Column(at.Chunk()) == nil:
		return at, command.Fail("argument.pos.unloaded")
	case !inWorld(src.Level, at):
		return at, command.Fail("argument.pos.outofworld")
	}
	return at, nil
}

func inWorld(l *tick.Level, p geom.BlockPos) bool {
	inside := p.X >= -farthest && p.X < farthest && p.Z >= -farthest && p.Z < farthest
	return inside && p.Y >= l.Dim.MinY && p.Y < l.Dim.MinY+16*l.Dim.Sections
}

func (c *Commands) isAir(s registry.State) bool { return c.env.Data.States[s].Flags&registry.Air != 0 }

// place changes one block. It returns what was there before.
func (c *Commands) place(l *tick.Level, at geom.BlockPos, b command.Block, how placing) (old registry.State, changed bool) {
	old, ok := l.Blocks.Get(at)
	if !ok || how.keep && !c.isAir(old) {
		return old, false
	}
	if how.destroy && c.env.Blocks.Break(l, at) {
		c.work(dropEffort) // which ends the line after this command when it was too much
		if c.isAir(b.State) {
			return old, true
		}
	}
	return old, c.env.Blocks.Place(l, at, b, how.strict)
}

func (c *Commands) setblock(src *Source, line *command.Context) (int, error) {
	how := placingOf(line)
	at, err := c.loaded(src, line, "pos")
	if err != nil {
		return 0, err
	}
	block := command.Value[command.Block](line, "block")
	if err := c.claim(block.Data, 1); err != nil {
		return 0, err
	}
	old, changed := c.place(src.Level, at, block, how)
	if !changed && !(how.destroy && c.isAir(block.State)) {
		return 0, command.Fail("commands.setblock.failed")
	}
	if !how.strict {
		c.env.Blocks.Notify(src.Level, at, old)
	}
	c.report(src, "commands.setblock.success", at.X, at.Y, at.Z)
	return 1, nil
}

const (
	defaultFillLimit = 32768
	filledPerWork    = 1 << 2 // blocks that are filled with the effort of one step
)

func (c *Commands) fill(src *Source, line *command.Context) (int, error) {
	how := placingOf(line)
	outline, hollow := line.Has("outline"), line.Has("hollow")
	from, err := c.loaded(src, line, "from")
	if err != nil {
		return 0, err
	}
	to, err := c.loaded(src, line, "to")
	if err != nil {
		return 0, err
	}
	low, high := boxOf(from, to)
	limit := int32(defaultFillLimit)
	if c.env.Rules != nil {
		limit = c.env.Rules.Rule(src.Level, "minecraft:max_block_modifications")
	}
	size := uint64(high.X-low.X+1) * uint64(high.Y-low.Y+1) * uint64(high.Z-low.Z+1)
	if size > uint64(max(limit, 0)) {
		return 0, command.Fail("commands.fill.toobig", limit, size)
	}
	if !c.work(int(size/filledPerWork) + 1) {
		return 0, errVoid
	}
	block := command.Value[command.Block](line, "block")
	filter, _ := command.Optional[*command.BlockTest](line, "filter")
	type change struct {
		at    geom.BlockPos
		old   registry.State
		empty bool // it becomes air
	}
	var places []change
	given := 0 // blocks that get the data
	for x := low.X; x <= high.X; x++ {
		for y := low.Y; y <= high.Y; y++ {
			for z := low.Z; z <= high.Z; z++ {
				at := geom.BlockPos{X: x, Y: y, Z: z}
				inside := x > low.X && x < high.X && y > low.Y && y < high.Y && z > low.Z && z < high.Z
				old, ok := src.Level.Blocks.Get(at)
				if !ok || inside && outline || how.keep && !c.isAir(old) || filter != nil && !c.passes(src.Level, at, filter) {
					continue
				}
				p := change{at, old, inside && hollow}
				if places = append(places, p); !p.empty {
					given++
				}
			}
		}
	}
	if c.effort < 0 {
		return 0, errVoid // the filter was not asked everywhere
	}
	if err := c.claim(block.Data, given); err != nil {
		return 0, err
	}
	changes := places[:0]
	for _, p := range places {
		if now, _ := src.Level.Blocks.Get(p.at); now != p.old && filter != nil && !c.passes(src.Level, p.at, filter) {
			continue // because of one that was placed before
		}
		b := block
		if p.empty {
			b = command.Block{State: c.air()}
		}
		if old, changed := c.place(src.Level, p.at, b, how); changed {
			p.old = old
			changes = append(changes, p)
		}
	}
	if len(changes) == 0 {
		return 0, command.Fail("commands.fill.failed")
	}
	if !how.strict {
		for _, ch := range changes {
			c.env.Blocks.Notify(src.Level, ch.at, ch.old)
		}
	}
	c.report(src, "commands.fill.success", len(changes))
	return len(changes), nil
}

func (c *Commands) air() registry.State {
	return c.env.Data.Blocks[c.id("minecraft:block", "minecraft:air")].Default
}

// passes reports false when there is no work left to compare the data of a block.
func (c *Commands) passes(l *tick.Level, at geom.BlockPos, t *command.BlockTest) bool {
	s, ok := l.Blocks.Get(at)
	return ok && t.Matches(c.env.Data, s, func() *nbt.Compound {
		data := c.env.Blocks.Saved(l, at)
		if data == nil || c.weigh(data) != nil || !c.work(command.Effort(data, t.Data)/reachedPerWork) {
			return nil
		}
		return data
	})
}
