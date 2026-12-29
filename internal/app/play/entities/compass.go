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
		if st.Patch == nil || !s.isItem(st, compass) {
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
