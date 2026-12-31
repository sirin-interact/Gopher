package cmds

import (
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Inventories changes what players carry.
type Inventories interface {
	// Give puts a stack into the inventory of p. What does not fit is dropped for p alone to pick up.
	Give(p Player, s item.Stack)
	// Clear removes up to most items that match, all of them when most is negative. With 0 it only counts.
	Clear(p Player, match func(item.Stack) bool, most int) int
	// Held returns what e has in its main hand. ok is false for entities that cannot hold anything.
	Held(e *entity.Entity) (s item.Stack, ok bool)
	SetHeld(e *entity.Entity, s item.Stack)
}

const (
	mostStacks = 100 // that one command can give to a player
	giveEffort = 16  // for a stack, little enough that thousands of players can get the most at once
)

func (c *Commands) addItems() {
	if c.env.Inventories == nil {
		return
	}
	d := c.env.Data
	give, clear, enchant := c.do(c.give), c.do(c.clear), c.do(c.enchant)
	c.add(
		builtin("give", command.Gamemaster).Then(command.Arg("targets", command.Players(d)).Then(
			command.Arg("item", command.Items(d, c.env.Components)).Do(give).Then(
				command.Arg("count", command.Int(1)).Do(give)))),
		builtin("clear", command.Gamemaster).Do(clear).Then(command.Arg("targets", command.Players(d)).Do(clear).Then(
			command.Arg("item", c.itemTests()).Do(clear).Then(
				command.Arg("maxCount", command.Int(0)).Do(clear)))),
		builtin("enchant", command.Gamemaster).Then(command.Arg("targets", command.Entities(d)).Then(
			command.Arg("enchantment", command.Entry(d, enchantments)).Do(enchant).Then(
				command.Arg("level", command.Int(0)).Do(enchant)))))
}

func (c *Commands) itemTests() command.Type {
	var matchers command.Matchers
	if c.env.Loot != nil {
		matchers = c.env.Loot.Component
	}
	return command.ItemTests(c.env.Data, c.env.Components, matchers)
}

// effortOf is the work for stacks that take so many steps each, and more with long components, which are compared and sent.
func effortOf(stacks []item.Stack, each int) (n int) {
	for _, s := range stacks {
		size := 0
		if s.Patch != nil {
			for _, v := range s.Patch.Set {
				size += command.Size(v.Data)
			}
		}
		n += each + size/copiedPerWork
	}
	return n
}

func (c *Commands) stackSize(s item.Stack) int32 {
	v, _ := c.component(s, "max_stack_size")
	n, _ := nbt.AsInt64(v)
	return max(int32(n), 1)
}

// isNothing reports whether s is a stack of air, which a line can name but nobody can hold.
func (c *Commands) isNothing(s item.Stack) bool {
	return s.Item == c.id("minecraft:item", "minecraft:air")
}

func (c *Commands) give(src *Source, line *command.Context) (int, error) {
	stack := command.Value[item.Stack](line, "item")
	targets, err := c.players(src, line, "targets")
	if err != nil {
		return 0, err
	}
	count, ok := command.Optional[int32](line, "count")
	if !ok {
		count = 1
	}
	size := c.stackSize(stack)
	label := labelFor(c, src, c.itemLabel, stack)
	if most := size * mostStacks; count > most {
		return c.refused(src, 0, "commands.give.failed.toomanyitems", most, label)
	}
	left := count
	if c.isNothing(stack) {
		left = 0
	}
	if !c.work(effortOf([]item.Stack{stack}, giveEffort) * len(targets) * int((left+size-1)/size)) {
		return 0, errVoid
	}
	for p := range playing(targets) {
		for left := left; left > 0 && !gone(p); left -= stack.Count {
			stack.Count = min(left, size)
			c.env.Inventories.Give(p, stack)
		}
	}
	key, who := c.about(src, "commands.give.success", bodies(targets))
	c.report(src, key, count, label, who)
	return len(targets), nil
}

// namesCleared is the first protocol in which clear tells about those who had something, and not about everybody it was for.
const namesCleared = 777

func (c *Commands) clear(src *Source, line *command.Context) (int, error) {
	targets, err := c.playersOrSelf(src, line, "targets")
	if err != nil {
		return 0, err
	}
	match := func(s item.Stack) bool { return s.Count > 0 }
	if test, ok := command.Optional[*command.ItemTest](line, "item"); ok {
		each := 1 + line.Length("item")/askedPerWork
		match = func(s item.Stack) bool { return c.work(each+test.Effort(s)/reachedPerWork) && test.Matches(s) }
	}
	most, limited := command.Optional[int32](line, "maxCount")
	if !limited {
		most = -1
	}
	total := 0
	var cleared []*entity.Entity
	for p := range playing(targets) {
		if n := c.env.Inventories.Clear(p, match, int(most)); n > 0 {
			total += n
			cleared = append(cleared, p.Body())
		}
	}
	if c.effort < 0 && most == 0 {
		return 0, errVoid // the number would be too low
	}
	if total == 0 {
		switch {
		case len(targets) > 1:
		case c.env.Data.Version.Protocol < namesCleared:
			return 0, command.Fail("clear.failed.single", targets[0].Login())
		default:
			return 0, command.Fail("clear.failed.single", targets[0].Name())
		}
		return 0, command.Fail("clear.failed.multiple", len(targets))
	}
	if c.env.Data.Version.Protocol < namesCleared {
		cleared = bodies(targets)
	}
	if most == 0 {
		key, who := c.about(src, "commands.clear.test", cleared)
		c.report(src, key, total, who)
	} else {
		key, who := c.about(src, "commands.clear.success", cleared)
		c.report(src, key, total, who)
	}
	return total, nil
}

const enchantments = "minecraft:enchantment"

func (c *Commands) enchant(src *Source, line *command.Context) (int, error) {
	id := command.Value[registry.ID](line, "enchantment")
	level, ok := command.Optional[int32](line, "level")
	if !ok {
		level = 1
	}
	rules := enchantment{c, id}
	if most := rules.levels(); level > most {
		return 0, command.Fail("commands.enchant.failed.level", level, most)
	}
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	var enchanted []*entity.Entity
	for e := range c.present(targets) {
		s, living := c.env.Inventories.Held(e)
		failure := ""
		var about text.Text
		switch {
		case !living:
			failure, about = "commands.enchant.failed.entity", c.plainName(e)
		case s.Count <= 0:
			failure, about = "commands.enchant.failed.itemless", c.plainName(e)
		case !rules.fits(s):
			failure, about = "commands.enchant.failed.incompatible", c.itemName(s)
		default:
			c.env.Inventories.SetHeld(e, rules.apply(s, level))
			enchanted = append(enchanted, e)
		}
		if failure != "" && len(targets) == 1 {
			return 0, command.Fail(failure, about)
		}
	}
	if len(enchanted) == 0 {
		return 0, command.Fail("commands.enchant.failed")
	}
	key, who := c.about(src, "commands.enchant.success", enchanted)
	c.report(src, key, rules.name(level), who)
	return len(enchanted), nil
}
