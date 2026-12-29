package game

import (
	"strings"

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
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	mostPerPage = 2560 // bytes of a book for each of its pages
	offHandSlot = -1   // as plugins count
)

// editBook writes what a player has typed into a book, and signs it.
func (g *Game) editBook(p *person, m in.EditBook) {
	inv, slot := p.screen.Inv, int(m.Slot)
	if slot != inventory.Offhand && (slot < 0 || slot >= inventory.HotbarSize) || p.Spectator() {
		return
	}
	old := inv.Get(slot)
	if types := &g.items.Types; !g.items.Has(old, types.WritableBookContent) {
		return
	}
	size := 0
	for _, page := range m.Pages {
		size += len(page)
	}
	if size > mostPerPage*max(len(m.Pages), 1) {
		p.session.Kick(text.Plain("Book too large!"))
		return
	}
	x := plugapi.Editing{Slot: slot, Old: old, New: g.written(old, m, p.session.Login()), Signs: m.Signed}
	if slot == inventory.Offhand {
		x.Slot = offHandSlot
	}
	if g.api != nil && (!g.api.Writing(p.body, &x) || !item.Equal(inv.Get(slot), old)) {
		p.screen.Resend()
		return
	}
	inv.Set(slot, x.New)
}

func (g *Game) written(old item.Stack, m in.EditBook, author string) item.Stack {
	types, pages := &g.items.Types, &nbt.List{}
	for _, page := range m.Pages {
		pages.Append(nbt.NewCompound().Put("raw", page))
	}
	if !m.Signed {
		return g.items.With(old, types.WritableBookContent, nbt.NewCompound().Put("pages", pages))
	}
	book := g.items.Transmute(old, g.items.Item("minecraft:written_book"), old.Count)
	book = g.items.Without(book, types.WritableBookContent)
	return g.items.With(book, types.WrittenBookContent, nbt.NewCompound().Put("pages", pages).
		Put("title", nbt.NewCompound().Put("raw", strings.TrimSpace(m.Title))).Put("author", author).PutBool("resolved", true))
}

// chooseMode is for the keys with which operators change their mode.
func (g *Game) chooseMode(p *person, m in.ChooseMode) {
	if p.session.May(command.Gamemaster, "minecraft.command.gamemode") {
		g.commands.Run(typed{g}.source(p.session), "minecraft:gamemode "+command.GameModeName(m.Mode))
	}
}

func (g *Game) chooseDifficulty(p *person, m in.ChooseDifficulty) {
	if p.session.May(command.Gamemaster, "minecraft.command.difficulty") {
		rules{g}.SetDifficulty(p.session.Level(), m.Difficulty)
	}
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
