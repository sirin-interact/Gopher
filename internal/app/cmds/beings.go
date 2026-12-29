package cmds

import (
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Attributes are the numbers that make up a being.
type Attributes interface {
	Value(registry.ID) float64
	Base(registry.ID) float64
	SetBase(registry.ID, float64)
	Modifiers(registry.ID) []out.Modifier
	Modify(id registry.ID, m out.Modifier, passes bool)
	Unmodify(registry.ID, key.Key)
}

// Beings changes entities beyond their health.
type Beings interface {
	// Hurt reports false when the damage did nothing. direct and by may be nil.
	Hurt(e *entity.Entity, damage registry.ID, amount float32, at *geom.Vec3, direct, by *entity.Entity) bool
	// Attributes returns nil for what does not live.
	Attributes(*entity.Entity) Attributes
	Ride(rider, vehicle *entity.Entity) bool
	Dismount(rider *entity.Entity) bool
	// Slot returns what an entity has in one of the slots that commands count. ok is false when it lacks the slot.
	Slot(e *entity.Entity, slot int) (s item.Stack, ok bool)
	SetSlot(e *entity.Entity, slot int, s item.Stack) bool
	// Stored and Store do the same for a block. known is false when it holds nothing.
	Stored(src *Source, at geom.BlockPos, slot int) (s item.Stack, ok, known bool)
	Store(src *Source, at geom.BlockPos, slot int, s item.Stack) (ok, known bool)
}

const (
	attributes  = "minecraft:attribute"
	damageTypes = "minecraft:damage_type"
)

func (c *Commands) addBeings() {
	d := c.env.Data
	targets := func() *command.Node { return command.Arg("targets", command.Entities(d)) }
	target := func() *command.Node { return command.Arg("target", command.Entity(d)) }
	tag := func(name string, run command.Run) *command.Node {
		return command.Word(name).Then(command.Arg("name", command.Name()).Do(run))
	}
	c.add(builtin("tag", command.Gamemaster).Then(targets().Then(
		tag("add", c.do(c.addTag)), tag("remove", c.do(c.removeTag)), command.Word("list").Do(c.do(c.listTags)))))
	value := func(name string) *command.Node {
		return command.Word(name).Then(command.Arg("range", command.Ranges()).Do(c.do(c.random)))
	}
	c.add(builtin("random", command.Everyone).Then(value("value"), value("roll")))
	if c.env.Mover != nil {
		run := c.do(c.rotate)
		c.add(builtin("rotate", command.Gamemaster).Then(target().Then(
			command.Arg("rotation", command.Rotations()).Do(run),
			command.Word("facing").Then(
				command.Word("entity").Then(command.Arg("facingEntity", command.Entity(d)).Do(run).Then(command.Arg("facingAnchor", command.Anchors()).Do(run))),
				command.Arg("facingLocation", command.Vec3()).Do(run)))))
	}
	if c.env.Beings == nil {
		return
	}
	hurt := c.do(c.damage)
	c.add(builtin("damage", command.Gamemaster).Then(target().Then(command.Arg("amount", command.Float(0)).Do(hurt).Then(
		command.Arg("damageType", command.Entry(d, damageTypes)).Do(hurt).Then(
			command.Word("at").Then(command.Arg("location", command.Vec3()).Do(hurt)),
			command.Word("by").Then(command.Arg("entity", command.Entity(d)).Do(hurt).Then(
				command.Word("from").Then(command.Arg("cause", command.Entity(d)).Do(hurt)))))))))
	c.add(builtin("ride", command.Gamemaster).Then(target().Then(
		command.Word("dismount").Do(c.do(c.dismount)), command.Word("mount").Then(command.Arg("vehicle", command.Entity(d)).Do(c.do(c.mount))))))
	c.addAttributes(target)
	c.addSlots()
}

const mostTags = 1024

func (c *Commands) tagged(src *Source, line *command.Context, key string, change func(e *entity.Entity, tag string) bool) (int, error) {
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	tag := command.Value[string](line, "name")
	n := 0
	for e := range c.present(targets) {
		if change(e, tag) {
			n++
		}
	}
	if n == 0 {
		return 0, command.Fail(key + ".failed")
	}
	key, who := c.about(key+".success", targets)
	c.report(src, key, tag, who)
	return n, nil
}

func (c *Commands) addTag(src *Source, line *command.Context) (int, error) {
	return c.tagged(src, line, "commands.tag.add", func(e *entity.Entity, tag string) bool {
		if len(e.Tags) >= mostTags || slices.Contains(e.Tags, tag) {
			return false
		}
		e.Tags = append(e.Tags, tag)
		return true
	})
}

func (c *Commands) removeTag(src *Source, line *command.Context) (int, error) {
	return c.tagged(src, line, "commands.tag.remove", func(e *entity.Entity, tag string) bool {
		i := slices.Index(e.Tags, tag)
		if i >= 0 {
			e.Tags = slices.Delete(slices.Clone(e.Tags), i, i+1)
		}
		return i >= 0
	})
}

func (c *Commands) listTags(src *Source, line *command.Context) (int, error) {
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	var tags []string
	for _, e := range targets {
		tags = append(tags, e.Tags...)
	}
	slices.Sort(tags)
	tags = slices.Compact(tags)
	shown := make([]text.Text, len(tags))
	for i, tag := range tags {
		shown[i] = styled(text.Plain(tag), "green", false)
	}
	switch {
	case len(targets) == 1 && len(tags) == 0:
		c.answer(src, "commands.tag.list.single.empty", c.nameOf(targets[0]))
	case len(targets) == 1:
		c.answer(src, "commands.tag.list.single.success", c.nameOf(targets[0]), len(tags), joined(shown))
	case len(tags) == 0:
		c.answer(src, "commands.tag.list.multiple.empty", len(targets))
	default:
		c.answer(src, "commands.tag.list.multiple.success", len(targets), len(tags), joined(shown))
	}
	return len(tags), nil
}

func (c *Commands) random(src *Source, line *command.Context) (int, error) {
	r := command.Value[command.Range](line, "range")
	least := int64(1) // number that lie in a range, one more before 26
	if !c.env.Lang.Has("commands.item.target.failed") {
		least = 2
	}
	switch n := int64(r.Max) - int64(r.Min) + 1; {
	case n <= least-1 || n == 1:
		return 0, command.Fail("commands.random.error.range_too_small")
	case n >= 1<<31-1:
		return 0, command.Fail("commands.random.error.range_too_large")
	}
	v := r.Min + rand.Int32N(r.Max-r.Min+1)
	if !line.Has("roll") {
		c.answer(src, "commands.random.sample.success", v)
		return int(v), nil
	}
	said := command.Translate("commands.random.roll", src.Name(), v, r.Min, r.Max)
	for _, p := range c.env.Players.Online() {
		p.Send(said)
	}
	c.env.Print(c.env.Lang.Plain(said))
	return int(v), nil
}

func (c *Commands) rotate(src *Source, line *command.Context) (int, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return 0, err
	}
	face, err := c.facing(src, line)
	if err != nil {
		return 0, err
	}
	to := Place{Level: src.Level, Pos: e.Body.Pos, Relative: allMoves}
	for _, l := range c.env.Levels() {
		if l.Dim.Key == e.Dim {
			to.Level = l
		}
	}
	if turn, ok := command.Optional[command.Rotation](line, "rotation"); ok {
		to.Rot = turn.Resolve(e.Body.Rot)
	} else if face != nil {
		to.Rot = lookAt(e.Body.Pos, *face)
	}
	if e = c.env.Mover.Teleport(e, to); e == nil {
		return 0, command.Fail("command.failed")
	}
	c.report(src, "commands.rotate.success", c.nameOf(e))
	return 1, nil
}

