package cmds

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/sites"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// condition returns how much of what a line asks for there is, and whether that is enough.
type condition func(src *Source, line *command.Context) (found int, holds bool, err error)

// addConditions adds if and unless. Behind a condition the line goes on with the children of x.
func (c *Commands) addConditions(x *command.Node) {
	x.Then(c.conditions("if", x, false), c.conditions("unless", x, true))
}

// test makes n a condition, which filters sources, or answers at the end of a line. With counts it tells how much it found.
func (c *Commands) test(n, x *command.Node, unless, counts bool, holds condition) *command.Node {
	ask := func(src *Source, line *command.Context) (int, bool, error) {
		found, ok, err := holds(src, line)
		if err == nil && c.effort < 0 { // it did not look at everything
			err = errVoid
		}
		return found, ok, err
	}
	return n.Via(x, c.fork(func(src *Source, line *command.Context, next func(Source)) error {
		_, holds, err := ask(src, line)
		if err == nil && holds != unless {
			next(*src)
		}
		return err
	})).Do(c.do(func(src *Source, line *command.Context) (int, error) {
		found, holds, err := ask(src, line)
		switch {
		case err != nil:
			return 0, err
		case holds && unless && counts:
			return 0, command.Fail("commands.execute.conditional.fail_count", found)
		case holds == unless:
			return 0, command.Fail("commands.execute.conditional.fail")
		case holds && counts:
			c.answer(src, "commands.execute.conditional.pass_count", found)
			return found, nil
		}
		c.answer(src, "commands.execute.conditional.pass")
		return 1, nil
	}))
}

// conditions adds every condition behind the word name.
func (c *Commands) conditions(name string, x *command.Node, unless bool) *command.Node {
	d, env, word := c.env.Data, &c.env, command.Word(name)
	is := func(n *command.Node, holds func(*Source, *command.Context) (bool, error)) *command.Node {
		return c.test(n, x, unless, false, func(src *Source, line *command.Context) (int, bool, error) {
			ok, err := holds(src, line)
			return 1, ok, err
		})
	}
	count := func(n *command.Node, find func(*Source, *command.Context) (int, error)) *command.Node {
		return c.test(n, x, unless, true, func(src *Source, line *command.Context) (int, bool, error) {
			found, err := find(src, line)
			return found, found > 0, err
		})
	}
	word.Then(
		command.Word("biome").Then(command.Arg("pos", command.BlockPos()).Then(is(command.Arg("biome", command.Entries(d, "minecraft:worldgen/biome")), c.inBiome))),
		command.Word("data").Then(c.holders("source", "sourcePos", false, func(at *command.Node, find finder) {
			at.Then(count(command.Arg("path", command.Paths()), func(src *Source, line *command.Context) (int, error) {
				h, err := find(src, line)
				if err != nil {
					return 0, err
				}
				data, err := h.read()
				if err != nil {
					return 0, err
				}
				path := command.Value[*command.Path](line, "path")
				if err := c.walk(data, path); err != nil {
					return 0, err
				}
				return len(path.Find(data)), nil
			}))
		})...),
		command.Word("dimension").Then(is(command.Arg("dimension", command.Dimensions(c.dimensions)), c.inDimension)),
		command.Word("entity").Then(count(command.Arg("entities", command.Entities(d)), func(src *Source, line *command.Context) (int, error) {
			return len(c.search(src, command.Value[*command.Selector](line, "entities")).run(src)), nil
		})),
		command.Word("function").Then(c.functionArg().Free().Via(x, c.fork(func(src *Source, line *command.Context, next func(Source)) error {
			times, holds, err := c.ask(src, line)
			if err == nil && c.effort < 0 {
				err = errVoid
			}
			if err == nil && holds != unless {
				for range times {
					next(*src)
				}
			}
			return err
		}))),
		command.Word("loaded").Then(is(command.Arg("pos", command.BlockPos()), c.isLoaded)))
	if env.Blocks != nil {
		word.Then(
			command.Word("block").Then(command.Arg("pos", command.BlockPos()).Then(is(command.Arg("block", command.BlockTests(d)), c.isBlock))),
			command.Word("blocks").Then(command.Arg("start", command.BlockPos()).Then(command.Arg("end", command.BlockPos()).Then(command.Arg("destination", command.BlockPos()).Then(
				c.test(command.Word("all"), x, unless, true, c.sameBlocks), c.test(command.Word("masked"), x, unless, true, c.sameBlocks))))))
	}
	if env.BlockData != nil || env.Slots != nil {
		place, who := "pos", "entities"
		if c.plainNames() {
			place, who = "source", "source"
		}
		word.Then(command.Word("items").Then(c.pockets(place, who, func(at *command.Node, find pocketFinder) {
			at.Then(command.Arg("slots", c.severalSlots()).Then(count(command.Arg("item_predicate", c.itemTests()), c.itemsIn(find))))
		})...))
		if command.HasType(d, "slot_source") {
			word.Then(command.Word("slots").Then(c.pockets(place, who, func(at *command.Node, find pocketFinder) {
				at.Then(count(command.Arg("slots", c.severalSlots()), c.slotsIn(find)))
			})...))
		}
	}
	if env.Loot != nil {
		predicate := c.document("loot_predicate", "command_predicate", "predicate", func(v any, given ...string) (any, error) {
			return env.Loot.Predicate(v, given...)
		})
		word.Then(command.Word("predicate").Then(is(command.Arg("predicate", predicate), func(src *Source, line *command.Context) (bool, error) {
			if !c.work(line.Length("predicate") / askedPerWork) {
				return false, errVoid
			}
			x := c.occasion(src, src.Pos)
			holds := command.Value[func(*loot.Context) bool](line, "predicate")(x)
			return c.work(x.Effort()/drawsPerWork) && holds, nil
		})))
	}
	if env.Scoreboard != nil {
		order := c.objectiveArg("targetObjective").Then(command.Word("matches").Then(is(command.Arg("range", command.IntRange()), c.scoreMatches)))
		for _, by := range comparisons {
			order.Then(command.Word(by.sign).Then(command.Arg("source", command.ScoreHolder(d)).Then(is(c.objectiveArg("sourceObjective"), c.compareScores(by.holds)))))
		}
		word.Then(command.Word("score").Then(command.Arg("target", command.ScoreHolder(d)).Then(order)))
	}
	if env.Stopwatch != nil {
		id := command.Arg("id", command.Key()).Hint(func(q *command.Completion) {
			if env.Stopwatches != nil {
				q.Keys(env.Stopwatches())
			}
		})
		word.Then(command.Word("stopwatch").Then(id.Then(is(command.Arg("range", command.FloatRange()), c.stopwatchIn))))
	}
	return word
}

