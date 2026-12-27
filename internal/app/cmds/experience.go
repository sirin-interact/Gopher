package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
)

// Experience changes the experience of players.
type Experience interface {
	// Get returns the level, the points towards the next one and how many points that takes.
	Get(p Player) (level, points, needed int32)
	Add(p Player, levels, points int32)
	Set(p Player, level, points int32)
}

func (c *Commands) addExperience() {
	if c.env.Experience == nil {
		return
	}
	d := c.env.Data
	add, set, query := c.do(c.addXP), c.do(c.setXP), c.do(c.queryXP)
	xp := builtin("experience", command.Gamemaster).Then(
		command.Word("add").Then(command.Arg("target", command.Players(d)).Then(
			command.Arg("amount", command.Int()).Do(add).Then(words(add, "points", "levels")...))),
		command.Word("set").Then(command.Arg("target", command.Players(d)).Then(
			command.Arg("amount", command.Int(0)).Do(set).Then(words(set, "points", "levels")...))),
		command.Word("query").Then(command.Arg("target", command.Player(d)).Then(words(query, "points", "levels")...)))
	c.add(xp, builtin("xp", command.Gamemaster).To(xp))
}

// unit completes a message key with what the amount counts.
func unit(line *command.Context, key string) string {
	if line.Has("levels") {
		return key + ".levels"
	}
	return key + ".points"
}

func (c *Commands) addXP(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "target")
	if err != nil {
		return 0, err
	}
	amount := command.Value[int32](line, "amount")
	for p := range playing(targets) {
		if line.Has("levels") {
			c.env.Experience.Add(p, amount, 0)
		} else {
			c.env.Experience.Add(p, 0, amount)
		}
	}
	key, who := c.about(unit(line, "commands.experience.add")+".success", bodies(targets))
	c.report(src, key, amount, who)
	return len(targets), nil
}

func (c *Commands) setXP(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "target")
	if err != nil {
		return 0, err
	}
	amount := command.Value[int32](line, "amount")
	var changed []Player
	for p := range playing(targets) {
		level, points, needed := c.env.Experience.Get(p)
		if line.Has("levels") {
			level = amount
		} else {
			if amount >= needed {
				continue
			}
			points = amount
		}
		c.env.Experience.Set(p, level, points)
		changed = append(changed, p)
	}
	if len(changed) == 0 {
		return 0, command.Fail("commands.experience.set.points.invalid")
	}
	key, who := c.about(unit(line, "commands.experience.set")+".success", bodies(changed))
	c.report(src, key, amount, who)
	return len(changed), nil
}

func (c *Commands) queryXP(src *Source, line *command.Context) (int, error) {
	targets, err := c.players(src, line, "target")
	if err != nil {
		return 0, err
	}
	level, points, _ := c.env.Experience.Get(targets[0])
	amount := points
	if line.Has("levels") {
		amount = level
	}
	c.answer(src, unit(line, "commands.experience.query"), c.nameOf(targets[0].Body()), amount)
	return int(amount), nil
}
