package cmds

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	creativeMode  = 1
	spectatorMode = 3
)

// Cameras let spectators look through the eyes of others.
type Cameras interface {
	// Spectate takes nil for the eyes of the player itself. It reports false when nothing changed.
	Spectate(p Player, e *entity.Entity) bool
}

func (c *Commands) addSpectate() {
	if c.env.Cameras == nil {
		return
	}
	run := c.do(c.spectate)
	c.add(builtin("spectate", command.Gamemaster).Do(run).Then(command.Arg("target", command.Entity(c.env.Data)).Do(run).Then(
		command.Arg("player", command.Player(c.env.Data)).Do(run))))
}

func (c *Commands) spectate(src *Source, line *command.Context) (int, error) {
	var target *entity.Entity
	if _, ok := command.Optional[*command.Selector](line, "target"); ok {
		e, err := c.entity(src, line, "target")
		if err != nil {
			return 0, err
		}
		target = e
	}
	who, err := c.playersOrSelf(src, line, "player")
	if err != nil {
		return 0, err
	}
	p := who[0]
	switch {
	case target == p.Body():
		return 0, command.Fail("commands.spectate.self")
	case p.Mode() != spectatorMode:
		return 0, command.Fail("commands.spectate.not_spectator", p.Name())
	case target != nil && c.env.Data.Entities[target.Type].TrackRange == 0:
		return 0, command.Fail("commands.spectate.cannot_spectate", c.nameOf(target))
	}
	if c.env.Cameras.Spectate(p, target); target == nil {
		c.answer(src, "commands.spectate.success.stopped")
	} else {
		c.answer(src, "commands.spectate.success.started", c.nameOf(target))
	}
	return 1, nil
}

func (c *Commands) addDialog() {
	d := c.env.Data
	if c.env.Display == nil || !command.HasType(d, "dialog") {
		return
	}
	targets := func() *command.Node { return command.Arg("targets", command.Players(d)) }
	dialogs := command.Documents(command.Document{
		Type: "dialog", Registry: "minecraft:dialog",
		Names: func() []key.Key { return d.Reg["minecraft:dialog"].Keys },
		Read: func(v any) (any, bool, error) {
			m := out.Dialog{ID: registry.None}
			if name, ok := v.(key.Key); ok {
				m.ID = d.ID("minecraft:dialog", name)
				return m, m.ID != registry.None, nil
			}
			if m.Body, _ = v.(*nbt.Compound); m.Body == nil {
				return nil, true, errors.New("want an object")
			}
			if c.env.Check != nil {
				if err := c.env.Check(&m); err != nil {
					return nil, true, err
				}
			}
			return m, true, nil
		},
	})
	show := func(m func(*command.Context) out.Dialog, key string) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			who, err := c.players(src, line, "targets")
			if err != nil {
				return 0, err
			}
			message := m(line)
			for p := range playing(who) {
				c.env.Display.Show(p, &message)
			}
			if len(who) == 1 {
				c.report(src, key+".single", who[0].Name())
			} else {
				c.report(src, key+".multiple", len(who))
			}
			return len(who), nil
		})
	}
	c.add(builtin("dialog", command.Gamemaster).Then(
		command.Word("show").Then(targets().Then(command.Arg("dialog", dialogs).Do(show(func(line *command.Context) out.Dialog { return command.Value[out.Dialog](line, "dialog") }, "commands.dialog.show")))),
		command.Word("clear").Then(targets().Do(show(func(*command.Context) out.Dialog { return out.Dialog{ID: registry.None} }, "commands.dialog.clear")))))
}

