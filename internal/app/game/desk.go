package game

import (
	"slices"
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const offHandSlot = -1 // as plugins count

// writeBook puts what a player has typed into a book, unless a plugin refuses.
func (g *Game) writeBook(p *person, m in.BookText) {
	if g.api == nil {
		p.screen.Write(m, p.body.Name, nil)
		return
	}
	p.screen.Write(m, p.body.Name, func(old, now item.Stack) (item.Stack, bool) {
		x := plugapi.Editing{Slot: int(m.Slot), Old: old, New: now, Signs: m.Signed}
		if x.Slot == inventory.Offhand {
			x.Slot = offHandSlot
		}
		ok := g.api.Writing(p.body, &x)
		return x.New, ok
	})
}

// chooseMode is for the keys with which operators change their mode.
func (g *Game) chooseMode(p *person, m in.ChooseMode) {
	if p.session.May(command.Gamemaster, "minecraft.command.gamemode") {
		g.keyed = true
		g.commands.Run(typed{g}.source(p.session), "minecraft:gamemode "+command.GameModeName(m.Mode))
		g.keyed = false
	}
}

// mayTune reports whether a player may choose and lock the difficulty in the options of its client.
func (p *person) mayTune() bool {
	return p.session.May(command.Gamemaster, "minecraft.command.difficulty")
}

func (g *Game) chooseDifficulty(p *person, m in.ChooseDifficulty) {
	if !p.mayTune() {
		return
	}
	r, l := rules{g}, p.session.Level()
	if now := r.difficultyOf(l); now.Locked {
		p.Send(now)
		return
	}
	r.SetDifficulty(l, m.Difficulty)
}

func (g *Game) lockDifficulty(p *person, m in.LockDifficulty) {
	if p.mayTune() {
		rules{g}.lockDifficulty(p.session.Level(), m.On)
	}
}

// mayRule reports whether a player may change the rules of the game on the screen that its client has for that.
func (p *person) mayRule() bool {
	return p.session.May(command.Gamemaster, "minecraft.command.gamerule")
}

func (g *Game) showRules(p *person) {
	if !p.mayRule() {
		return
	}
	m := &out.Rules{}
	r, l := rules{g}, p.session.Level()
	for _, one := range r.Rules() {
		v := r.Rule(l, one.Name)
		value := strconv.Itoa(int(v))
		if one.Switch {
			value = strconv.FormatBool(v != 0)
		}
		m.Values = append(m.Values, out.Rule{Name: one.Name, Value: value})
	}
	p.Send(m)
}

// setRules takes over what an operator has chosen on that screen, as far as it makes sense.
func (g *Game) setRules(p *person, m in.SetRules) {
	if !p.mayRule() {
		return
	}
	all := rules{g}.Rules()
	for _, want := range m.Rules {
		i := slices.IndexFunc(all, func(r cmds.Rule) bool { return r.Name == want.Name })
		if i < 0 || !p.here { // a plugin has heard of the last one
			continue
		}
		line := "minecraft:gamerule " + string(want.Name) + " " + want.Value
		if on, err := strconv.ParseBool(want.Value); all[i].Switch && err == nil && want.Value == strconv.FormatBool(on) {
			g.commands.Run(typed{g}.source(p.session), line)
		} else if n, err := strconv.ParseInt(want.Value, 10, 32); !all[i].Switch && err == nil && want.Value == strconv.FormatInt(n, 10) {
			g.commands.Run(typed{g}.source(p.session), line)
		}
	}
	g.showRules(p)
}

const bySpectating = "SPECTATE"

// visit brings a spectator to somebody it has chosen from a list.
func (g *Game) visit(p *person, m in.Visit) {
	if !p.Spectator() {
		return
	}
	for _, l := range g.openLevels() {
		if e := l.Ents.ByUUID(entity.UUID(m.Who)); e != nil && !p.session.Viewer().Hides(e.UUID) {
			p.session.Teleport(session.Place{Level: l, Pos: e.Body.Pos, Rot: e.Body.Rot}, bySpectating)
			return
		}
	}
}

// showBlockData answers operators whose clients copy what is in front of them.
func (g *Game) showBlockData(p *person, m in.AskBlock) {
	if !p.session.May(command.Gamemaster, "minecraft.command.data") {
		return
	}
	c := g.blocks.EntityData(p.session.Level(), m.Pos)
	for _, name := range [...]string{"id", "x", "y", "z", "keepPacked"} {
		c.Delete(name)
	}
	p.Send(&out.QueriedData{ID: m.ID, Data: c})
}

func (g *Game) showEntityData(p *person, m in.AskEntity) {
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if e == nil || !p.session.May(command.Gamemaster, "minecraft.command.data") {
		return
	}
	var c *nbt.Compound
	if who, ok := e.Logic.(*entities.Player); ok {
		c = g.entities.SavePlayer(who)
	} else {
		c = g.entities.Save(e)
	}
	p.Send(&out.QueriedData{ID: m.ID, Data: c})
}

// tellPace lets clients move at the pace of the server what they move themselves.
func (g *Game) tellPace(p tick.Pace, steps bool) {
	if steps {
		g.publisher.Everyone(&out.TickSteps{Steps: int32(p.Steps)})
	} else {
		g.publisher.Everyone(&out.TickRate{Rate: float32(p.Rate), Frozen: p.Frozen})
	}
}

// greetPace tells somebody new when time does not pass as usual.
func (g *Game) greetPace(p *person) {
	if now := g.opt.Engine.Pace(); now.Rate != tick.UsualRate || now.Frozen {
		p.Send(&out.TickRate{Rate: float32(now.Rate), Frozen: now.Frozen})
		p.Send(&out.TickSteps{Steps: int32(now.Steps)})
	}
}
