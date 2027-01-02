package cmds

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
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

const entityProfile = "commands.fetchprofile.entity.success"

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
						c.answer(src, "commands.fetchprofile."+kind+".success", who, profileLinks(p))
						return 1, nil
					})
				})
			})
		})
	}
	node := builtin("fetchprofile", command.Gamemaster).Then(
		command.Word("name").Then(command.Arg("name", command.Rest()).Do(find("name", func(line *command.Context) string { return command.Value[string](line, "name") }))),
		command.Word("id").Then(command.Arg("id", command.UUID()).Do(find("id", func(line *command.Context) string { return entity.UUID(command.Value[[16]byte](line, "id")).String() }))))
	if c.env.Lang.Has(entityProfile) {
		node.Then(command.Word("entity").Then(command.Arg("entity", command.Entity(c.env.Data)).Do(c.do(func(src *Source, line *command.Context) (int, error) {
			e, err := c.entity(src, line, "entity")
			if err != nil {
				return 0, err
			}
			if !c.withProfile(e, func(t text.Text) { c.answer(src, entityProfile, c.nameOf(e), t) }) {
				return 0, command.Fail("commands.fetchprofile.no_profile", c.nameOf(e))
			}
			return 1, nil
		}))))
	}
	c.add(node)
}

// ShowProfile tells a player the profile of a being, as if it had asked with /fetchprofile.
func (c *Commands) ShowProfile(p Player, l *tick.Level, e *entity.Entity) {
	if c.env.Access != nil && c.env.Access.Profiles != nil && c.env.Lang.Has(entityProfile) {
		c.withProfile(e, func(t text.Text) { c.answer(PlayerSource(p, l), entityProfile, c.nameOf(e), t) })
	}
}

// withProfile hands over the links to the profile of a player or a mannequin. It reports false for all others, who have none.
func (c *Commands) withProfile(e *entity.Entity, tell func(text.Text)) bool {
	p, ok := c.env.Players.Of(e)
	if !ok {
		profile, ok := c.mannequin(e)
		if ok {
			tell(linksOf(profile))
		}
		return ok
	}
	c.env.Access.Profiles.Find(p.Login(), func(x port.Profile, ok bool) { // who is there is known at once
		if ok {
			tell(profileLinks(x))
		}
	})
	return true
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

func profileLinks(p port.Profile) text.Text {
	saved := nbt.NewCompound().Put("name", p.Name).Put("id", entity.UUID(p.ID).Ints())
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
	return linksOf(saved)
}

// linksOf offers what somebody may want to do with a profile.
func linksOf(profile *nbt.Compound) text.Text {
	form := nbt.Format(profile)
	link := func(action, field, value, label string, with ...any) text.Text {
		t := command.Translate(label, with...)
		if tree, ok := t.Value.(*nbt.Compound); ok {
			tree.Put("color", "green").Put("click_event", nbt.NewCompound().Put("action", action).Put(field, value))
		}
		return command.Translate("chat.square_brackets", t)
	}
	head := text.Text{Value: nbt.NewCompound().Put("player", profile).Put("color", "white")}
	return command.Join(
		link("copy_to_clipboard", "value", form, "commands.fetchprofile.copy_component"), text.Plain(" "),
		link("run_command", "command", "give @s minecraft:player_head[profile="+form+"]", "commands.fetchprofile.give_item"), text.Plain(" "),
		link("run_command", "command", "summon minecraft:mannequin ~ ~ ~ {profile:"+form+"}", "commands.fetchprofile.summon_mannequin"), text.Plain(" "),
		link("copy_to_clipboard", "value", "{player:"+form+"}", "commands.fetchprofile.copy_text", head),
	)
}
