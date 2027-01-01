package cmds

import (
	"math/rand/v2"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

type (
	// source rolls a loot table.
	source func(src *Source, line *command.Context) (haul, error)
	// taker puts stacks somewhere and counts those that found a place.
	taker func(src *Source, line *command.Context, stacks []item.Stack) (tally, error)
)

// haul is what a loot table gave. table is its name when the answer tells it.
type haul struct {
	stacks []item.Stack
	table  key.Key
}

type tally struct {
	stacks int
	last   item.Stack
}

func (t *tally) add(s item.Stack) { t.stacks, t.last = t.stacks+1, s }

const (
	rollEffort   = 256                    // for a table, and 1 for each roll of its pools above that
	drawsPerWork = 1 << 8                 // random numbers that are drawn with the effort of one step
	dropEffort   = 64                     // for a stack that may end up on the ground
	pickupDelay  = 10                     // ticks
	mostSlots    = command.SlotHorse + 15 // above the number of every slot
)

func (c *Commands) addLoot() {
	if c.env.Loot == nil {
		return
	}
	d := c.env.Data
	var takers, holders []*command.Node
	if c.env.Inventories != nil {
		takers = append(takers, command.Word("give").Then(command.Arg("players", command.Players(d)).Then(c.sources(c.giveLoot)...)))
	}
	if c.env.BlockData != nil {
		takers = append(takers, command.Word("insert").Then(command.Arg("targetPos", command.BlockPos()).Then(c.sources(c.insertLoot)...)))
		holders = append(holders, command.Word("block").Then(command.Arg("targetPos", command.BlockPos()).Then(c.replacing(c.replaceInBlock))))
	}
	if c.env.Drops != nil {
		takers = append(takers, command.Word("spawn").Then(command.Arg("targetPos", command.Vec3()).Then(c.sources(c.dropLoot)...)))
	}
	if c.env.Slots != nil {
		holders = append(holders, command.Word("entity").Then(command.Arg("entities", command.Entities(d)).Then(c.replacing(c.replaceInEntities))))
	}
	if len(holders) > 0 {
		takers = append(takers, command.Word("replace").Then(holders...))
	}
	if len(takers) > 0 {
		c.add(builtin("loot", command.Gamemaster).Then(takers...))
	}
}

// replacing is the first slot, how many of them, and what follows.
func (c *Commands) replacing(to taker) *command.Node {
	return command.Arg("slot", command.ItemSlot(c.env.Data)).Then(c.sources(to)...).Then(
		command.Arg("count", command.Int(0)).Then(c.sources(to)...))
}

// sources are the words behind the place where the stacks go.
func (c *Commands) sources(to taker) []*command.Node {
	run := func(from source) command.Run {
		return c.do(func(src *Source, line *command.Context) (int, error) {
			h, err := from(src, line)
			if err != nil {
				return 0, err
			}
			t, err := to(src, line, h.stacks)
			if err != nil {
				return 0, err
			}
			c.tellLoot(src, h.table, t)
			return t.stacks, nil
		})
	}
	table := func(context string) *command.Node {
		return command.Arg("loot_table", c.document("loot_table", context, "loot_table", func(v any, given ...string) (any, error) { return c.env.Loot.Read(v, given...) }))
	}
	place := func(run command.Run) *command.Node {
		pos := command.Arg("pos", command.BlockPos()).Do(run).Then(command.Arg("tool", command.Items(c.env.Data, c.env.Components)).Do(run))
		if c.env.Inventories != nil {
			pos.Then(command.Word("mainhand").Do(run))
		}
		if c.env.Slots != nil {
			pos.Then(command.Word("offhand").Do(run))
		}
		return pos
	}
	nodes := []*command.Node{
		command.Word("fish").Then(table("fishing").Then(place(run(c.fished)))),
		command.Word("loot").Then(table("chest").Do(run(c.rolled))),
		command.Word("mine").Then(place(run(c.mined))),
	}
	if c.env.Remains != nil {
		nodes = append(nodes, command.Word("kill").Then(command.Arg("target", command.Entity(c.env.Data)).Do(run(c.killed))))
	}
	return nodes
}

func (c *Commands) tellLoot(src *Source, table key.Key, t tally) {
	key, args := "commands.drop.success.multiple", []any{t.stacks}
	if t.stacks == 1 {
		key, args = "commands.drop.success.single", []any{t.last.Count, labelFor(c, src, c.itemLabel, t.last)}
	}
	if table != "" {
		key, args = key+"_with_table", append(args, table)
	}
	c.answer(src, key, args...)
}

func (c *Commands) roll(table *loot.Table, x *loot.Context) (h haul, err error) {
	if !c.work(rollEffort) {
		return h, errVoid
	}
	x.Hollow = true
	h.stacks, err = c.env.Loot.RollTable(nil, table, x)
	if err == nil && !c.work(max(x.Rolls()+x.Effort()/drawsPerWork-rollEffort, 0)) {
		err = errVoid
	}
	return h, err
}

func (c *Commands) rollNamed(name key.Key, x *loot.Context) (haul, error) {
	table, err := c.env.Loot.Table(name)
	if err != nil {
		return haul{}, err
	}
	h, err := c.roll(table, x)
	h.table = name
	return h, err
}

func (c *Commands) rolled(src *Source, line *command.Context) (haul, error) {
	return c.roll(command.Value[*loot.Table](line, "loot_table"), c.occasion(src, src.Pos))
}

func (c *Commands) fished(src *Source, line *command.Context) (haul, error) {
	x, err := c.toolUse(src, line)
	if err != nil {
		return haul{}, err
	}
	return c.roll(command.Value[*loot.Table](line, "loot_table"), x)
}

func (c *Commands) mined(src *Source, line *command.Context) (haul, error) {
	x, err := c.toolUse(src, line)
	if err != nil {
		return haul{}, err
	}
	state, _ := src.Level.Blocks.Get(x.At)
	block := c.env.Data.BlockOf(state)
	if block.Loot == "" {
		return haul{}, command.Fail("commands.drop.no_loot_table.block", command.Translate(command.DescriptionKey("block", block.Key)))
	}
	c.showBlock(x, x.At, state)
	return c.rollNamed(block.Loot, x)
}

func (c *Commands) killed(src *Source, line *command.Context) (haul, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return haul{}, err
	}
	table, ok := c.env.Remains(e)
	switch {
	case table == "":
		return haul{}, command.Fail("commands.drop.no_loot_table.entity", c.nameFor(src, e))
	case !ok:
		return haul{table: table}, nil
	}
	x := c.occasion(src, src.Pos)
	x.Attacker, x.Direct, x.ByPlayer = x.This, x.This, src.Player != nil
	if c.env.Subject != nil {
		x.This = seenFrom(x.World, src.Pos, c.env.Subject(e))
	}
	x.Damage, x.DamageType = true, c.id("minecraft:damage_type", "minecraft:magic")
	return c.rollNamed(table, x)
}

