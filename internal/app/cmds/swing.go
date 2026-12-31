package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const (
	swung      = "commands.swing.success."
	swingTicks = 6 // without a duration in the line
)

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
				c.swing(e, line)
			}
		}
		switch len(arms) {
		case 0:
			return 0, command.Fail("commands.swing.failed.notliving")
		case 1:
			c.report(src, swung+"single", c.nameFor(src, arms[0]))
		default:
			c.report(src, swung+"multiple", len(arms))
		}
		return len(arms), nil
	})
	hands := words(run, "mainhand", "offhand")
	if c.env.SwingAs != nil && command.HasType(c.env.Data, "swing_animation") {
		for _, hand := range hands {
			hand.Then(command.Arg("animation", command.SwingAnimations()).Do(run).Then(command.Arg("duration", command.Time(1)).Do(run)))
		}
	}
	c.add(builtin("swing", command.Gamemaster).Do(run).Then(command.Arg("targets", command.Entities(c.env.Data)).Do(run).Then(hands...)))
}

func (c *Commands) swing(e *entity.Entity, line *command.Context) {
	off := line.Has("offhand")
	kind, own := command.Optional[uint8](line, "animation")
	if !own {
		c.env.Swing(e, off)
		return
	}
	ticks, ok := command.Optional[int32](line, "duration")
	if !ok {
		ticks = swingTicks
	}
	c.env.SwingAs(e, off, kind, ticks)
}
