package cmds

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// computeAnswer returns the name of a message, whose beginning was misspelt in 26.3.
func (c *Commands) computeAnswer(name string) string {
	if key := "commands.compute.result.unnamed." + name; c.env.Lang.Has(key) {
		return key
	}
	return "command.compute.result.unnamed." + name
}

// addCompute shows numbers of the datapacks, in versions that have them.
func (c *Commands) addCompute() {
	if c.env.Loot == nil || !command.HasType(c.env.Data, wholeNumber) || !c.env.Lang.Has(c.computeAnswer("exact")) {
		return
	}
	amounts := func(at *command.Node, context string, find occasion) *command.Node {
		run := c.inLevel(func(src *Source, line *command.Context) (int, error) {
			x, err := find(src, line)
			if err != nil {
				return 0, err
			}
			return c.compute(src, line, x)
		})
		return at.Then(
			command.Word("float").Then(c.amountArg("provider", realNumber, context).Do(run).Then(command.Arg("scale", command.Float()).Do(run))),
			command.Word("integer").Then(c.amountArg("provider", wholeNumber, context).Do(run)))
	}
	c.add(c.occasions(builtin("compute", command.Gamemaster), amounts))
}

func (c *Commands) compute(src *Source, line *command.Context, x *loot.Context) (int, error) {
	n := command.Value[amount](line, "provider")
	if !c.work(n.work) {
		return 0, errVoid
	}
	exact, whole := 0.0, line.Has("integer")
	if whole {
		exact = float64(n.whole(x))
	} else if exact = float64(n.real(x)); !whole {
		if scale, ok := command.Optional[float32](line, "scale"); ok {
			exact *= float64(scale)
		}
	}
	if !c.work(x.Effort() / drawsPerWork) {
		return 0, errVoid
	}
	if x.Invalid() || math.IsNaN(exact) || math.IsInf(exact, 0) {
		return 0, command.Fail(c.computeAnswer("invalid"), exact)
	}
	rounded := int(command.Whole(math.Floor(exact)))
	if float64(rounded) == exact {
		c.report(src, c.computeAnswer("exact"), rounded)
	} else {
		c.report(src, c.computeAnswer("rounded"), exact, rounded)
	}
	return rounded, nil
}