func (c *Commands) inBiome(src *Source, line *command.Context) (bool, error) {
	at, err := c.loaded(src, line, "pos")
	if err != nil {
		return false, err
	}
	return slices.Contains(command.Value[[]registry.ID](line, "biome"), sites.Site{Level: src.Level}.Biome(at)), nil
}

func (c *Commands) isBlock(src *Source, line *command.Context) (bool, error) {
	at, err := c.loaded(src, line, "pos")
	if err != nil {
		return false, err
	}
	return c.passes(src.Level, at, command.Value[*command.BlockTest](line, "block")), nil
}

func (c *Commands) isLoaded(src *Source, line *command.Context) (bool, error) {
	at, l := command.Value[command.Position](line, "pos").Block(src.origin()), src.Level // the height does not matter
	if l == nil || l.Blocks.Column(at.Chunk()) == nil {
		return false, nil
	}
	return c.env.Active == nil || c.env.Active(l, at.Chunk()), nil
}

func (c *Commands) inDimension(src *Source, line *command.Context) (bool, error) {
	name := command.Value[key.Key](line, "dimension")
	if !slices.Contains(c.dimensions(), name) {
		return false, command.Fail("argument.dimension.invalid", name)
	}
	return src.Level.Dim.Key == name, nil
}

func (c *Commands) stopwatchIn(_ *Source, line *command.Context) (bool, error) {
	name := command.Value[key.Key](line, "id")
	seconds, ok := c.env.Stopwatch(name)
	if !ok {
		return false, command.Fail("commands.stopwatch.does_not_exist", name)
	}
	return command.Value[command.Bounds[float64]](line, "range").Contains(seconds), nil
}
