package game

import (
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// teamTints are the colours of teams as RGB, in the order of scoreboard.Colors.
var teamTints = [...]int32{
	0x000000, 0x0000AA, 0x00AA00, 0x00AAAA, 0xAA0000, 0xAA00AA, 0xFFAA00, 0xAAAAAA,
	0x555555, 0x5555FF, 0x55FF55, 0x55FFFF, 0xFF5555, 0xFF55FF, 0xFFFF55, 0xFFFFFF,
}

// signal is what the locator bars of others show of a player.
func (g *Game) signal(e *entity.Entity) (s publish.Signal) {
	const sneaks, invisible = 2, 32 // in the shared flags
	p, ok := e.Logic.(*entities.Player)
	if !ok || (rules{g}).Rule(g.entities.Level(e), "minecraft:locator_bar") == 0 {
		return s
	}
	reach := func(name string) float64 {
		id := g.data.ID("minecraft:attribute", key.Key("minecraft:waypoint_"+name))
		if id == registry.None {
			return 0
		}
		return p.Value(id)
	}
	s.Hears = reach("receive_range")
	if s.Color, s.Style = iconOf(e); s.Color >= 0 {
	} else if t := g.teamOf(e); t != nil && t.Color >= 0 && int(t.Color) < len(teamTints) {
		s.Color = teamTints[t.Color]
	}
	if hides := e.Flag(g.sharedFlags, invisible) && p.Mode != entities.Spectator; !hides && !e.Flag(g.sharedFlags, sneaks) && p.Health > 0 {
		s.Sends = reach("transmit_range")
	}
	return s
}

// Saved keys. Both also belong to plugins, which change them with the other data of an entity.
const (
	savedIcon    = "locator_bar_icon"
	savedEffects = "post_effects"
)

// iconOf returns a colour below 0 and an empty style for the usual ones.
func iconOf(e *entity.Entity) (color int32, style key.Key) {
	icon, ok := e.Extra.Compound(savedIcon)
	if !ok {
		return -1, ""
	}
	color, ok = icon.Int32("color")
	if !ok {
		color = -1
	} else {
		color &= 0xFFFFFF
	}
	if name, _ := icon.String("style"); name != "minecraft:default" {
		style = key.Key(name)
	}
	return color, style
}

type marks struct{ *Game }

func (marks) Tint(color uint8) int32 { return teamTints[color] }

func (m marks) Waypoints(l *tick.Level) (list []*entity.Entity) {
	for _, p := range m.people {
		if e := p.body.Entity; m.entities.Level(e) == l && m.signal(e).Sends > 0 {
			list = append(list, e)
		}
	}
	return list
}

func (marks) SetIcon(e *entity.Entity, change func(color *int32, style *key.Key)) bool {
	if entities.LivingOf(e) == nil {
		return false
	}
	color, style := iconOf(e)
	if change(&color, &style); color < 0 && style == "" {
		e.Extra.Delete(savedIcon)
		return true
	}
	icon := nbt.NewCompound()
	if color >= 0 {
		icon.Put("color", color)
	}
	if style == "" {
		style = "minecraft:default"
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.Put(savedIcon, icon.Put("style", string(style)))
	return true
}

func postEffectsOf(e *entity.Entity) (names []key.Key) {
	list, _ := e.Extra.List(savedEffects)
	for i := range list.Len() {
		if name, ok := list.Items[i].(string); ok {
			names = append(names, key.Key(name))
		}
	}
	return names
}

func (m marks) PostEffects(p cmds.Player) []key.Key { return postEffectsOf(p.Body()) }

func (m marks) SetPostEffects(p cmds.Player, names []key.Key) { m.showPostEffects(p.Body(), names) }

// showPostEffects changes how the client of a player draws everything.
func (g *Game) showPostEffects(e *entity.Entity, names []key.Key) {
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	if len(names) == 0 {
		e.Extra.Delete(savedEffects)
	} else {
		list := nbt.NewList(nbt.String)
		for _, name := range names {
			list.Append(string(name))
		}
		e.Extra.Put(savedEffects, list)
	}
	g.personOf(e).Send(&out.PostEffects{List: names})
}
