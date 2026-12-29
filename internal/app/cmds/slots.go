package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// pocket is something with numbered slots. Both functions report false when there is no such slot.
type pocket struct {
	get func(n int) (item.Stack, bool)
	set func(n int, s item.Stack) bool
}

// blockPocket returns the slots of the container at a place. role is target or source, for the message when it is none.
func (c *Commands) blockPocket(src *Source, at geom.BlockPos, role string) (*pocket, error) {
	parts := c.env.BlockData.Inventory(src.Level, at, false)
	if len(parts) == 0 {
		return nil, command.Fail("commands.item."+role+".not_a_container", at.X, at.Y, at.Z)
	}
	v := parts[0]
	return &pocket{
		get: func(n int) (item.Stack, bool) {
			if n < 0 || n >= v.Len() {
				return item.Stack{}, false
			}
			return v.Get(n), true
		},
		set: func(n int, s item.Stack) bool {
			if n < 0 || n >= v.Len() {
				return false
			}
			v.Set(n, s)
			return true
		},
	}, nil
}

func (c *Commands) entityPocket(e *entity.Entity) *pocket {
	return &pocket{
		get: func(n int) (item.Stack, bool) { return c.env.Slots.Slot(e, n) },
		set: func(n int, s item.Stack) bool { return c.env.Slots.SetSlot(e, n, s) },
	}
}
