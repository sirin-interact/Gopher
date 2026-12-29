package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// filling is what an item command does with the slots it names.
type filling uint8

const (
	replacing  filling = iota // each slot gets one stack, as long as there are some
	repeating                 // the stacks start again when they are used up
	overriding                // slots without a stack become empty
)

// modifier changes a stack, such as a function of a loot table does.
type modifier = func(*loot.Context, item.Stack) item.Stack

func (c *Commands) addReplace() {
	d := c.env.Data
	// Since 26.3 a line may name several slots, and more ways to fill them.
	many := command.HasType(d, "slot_source")
	names := struct{ block, entities, slot, from string }{"pos", "targets", "slot", "sourceSlot"}
	source, slots := command.Entity(d), command.ItemSlot(d)
	if many {
		names.block, names.entities, names.slot, names.from = "target", "target", "slots", "sourceSlots"
		source, slots = command.Entities(d), command.ItemSlots(d)
	}
	modify := func(run command.Run) *command.Node {
		return command.Arg("modifier", c.document("loot_modifier", "command_modifier", "item_modifier", "{[", func(v any) (any, error) { return c.env.Loot.Modifier(v) })).Do(run)
	}
	stuff := func(run command.Run) []*command.Node {
		origin := func() *command.Node {
			n := command.Arg(names.from, slots).Do(run)
			if c.env.Loot != nil {
				n.Then(modify(run))
			}
			return n
		}
		from := command.Word("from")
		if c.env.BlockData != nil {
			from.Then(command.Word("block").Then(command.Arg("source", command.BlockPos()).Then(origin())))
		}
		if c.env.Slots != nil {
			from.Then(command.Word("entity").Then(command.Arg("source", source).Then(origin())))
		}
		return []*command.Node{command.Word("with").Then(command.Arg("item", command.Items(d, c.env.Components)).Do(run).Then(command.Arg("count", command.Int(1, 99)).Do(run))), from}
	}
	place := func(verb string, more func() []*command.Node) *command.Node {
		n := command.Word(verb)
		if c.env.Slots != nil {
			n.Then(command.Word("entity").Then(command.Arg(names.entities, command.Entities(d)).Then(command.Arg(names.slot, slots).Then(more()...))))
		}
		if c.env.BlockData != nil {
			n.Then(command.Word("block").Then(command.Arg(names.block, command.BlockPos()).Then(command.Arg(names.slot, slots).Then(more()...))))
		}
		return n
	}
	if c.env.Slots == nil && c.env.BlockData == nil {
		return
	}
	on := itemArgs{names.block, names.entities, names.slot, names.from}
	verbs := []*command.Node{place("replace", func() []*command.Node { return stuff(c.do(on.fill(c, replacing))) })}
	if many {
		verbs = append(verbs, place("fill", func() []*command.Node { return stuff(c.do(on.fill(c, repeating))) }),
			place("override", func() []*command.Node { return stuff(c.do(on.fill(c, overriding))) }))
	}
	if c.env.Loot != nil {
		verbs = append(verbs, place("modify", func() []*command.Node { return []*command.Node{modify(c.do(on.modify(c)))} }))
	}
	c.add(builtin("item", command.Gamemaster).Then(verbs...))
}

// itemArgs has the names of the arguments, which versions call differently.
type itemArgs struct{ block, entities, slot, from string }

func (c *Commands) stackOf(line *command.Context) (item.Stack, bool) {
	s, ok := command.Optional[item.Stack](line, "item")
	if !ok {
		return s, false
	}
	s.Count = 1
	if n, ok := command.Optional[int32](line, "count"); ok {
		s.Count = min(n, c.stackSize(s))
	}
	if c.isNothing(s) {
		s = item.Stack{}
	}
	return s, true
}

// noSlot is the failure of somebody or something without a slot. role is target or source.
func (c *Commands) noSlot(role string, slots command.Slots) error {
	if key := "commands.item." + role + ".no_such_slot.unnamed"; c.env.Lang.Has(key) {
		return command.Fail(key)
	}
	return command.Fail("commands.item."+role+".no_such_slot", slots.Name)
}

