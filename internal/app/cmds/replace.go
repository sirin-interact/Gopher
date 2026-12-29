package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func (c *Commands) addReplace() {
	d := c.env.Data
	run := c.do(c.replaceItem)
	slot := func(name string) *command.Node { return command.Arg(name, command.ItemSlot(d)) }
	fill := func(n *command.Node) *command.Node {
		from := command.Word("from")
		if c.env.BlockData != nil {
			from.Then(command.Word("block").Then(command.Arg("source", command.BlockPos()).Then(slot("sourceSlot").Do(run))))
		}
		if c.env.Slots != nil {
			from.Then(command.Word("entity").Then(command.Arg("sourceEntity", command.Entity(d)).Then(slot("sourceSlot").Do(run))))
		}
		return n.Then(command.Word("with").Then(command.Arg("item", command.Items(d, c.env.Components)).Do(run).Then(command.Arg("count", command.Int(1, 99)).Do(run))), from)
	}
	replace := command.Word("replace")
	if c.env.Slots != nil {
		replace.Then(command.Word("entity").Then(command.Arg("targets", command.Entities(d)).Then(fill(slot("slot")))))
	}
	if c.env.BlockData != nil {
		replace.Then(command.Word("block").Then(command.Arg("pos", command.BlockPos()).Then(fill(slot("slot")))))
	}
	if c.env.Slots != nil || c.env.BlockData != nil {
		c.add(builtin("item", command.Gamemaster).Then(replace))
	}
}

// newItem is what an item command puts into the slots.
func (c *Commands) newItem(src *Source, line *command.Context) (item.Stack, error) {
	if s, ok := command.Optional[item.Stack](line, "item"); ok {
		s.Count = 1
		if n, ok := command.Optional[int32](line, "count"); ok {
			s.Count = min(n, c.stackSize(s))
		}
		if c.isNothing(s) {
			s = item.Stack{}
		}
		return s, nil
	}
	var from *pocket
	if _, ok := command.Optional[command.Position](line, "source"); ok {
		at, err := c.loaded(src, line, "source")
		if err != nil {
			return item.Stack{}, err
		}
		if from, err = c.blockPocket(src, at, "source"); err != nil {
			return item.Stack{}, err
		}
	} else {
		e, err := c.entity(src, line, "sourceEntity")
		if err != nil {
			return item.Stack{}, err
		}
		from = c.entityPocket(e)
	}
	slot := command.Value[command.Slots](line, "sourceSlot")
	s, ok := from.get(slot.List[0])
	if !ok {
		return s, command.Fail("commands.item.source.no_such_slot", slot.Name)
	}
	return s, nil
}

func (c *Commands) replaceItem(src *Source, line *command.Context) (int, error) {
	s, err := c.newItem(src, line)
	if err != nil {
		return 0, err
	}
	slot, label := command.Value[command.Slots](line, "slot"), any(c.itemLabel(s))
	if s.Empty() {
		label = command.Translate("chat.square_brackets", command.Translate("block.minecraft.air"))
	}
	counts := c.env.Lang.Has("commands.item.entity.replace.success.single.known_item")
	if _, ok := command.Optional[command.Position](line, "pos"); ok {
		at, err := c.loaded(src, line, "pos")
		if err != nil {
			return 0, err
		}
		to, err := c.blockPocket(src, at, "target")
		if err != nil {
			return 0, err
		}
		if !to.set(slot.List[0], s) {
			return 0, command.Fail("commands.item.target.no_such_slot", slot.Name)
		}
		if counts {
			c.report(src, "commands.item.block.replace.success.known_item", 1, at.X, at.Y, at.Z, label)
		} else {
			c.report(src, "commands.item.block.set.success", at.X, at.Y, at.Z, label)
		}
		return 1, nil
	}
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	var changed []*entity.Entity
	for e := range c.present(targets) {
		if c.entityPocket(e).set(slot.List[0], s) {
			changed = append(changed, e)
		}
	}
	switch {
	case len(changed) == 0:
		return 0, command.Fail("commands.item.target.no_changed.known_item", label, slot.Name)
	case counts && len(changed) == 1:
		c.report(src, "commands.item.entity.replace.success.single.known_item", 1, c.nameOf(changed[0]), label)
	case counts:
		c.report(src, "commands.item.entity.replace.success.multiple.known_item", len(changed), label)
	default:
		key, who := c.about("commands.item.entity.set.success", changed)
		c.report(src, key, who, label)
	}
	return len(changed), nil
}
