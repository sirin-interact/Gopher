package cmds

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Locator finds the nearest structure or biome.
type Locator interface {
	// Locate calls done on the tick goroutine, maybe much later. Its place is nil when there is none near enough. name is an entry of
	// the registry, or a tag with a # in front.
	Locate(l *tick.Level, from geom.BlockPos, biome bool, name string, done func(at *geom.BlockPos, found key.Key))
}

func (c *Commands) addLocate() {
	if c.env.Locator == nil {
		return
	}
	word := func(name string, biome bool, unknown string) *command.Node {
		if !c.env.Lang.Has(unknown) {
			unknown = ""
		}
		folder := "worldgen/" + name
		return command.Word(name).Then(command.Arg(name, command.Listed(key.MC(folder), unknown,
			func() []key.Key { return c.fileNames(folder, ".json") }, func() []key.Key { return c.fileNames("tags/"+folder, ".json") })).
			Do(c.inLevel(func(src *Source, line *command.Context) (int, error) { return c.locate(src, line, name, biome) })))
	}
	c.add(builtin("locate", command.Gamemaster).Then(word("structure", false, "commands.locate.structure.invalid"), word("biome", true, "")))
}

// locate answers when the search is over, because that can take minutes. Until then the command counts as done.
func (c *Commands) locate(src *Source, line *command.Context, kind string, biome bool) (int, error) {
	name, from := command.Value[string](line, kind), command.BlockAt(src.Pos)
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Locator.Locate(src.Level, from, biome, name, func(at *geom.BlockPos, found key.Key) {
			done(func(src *Source) (int, error) {
				if at == nil {
					return 0, command.Fail("commands.locate."+kind+".not_found", name)
				}
				shown, height := text.Plain(name), "~"
				if name[0] == '#' {
					shown = text.Plain(name + " (" + string(found) + ")")
				}
				away := math.Hypot(float64(at.X)-float64(from.X), float64(at.Z)-float64(from.Z))
				if biome {
					height, away = strconv.Itoa(int(at.Y)), math.Hypot(away, float64(at.Y)-float64(from.Y))
				}
				c.answer(src, "commands.locate."+kind+".success", shown, wayTo(*at, height), int(away))
				return int(away), nil
			})
		})
	})
}

// ending is the rest of a command that had to wait.
type ending func(src *Source) (int, error)

// awaits runs a command that may end later, which counts as done until then. begin calls done once, on the tick goroutine.
func (c *Commands) awaits(src *Source, line string, begin func(done func(ending))) (int, error) {
	var (
		result   = 1
		failure  error
		returned bool
		asker    = *src
	)
	begin(func(end ending) {
		n, err := end(&asker)
		if !returned {
			result, failure = n, err
		} else if err != nil {
			c.fail(&asker, line, err)
		}
	})
	returned = true
	return result, failure
}

// wayTo shows a place that a click leads to.
func wayTo(at geom.BlockPos, height string) text.Text {
	x, z := strconv.Itoa(int(at.X)), strconv.Itoa(int(at.Z))
	t := command.Translate("chat.square_brackets", command.Translate("chat.coordinates", at.X, height, at.Z))
	c, ok := t.Value.(*nbt.Compound)
	if !ok {
		return t
	}
	return text.Text{Value: c.Put("color", "green").
		Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", "/tp @s "+x+" "+height+" "+z)).
		Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", command.Translate("chat.coordinates.tooltip").Value))}
}