// stacks is what an item command puts into the slots. known is true for an item that the line names.
func (h itemArgs) stacks(c *Commands, src *Source, line *command.Context) (list []item.Stack, known bool, err error) {
	if s, ok := c.stackOf(line); ok {
		return []item.Stack{s}, true, nil
	}
	var from []*pocket
	x := c.occasion(src, src.Pos)
	if _, ok := command.Optional[command.Position](line, "source"); ok {
		at, err := c.loaded(src, line, "source")
		if err != nil {
			return nil, false, err
		}
		p, err := c.blockPocket(src, at, "source")
		if err != nil {
			return nil, false, err
		}
		from = append(from, p)
	} else {
		sources, err := c.entities(src, line, "source")
		if err != nil {
			return nil, false, err
		}
		for e := range c.present(sources) {
			from = append(from, c.entityPocket(e))
		}
	}
	slots := command.Value[command.Slots](line, h.from)
	change, _ := command.Optional[modifier](line, "modifier")
	for _, p := range from {
		for _, n := range slots.List {
			s, ok := p.get(n)
			if !ok {
				continue
			}
			if change != nil {
				if s, err = c.changed(x, s, change); err != nil {
					return nil, false, err
				}
			}
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		return nil, false, c.noSlot("source", slots)
	}
	return list, false, nil
}

// changed applies a modifier, whose work counts like that of a loot table.
func (c *Commands) changed(x *loot.Context, s item.Stack, change modifier) (item.Stack, error) {
	if s.Empty() {
		return s, nil
	}
	before := x.Rolls() + x.Effort()/drawsPerWork
	s = change(x, s)
	if !c.work(rollEffort + max(x.Rolls()+x.Effort()/drawsPerWork-before, 0)) {
		return s, errVoid
	}
	if s.Empty() {
		return item.Stack{}, nil
	}
	return s.WithCount(min(s.Count, c.stackSize(s))), nil
}

// each calls put with the slots that get something, and counts those that took it.
func (how filling) each(slots []int, stacks []item.Stack, put func(n int, s item.Stack) bool) (changed int) {
	for i, n := range slots {
		var s item.Stack
		switch {
		case i < len(stacks):
			s = stacks[i]
		case how == replacing:
			return changed
		case how == repeating:
			s = stacks[i%len(stacks)]
		}
		if put(n, s) {
			changed++
		}
	}
	return changed
}

func (h itemArgs) fill(c *Commands, how filling) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		stacks, known, err := h.stacks(c, src, line)
		if err != nil {
			return 0, err
		}
		var label any
		if len(stacks) == 1 {
			if label = c.itemLabel(stacks[0]); stacks[0].Empty() {
				label = command.Translate("chat.square_brackets", command.Translate("block.minecraft.air"))
			}
		}
		slots := command.Value[command.Slots](line, h.slot)
		return h.change(c, src, line, "replace", label, known, func(_ *entity.Entity, p *pocket) (int, error) {
			return how.each(slots.List, stacks, p.set), nil
		})
	}
}

func (h itemArgs) modify(c *Commands) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		change, slots := command.Value[modifier](line, "modifier"), command.Value[command.Slots](line, h.slot)
		var last item.Stack
		n, err := h.change(c, src, line, "modify", func() any { return c.itemLabel(last) }, false, func(e *entity.Entity, p *pocket) (int, error) {
			changed := 0
			for _, n := range slots.List {
				s, ok := p.get(n)
				if !ok {
					continue
				}
				s, err := c.changed(c.occasion(src, src.Pos), s, change)
				if err != nil {
					return changed, err
				}
				if p.set(n, s) {
					changed, last = changed+1, s
				}
			}
			return changed, nil
		})
		return n, err
	}
}

// change does something to the pockets that a line names and tells what came of it.
func (h itemArgs) change(c *Commands, src *Source, line *command.Context, verb string, label any, known bool, do func(*entity.Entity, *pocket) (int, error)) (int, error) {
	slots := command.Value[command.Slots](line, h.slot)
	named := func() any {
		if f, ok := label.(func() any); ok {
			return f()
		}
		return label
	}
	counts, suffix, last := c.env.Lang.Has("commands.item.entity.replace.success.single"), "", []any{}
	if counts && known {
		suffix, last = ".known_item", []any{named()}
	}
	if _, ok := command.Optional[command.Position](line, h.block); ok {
		at, err := c.loaded(src, line, h.block)
		if err != nil {
			return 0, err
		}
		to, err := c.blockPocket(src, at, "target")
		if err != nil {
			return 0, err
		}
		n, err := do(nil, to)
		switch {
		case err != nil:
			return 0, err
		case n == 0:
			return 0, c.noSlot("target", slots)
		case counts:
			c.report(src, "commands.item.block."+verb+".success"+suffix, append([]any{n, at.X, at.Y, at.Z}, last...)...)
		default:
			c.report(src, "commands.item.block.set.success", at.X, at.Y, at.Z, named())
		}
		return max(n, 1), nil
	}
	targets, err := c.entities(src, line, h.entities)
	if err != nil {
		return 0, err
	}
	var changed []*entity.Entity
	n := 0
	for e := range c.present(targets) {
		m, err := do(e, c.entityPocket(e))
		if err != nil {
			return 0, err
		}
		if m > 0 {
			changed, n = append(changed, e), n+m
		}
	}
	switch {
	case len(changed) == 0 && c.env.Lang.Has("commands.item.target.failed"):
		return 0, command.Fail("commands.item.target.failed"+suffix, last...)
	case len(changed) == 0 && verb == "modify":
		return 0, command.Fail("commands.item.target.no_changes", slots.Name)
	case len(changed) == 0:
		return 0, command.Fail("commands.item.target.no_changed.known_item", named(), slots.Name)
	case counts && len(changed) == 1:
		c.report(src, "commands.item.entity."+verb+".success.single"+suffix, append([]any{n, c.nameOf(changed[0])}, last...)...)
	case counts:
		c.report(src, "commands.item.entity."+verb+".success.multiple"+suffix, append([]any{len(changed)}, last...)...)
	default:
		key, who := c.about("commands.item.entity.set.success", changed)
		c.report(src, key, who, named())
	}
	return len(changed), nil
}
