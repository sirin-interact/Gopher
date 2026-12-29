package game

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// lent are the rights that a sign lends to those who click on it. They read at most why its commands fail.
type lent struct {
	player
	told bool
}

func (lent) May(level int, _ string) bool { return level <= gamemasters }

func (l lent) Send(t text.Text) {
	if l.told {
		l.player.Send(t)
	}
}

// signed does what a line of a sign asks for when somebody clicks on it.
func (g *Game) signed(p blocks.Player, at blocks.Place, front bool, click *nbt.Compound) {
	who := g.personOf(p.Body())
	if who == nil || !who.alive() || who.session == nil || who.session.Gone() {
		return
	}
	switch action, _ := click.String("action"); action {
	case "run_command":
		line, _ := click.String("command")
		g.signOrder(who, at, front, strings.TrimSpace(line))
	case "show_dialog":
		m := out.Dialog{ID: registry.None}
		switch d, _ := click.Get("dialog"); d := d.(type) {
		case string:
			if m.ID = g.data.ID("minecraft:dialog", key.Key(item.Canonical(d))); m.ID == registry.None {
				return
			}
		case *nbt.Compound:
			m.Body = d
		default:
			return
		}
		who.Send(&m)
	case "custom":
		if name, _ := click.String("id"); g.api != nil && name != "" {
			data, _ := click.Get("payload")
			g.api.Clicked(who.body, in.ClickAction{ID: key.Key(item.Canonical(name)), Data: data})
		}
	}
}

func (g *Game) signOrder(p *person, at blocks.Place, front bool, line string) {
	if g.api != nil {
		line = g.api.SignRun(p.body, at.Pos, front, line)
	}
	if line = strings.TrimPrefix(line, "/"); line == "" || !p.alive() || p.session.Gone() {
		return
	}
	src := cmds.PlayerSource(player{p}, at.Level)
	src.Sender, src.Pos, src.Rot = lent{player{p}, g.land(at.Level).settings.ToldSigns}, block.Middle(at.Pos), geom.Rot{}
	src.Quiet, src.Unlogged, src.Sullen = true, true, true
	g.commands.Run(src, line)
}
