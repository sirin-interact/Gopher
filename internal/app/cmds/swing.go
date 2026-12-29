package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const swung = "commands.swing.success."

// addSwing lets beings move an arm, in versions that have a command for it.
func (c *Commands) addSwing() {
	if c.env.Swing == nil || c.env.Beings == nil || !c.env.Lang.Has(swung+"single") {
		return
	}
	run := c.do(func(src *Source, line *command.Context) (int, error) {
		found, err := c.entitiesOrSelf(src, line, "targets")
		if err != nil {
			return 0, err
		}
		var arms []*entity.Entity
		for _, e := range found {
			if c.env.Beings.Attributes(e) != nil {
				arms = append(arms, e)
				c.env.Swing(e, line.Has("offhand"))
			}
		}
		switch len(arms) {
		case 0:
			return 0, command.Fail("commands.swing.failed.notliving")
		case 1:
			c.report(src, swung+"single", c.nameOf(arms[0]))
		default:
			c.report(src, swung+"multiple", len(arms))
		}
		return len(arms), nil
	})
	c.add(builtin("swing", command.Gamemaster).Do(run).Then(command.Arg("targets", command.Entities(c.env.Data)).Do(run).Then(words(run, "mainhand", "offhand")...)))
}