// toolUse is what loot tables may ask when src uses a tool on a block.
func (c *Commands) toolUse(src *Source, line *command.Context) (*loot.Context, error) {
	at, err := c.loaded(src, line, "pos")
	if err != nil {
		return nil, err
	}
	x := c.occasion(src, geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y) + 0.5, Z: float64(at.Z) + 0.5})
	x.Tool, err = c.tool(src, line)
	return x, err
}

func (c *Commands) tool(src *Source, line *command.Context) (item.Stack, error) {
	var held func(*entity.Entity) (item.Stack, bool)
	switch {
	case line.Has("mainhand"):
		held = c.env.Inventories.Held
	case line.Has("offhand"):
		held = func(e *entity.Entity) (item.Stack, bool) { return c.env.Slots.Slot(e, command.SlotOffHand) }
	default:
		if s, ok := command.Optional[item.Stack](line, "tool"); ok && !c.isNothing(s) {
			return s, nil
		}
		return item.Stack{}, nil
	}
	if src.Body == nil {
		return item.Stack{}, command.Fail("permissions.requires.entity")
	}
	s, ok := held(src.Body)
	if !ok {
		return s, command.Fail("commands.drop.no_held_items")
	}
	return s, nil
}

func (c *Commands) giveLoot(src *Source, line *command.Context, stacks []item.Stack) (t tally, err error) {
	players, err := c.players(src, line, "players")
	if err != nil {
		return t, err
	}
	if !c.work(effortOf(stacks, dropEffort) * len(players)) {
		return t, errVoid
	}
	for p := range playing(players) {
		for _, s := range stacks {
			if gone(p) {
				break
			}
			n := c.carried(p, s)
			if n > 0 {
				c.env.Inventories.Give(p, s.WithCount(n))
			}
			if !s.Empty() && (n == s.Count || p.Mode() == creativeMode) { // what does not fit is gone
				t.add(s)
			}
		}
	}
	return t, nil
}

