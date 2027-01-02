package game

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const nowhere = -1 // the slot of an item that nobody has

// pickBlock gives a player the item of the block it points at.
func (g *Game) pickBlock(p *person, m in.PickBlock) {
	l := p.session.Level()
	if !g.blocks.Reaches(p.hand, m.Pos) || g.publisher.Conceals(l, m.Pos) {
		return
	}
	whole := m.Data && p.Creative()
	g.pick(p, g.goods.Pick(g.blocks, l, m.Pos, whole), &plugapi.Pick{Block: m.Pos, Whole: m.Data})
}

func (g *Game) pickEntity(p *person, m in.PickEntity) {
	e := p.session.Level().Ents.ByID(entity.ID(m.Entity))
	if e == nil || e == p.body.Entity || !g.entities.Reaches(p.body, e) || p.session.Viewer().Ignores(e.UUID) {
		return
	}
	if m.Data && p.Creative() && p.session.May(gamemasters, "") {
		g.commands.ShowProfile(player{p}, p.session.Level(), e)
	}
	g.pick(p, g.entities.Pick(e), &plugapi.Pick{Entity: e, Whole: m.Data})
}

// pick puts an item into the hand of a player: from the inventory, or out of nothing for somebody who builds without limits.
func (g *Game) pick(p *person, x item.Stack, about *plugapi.Pick) {
	inv := p.screen.Inv
	if x.Empty() || p.Spectator() {
		return
	}
	about.From = nowhere
	for i := range inventory.MainSize {
		if have := inv.Get(i); !have.Empty() && item.Same(have, x) {
			about.From = i
			break
		}
	}
	about.To = about.From
	if about.From < 0 || about.From >= inventory.HotbarSize {
		about.To = g.freeHand(p)
	}
	if g.api != nil && !g.api.Picking(p.body, x, about) {
		return
	}
	from, to := about.From, about.To
	switch {
	case to < 0 || to >= inventory.HotbarSize || from >= inventory.MainSize:
		return
	case from >= 0 && from != to:
		had := inv.Get(to)
		inv.Set(to, inv.Get(from))
		inv.Set(from, had)
	case from < 0 && !p.Creative():
		p.Send(&out.HeldSlot{Slot: int32(p.body.Held)})
		return
	case from < 0:
		if had := inv.Get(to); !had.Empty() {
			for i := range inventory.MainSize {
				if inv.Get(i).Empty() {
					inv.Set(i, had)
					break
				}
			}
		}
		inv.Set(to, x)
	}
	g.entities.Select(p.body, to)
	p.Send(&out.HeldSlot{Slot: int32(p.body.Held)})
}

// freeHand is the slot of the hotbar that a picked item takes: an empty one, or else one without enchantments, beginning with the selected one.
func (g *Game) freeHand(p *person) int {
	enchanted := func(x item.Stack) bool {
		v, _ := g.items.Get(x, g.items.Types.Enchantments)
		c, _ := v.(*nbt.Compound)
		return c.Len() > 0
	}
	for _, fits := range [...]func(item.Stack) bool{item.Stack.Empty, func(x item.Stack) bool { return !enchanted(x) }} {
		for i := range inventory.HotbarSize {
			if slot := (p.body.Held + i) % inventory.HotbarSize; fits(p.screen.Inv.Get(slot)) {
				return slot
			}
		}
	}
	return p.body.Held
}
