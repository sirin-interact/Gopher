package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// shortStates is the data version since which the files spell block states in a shorter way.
const shortStates = 5006

// readState reads a block state in any spelling. What it does not know is air.
func (s *Entities) readState(v any) registry.State {
	if name, ok := v.(string); ok {
		return s.plainState(canonical(name))
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return 0
	}
	name, ok := c.String("id")
	props, _ := c.Compound("properties")
	if !ok {
		name, _ = c.String("Name")
		props, _ = c.Compound("Properties")
	}
	state := s.plainState(canonical(name))
	b := s.data.BlockOf(state)
	for _, p := range b.Props {
		if value, ok := props.String(p.Name); ok {
			if next, ok := b.With(state, p.Name, value); ok {
				state = next
			}
		}
	}
	return state
}

func (s *Entities) plainState(name key.Key) registry.State {
	if id := s.data.ID(blocks, name); id != registry.None {
		return s.data.Blocks[id].Default
	}
	return 0
}

// writeState spells a block state the way the version does.
func (s *Entities) writeState(state registry.State) any {
	b := s.data.BlockOf(state)
	id, properties := "Name", "Properties"
	if s.data.Version.Data >= shortStates {
		if state == b.Default {
			return string(b.Key)
		}
		id, properties = "id", "properties"
	}
	c := nbt.NewCompound().Put(id, string(b.Key))
	if len(b.Props) > 0 {
		props := nbt.NewCompound()
		for i := range b.Props {
			props.Put(b.Props[i].Name, b.Props[i].Values[b.Index(state, i)])
		}
		c.Put(properties, props)
	}
	return c
}