const allMoves = 1 | 2 | 4 | 32 | 64 | 128 // of Place.Relative

func (c *Commands) damage(src *Source, line *command.Context) (int, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return 0, err
	}
	amount := command.Value[float32](line, "amount")
	kind, ok := command.Optional[registry.ID](line, "damageType")
	if !ok {
		kind = c.id(damageTypes, "minecraft:generic")
	}
	var at *geom.Vec3
	if p, ok := command.Optional[command.Position](line, "location"); ok {
		place := p.Resolve(src.origin())
		at = &place
	}
	var direct, by *entity.Entity
	for name, to := range map[string]**entity.Entity{"entity": &direct, "cause": &by} {
		if _, ok := command.Optional[*command.Selector](line, name); ok {
			if *to, err = c.entity(src, line, name); err != nil {
				return 0, err
			}
		}
	}
	if by == nil {
		by = direct
	}
	if !c.env.Beings.Hurt(e, kind, amount, at, direct, by) {
		return 0, command.Fail("commands.damage.invulnerable")
	}
	c.report(src, "commands.damage.success", amount, c.nameOf(e))
	return 1, nil
}

func (c *Commands) vehicleOf(e *entity.Entity) (vehicle *entity.Entity) {
	if e.Vehicle == 0 {
		return nil
	}
	for _, l := range c.env.Levels() {
		if l.Dim.Key == e.Dim {
			vehicle = l.Ents.ByID(e.Vehicle)
		}
	}
	return vehicle
}