// carried is how much of a stack p has room for.
func (c *Commands) carried(p Player, s item.Stack) (n int32) {
	if c.env.Slots == nil {
		return s.Count
	}
	size := c.stackSize(s)
	for slot := range inventory.MainSize {
		if have, _ := c.env.Slots.Slot(p.Body(), slot); have.Empty() {
			n += size
		} else if item.Same(have, s) {
			n += max(size-have.Count, 0)
		}
	}
	if have, _ := c.env.Slots.Slot(p.Body(), command.SlotOffHand); !have.Empty() && item.Same(have, s) {
		n += max(size-have.Count, 0)
	}
	return min(n, s.Count)
}

func (c *Commands) insertLoot(src *Source, line *command.Context, stacks []item.Stack) (t tally, err error) {
	at, err := c.loaded(src, line, "targetPos")
	if err != nil {
		return t, err
	}
	boxes := c.boxes(src.Level, at)
	if len(boxes) == 0 {
		return t, command.Fail("commands.item.target.not_a_container", at.X, at.Y, at.Z)
	}
	mixes := c.blockAt(src.Level, at) != "minecraft:crafter"
	if !c.work(effortOf(stacks, 1)) {
		return t, errVoid
	}
	for _, s := range stacks {
		if rest := c.env.BlockData.Stow(src.Level, at, s); rest.Count < s.Count {
			t.add(s.WithCount(s.Count - rest.Count))
		} else if mixes && !s.Empty() && slices.ContainsFunc(boxes, func(v *inventory.Inventory) bool { return contains(v, s) }) {
			t.add(s) // it counts although nothing of it fits
		}
	}
	return t, nil
}

func contains(v *inventory.Inventory, s item.Stack) bool {
	for i := range v.Len() {
		if item.Same(v.Get(i), s) {
			return true
		}
	}
	return false
}

func (c *Commands) dropLoot(src *Source, line *command.Context, stacks []item.Stack) (t tally, err error) {
	at := command.Value[command.Position](line, "targetPos").Resolve(src.origin())
	if src.Level == nil || src.Level.Blocks.Column(command.BlockAt(at).Chunk()) == nil { // where nobody would save them
		return t, command.Fail("argument.pos.unloaded")
	}
	if !c.work(effortOf(stacks, dropEffort)) {
		return t, errVoid
	}
	for _, s := range stacks {
		hop := geom.Vec3{X: rand.Float64()*0.2 - 0.1, Y: 0.2, Z: rand.Float64()*0.2 - 0.1}
		if s.Empty() || c.env.Drops.DropItem(src.Level, at, hop, s, pickupDelay) != nil {
			t.add(s)
		}
	}
	return t, nil
}

func (c *Commands) replaceInBlock(src *Source, line *command.Context, stacks []item.Stack) (t tally, err error) {
	at, err := c.loaded(src, line, "targetPos")
	if err != nil {
		return t, err
	}
	p, err := c.blockPocket(src, at, "target")
	if err != nil {
		return t, err
	}
	first := command.Value[command.Slots](line, "slot").List[0]
	if _, ok := p.Get(first); !ok {
		return t, command.Fail("commands.item.target.no_such_slot", first)
	}
	stacks = fitted(line, first, stacks)
	if !c.work(len(stacks)) {
		return t, errVoid
	}
	t.replace(p, first, stacks)
	if t.stacks < len(stacks) {
		return t, misread{command.Fail("command.failed")} // the game trips over the end of the container
	}
	return t, nil
}

func (c *Commands) replaceInEntities(src *Source, line *command.Context, stacks []item.Stack) (t tally, err error) {
	targets, err := c.entities(src, line, "entities")
	if err != nil {
		return t, err
	}
	first := command.Value[command.Slots](line, "slot").List[0]
	stacks = fitted(line, first, stacks)
	if !c.work(len(targets) * len(stacks)) {
		return t, errVoid
	}
	for e := range c.present(targets) {
		t.replace(c.entityPocket(e), first, stacks)
	}
	return t, nil
}

// fitted returns a stack for each slot that a line replaces from the first on. Those behind the last stack are empty.
func fitted(line *command.Context, first int, stacks []item.Stack) []item.Stack {
	n := len(stacks)
	if count, ok := command.Optional[int32](line, "count"); ok {
		n = int(count)
	}
	list := make([]item.Stack, min(n, mostSlots-first))
	copy(list, stacks)
	return list
}

func (t *tally) replace(p loot.Pocket, first int, stacks []item.Stack) {
	for i, s := range stacks {
		if p.Set(first+i, s) {
			t.add(s)
		}
	}
}
