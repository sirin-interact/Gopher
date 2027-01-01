package cmds

import (
	"errors"
	"io/fs"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Pack is a datapack.
type Pack struct {
	Name        string
	Description text.Text
	Source      port.PackSource
	Enabled     bool
	Problem     string // why it cannot be used
	Features    []key.Key
}

// Packs are the datapacks of the world. Everything that is done is called on the tick goroutine, maybe later.
type Packs interface {
	// Known returns what was found the last time.
	Known() []Pack
	// Find looks at the disk again. The packs in use come first, in their order.
	Find(done func([]Pack, error))
	// Use reads the data again with these packs, or with those in use and all new ones when there are none.
	Use(names []string, done func(error))
	Make(name string, about text.Text, done func(error))
}

func (c *Commands) addDatapacks() {
	if c.env.Packs == nil {
		return
	}
	named := func(enabled bool) func(*command.Completion) {
		return func(q *command.Completion) {
			for _, p := range c.env.Packs.Known() {
				if p.Enabled == enabled {
					q.Quoted(p.Name)
				}
			}
		}
	}
	existing := func(run command.Run) *command.Node {
		return command.Arg("existing", command.Quotable()).Hint(named(true)).Do(run)
	}
	enable, list := c.do(c.enablePack), c.do(c.listPacks)
	c.add(
		builtin("datapack", command.Gamemaster).Then(
			command.Word("enable").Then(command.Arg("name", command.Quotable()).Hint(named(false)).Do(enable).Then(
				command.Word("after").Then(existing(enable)), command.Word("before").Then(existing(enable)),
				command.Word("last").Do(enable), command.Word("first").Do(enable))),
			command.Word("disable").Then(command.Arg("name", command.Quotable()).Hint(named(true)).Do(c.do(c.disablePack))),
			command.Word("list").Do(list).Then(command.Word("available").Do(list), command.Word("enabled").Do(list)),
			command.Word("create").Need(command.Owner, "minecraft.command.datapack.create").Then(command.Arg("id", command.Quotable()).Then(
				command.Arg("description", command.Component()).Do(c.do(c.createPack))))),
		builtin("reload", command.Gamemaster).Do(c.do(c.reloadData)))
}

// label shows a pack with where it comes from.
func (p *Pack) label() text.Text {
	colour := "red"
	if p.Enabled {
		colour = "green"
	}
	var source text.Text
	switch p.Source {
	case port.OfGame:
		source = command.Translate("pack.source.builtin")
	case port.Experiment:
		source = command.Translate("pack.source.feature")
	case port.OfWorld:
		source = command.Translate("pack.source.world")
	default:
		source = text.Plain("plugin")
	}
	t := command.Translate("chat.square_brackets", styled(command.Translate("pack.nameAndSource", p.Name, source), "gray", false))
	c, ok := t.Value.(*nbt.Compound)
	if !ok {
		return t
	}
	hint := p.Description
	if p.Problem != "" {
		hint = text.Plain(p.Problem)
	}
	if hint.Value != nil {
		c.Put("hover_event", nbt.NewCompound().Put("action", "show_text").Put("value", hint.Value))
	}
	return text.Text{Value: c.Put("color", colour).Put("insertion", quoted(p.Name))}
}

func listOf(names []key.Key) string {
	list := make([]string, len(names))
	for i, name := range names {
		list[i] = string(name)
	}
	return strings.Join(list, ", ")
}

func quoted(s string) string { return nbt.Format(s) }

func (c *Commands) listPacks(src *Source, line *command.Context) (int, error) {
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Packs.Find(func(packs []Pack, err error) {
			done(func(src *Source) (int, error) {
				if err != nil {
					return 0, err
				}
				total := 0
				for _, kind := range [...]struct {
					name    string
					enabled bool
				}{{"enabled", true}, {"available", false}} {
					other := map[string]string{"enabled": "available", "available": "enabled"}[kind.name]
					if line.Has(other) {
						continue
					}
					var names []text.Text
					for i := range packs {
						if p := &packs[i]; p.Enabled == kind.enabled && (p.Enabled || p.Source != port.Experiment) { // the game hides experiments that are off
							names = append(names, p.label())
						}
					}
					if total += len(names); len(names) == 0 {
						c.answer(src, "commands.datapack.list."+kind.name+".none")
					} else {
						c.answer(src, "commands.datapack.list."+kind.name+".success", len(names), joined(names))
					}
				}
				return total, nil
			})
		})
	})
}

