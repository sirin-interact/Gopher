package game

import (
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// orders carries out the commands in blocks and minecarts.
type orders struct{ *Game }

const (
	usualName = "@"
	everyWord = "*" // in the settings, for all commands
)

func (o orders) Run(m *machine.Machine, at machine.Place) int32 {
	who, line := &operator{game: o.Game, machine: m, at: at}, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Command), "/"))
	if label := labelOf(line); slices.Contains(o.opt.VanillaOrders, label) || slices.Contains(o.opt.VanillaOrders, everyWord) {
		if own := vanillaSpace + label; o.commands.Has(own) {
			line = own + line[len(label):]
		}
	}
	if o.api != nil {
		return o.api.OperatorRun(who, line)
	}
	worked := int32(0)
	src := who.Source()
	src.Tally = &worked
	o.commands.Run(src, line)
	return worked
}

const vanillaSpace = "minecraft:"

// operator is a command block or its minecart while it runs a command.
type operator struct {
	game    *Game
	machine *machine.Machine
	at      machine.Place
}

func (o *operator) May(level int, _ string) bool {
	set := &o.game.land(o.at.Level).settings.Orders
	most := gamemasters
	if set.Level != nil {
		most = *set.Level
	}
	return set.All || level <= most
}

func (o *operator) Name() text.Text {
	if o.machine.Name != nil {
		return *o.machine.Name
	}
	return text.Plain(usualName)
}

func (o *operator) Send(t text.Text) {
	now := time.Now()
	if stamp := o.game.land(o.at.Level).settings.Orders.Stamp; stamp != nil {
		o.machine.Say(t, stamp(now))
		return
	}
	o.machine.Say(t, now.Format(time.TimeOnly))
}

func (o *operator) Place() machine.Place { return o.at }

func (o *operator) Source() *cmds.Source {
	r := rules{o.game}
	return &cmds.Source{
		Sender: o, Body: o.at.Cart, Level: o.at.Level, Pos: o.at.Pos, Rot: o.at.Rot, Machine: true, Unlogged: o.game.opt.SilentOrders,
		Quiet: !r.on(o.at.Level, "minecraft:command_block_output"),
	}
}

// mayOrder tells a player who wants to change a command why that is not possible.
func (g *Game) mayOrder(p *person) bool {
	switch {
	case !(rules{g}).on(p.session.Level(), "minecraft:command_blocks_work"):
		p.session.Send(command.Translate("advMode.notEnabled"))
	case !p.hand.Master():
		p.session.Send(command.Translate("advMode.notAllowed"))
	default:
		return true
	}
	return false
}

func (g *Game) ordered(p *person, line string) {
	if line != "" {
		p.session.Send(command.Translate("advMode.setCommand.success", line))
	}
}

func (g *Game) editBlock(p *person, m in.CommandBlock) {
	if !g.mayOrder(p) || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	o := blocks.Order{Pos: m.Pos, Command: m.Command, Mode: m.Mode, Tracks: m.Track, Conditional: m.Conditional, Always: m.Always}
	if g.blocks.Command(p.session.Level(), &o) {
		g.ordered(p, m.Command)
	}
}

func (g *Game) editCart(p *person, m in.CommandCart) {
	if !g.mayOrder(p) {
		return
	}
	if e := p.session.Level().Ents.ByID(entity.ID(m.Entity)); e != nil && g.entities.Reaches(p.body, e) && g.entities.Order(e, m.Command, m.Track) {
		g.ordered(p, m.Command)
	}
}