func (c *Commands) addFetchProfile() {
	if c.env.Access == nil || c.env.Access.Profiles == nil || !c.env.Lang.Has("commands.fetchprofile.name.success") {
		return
	}
	find := func(kind string, wanted func(*command.Context) string) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			who := wanted(line)
			return c.awaits(src, line.Line, func(done func(ending)) {
				c.env.Access.Profiles.Find(who, func(p port.Profile, ok bool) {
					done(func(src *Source) (int, error) {
						if !ok {
							return 0, command.Fail("commands.fetchprofile."+kind+".failure", who)
						}
						c.answer(src, "commands.fetchprofile."+kind+".success", who, c.profileLinks(p))
						return 1, nil
					})
				})
			})
		})
	}
	node := builtin("fetchprofile", command.Gamemaster).Then(
		command.Word("name").Then(command.Arg("name", command.Rest()).Do(find("name", func(line *command.Context) string { return command.Value[string](line, "name") }))),
		command.Word("id").Then(command.Arg("id", command.UUID()).Do(find("id", func(line *command.Context) string { return formatUUID(command.Value[[16]byte](line, "id")) }))))
	if c.env.Lang.Has("commands.fetchprofile.entity.success") {
		node.Then(command.Word("entity").Then(command.Arg("entity", command.Entity(c.env.Data)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			e, err := c.entity(src, line, "entity")
			if err != nil {
				return 0, err
			}
			p, ok := c.env.Players.Of(e)
			if !ok {
				if profile, ok := c.mannequin(e); ok {
					c.answer(src, "commands.fetchprofile.entity.success", c.nameOf(e), command.Join(c.linksOf(profile)...))
					return 1, nil
				}
				return 0, command.Fail("commands.fetchprofile.no_profile", c.nameOf(e))
			}
			c.env.Access.Profiles.Find(p.Login(), func(x port.Profile, ok bool) { // who is there is known at once
				if ok {
					c.answer(src, "commands.fetchprofile.entity.success", c.nameOf(e), c.profileLinks(x))
				}
			})
			return 1, nil
		}))))
	}
	c.add(node)
}

// mannequin returns the profile that a mannequin looks like.
func (c *Commands) mannequin(e *entity.Entity) (*nbt.Compound, bool) {
	if c.env.Data.Entities[e.Type].Class != "Mannequin" {
		return nil, false
	}
	if p, ok := c.env.Entities.Save(e).Compound("profile"); ok {
		return p, true
	}
	return nbt.NewCompound(), true
}

func (c *Commands) profileLinks(p port.Profile) text.Text {
	saved := nbt.NewCompound().Put("name", p.Name).Put("id", idInts(p.ID))
	list := nbt.NewList(nbt.CompoundKind)
	for _, x := range p.Properties {
		one := nbt.NewCompound().Put("name", x.Name).Put("value", x.Value)
		if x.Signature != "" {
			one.Put("signature", x.Signature)
		}
		list.Append(one)
	}
	if list.Len() > 0 {
		saved.Put("properties", list)
	}
	return command.Join(append([]text.Text{text.Plain(p.Name), text.Plain(" ")}, c.linksOf(saved)...)...)
}

// linksOf offers what somebody may want to do with a profile.
func (c *Commands) linksOf(profile *nbt.Compound) []text.Text {
	form := nbt.Format(profile)
	link := func(label, action, field, value string) text.Text {
		t := command.Translate("chat.square_brackets", command.Translate(label))
		if tree, ok := t.Value.(*nbt.Compound); ok {
			tree.Put("color", "green").Put("click_event", nbt.NewCompound().Put("action", action).Put(field, value))
		}
		return t
	}
	return []text.Text{
		link("commands.fetchprofile.copy_component", "copy_to_clipboard", "value", form), text.Plain(" "),
		link("commands.fetchprofile.give_item", "run_command", "command", "give @s minecraft:player_head[minecraft:profile="+form+"]"), text.Plain(" "),
		link("commands.fetchprofile.summon_mannequin", "run_command", "command", "summon minecraft:mannequin ~ ~ ~ {profile:"+form+"}"),
	}
}

func idInts(id [16]byte) []int32 {
	list := make([]int32, 4)
	for i, x := range id {
		list[i/4] = list[i/4]<<8 | int32(x)
	}
	return list
}
