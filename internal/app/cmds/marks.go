package cmds

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Marks change how beings look on the locator bars of others, and how the clients of players draw everything.
type Marks interface {
	// Waypoints are the beings of a world that locator bars show.
	Waypoints(*tick.Level) []*entity.Entity
	// SetIcon reports false for what cannot be on a locator bar. A color below 0 and an empty style stand for the usual ones.
	SetIcon(e *entity.Entity, change func(color *int32, style *key.Key)) bool
	// Tint returns the colour of a team as RGB.
	Tint(color uint8) int32

	PostEffects(Player) []key.Key
	SetPostEffects(Player, []key.Key)
}

const usualPort = 25565

func (c *Commands) addTransfer() {
	if c.env.Display == nil {
		return
	}
	run := c.do(c.transfer)
	c.add(builtin("transfer", command.Admin).Then(command.Arg("hostname", command.Quotable()).Do(run).Then(
		command.Arg("port", command.Int(1, 65535)).Do(run).Then(command.Arg("players", command.Players(c.env.Data)).Do(run)))))
}

func (c *Commands) transfer(src *Source, line *command.Context) (int, error) {
	host, port := command.Value[string](line, "hostname"), int32(usualPort)
	if n, ok := command.Optional[int32](line, "port"); ok {
		port = n
	}
	who, err := c.playersOrSelf(src, line, "players")
	if err != nil {
		return 0, err
	}
	for p := range playing(who) {
		c.env.Display.Show(p, &out.Transfer{Host: host, Port: port})
	}
	if len(who) == 1 {
		c.report(src, "commands.transfer.success.single", who[0].Name(), host, int(port))
	} else {
		c.report(src, "commands.transfer.success.multiple", len(who), host, int(port))
	}
	return len(who), nil
}

func (c *Commands) addWaypoint() {
	if c.env.Marks == nil || !c.env.Lang.Has("commands.waypoint.list.empty") {
		return
	}
	d := c.env.Data
	set := func(answer func(*command.Context) (string, []any), change func(l *command.Context, color *int32, style *key.Key)) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			e, err := c.entity(src, line, "waypoint")
			if err != nil {
				return 0, err
			}
			if !c.env.Marks.SetIcon(e, func(color *int32, style *key.Key) { change(line, color, style) }) {
				return 0, command.Fail("argument.waypoint.invalid")
			}
			name, args := answer(line)
			c.report(src, name, args...)
			return 0, nil
		})
	}
	plain := func(name string) func(*command.Context) (string, []any) {
		return func(*command.Context) (string, []any) { return name, nil }
	}
	const colored, styledKey = "commands.waypoint.modify.color", "commands.waypoint.modify.style"
	named := set(func(l *command.Context) (string, []any) {
		n := command.Value[uint8](l, "color")
		if int(n) >= len(scoreboard.Colors) {
			return "commands.waypoint.modify.color.reset", nil
		}
		return colored, []any{styled(text.Plain(scoreboard.Colors[n]), scoreboard.Colors[n], false)}
	}, func(l *command.Context, color *int32, _ *key.Key) {
		if n := command.Value[uint8](l, "color"); int(n) < len(scoreboard.Colors) {
			*color = c.env.Marks.Tint(n)
		} else {
			*color = -1
		}
	})
	free := set(func(l *command.Context) (string, []any) {
		code := fmt.Sprintf("%06X", command.Value[int32](l, "color"))
		return colored, []any{styled(text.Plain(code), "#"+code, false)}
	}, func(l *command.Context, color *int32, _ *key.Key) { *color = command.Value[int32](l, "color") })
	c.add(builtin("waypoint", command.Gamemaster).Then(
		command.Word("list").Do(c.do(c.listWaypoints)),
		command.Word("modify").Then(command.Arg("waypoint", command.Entity(d)).Then(
			command.Word("color").Then(command.Arg("color", command.TeamColor(c.id("minecraft:command_argument_type", "minecraft:team_color") == registry.None)).Do(named),
				command.Word("hex").Then(command.Arg("color", command.HexColor()).Do(free)),
				command.Word("reset").Do(set(plain("commands.waypoint.modify.color.reset"), func(_ *command.Context, color *int32, _ *key.Key) { *color = -1 }))),
			command.Word("style").Then(command.Word("reset").Do(set(plain(styledKey), func(_ *command.Context, _ *int32, style *key.Key) { *style = "" })),
				command.Word("set").Then(command.Arg("style", command.Key()).Do(set(plain(styledKey),
					func(l *command.Context, _ *int32, style *key.Key) { *style = command.Value[key.Key](l, "style") }))))))))
}

