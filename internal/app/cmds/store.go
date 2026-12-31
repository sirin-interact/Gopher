package cmds

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// target finds out where a number goes when its step runs. put writes it there when the command has ended.
type target func(src *Source, line *command.Context) (put func(v int32), err error)

// storeCost is the work of one store, because every source keeps what it needs for it until the line ends.
const storeCost = 16

// addStore adds the words that keep the result of a line. Behind them the line goes on with the children of x.
func (c *Commands) addStore(x *command.Node) {
	store := command.Word("store")
	for _, what := range [...]string{"result", "success"} {
		store.Then(command.Word(what).Then(c.places(func(last *command.Node, find target) *command.Node {
			return last.Via(x, c.turn(func(src *Source, line *command.Context) error {
				if !c.work(storeCost) {
					return errVoid
				}
				put, err := find(src, line)
				if err != nil {
					return err
				}
				src.want(func(ok bool, result int) {
					switch {
					case what == "result":
						put(int32(result)) // a seed is longer
					case ok:
						put(1)
					default:
						put(0)
					}
				})
				return nil
			}))
		})...))
	}
	x.Then(store)
}

// places are the words for everything a number can go to. end finishes each of them.
func (c *Commands) places(end func(last *command.Node, find target) *command.Node) []*command.Node {
	nodes := c.holders("target", "targetPos", true, func(at *command.Node, find finder) {
		path := command.Arg("path", command.Paths())
		for _, n := range numbers {
			path.Then(command.Word(n.name).Then(end(command.Arg("scale", command.Double()), c.intoData(find, n.of))))
		}
		at.Then(path)
	})
	if c.env.Bars != nil {
		names := func(q *command.Completion) { q.Keys(c.env.Bars.Names()) }
		nodes = append(nodes, command.Word("bossbar").Then(command.Arg("id", command.Key()).Hint(names).Then(
			end(command.Word("value"), c.intoBar(false)), end(command.Word("max"), c.intoBar(true)))))
	}
	if c.env.Scoreboard != nil {
		nodes = append(nodes, command.Word("score").Then(command.Arg("targets", command.ScoreHolders(c.env.Data)).Then(
			end(c.objectiveArg("objective"), c.intoScore))))
	}
	return nodes
}

// numbers are the types a result can have in data. The small ones take the lower bits of an int.
var numbers = [...]struct {
	name string
	of   func(float64) any
}{
	{"byte", func(x float64) any { return int8(toInt(x)) }},
	{"short", func(x float64) any { return int16(toInt(x)) }},
	{"int", func(x float64) any { return toInt(x) }},
	{"long", func(x float64) any { return command.Whole(x) }},
	{"float", func(x float64) any { return float32(x) }},
	{"double", func(x float64) any { return x }},
}

func toInt(x float64) int32 { return int32(min(max(command.Whole(x), math.MinInt32), math.MaxInt32)) }

func (c *Commands) intoData(find finder, number func(float64) any) target {
	return func(src *Source, line *command.Context) (func(int32), error) {
		h, err := find(src, line)
		if err != nil {
			return nil, err
		}
		path, scale := command.Value[*command.Path](line, "path"), command.Value[float64](line, "scale")
		return func(v int32) {
			_ = h.edit(func(data *nbt.Compound) error { // nobody hears about what cannot be stored
				if err := c.walk(data, path); err != nil {
					return err
				}
				_, err := c.changePath(path, data, c.room, func(any) (any, error) { return c.keep(number(float64(v)*scale+0), path.Len()) })
				return err
			})
		}, nil
	}
}

func (c *Commands) intoBar(most bool) target {
	return func(_ *Source, line *command.Context) (func(int32), error) {
		id := command.Value[key.Key](line, "id")
		if !slices.Contains(c.env.Bars.Names(), id) {
			return nil, command.Fail("commands.bossbar.unknown", id)
		}
		return func(v int32) { c.env.Bars.SetBar(id, most, v) }, nil
	}
}

func (c *Commands) intoScore(src *Source, line *command.Context) (func(int32), error) {
	names, err := c.ownerNames(src, line, "targets", c.everybody)
	if err != nil {
		return nil, err
	}
	o, err := c.objective(line, "objective")
	if err != nil {
		return nil, err
	}
	if !c.work(len(names)) {
		return nil, errVoid
	}
	return func(v int32) {
		if o.Criterion.Fixed() { // the game finds out too late, too
			c.tripped = c.tripped || len(names) > 0
			return
		}
		for _, name := range names {
			c.board().Put(o, name, v)
		}
	}, nil
}
