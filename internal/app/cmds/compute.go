package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// computeAnswer returns the name of a message, whose beginning was misspelt in 26.3.
func (c *Commands) computeAnswer(name string) string {
	if key := "commands.compute.result." + name; c.env.Lang.Has(key) {
		return key
	}
	return "command.compute.result." + name
}

// addCompute shows numbers of the datapacks, in versions that have them.
func (c *Commands) addCompute() {
	if c.env.Loot == nil || !command.HasType(c.env.Data, wholeNumber) || !c.env.Lang.Has(c.computeAnswer("unnamed.exact")) {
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
			command.Word("float").Then(c.amountArg(realNumber, context).Do(run).Then(command.Arg("scale", command.Float()).Do(run))),
			command.Word("integer").Then(c.amountArg(wholeNumber, context).Do(run)))
	}
	c.add(c.occasions(builtin("compute", command.Gamemaster), amounts))
}

func (c *Commands) compute(src *Source, line *command.Context, x *loot.Context) (int, error) {
	n := command.Value[amount](line, "provider")
	if !c.work(n.work) {
		return 0, errVoid
	}
	var (
		result int32
		shown  any
		wrong  error
	)
	if line.Has("integer") {
		result, wrong = n.whole(x)
		shown = result
	} else {
		var v float32
		v, wrong = n.real(x)
		scale, ok := command.Optional[float32](line, "scale")
		if !ok {
			scale = 1
		}
		scaled := v * scale
		result, shown = int32(command.Floor(float64(scaled))), v
		if float32(result) == scaled {
			shown = result
		}
	}
	if !c.work(x.Effort() / drawsPerWork) {
		return 0, errVoid
	}
	about, args := "unnamed.", []any(nil)
	if n.name != "" {
		about, args = "named.", []any{n.name}
	}
	switch {
	case wrong != nil:
		return 0, command.Fail(c.computeAnswer(about+"invalid"), append(args, wrong.Error())...)
	case shown == any(result):
		c.answer(src, c.computeAnswer(about+"exact"), append(args, result)...)
	default:
		c.answer(src, c.computeAnswer(about+"rounded"), append(args, shown, result)...)
	}
	return int(result), nil
}
