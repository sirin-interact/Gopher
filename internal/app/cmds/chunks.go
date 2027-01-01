package cmds

import (
	"cmp"
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Forced keeps chunks loaded for good, whoever is near.
type Forced interface {
	Forced(*tick.Level) []geom.ChunkPos
	// Force reports false when that was so already.
	Force(l *tick.Level, at geom.ChunkPos, on bool) bool
}

const mostForced = 256 // chunks in one command

func (c *Commands) addForced() {
	if c.env.Forced == nil {
		return
	}
	change := func(name string, on bool) *command.Node {
		run := c.inLevel(func(src *Source, line *command.Context) (int, error) { return c.force(src, line, on) })
		return command.Word(name).Then(command.Arg("from", command.ColumnPos(c.env.Data)).Do(run).Then(command.Arg("to", command.ColumnPos(c.env.Data)).Do(run)))
	}
	c.add(builtin("forceload", command.Gamemaster).Then(
		change("add", true),
		change("remove", false).Then(command.Word("all").Do(c.inLevel(func(src *Source, _ *command.Context) (int, error) {
			for _, at := range c.env.Forced.Forced(src.Level) {
				c.env.Forced.Force(src.Level, at, false)
			}
			c.report(src, "commands.forceload.removed.all", src.Level.Dim.Key)
			return 0, nil
		}))),
		command.Word("query").Do(c.inLevel(c.listForced)).Then(command.Arg("pos", command.ColumnPos(c.env.Data)).Do(c.inLevel(c.askForced)))))
}

func chunkName(at geom.ChunkPos) string {
	return "[" + strconv.Itoa(int(at.X)) + ", " + strconv.Itoa(int(at.Z)) + "]"
}

// chunkIn reads the chunk of a column.
func chunkIn(src *Source, line *command.Context, name string) (geom.ChunkPos, error) {
	at := command.Value[command.Position](line, name).Resolve(src.origin())
	at.Y = 0
	if !inBounds(at) {
		return geom.ChunkPos{}, command.Fail("argument.pos.outofworld")
	}
	return command.BlockAt(at).Chunk(), nil
}

func (c *Commands) force(src *Source, line *command.Context, on bool) (int, error) {
	from, err := chunkIn(src, line, "from")
	if err != nil {
		return 0, err
	}
	to := from
	if _, ok := command.Optional[command.Position](line, "to"); ok {
		if to, err = chunkIn(src, line, "to"); err != nil {
			return 0, err
		}
	}
	from, to = geom.ChunkPos{X: min(from.X, to.X), Z: min(from.Z, to.Z)}, geom.ChunkPos{X: max(from.X, to.X), Z: max(from.Z, to.Z)}
	if n := (int64(to.X) - int64(from.X) + 1) * (int64(to.Z) - int64(from.Z) + 1); n > mostForced {
		return 0, command.Fail("commands.forceload.toobig", mostForced, n)
	}
	n, last, what := 0, from, "added"
	if !on {
		what = "removed"
	}
	var fresh []geom.ChunkPos
	for x := from.X; x <= to.X; x++ {
		for z := from.Z; z <= to.Z; z++ {
			if at := (geom.ChunkPos{X: x, Z: z}); c.env.Forced.Force(src.Level, at, on) {
				n, last, fresh = n+1, at, append(fresh, at)
			}
		}
	}
	if on && c.env.Reach != nil {
		for _, at := range fresh { // the next command of a function may already build there
			if c.env.Reach(src.Level, geom.Vec3{X: float64(at.X)*16 + 8, Z: float64(at.Z)*16 + 8}) != nil {
				break
			}
		}
	}
	switch n {
	case 0:
		return 0, command.Fail("commands.forceload." + what + ".failure")
	case 1:
		c.report(src, "commands.forceload."+what+".single", chunkName(last), src.Level.Dim.Key)
	default:
		c.report(src, "commands.forceload."+what+".multiple", n, src.Level.Dim.Key, chunkName(from), chunkName(to))
	}
	return n, nil
}

func (c *Commands) listForced(src *Source, _ *command.Context) (int, error) {
	list, world := c.env.Forced.Forced(src.Level), src.Level.Dim.Key
	if len(list) == 0 {
		c.complain(src, command.Fail("commands.forceload.added.none", world))
		return 0, nil
	}
	slices.SortFunc(list, func(a, b geom.ChunkPos) int {
		return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(uint32(a.X), uint32(b.X)))
	})
	names := ""
	for i, at := range list {
		if i > 0 {
			names += ", "
		}
		names += chunkName(at)
	}
	if len(list) == 1 {
		c.answer(src, "commands.forceload.list.single", world, names)
	} else {
		c.answer(src, "commands.forceload.list.multiple", len(list), world, names)
	}
	return len(list), nil
}

func (c *Commands) askForced(src *Source, line *command.Context) (int, error) {
	at, err := chunkIn(src, line, "pos")
	if err != nil {
		return 0, err
	}
	if !slices.Contains(c.env.Forced.Forced(src.Level), at) {
		return 0, command.Fail("commands.forceload.query.failure", chunkName(at), src.Level.Dim.Key)
	}
	c.answer(src, "commands.forceload.query.success", chunkName(at), src.Level.Dim.Key)
	return 1, nil
}
