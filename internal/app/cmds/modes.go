package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Modes changes game modes.
type Modes interface {
	// SetMode reports false when p had the mode already or a plugin refused, which may say why.
	SetMode(p Player, mode uint8) (changed bool, why text.Text)
}

// about names one target or counts several. It completes a message key with .single or .multiple.
func (c *Commands) about(src *Source, key string, targets []*entity.Entity) (string, any) {
	if len(targets) == 1 {
		return key + ".single", c.nameFor(src, targets[0])
	}
	return key + ".multiple", len(targets)
}

func bodies(players []Player) []*entity.Entity {
	list := make([]*entity.Entity, len(players))
	for i, p := range players {
		list[i] = p.Body()
	}
	return list
}

func (c *Commands) addModes() {
	if c.env.Modes == nil {
		return
	}
	run := c.do(c.gamemode)
	c.add(builtin("gamemode", command.Gamemaster).Then(
		command.Arg("gamemode", command.GameModes()).Do(run).Then(
			command.Arg("target", command.Players(c.env.Data)).Do(run))))
	if c.env.DefaultMode != nil {
		c.add(builtin("defaultgamemode", command.Gamemaster).Then(command.Arg("gamemode", command.GameModes()).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			mode := command.Value[uint8](line, "gamemode")
			c.env.DefaultMode(mode)
			changed := 0
			if c.env.ForceMode != nil {
				changed = c.env.ForceMode(mode)
			}
			c.report(src, "commands.defaultgamemode.success", command.Translate("gameMode."+command.GameModeName(mode)))
			return changed, nil
		}))))
	}
}

func (c *Commands) gamemode(src *Source, line *command.Context) (int, error) {
	targets, err := c.playersOrSelf(src, line, "target")
	if err != nil {
		return 0, err
	}
	mode := command.Value[uint8](line, "gamemode")
	name := command.Translate("gameMode." + command.GameModeName(mode))
	changed := 0
	for p := range playing(targets) {
		if ok, why := c.env.Modes.SetMode(p, mode); !ok {
			if why.Value != nil {
				src.Send(why)
			}
			continue
		}
		changed++
		if p == src.Player {
			c.report(src, "commands.gamemode.success.self", name)
			continue
		}
		if c.rule(src, feedbackRule) {
			p.Send(command.Translate("gameMode.changed", name))
		}
		c.report(src, "commands.gamemode.success.other", c.nameFor(src, p.Body()), name)
	}
	return changed, nil
}

// playersOrSelf resolves an optional argument that stands for the source when it is missing.
func (c *Commands) playersOrSelf(src *Source, line *command.Context, name string) ([]Player, error) {
	if _, ok := command.Optional[*command.Selector](line, name); ok {
		return c.players(src, line, name)
	}
	if src.Player == nil {
		return nil, command.Fail("permissions.requires.player")
	}
	return []Player{src.Player}, nil
}

func (c *Commands) entitiesOrSelf(src *Source, line *command.Context, name string) ([]*entity.Entity, error) {
	if _, ok := command.Optional[*command.Selector](line, name); ok {
		return c.entities(src, line, name)
	}
	if src.Body == nil {
		return nil, command.Fail("permissions.requires.entity")
	}
	return []*entity.Entity{src.Body}, nil
}
