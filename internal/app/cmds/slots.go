package cmds

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// boxPocket has the slots of a container.
type boxPocket struct {
	v     *inventory.Inventory
	takes func(item.Stack) bool // nil for everything. The rest is lost without a word
}

func (p boxPocket) Get(n int) (item.Stack, bool) { return p.v.Get(n), n >= 0 && n < p.v.Len() }

func (p boxPocket) Set(n int, s item.Stack) bool {
	if p.takes == nil || s.Empty() || p.takes(s) {
		p.v.Set(n, s)
	}
	return n >= 0 && n < p.v.Len()
}

// bodyPocket has the slots of an entity.
type bodyPocket struct {
	Slots
	e *entity.Entity
}

func (p bodyPocket) Get(n int) (item.Stack, bool) { return p.Slot(p.e, n) }
func (p bodyPocket) Set(n int, s item.Stack) bool { return p.SetSlot(p.e, n, s) }

// blockPocket returns the slots of the container at a place. role is target or source, for the message when it is none.
func (c *Commands) blockPocket(src *Source, at geom.BlockPos, role string) (loot.Pocket, error) {
	parts := c.boxes(src.Level, at)
	if len(parts) == 0 {
		return nil, command.Fail("commands.item."+role+".not_a_container", at.X, at.Y, at.Z)
	}
	p := boxPocket{v: parts[0]}
	if c.blockAt(src.Level, at) == "minecraft:chiseled_bookshelf" {
		p.takes = func(s item.Stack) bool {
			return c.env.Data.Tagged("minecraft:item", "minecraft:bookshelf_books", s.Item)
		}
	}
	return p, nil
}

func (c *Commands) blockAt(l *tick.Level, at geom.BlockPos) key.Key {
	state, _ := l.Blocks.Get(at)
	return c.env.Data.BlockOf(state).Key
}

// boxes returns what is in the slots of a block. The book of a lectern is in none.
func (c *Commands) boxes(l *tick.Level, at geom.BlockPos) []*inventory.Inventory {
	if c.blockAt(l, at) == "minecraft:lectern" {
		return nil
	}
	return c.env.BlockData.Inventory(l, at, false)
}

func (c *Commands) entityPocket(e *entity.Entity) loot.Pocket { return bodyPocket{c.env.Slots, e} }

// severalSlots is the argument for slots by name, or since 26.3 as a document.
func (c *Commands) severalSlots() command.Type {
	if c.env.Loot == nil || !command.HasType(c.env.Data, "slot_source") {
		return command.ItemSlots(c.env.Data)
	}
	return command.SlotSources(c.env.Data, c.written("slot_source", "command_slot_source", "slot_source", func(v any, given ...string) (any, error) {
		slots, err := c.env.Loot.Slots(v, given...)
		file, _ := v.(key.Key)
		return slotSource{slots, file}, err
	}))
}

// slotSource is a document that says which slots.
type slotSource struct {
	slots loot.Slots
	file  key.Key // "" when it is written out
}

// slotsOf returns the slots that a line says, and their name unless it writes out a document. Before 26.3 answers have the number instead.
func (c *Commands) slotsOf(line *command.Context, arg string) (from loot.Slots, name any) {
	s, ok := command.Optional[command.Slots](line, arg)
	if !ok {
		source := command.Value[slotSource](line, arg)
		if source.file != "" {
			name = source.file
		}
		return source.slots, name
	}
	if name = s.Name; !command.HasType(c.env.Data, "slot_source") {
		name = s.List[0]
	}
	return loot.SlotsOf(s.List), name
}

const (
	slotsPerWork = 1 << 4
	stackMemory  = 1 << 5 // bytes that a list needs for each stack
)

// tour goes through slots of things, one thing after the other, and pays for that before it gets out of hand.
type tour struct {
	*Commands
	x     *loot.Context
	slots loot.Slots
	price int // for what is asked about each slot
	paid  int
}

func (c *Commands) tour(x *loot.Context, slots loot.Slots, price int) *tour {
	return &tour{c, x, slots, price, x.Effort() * price / slotsPerWork}
}

// limit lets the slots take what is left in the budget.
func (w *tour) limit() { w.x.Most = max(((w.paid+w.effort+1)*slotsPerWork-1)/w.price, 1) }

// through visits the slots of p until visit has enough. It fails when there is nothing left to pay with.
func (w *tour) through(p loot.Pocket, visit func(loot.Slot) (more bool, err error)) (err error) {
	w.x.Container = p
	w.x.Room = func(bytes int) bool {
		err = w.room(bytes)
		return err == nil
	}
	w.limit()
	for slot := range w.slots(w.x) {
		more, failure := visit(slot)
		if failure != nil {
			w.x.Stop()
			err = failure
		}
		if w.limit(); !more || err != nil {
			break
		}
	}
	due := w.x.Effort() * w.price / slotsPerWork
	if !w.work(due - w.paid) {
		return errVoid
	}
	w.paid = due
	return err
}

// noSlot is the failure of somebody or something without a slot. role is target or source.
func noSlot(role string, name any) error {
	if name == nil {
		return command.Fail("commands.item." + role + ".no_such_slot.unnamed")
	}
	return command.Fail("commands.item."+role+".no_such_slot", name)
}