func (c *Commands) dismount(src *Source, line *command.Context) (int, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return 0, err
	}
	v := c.vehicleOf(e)
	if v == nil || !c.env.Beings.Dismount(e) {
		return 0, command.Fail("commands.ride.not_riding", c.nameOf(e))
	}
	c.report(src, "commands.ride.dismount.success", c.nameOf(e), c.nameOf(v))
	return 1, nil
}

func (c *Commands) mount(src *Source, line *command.Context) (int, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return 0, err
	}
	v, err := c.entity(src, line, "vehicle")
	if err != nil {
		return 0, err
	}
	if old := c.vehicleOf(e); old != nil {
		return 0, command.Fail("commands.ride.already_riding", c.nameOf(e), c.nameOf(old))
	}
	_, player := c.env.Players.Of(v)
	switch {
	case player:
		return 0, command.Fail("commands.ride.mount.failure.cant_ride_players")
	case v == e || slices.Contains(e.Riders, v.ID):
		return 0, command.Fail("commands.ride.mount.failure.loop")
	case v.Dim != e.Dim:
		return 0, command.Fail("commands.ride.mount.failure.wrong_dimension")
	case !c.env.Beings.Ride(e, v):
		return 0, command.Fail("commands.ride.mount.failure.generic", c.nameOf(e), c.nameOf(v))
	}
	c.report(src, "commands.ride.mount.success", c.nameOf(e), c.nameOf(v))
	return 1, nil
}

// --- attributes ---------------------------------------------------------------------------------------------------------

func (c *Commands) addAttributes(target func() *command.Node) {
	d := c.env.Data
	scaled := func(run command.Run, n *command.Node) *command.Node {
		return n.Do(run).Then(command.Arg("scale", command.Double()).Do(run))
	}
	about := func(name string, run func(*attributeOrder) (int, error)) command.Run { return c.attribute(run) }
	id := func() *command.Node { return command.Arg("id", command.Key()) }
	amount := command.Arg("value", command.Double())
	for i, name := range modifierKinds {
		amount.Then(command.Word(name).Do(about(name, func(o *attributeOrder) (int, error) { return o.add(uint8(i)) })))
	}
	c.add(builtin("attribute", command.Gamemaster).Then(target().Then(command.Arg("attribute", command.Entry(d, attributes)).Then(
		scaled(about("get", (*attributeOrder).get), command.Word("get")),
		command.Word("base").Then(
			scaled(about("base", (*attributeOrder).base), command.Word("get")),
			command.Word("set").Then(command.Arg("value", command.Double()).Do(about("set", (*attributeOrder).set))),
			command.Word("reset").Do(about("reset", (*attributeOrder).reset))),
		command.Word("modifier").Then(
			command.Word("add").Then(id().Then(amount)),
			command.Word("remove").Then(id().Do(about("remove", (*attributeOrder).remove))),
			command.Word("value").Then(command.Word("get").Then(scaled(about("value", (*attributeOrder).modifier), id()))))))))
}

