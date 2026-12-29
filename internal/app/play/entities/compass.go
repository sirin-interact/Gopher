package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	compass   key.Key = "minecraft:compass"
	lodestone key.Key = "minecraft:lodestone"

	compassEvery = 20 // ticks between two looks whether the lodestones of the compasses of a player are still there
)

// bindCompass lets a compass point to a lodestone from now on.
func (s *Entities) bindCompass(p *Player, slot int, st item.Stack, at geom.BlockPos) bool {
	bound := s.withPart(st.WithCount(1), lodestonePart, nbt.NewCompound().
		Put("target", Spot{p.Dim, at}.save()).PutBool("tracked", true))
	s.sound(s.Level(p.Entity), middle(at), "minecraft:item.lodestone_compass.lock", sourcePlayers, 1, 1)
	if st.Count == 1 && !p.Abilities.Instabuild {
		p.Inventory.Set(slot, bound)
		return true
	}
	p.use(slot, st)
	if left := p.Inventory.Give(bound, p.Held); left.Count > 0 {
		s.Throw(p, left)
	}
	return true
}

// checkCompasses makes the compasses of a player forget lodestones that are gone.
func (s *Entities) checkCompasses(r *room, p *Player) {
	if (p.Age+int32(p.ID))%compassEvery != 0 {
		return
	}
	for slot := range allSlots {
		st := p.Inventory.Get(slot)
		if !s.leads(st) {
			continue
		}
		about := s.compoundPart(st, lodestonePart)
		if tracked, said := about.Bool("tracked"); about == nil || said && !tracked {
			continue
		}
		spot, ok := readSpot(first(about.Compound("target")))
		if !ok || spot.Dim != r.Dim.Key {
			continue
		}
		if state, loaded := r.Blocks.Get(spot.Pos); loaded && s.data.BlockOf(state).Key != lodestone {
			p.Inventory.Set(slot, s.withPart(st, lodestonePart, nbt.NewCompound().PutBool("tracked", true)))
		}
	}
}

// leads reports whether something may be a compass that points at a lodestone.
func (s *Entities) leads(st item.Stack) bool { return st.Patch != nil && s.isItem(st, compass) }

// hasLead reports whether a player carries anything that leads.
func (s *Entities) hasLead(p *Player) bool {
	for slot := range allSlots {
		if s.leads(p.Inventory.Get(slot)) {
			return true
		}
	}
	return false
}

// Poked returns the property that a player has chosen with its debug stick for a kind of block, or nothing.
func (s *Entities) Poked(p *Player, off bool, block key.Key) string {
	name, _ := s.compoundPart(p.Inventory.Get(p.slot(off)), debugPart).String(string(block))
	return name
}

// Poke remembers the property of a kind of block that a player chooses.
func (s *Entities) Poke(p *Player, off bool, block key.Key, property string) {
	slot := p.slot(off)
	st := p.Inventory.Get(slot)
	chosen := s.compoundPart(st, debugPart).Clone()
	if chosen == nil {
		chosen = nbt.NewCompound()
	}
	p.Inventory.Set(slot, s.withPart(st, debugPart, chosen.Put(string(block), property)))
}

// Recipes returns what a knowledge book teaches.
func (s *Entities) Recipes(book item.Stack) (names []key.Key) {
	list, _ := s.part(book, recipesPart).(*nbt.List)
	for i := range list.Len() {
		if name, ok := list.Items[i].(string); ok {
			names = append(names, canonical(name))
		}
	}
	return names
}
