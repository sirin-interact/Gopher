package cmds

import (
	"cmp"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const mostCompared = 1 << 15 // blocks in one box

// sameBlocks compares two boxes of the same size. It counts all blocks or, with the word masked, those that are no air.
func (c *Commands) sameBlocks(src *Source, line *command.Context) (compared int, same bool, err error) {
	var corners [3]geom.BlockPos
	for i, name := range [...]string{"start", "end", "destination"} {
		if corners[i], err = c.loaded(src, line, name); err != nil {
			return 0, false, err
		}
	}
	l, a, b, to := src.Level, corners[0], corners[1], corners[2]
	from := geom.BlockPos{X: min(a.X, b.X), Y: min(a.Y, b.Y), Z: min(a.Z, b.Z)}
	far := geom.BlockPos{X: max(a.X, b.X) - from.X, Y: max(a.Y, b.Y) - from.Y, Z: max(a.Z, b.Z) - from.Z}
	size := int64(far.X+1) * int64(far.Y+1) * int64(far.Z+1)
	switch {
	case size > mostCompared:
		return 0, false, command.Fail("commands.execute.blocks.toobig", mostCompared, size)
	case !chunksLoaded(l, from, shifted(from, far)) || !chunksLoaded(l, to, shifted(to, far)):
		return 0, false, command.Fail("argument.pos.unloaded")
	case !c.work(int(size/16) + 1):
		return 0, false, errVoid
	}
	masked := line.Has("masked")
	for x := range far.X + 1 {
		for y := range far.Y + 1 {
			for z := range far.Z + 1 {
				d := geom.BlockPos{X: x, Y: y, Z: z}
				at, other := shifted(from, d), shifted(to, d)
				state, _ := l.Blocks.Get(at)
				if masked && c.isAir(state) {
					continue
				}
				if s, _ := l.Blocks.Get(other); s != state || !inWorld(l, other) {
					return 0, false, nil
				}
				if c.env.Data.BlockOf(state).Entity != registry.None {
					if same, err := c.sameData(l, at, other); !same {
						return 0, false, err
					}
				}
				compared++
			}
		}
	}
	return compared, true, nil
}

func shifted(p, by geom.BlockPos) geom.BlockPos {
	return geom.BlockPos{X: p.X + by.X, Y: p.Y + by.Y, Z: p.Z + by.Z}
}

func chunksLoaded(l *tick.Level, low, high geom.BlockPos) bool {
	from, to := low.Chunk(), high.Chunk()
	for x := from.X; x <= to.X; x++ {
		for z := from.Z; z <= to.Z; z++ {
			if l.Blocks.Column(geom.ChunkPos{X: x, Z: z}) == nil {
				return false
			}
		}
	}
	return true
}

// sameData compares two block entities. That is work, because it copies both.
func (c *Commands) sameData(l *tick.Level, a, b geom.BlockPos) (bool, error) {
	data, other := c.env.Blocks.Saved(l, a), c.env.Blocks.Saved(l, b)
	if !c.work((command.Size(data)+command.Size(other))/copiedPerWork + 1) {
		return false, errVoid
	}
	return data == nil || nbt.Equal(data, other), nil
}

// comparisons are the signs between two scores. order is below 0 when the first is less.
var comparisons = [...]struct {
	sign  string
	holds func(order int) bool
}{
	{"<", func(order int) bool { return order < 0 }},
	{"<=", func(order int) bool { return order <= 0 }},
	{"=", func(order int) bool { return order == 0 }},
	{">=", func(order int) bool { return order >= 0 }},
	{">", func(order int) bool { return order > 0 }},
}

func (c *Commands) compareScores(holds func(order int) bool) func(*Source, *command.Context) (bool, error) {
	return func(src *Source, line *command.Context) (bool, error) {
		a, hasA, err := c.scoreOf(src, line, "target", "targetObjective")
		if err != nil {
			return false, err
		}
		b, hasB, err := c.scoreOf(src, line, "source", "sourceObjective")
		return hasA && hasB && holds(cmp.Compare(a, b)), err
	}
}

func (c *Commands) scoreMatches(src *Source, line *command.Context) (bool, error) {
	v, has, err := c.scoreOf(src, line, "target", "targetObjective")
	return has && command.Value[command.Bounds[int32]](line, "range").Contains(v), err
}

// scoreOf returns the score of the only owner a line names. has is false when there is none.
func (c *Commands) scoreOf(src *Source, line *command.Context, who, objective string) (v int32, has bool, err error) {
	names, err := c.ownerNames(src, line, who, nobody)
	if err != nil {
		return 0, false, err
	}
	o, err := c.objective(line, objective)
	if err != nil {
		return 0, false, err
	}
	if s := o.Score(names[0]); s != nil {
		return s.Value, true, nil
	}
	return 0, false, nil
}

// pocketFinder reads which things with slots a line names.
type pocketFinder func(src *Source, line *command.Context) ([]loot.Pocket, error)

// pockets are the words for what has slots. place and who name the arguments for a block and for entities, next adds the rest.
func (c *Commands) pockets(place, who string, next func(at *command.Node, find pocketFinder)) []*command.Node {
	var nodes []*command.Node
	add := func(kind string, arg *command.Node, find pocketFinder) {
		next(arg, find)
		nodes = append(nodes, command.Word(kind).Then(arg))
	}
	if c.env.BlockData != nil {
		add("block", command.Arg(place, command.BlockPos()), func(src *Source, line *command.Context) ([]loot.Pocket, error) {
			at, err := c.loaded(src, line, place)
			if err != nil {
				return nil, err
			}
			p, err := c.blockPocket(src, at, "source")
			return []loot.Pocket{p}, err
		})
	}
	if c.env.Slots != nil {
		add("entity", command.Arg(who, command.Entities(c.env.Data)), func(src *Source, line *command.Context) ([]loot.Pocket, error) {
			found, err := c.entities(src, line, who)
			list := make([]loot.Pocket, len(found))
			for i, e := range found {
				list[i] = c.entityPocket(e)
			}
			return list, err
		})
	}
	return nodes
}

// itemsIn counts the items in the slots of a line that match, slotsIn the slots that are there, empty or not.
func (c *Commands) itemsIn(find pocketFinder) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		n, wanted := 0, command.Value[*command.ItemTest](line, "item_predicate")
		err := c.eachSlot(find, src, line, func(s item.Stack) error {
			if !c.work(wanted.Effort(s) / reachedPerWork) {
				return errVoid
			}
			if wanted.Matches(s) {
				n += int(s.Count)
			}
			return nil
		})
		return n, err
	}
}

func (c *Commands) slotsIn(find pocketFinder) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (n int, err error) {
		err = c.eachSlot(find, src, line, func(item.Stack) error { n++; return nil })
		return n, err
	}
}

func (c *Commands) eachSlot(find pocketFinder, src *Source, line *command.Context, visit func(item.Stack) error) error {
	pockets, err := find(src, line)
	if err != nil {
		return err
	}
	slots, name := c.slotsOf(line, "slots")
	x := &loot.Context{}
	if _, file := name.(key.Key); file || name == nil { // only a document asks about more than the slots
		x = c.occasion(src, src.Pos)
		x.Pocket = c.entityPocket
	}
	w := c.tour(x, slots, 1+line.Length("item_predicate")/askedPerWork)
	for _, p := range pockets {
		if err := w.through(p, func(slot loot.Slot) (bool, error) { return true, visit(slot.Get()) }); err != nil {
			return err
		}
	}
	return nil
}