var modifierKinds = [...]string{"add_value", "add_multiplied_base", "add_multiplied_total"}

// attributeOrder is one line about one attribute of one being.
type attributeOrder struct {
	Attributes
	c        *Commands
	src      *Source
	line     *command.Context
	e        *entity.Entity
	id       registry.ID
	who, tag text.Text
}

func (c *Commands) attribute(run func(*attributeOrder) (int, error)) command.Run {
	return c.do(func(src *Source, line *command.Context) (int, error) {
		e, err := c.entity(src, line, "target")
		if err != nil {
			return 0, err
		}
		o := &attributeOrder{c: c, src: src, line: line, e: e, id: command.Value[registry.ID](line, "attribute"), who: c.nameOf(e)}
		if o.Attributes = c.env.Beings.Attributes(e); o.Attributes == nil {
			return 0, command.Fail("commands.attribute.failed.entity", o.who)
		}
		o.tag = command.Translate("attribute.name." + strings.TrimPrefix(string(c.env.Data.Reg[attributes].Key(o.id)), "minecraft:"))
		if _, ok := c.env.Data.Entities[e.Type].Attributes[o.id]; !ok {
			return 0, command.Fail("commands.attribute.failed.no_attribute", o.who, o.tag)
		}
		return run(o)
	})
}

func (o *attributeOrder) tell(key string, v float64, args ...any) (int, error) {
	scale, ok := command.Optional[float64](o.line, "scale")
	if !ok {
		scale = 1
	}
	o.c.answer(o.src, key, append(args, decimalOf(v))...)
	return int(v * scale), nil
}

func decimalOf(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	if v == float64(int64(v)) {
		s += ".0"
	}
	return s
}

func (o *attributeOrder) get() (int, error) {
	return o.tell("commands.attribute.value.get.success", o.Value(o.id), o.tag, o.who)
}

func (o *attributeOrder) base() (int, error) {
	return o.tell("commands.attribute.base_value.get.success", o.Base(o.id), o.tag, o.who)
}

func (o *attributeOrder) set() (int, error) {
	v := command.Value[float64](o.line, "value")
	o.SetBase(o.id, v)
	o.c.report(o.src, "commands.attribute.base_value.set.success", o.tag, o.who, decimalOf(v))
	return 1, nil
}

func (o *attributeOrder) reset() (int, error) {
	v := o.c.env.Data.Entities[o.e.Type].Attributes[o.id]
	o.SetBase(o.id, v)
	o.c.report(o.src, "commands.attribute.base_value.reset.success", o.tag, o.who, decimalOf(v))
	return 1, nil
}

func (o *attributeOrder) find() (id key.Key, m out.Modifier, ok bool) {
	id = command.Value[key.Key](o.line, "id")
	all := o.Modifiers(o.id)
	i := slices.IndexFunc(all, func(m out.Modifier) bool { return m.Key == id })
	if i < 0 {
		return id, m, false
	}
	return id, all[i], true
}

func (o *attributeOrder) add(kind uint8) (int, error) {
	id, _, there := o.find()
	if there {
		return 0, command.Fail("commands.attribute.failed.modifier_already_present", id, o.tag, o.who)
	}
	o.Modify(o.id, out.Modifier{Key: id, Amount: command.Value[float64](o.line, "value"), Op: kind}, false)
	o.c.report(o.src, "commands.attribute.modifier.add.success", id, o.tag, o.who)
	return 1, nil
}

