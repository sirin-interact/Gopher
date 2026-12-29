package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const dayLength = 24000

// partsOfDay are the names the time command knows in versions without world clocks.
var partsOfDay = [...]struct {
	name  string
	ticks int64
}{{"day", 1000}, {"noon", 6000}, {"night", 13000}, {"midnight", 18000}}

// addDayTime registers the time command of versions without world clocks.
func (c *Commands) addDayTime() {
	set := command.Word("set")
	for _, part := range partsOfDay {
		set.Then(command.Word(part.name).Do(c.do(func(src *Source, _ *command.Context) (int, error) {
			return c.setDayTime(src, part.ticks, part.ticks)
		})))
	}
	set.Then(command.Arg("time", command.Time(0)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
		ticks := int64(command.Value[int32](line, "time"))
		return c.setDayTime(src, ticks, ticks)
	})))
	add := command.Arg("time", command.Time(0)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
		ticks := c.dayTime(src.Level) + int64(command.Value[int32](line, "time"))
		return c.setDayTime(src, ticks, ticks%dayLength)
	}))
	query := func(name string, read func(*tick.Level) int64) *command.Node {
		return command.Word(name).Do(c.inLevel(func(src *Source, _ *command.Context) (int, error) {
			v := read(src.Level)
			c.answer(src, "commands.time.query", v)
			return int(v), nil
		}))
	}
	c.add(builtin("time", command.Gamemaster).Then(set, command.Word("add").Then(add), command.Word("query").Then(
		query("daytime", func(l *tick.Level) int64 { return c.dayTime(l) % dayLength }),
		query("gametime", func(l *tick.Level) int64 { return c.env.Clocks.GameTime(l) % timeLimit }),
		query("day", func(l *tick.Level) int64 { return c.dayTime(l) / dayLength % timeLimit }))))
}

func (c *Commands) dayTime(l *tick.Level) int64 { return c.env.Clocks.Clock(l, registry.None).Ticks }

// setDayTime tells the source the number shown.
func (c *Commands) setDayTime(src *Source, ticks, shown int64) (int, error) {
	clock := c.env.Clocks.Clock(src.Level, registry.None)
	clock.Ticks = ticks
	c.env.Clocks.SetClock(src.Level, registry.None, clock)
	c.report(src, "commands.time.set", shown)
	return int(ticks % dayLength), nil
}
