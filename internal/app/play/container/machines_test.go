package container

import (
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// atlas numbers its maps from 0.
type atlas []struct {
	scale  int32
	locked bool
}

func (a *atlas) Map(id int32) (int32, bool, bool) {
	if id < 0 || int(id) >= len(*a) {
		return 0, false, false
	}
	return (*a)[id].scale, (*a)[id].locked, true
}

func (a *atlas) Extend(id int32) int32 {
	m := (*a)[id]
	m.scale++
	*a = append(*a, m)
	return int32(len(*a) - 1)
}

func (a *atlas) Lock(id int32) int32 {
	m := (*a)[id]
	m.locked = true
	*a = append(*a, m)
	return int32(len(*a) - 1)
}

func (p *tester) chart(id int32) item.Stack {
	return p.with(p.of("filled_map", 1), p.c.Types.MapID, id)
}

func (p *tester) book3() item.Stack {
	pages := nbt.NewList(nbt.CompoundKind, compound("raw", "a"), compound("raw", "b"), compound("raw", "c"))
	return p.with(p.of("written_book", 1), p.c.Types.WrittenBookContent, compound("pages", pages))
}

// toggle is what a client does: it shows the new state at once.
func (p *tester) toggle(slot int32, on bool) {
	w := p.Window()
	if !p.spectator && w.Kind == "minecraft:crafter_3x3" {
		p.props[int16(slot)] = flag(!on)
	}
	p.Toggle(in.ToggleSlot{Slot: slot, Container: w.ID(), On: on})
}