func (o *attributeOrder) remove() (int, error) {
	id, _, there := o.find()
	if !there {
		return 0, command.Fail("commands.attribute.failed.no_modifier", o.tag, o.who, id)
	}
	o.Unmodify(o.id, id)
	o.c.report(o.src, "commands.attribute.modifier.remove.success", id, o.tag, o.who)
	return 1, nil
}

func (o *attributeOrder) modifier() (int, error) {
	id, m, there := o.find()
	if !there {
		return 0, command.Fail("commands.attribute.failed.no_modifier", o.tag, o.who, id)
	}
	return o.tell("commands.attribute.modifier.value.get.success", m.Amount, id, o.tag, o.who)
}

// --- items in slots -----------------------------------------------------------------------------------------------------

func (c *Commands) addSlots() {
	d := c.env.Data
	run := c.do(c.replaceItem)
	fill := func(n *command.Node) *command.Node {
		return n.Then(
			command.Word("with").Then(command.Arg("item", command.Items(d, c.env.Components)).Do(run).Then(command.Arg("count", command.Int(1, 99)).Do(run))),
			command.Word("from").Then(
				command.Word("block").Then(command.Arg("source", command.BlockPos()).Then(command.Arg("sourceSlot", command.Slots()).Do(run))),
				command.Word("entity").Then(command.Arg("sourceEntity", command.Entity(d)).Then(command.Arg("sourceSlot", command.Slots()).Do(run)))))
	}
	c.add(builtin("item", command.Gamemaster).Then(command.Word("replace").Then(
		command.Word("entity").Then(command.Arg("targets", command.Entities(d)).Then(fill(command.Arg("slot", command.Slots())))),
		command.Word("block").Then(command.Arg("pos", command.BlockPos()).Then(fill(command.Arg("slot", command.Slots())))))))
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
	from := command.Value[command.Slot](line, "sourceSlot")
	if _, ok := command.Optional[command.Position](line, "source"); ok {
		at, err := c.loaded(src, line, "source")
		if err != nil {
			return item.Stack{}, err
		}
		s, ok, known := c.env.Beings.Stored(src, at, from.Number)
		switch {
		case !known:
			return s, command.Fail("commands.item.source.not_a_container", at.X, at.Y, at.Z)
		case !ok:
			return s, command.Fail("commands.item.source.no_such_slot", from.Name)
		}
		return s, nil
	}
	e, err := c.entity(src, line, "sourceEntity")
	if err != nil {
		return item.Stack{}, err
	}
	s, ok := c.env.Beings.Slot(e, from.Number)
	if !ok {
		return s, command.Fail("commands.item.source.no_such_slot", from.Name)
	}
	return s, nil
}

func (c *Commands) replaceItem(src *Source, line *command.Context) (int, error) {
	s, err := c.newItem(src, line)
	if err != nil {
		return 0, err
	}
	slot, label := command.Value[command.Slot](line, "slot"), any(c.itemLabel(s))
	if s.Count <= 0 {
		label = command.Translate("chat.square_brackets", command.Translate("block.minecraft.air"))
	}
	counts := c.env.Lang.Has("commands.item.entity.replace.success.single.known_item")
	if _, ok := command.Optional[command.Position](line, "pos"); ok {
		at, err := c.loaded(src, line, "pos")
		if err != nil {
			return 0, err
		}
		done, known := c.env.Beings.Store(src, at, slot.Number, s)
		switch {
		case !known:
			return 0, command.Fail("commands.item.target.not_a_container", at.X, at.Y, at.Z)
		case !done:
			return 0, command.Fail("commands.item.target.no_such_slot", slot.Name)
		case counts:
			c.report(src, "commands.item.block.replace.success.known_item", 1, at.X, at.Y, at.Z, label)
		default:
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
		if c.env.Beings.SetSlot(e, slot.Number, s) {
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
