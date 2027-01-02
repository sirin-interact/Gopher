package cmds

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
	worn := command.Arg("name", command.Name()).Hint(func(q *command.Completion) {
		for _, p := range c.env.Players.Online() {
			q.Words(p.Body().Tags...)
		}
	})
	c.add(builtin("tag", command.Gamemaster).Then(targets().Then(
		tag("add", c.do(c.addTag)), command.Word("remove").Then(worn.Do(c.do(c.removeTag))), command.Word("list").Do(c.do(c.listTags)))))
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
}

const mostTags = 1024

func (c *Commands) tagged(src *Source, line *command.Context, key string, change func(e *entity.Entity, tag string) bool) (int, error) {
	targets, err := c.entities(src, line, "targets")
	if err != nil {
		return 0, err
	}
	tag := command.Value[string](line, "name")
	var changed []*entity.Entity
	for e := range c.present(targets) {
		if change(e, tag) {
			changed = append(changed, e)
		}
	}
	if len(changed) == 0 {
		return 0, command.Fail(key + ".failed")
	}
	key, who := c.about(src, key+".success", c.concerned(targets, changed))
	c.report(src, key, tag, who)
	return len(changed), nil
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
	if c.env.Data.Version.Protocol >= changedRecipes { // the game names only those with tags, even if that is nobody
		targets = slices.DeleteFunc(targets, func(e *entity.Entity) bool { return len(e.Tags) == 0 })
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
		c.answer(src, "commands.tag.list.single.empty", c.nameFor(src, targets[0]))
	case len(targets) == 1:
		c.answer(src, "commands.tag.list.single.success", c.nameFor(src, targets[0]), len(tags), joined(shown))
	case len(tags) == 0:
		c.answer(src, "commands.tag.list.multiple.empty", len(targets))
	default:
		c.answer(src, "commands.tag.list.multiple.success", len(targets), len(tags), joined(shown))
	}
	return len(tags), nil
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
	if l := c.levelOf(e); l != nil {
		to.Level = l
	}
	if turn, ok := command.Optional[command.Rotation](line, "rotation"); ok {
		to.Rot = turn.Resolve(e.Body.Rot)
	} else if face != nil {
		to.Rot = lookAt(e.Body.Pos, *face)
	}
	if c.turns(e, to.Rot) {
	} else if e = c.env.Mover.Teleport(e, to); e == nil {
		return 0, command.Fail("command.failed")
	}
	c.report(src, "commands.rotate.success", c.nameFor(src, e))
	return 1, nil
}

// turns lets a being look elsewhere without a teleport, which would end its ride and turn those who ride on it. It returns false for those who
// have to be told or hung anew.
func (c *Commands) turns(e *entity.Entity, to geom.Rot) bool {
	x, ok := c.env.Drops.(interface {
		Look(e *entity.Entity, to geom.Rot)
	})
	if _, plays := c.env.Players.Of(e); !ok || plays || c.env.Data.Entities[e.Type].Is("BlockAttachedEntity") {
		return false
	}
	x.Look(e, to)
	return true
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
	c.report(src, "commands.damage.success", amount, c.nameFor(src, e))
	return 1, nil
}

func (c *Commands) vehicleOf(e *entity.Entity) *entity.Entity {
	if e.Vehicle == 0 {
		return nil
	}
	if l := c.levelOf(e); l != nil {
		return l.Ents.ByID(e.Vehicle)
	}
	return nil
}

func (c *Commands) dismount(src *Source, line *command.Context) (int, error) {
	e, err := c.entity(src, line, "target")
	if err != nil {
		return 0, err
	}
	v := c.vehicleOf(e)
	if v == nil || !c.env.Beings.Dismount(e) {
		return 0, command.Fail("commands.ride.not_riding", c.nameFor(src, e))
	}
	c.report(src, "commands.ride.dismount.success", c.nameFor(src, e), c.nameFor(src, v))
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
		return 0, command.Fail("commands.ride.already_riding", c.nameFor(src, e), c.nameFor(src, old))
	}
	_, player := c.env.Players.Of(v)
	switch {
	case player && !c.env.RidePlayers:
		return 0, command.Fail("commands.ride.mount.failure.cant_ride_players")
	case v == e || slices.Contains(e.Riders, v.ID):
		return 0, command.Fail("commands.ride.mount.failure.loop")
	case v.Dim != e.Dim:
		return 0, command.Fail("commands.ride.mount.failure.wrong_dimension")
	case !c.env.Beings.Ride(e, v):
		return 0, command.Fail("commands.ride.mount.failure.generic", c.nameFor(src, e), c.nameFor(src, v))
	}
	c.report(src, "commands.ride.mount.success", c.nameFor(src, e), c.nameFor(src, v))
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
	held := func() *command.Node { return id().Hint(c.suggestModifiers) }
	amount := command.Arg("value", command.Double())
	for i, name := range registry.Operations {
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
			command.Word("remove").Then(held().Do(about("remove", (*attributeOrder).remove))),
			command.Word("value").Then(command.Word("get").Then(scaled(about("value", (*attributeOrder).modifier), held()))))))))
}

// suggestModifiers names the modifiers that the target of a line has.
func (c *Commands) suggestModifiers(q *command.Completion) {
	target, ok := command.Parsed[*command.Selector](q, "target")
	id, known := command.Parsed[registry.ID](q, "attribute")
	if word, _, _ := strings.Cut(q.Line, " "); !ok || !known || !strings.HasSuffix(word, "attribute") {
		return // the game names none behind /execute, where @s is somebody else
	}
	src := q.Source.(*Source)
	defer c.begin(src)()
	var keys []key.Key
	for _, e := range c.search(src, target).run(src) {
		if a := c.env.Beings.Attributes(e); a != nil {
			for _, m := range a.Modifiers(id) {
				keys = append(keys, m.Key)
			}
		}
	}
	q.Keys(keys)
}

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
		o := &attributeOrder{c: c, src: src, line: line, e: e, id: command.Value[registry.ID](line, "attribute"), who: c.nameFor(src, e)}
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
	return int(toInt(v * scale)), nil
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
