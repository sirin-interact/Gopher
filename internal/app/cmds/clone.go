package cmds

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (c *Commands) addClone() {
	if c.env.Blocks == nil {
		return
	}
	run := c.do(c.clone)
	d := c.env.Data
	how := func(n *command.Node) *command.Node { return n.Do(run).Then(words(run, "force", "move", "normal")...) }
	masks := func(n *command.Node) *command.Node {
		return n.Do(run).Then(how(command.Word("replace")), how(command.Word("masked")), command.Word("filtered").Then(how(command.Arg("filter", command.BlockTests(d)))))
	}
	destination := func() *command.Node {
		return masks(command.Arg("destination", command.BlockPos())).Then(masks(command.Word("strict")))
	}
	begin := func() *command.Node {
		return command.Arg("begin", command.BlockPos()).Then(command.Arg("end", command.BlockPos()).Then(destination(),
			command.Word("to").Then(command.Arg("targetDimension", command.Dimensions(c.dimensions)).Then(destination()))))
	}
	c.add(builtin("clone", command.Gamemaster).Then(begin(), command.Word("from").Then(command.Arg("sourceDimension", command.Dimensions(c.dimensions)).Then(begin()))))
}

// levelIn returns the level that a word of the line names, or the one of the source without it.
func (c *Commands) levelIn(src *Source, line *command.Context, word string) (*tick.Level, error) {
	name, ok := command.Optional[key.Key](line, word)
	if !ok {
		return src.Level, nil
	}
	if l := c.levelNamed(name); l != nil {
		return l, nil
	}
	return nil, command.Fail("argument.dimension.invalid", name)
}

func boxOf(a, b geom.BlockPos) (low, high geom.BlockPos) {
	return geom.BlockPos{X: min(a.X, b.X), Y: min(a.Y, b.Y), Z: min(a.Z, b.Z)}, geom.BlockPos{X: max(a.X, b.X), Y: max(a.Y, b.Y), Z: max(a.Z, b.Z)}
}

func (c *Commands) clone(src *Source, line *command.Context) (int, error) {
	source, err := c.levelIn(src, line, "sourceDimension")
	if err != nil {
		return 0, err
	}
	target, err := c.levelIn(src, line, "targetDimension")
	if err != nil {
		return 0, err
	}
	at, there := *src, *src
	at.Level, there.Level = source, target
	begin, err := c.loaded(&at, line, "begin")
	if err != nil {
		return 0, err
	}
	end, err := c.loaded(&at, line, "end")
	if err != nil {
		return 0, err
	}
	to, err := c.loaded(&there, line, "destination")
	if err != nil {
		return 0, err
	}
	low, high := boxOf(begin, end)
	shift := geom.BlockPos{X: to.X - low.X, Y: to.Y - low.Y, Z: to.Z - low.Z}
	size := geom.BlockPos{X: high.X - low.X + 1, Y: high.Y - low.Y + 1, Z: high.Z - low.Z + 1}
	if source == target && abs(shift.X) < size.X && abs(shift.Y) < size.Y && abs(shift.Z) < size.Z && !line.Has("force") && !line.Has("move") {
		return 0, command.Fail("commands.clone.overlap")
	}
	limit := int32(defaultFillLimit)
	if c.env.Rules != nil {
		limit = c.env.Rules.Rule(src.Level, "minecraft:max_block_modifications")
	}
	if n := uint64(size.X) * uint64(size.Y) * uint64(size.Z); n > uint64(max(limit, 0)) {
		return 0, command.Fail("commands.clone.toobig", limit, n)
	}
	last := shifted(high, shift)
	if !chunksLoaded(source, low, high) || !chunksLoaded(target, to, last) {
		return 0, command.Fail("argument.pos.unloaded")
	}
	filter, _ := command.Optional[*command.BlockTest](line, "filter")
	type copied struct {
		from  geom.BlockPos
		block command.Block
		old   registry.State
		done  bool
	}
	var list []copied
	barrier, counted := c.id("minecraft:block", "minecraft:barrier"), 0
	for x := low.X; x <= high.X; x++ {
		for y := low.Y; y <= high.Y; y++ {
			for z := low.Z; z <= high.Z; z++ {
				at := geom.BlockPos{X: x, Y: y, Z: z}
				s, ok := source.Blocks.Get(at)
				if !ok || line.Has("masked") && c.isAir(s) || filter != nil && !c.passes(source, at, filter) {
					continue
				}
				var data *nbt.Compound
				if c.env.Data.BlockOf(s).Entity != registry.None {
					data = c.env.Blocks.Saved(source, at)
				}
				list = append(list, copied{from: at, block: command.Block{State: s, Data: data}})
				if c.env.Data.States[s].Block != barrier && inWorld(target, shifted(at, shift)) { // barriers are copied, but do not count
					counted++
				}
			}
		}
	}
	if line.Has("move") {
		for _, x := range list {
			c.env.Blocks.Place(source, x.from, command.Block{State: c.air()}, true)
		}
	}
	if line.Has("strict") {
		for _, x := range list {
			if x.block.Data != nil { // a copy is always new, so command blocks run again
				c.env.Blocks.Place(target, shifted(x.from, shift), command.Block{State: c.air()}, true)
			}
			c.env.Blocks.Place(target, shifted(x.from, shift), x.block, true)
		}
	} else {
		// Full blocks come first, for the others hang on them. Until it is their turn all places are solid, so that a rail finds its hold.
		solid := command.Block{State: c.air()}
		if barrier != registry.None {
			solid.State = c.env.Data.Blocks[barrier].Default
		}
		slices.SortStableFunc(list, func(a, b copied) int { return cmp.Compare(c.turnOf(a.block), c.turnOf(b.block)) })
		for i := range list {
			at := shifted(list[i].from, shift)
			if list[i].old, list[i].done = target.Blocks.Get(at); list[i].done {
				c.env.Blocks.Place(target, at, solid, true)
			}
		}
		for i, x := range list {
			list[i].done = x.done && c.env.Blocks.Clone(target, shifted(x.from, shift), x.block.State)
		}
		for _, x := range list { // those with data come once more, as they were, but blank where the first one has fallen
			if at := shifted(x.from, shift); x.done && x.block.Data != nil {
				if s, _ := target.Blocks.Get(at); c.env.Data.States[s].Block != c.env.Data.States[x.block.State].Block {
					x.block.Data = nil
				}
				c.env.Blocks.Place(target, at, x.block, true)
			}
		}
		for _, x := range list {
			if x.done {
				c.env.Blocks.Notify(target, shifted(x.from, shift), x.old)
			}
			if line.Has("move") {
				c.env.Blocks.Notify(source, x.from, x.block.State)
			}
		}
	}
	if counted == 0 {
		return 0, command.Fail("commands.clone.failed")
	}
	c.report(src, "commands.clone.success", counted)
	return counted, nil
}

// turnOf tells when a copied block is put down.
func (c *Commands) turnOf(b command.Block) int {
	switch {
	case b.Data != nil:
		return 1
	case c.env.Data.States[b.State].Flags&(registry.SolidRender|registry.FullCollision) != 0:
		return 0
	}
	return 2
}

func abs(v int32) int32 { return max(v, -v) }
