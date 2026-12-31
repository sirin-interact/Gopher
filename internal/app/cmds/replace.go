package cmds

import (
	"cmp"
	"fmt"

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
		source, slots = command.Entities(d), c.severalSlots()
	}
	modify := func(run command.Run) *command.Node {
		read := func(v any, given ...string) (any, error) { return c.env.Loot.Modifier(v, given...) }
		if !many { // later also the name of a file or a tag in quotes
			read = structured(read)
		}
		return command.Arg("modifier", command.Documents(c.written("loot_modifier", "command_modifier", "item_modifier", read))).Do(run)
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

// stackOf returns the item that a line names, if any.
func (c *Commands) stackOf(line *command.Context) (s item.Stack, ok bool, err error) {
	if s, ok = command.Optional[item.Stack](line, "item"); !ok {
		return s, false, nil
	}
	s.Count = 1
	if n, ok := command.Optional[int32](line, "count"); ok {
		s.Count = n
	}
	most := c.stackSize(s)
	if c.isNothing(s) {
		most = 1
	}
	if s.Count > most {
		return s, true, command.Fail("arguments.item.overstacked", c.env.Data.Items[s.Item].Key, most)
	}
	if c.isNothing(s) {
		s = item.Stack{}
	}
	return s, true, nil
}

// stacks is what an item command puts into the slots. known is true for an item that the line names.
func (h itemArgs) stacks(c *Commands, how filling, src *Source, line *command.Context) (list []item.Stack, known bool, err error) {
	if s, ok, err := c.stackOf(line); ok {
		return []item.Stack{s}, true, err
	}
	var from []loot.Pocket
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
	slots, name := c.slotsOf(line, h.from)
	change, _ := command.Optional[modifier](line, "modifier")
	x := c.occasion(src, src.Pos)
	w := c.tour(x, slots, 1)
	for _, p := range from {
		if err := w.through(p, func(slot loot.Slot) (_ bool, err error) {
			s := slot.Get()
			if change != nil {
				s, err = c.changed(x, s, change)
			}
			list = append(list, s)
			return true, cmp.Or(err, c.room(stackMemory))
		}); err != nil {
			return nil, false, err
		}
	}
	if len(list) == 0 && (how != overriding || c.env.Data.Version.Protocol < protocol26_4) {
		return nil, false, noSlot("source", name)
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

// outcome is how many of the slots there are, and how many of them took what they got.
type outcome struct{ slots, changed int }

func (o *outcome) put(slot loot.Slot, s item.Stack) bool {
	ok := slot.Set(s)
	if o.slots++; ok {
		o.changed++
	}
	return ok
}

// next returns what the slot after a number of others gets, or false when nothing is left.
func (how filling) next(before int, stacks []item.Stack) (s item.Stack, ok bool) {
	switch {
	case before < len(stacks):
		s = stacks[before]
	case how == replacing:
		return s, false
	case how == repeating:
		s = stacks[before%len(stacks)]
	}
	return s, true
}

func (h itemArgs) fill(c *Commands, how filling) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		stacks, known, err := h.stacks(c, how, src, line)
		if err != nil {
			return 0, err
		}
		what := itemNews{verb: "replace"}
		if len(stacks) > 0 {
			what.label = labelFor(c, src, c.itemLabel, stacks[0])
		}
		if known {
			what.known = fmt.Sprint(stacks[0].Count, " ", c.env.Data.Items[stacks[0].Item].Key)
		}
		return h.change(c, src, line, &what, func(_ *loot.Context, slot loot.Slot, o *outcome) (bool, error) {
			s, more := how.next(o.slots, stacks)
			if more {
				o.put(slot, s)
			}
			return more, nil
		})
	}
}

func (h itemArgs) modify(c *Commands) func(*Source, *command.Context) (int, error) {
	return func(src *Source, line *command.Context) (int, error) {
		change, what := command.Value[modifier](line, "modifier"), itemNews{verb: "modify"}
		full := command.HasType(c.env.Data, "slot_source") && c.env.Data.Version.Protocol < protocol26_4 // 26.3 leaves out empty slots
		return h.change(c, src, line, &what, func(x *loot.Context, slot loot.Slot, o *outcome) (bool, error) {
			s := slot.Get()
			if full && s.Empty() {
				return true, nil
			}
			s, err := c.changed(x, s, change)
			if err == nil && o.put(slot, s) {
				what.label = labelFor(c, src, c.itemLabel, s)
			}
			return err == nil, err
		})
	}
}

// itemNews is what an item command tells about.
type itemNews struct {
	verb  string
	label any    // the last stack
	known string // the number and name of the item in the line, "" when it names none
}

// change does something to each slot that a line says, as long as do returns true, and tells what came of it.
func (h itemArgs) change(c *Commands, src *Source, line *command.Context, what *itemNews, do func(*loot.Context, loot.Slot, *outcome) (bool, error)) (int, error) {
	slots, name := c.slotsOf(line, h.slot)
	x := c.occasion(src, src.Pos)
	x.Pocket, x.Filling = c.entityPocket, what.verb == "replace"
	w := c.tour(x, slots, 1)
	in := func(p loot.Pocket) (o outcome, err error) {
		err = w.through(p, func(slot loot.Slot) (bool, error) {
			if !c.work(1) {
				return false, errVoid
			}
			return do(x, slot, &o)
		})
		return o, err
	}
	counts, suffix := c.env.Lang.Has("commands.item.entity.replace.success.single"), ""
	if counts && what.known != "" {
		suffix = ".known_item"
	}
	report := func(key string, args ...any) {
		if suffix != "" {
			args = append(args, what.label)
		}
		c.report(src, key+suffix, args...)
	}
	refused := func(o outcome) error {
		switch {
		case o.slots == 0:
			return noSlot("target", name)
		case suffix != "":
			return command.Fail("commands.item.target.failed"+suffix, what.known)
		}
		return command.Fail("commands.item.target.failed")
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
		o, err := in(to)
		switch {
		case err != nil:
			return 0, err
		case o.changed == 0:
			return 0, refused(o)
		case counts:
			report("commands.item.block."+what.verb+".success", o.changed, at.X, at.Y, at.Z)
		default:
			c.report(src, "commands.item.block.set.success", at.X, at.Y, at.Z, what.label)
		}
		return o.changed, nil
	}
	targets, err := c.entities(src, line, h.entities)
	if err != nil {
		return 0, err
	}
	var changed []*entity.Entity
	var all outcome
	for e := range c.present(targets) {
		o, err := in(c.entityPocket(e))
		if err != nil {
			return 0, err
		}
		if o.changed > 0 {
			changed = append(changed, e)
		}
		all.slots, all.changed = all.slots+o.slots, all.changed+o.changed
	}
	switch {
	case len(changed) == 0 && counts:
		return 0, refused(all)
	case len(changed) == 0 && what.verb == "modify":
		return 0, command.Fail("commands.item.target.no_changes", name)
	case len(changed) == 0:
		return 0, command.Fail("commands.item.target.no_changed.known_item", what.label, name)
	case counts && len(changed) == 1:
		report("commands.item.entity."+what.verb+".success.single", all.changed, c.nameFor(src, changed[0]))
	case counts:
		report("commands.item.entity."+what.verb+".success.multiple", len(changed))
	default:
		key, who := c.about(src, "commands.item.entity.set.success", changed)
		c.report(src, key, who, what.label)
	}
	return all.changed, nil
}