func (c *Commands) listWaypoints(src *Source, _ *command.Context) (int, error) {
	found, where := c.env.Marks.Waypoints(src.Level), string(src.Level.Dim.Key)
	if len(found) == 0 {
		c.answer(src, "commands.waypoint.list.empty", where)
		return 0, nil
	}
	names := make([]text.Text, 0, 2*len(found))
	for _, e := range found {
		shade := int32(0xFFFFFF)
		c.env.Marks.SetIcon(e, func(color *int32, _ *key.Key) { // which only reads the colour
			if *color >= 0 {
				shade = *color
			}
		})
		if len(names) > 0 {
			names = append(names, styled(text.Plain(", "), "gray", false))
		}
		names = append(names, c.pointer(e, where, fmt.Sprintf("#%06X", shade)))
	}
	c.answer(src, "commands.waypoint.list.success", len(found), where, command.Join(names...))
	return len(found), nil
}

// pointer is the name of a waypoint in its colour, which leads there.
func (c *Commands) pointer(e *entity.Entity, dimension, color string) text.Text {
	name, insertion := c.plainName(e), entity.UUID(e.UUID).String()
	if p, ok := c.env.Players.Of(e); ok {
		name, insertion = text.Plain(p.Login()), p.Login()
	}
	shown, ok := c.teamed(e, name).Value.(*nbt.Compound)
	if !ok {
		shown = wrap(name)
	}
	at := block.At(e.Body.Pos)
	return text.Text{Value: shown.Clone().Put("color", color).Put("insertion", insertion).
		Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", fmt.Sprintf("/execute in %s run tp @s %d %d %d", dimension, at.X, at.Y, at.Z))).
		Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", command.Translate("chat.coordinates.tooltip").Value))}
}

// postEffects are those of the game. Resource packs may have others.
var postEffects = []string{"minecraft:creeper", "minecraft:invert", "minecraft:spider"}

func (c *Commands) addPostEffect() {
	if c.env.Marks == nil || !c.env.Lang.Has("commands.posteffect.list.empty") {
		return
	}
	d := c.env.Data
	targets := func() *command.Node { return command.Arg("targets", command.Players(d)) }
	change := func(what string, f func(list []key.Key, name key.Key) []key.Key) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			who, err := c.players(src, line, "targets")
			if err != nil {
				return 0, err
			}
			name, named := command.Optional[key.Key](line, "posteffect")
			n := 0
			for p := range playing(who) {
				old := c.env.Marks.PostEffects(p)
				if now := f(slices.Clone(old), name); !slices.Equal(old, now) {
					c.env.Marks.SetPostEffects(p, now)
					n++
				}
			}
			if n == 0 {
				return 0, command.Fail("commands.posteffect." + what + ".failed")
			}
			var args []any
			if named {
				args = append(args, string(name))
			}
			if len(who) == 1 {
				c.report(src, "commands.posteffect."+what+".success.single", append(args, who[0].Name())...)
			} else {
				c.report(src, "commands.posteffect."+what+".success.multiple", append(args, len(who))...)
			}
			return n, nil
		})
	}
	effect := func(run command.Run) *command.Node {
		return targets().Then(command.Arg("posteffect", command.Key()).Hint(func(q *command.Completion) { q.Words(postEffects...) }).Do(run))
	}
	c.add(builtin("posteffect", command.Gamemaster).Then(
		command.Word("add").Then(effect(change("add", func(list []key.Key, name key.Key) []key.Key {
			if slices.Contains(list, name) {
				return list
			}
			return append(list, name)
		}))),
		command.Word("remove").Then(effect(change("remove", func(list []key.Key, name key.Key) []key.Key {
			return slices.DeleteFunc(list, func(k key.Key) bool { return k == name })
		}))),
		command.Word("clear").Then(targets().Do(change("clear", func([]key.Key, key.Key) []key.Key { return nil }))),
		command.Word("list").Then(command.Arg("target", command.Player(d)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			who, err := c.players(src, line, "target")
			if err != nil {
				return 0, err
			}
			list := c.env.Marks.PostEffects(who[0])
			if len(list) == 0 {
				c.answer(src, "commands.posteffect.list.empty", who[0].Name())
				return 0, nil
			}
			names := make([]text.Text, len(list))
			for i, name := range list {
				names[i] = text.Plain(string(name))
			}
			c.answer(src, "commands.posteffect.list.success", who[0].Name(), len(list), joined(names))
			return len(list), nil
		})))))
}