func packNamed(packs []Pack, name string) *Pack {
	if i := slices.IndexFunc(packs, func(p Pack) bool { return p.Name == name }); i >= 0 {
		return &packs[i]
	}
	return nil
}

func (c *Commands) enablePack(src *Source, line *command.Context) (int, error) {
	name := command.Value[string](line, "name")
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Packs.Find(func(packs []Pack, err error) {
			done(func(src *Source) (int, error) {
				if err != nil {
					return 0, err
				}
				p := packNamed(packs, name)
				switch {
				case p == nil:
					return 0, command.Fail("commands.datapack.unknown", name)
				case p.Enabled:
					return 0, command.Fail("commands.datapack.enable.failed", name)
				case p.Source == port.Experiment:
					return 0, command.Fail("commands.datapack.enable.failed.no_flags", name, listOf(p.Features))
				}
				var names []string
				for _, x := range packs {
					if x.Enabled {
						names = append(names, x.Name)
					}
				}
				at := len(names)
				if other, ok := command.Optional[string](line, "existing"); ok {
					switch x := packNamed(packs, other); {
					case x == nil:
						return 0, command.Fail("commands.datapack.unknown", other)
					case !x.Enabled:
						return 0, command.Fail("commands.datapack.disable.failed", other)
					}
					if at = slices.Index(names, other); line.Has("after") {
						at++
					}
				} else if line.Has("first") {
					at = 0
				}
				c.report(src, "commands.datapack.modify.enable", p.label())
				c.use(src, line, slices.Insert(names, at, name))
				return len(names) + 1, nil
			})
		})
	})
}

func (c *Commands) disablePack(src *Source, line *command.Context) (int, error) {
	name := command.Value[string](line, "name")
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Packs.Find(func(packs []Pack, err error) {
			done(func(src *Source) (int, error) {
				if err != nil {
					return 0, err
				}
				p := packNamed(packs, name)
				switch {
				case p == nil:
					return 0, command.Fail("commands.datapack.unknown", name)
				case !p.Enabled:
					return 0, command.Fail("commands.datapack.disable.failed", name)
				case p.Source == port.OfGame, p.Source == port.Experiment:
					return 0, command.Fail("commands.datapack.disable.failed.feature", name)
				}
				names := []string{}
				for _, x := range packs {
					if x.Enabled && x.Name != name {
						names = append(names, x.Name)
					}
				}
				c.report(src, "commands.datapack.modify.disable", p.label())
				c.use(src, line, names)
				return len(names), nil
			})
		})
	})
}

// use has the data read again. Whoever asked hears why when that fails.
func (c *Commands) use(src *Source, line *command.Context, names []string) {
	asker := *src
	c.env.Packs.Use(names, func(err error) {
		if err == nil {
			return
		}
		c.fail(&asker, line.Line, command.Fail("commands.reload.failure"))
		asker.Send(styled(text.Plain(err.Error()), "red", false))
		if !asker.isConsole() {
			c.env.Print("The datapacks stay as they are: " + err.Error())
		}
	})
}

func (c *Commands) reloadData(src *Source, line *command.Context) (int, error) {
	c.report(src, "commands.reload.success")
	c.use(src, line, nil)
	return 0, nil
}

func (c *Commands) createPack(src *Source, line *command.Context) (int, error) {
	name, about := command.Value[string](line, "id"), command.Value[text.Text](line, "description")
	if name == "" || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) }) {
		return 0, command.Fail("commands.datapack.create.invalid_name", name)
	}
	if strings.Trim(name, ".") == "" || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return 0, command.Fail("commands.datapack.create.invalid_full_name", name)
	}
	return c.awaits(src, line.Line, func(done func(ending)) {
		c.env.Packs.Make(name, about, func(err error) {
			done(func(src *Source) (int, error) {
				switch {
				case errors.Is(err, fs.ErrExist):
					return 0, command.Fail("commands.datapack.create.already_exists", name)
				case err != nil:
					c.env.Print("The datapack " + name + " is not created: " + err.Error())
					return 0, command.Fail("commands.datapack.create.io_failure", name)
				}
				c.report(src, "commands.datapack.create.success", name)
				return 1, nil
			})
		})
	})
}
