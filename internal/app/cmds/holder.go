package cmds

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// holder is a block, an entity or a storage with its data.
type holder struct {
	kind string // in the keys of the messages
	name []any  // in the messages
	// read returns the data as it is now. Nobody may change it.
	read func() (*nbt.Compound, error)
	// edit lets change work on the data and keeps it. What a change did before it failed stays in a storage, but not in anything else.
	edit func(change func(data *nbt.Compound) error) error
}

// says completes the key of a message about the holder. Its name comes between first and last.
func (h *holder) says(what string, first []any, last ...any) (string, []any) {
	return "commands.data." + h.kind + "." + what, slices.Concat(first, h.name, last)
}

// plainNames reports whether blocks are arguments with the same name as entities, as since 26.3.
func (c *Commands) plainNames() bool { return command.HasType(c.env.Data, "slot_source") }

// finder reads which holder a line names.
type finder func(src *Source, line *command.Context) (*holder, error)

// holders are the words for what has data. role and place name the arguments, change leaves out what nobody can change.
func (c *Commands) holders(role, place string, change bool, next func(at *command.Node, find finder)) []*command.Node {
	if c.plainNames() {
		place = role
	}
	var nodes []*command.Node
	add := func(kind string, arg *command.Node, find finder) {
		next(arg, find)
		nodes = append(nodes, command.Word(kind).Then(arg))
	}
	if c.env.Blocks != nil && (!change || c.env.BlockData != nil) {
		add("block", command.Arg(place, command.BlockPos()), func(src *Source, line *command.Context) (*holder, error) {
			at, err := c.loaded(src, line, place)
			if err != nil {
				return nil, err
			}
			return c.blockHolder(src, at)
		})
	}
	if !change || c.env.Rewriter != nil {
		add("entity", command.Arg(role, command.Entity(c.env.Data)), func(src *Source, line *command.Context) (*holder, error) {
			e, err := c.entity(src, line, role)
			if err != nil {
				return nil, err
			}
			return c.entityHolder(src, e), nil
		})
	}
	if c.env.Saved != nil {
		add("storage", command.Arg(role, command.Key()).Hint(c.suggestStorages), func(_ *Source, line *command.Context) (*holder, error) {
			name := command.Value[key.Key](line, role)
			if !command.Storable(string(name)) {
				return nil, command.Fail(tooLarge)
			}
			h := c.storageHolder(name)
			_, err := h.read()
			return h, err
		})
	}
	return nodes
}

// blockKeys say which block entity it is. No command changes them.
var blockKeys = []string{"id", "x", "y", "z"}

func (c *Commands) blockHolder(src *Source, at geom.BlockPos) (*holder, error) {
	l := src.Level
	h := &holder{kind: "block", name: []any{at.X, at.Y, at.Z}}
	h.read = func() (*nbt.Compound, error) {
		saved := c.env.Blocks.Saved(l, at)
		state, ok := l.Blocks.Get(at)
		if saved == nil || !ok {
			return nil, command.Fail("commands.data.block.invalid")
		}
		data := saved.Clone().Put("x", at.X).Put("y", at.Y).Put("z", at.Z)
		if r := c.env.Data.Reg["minecraft:block_entity_type"]; r != nil {
			if id := c.env.Data.BlockOf(state).Entity; id >= 0 && int(id) < len(r.Keys) {
				data.Put("id", string(r.Keys[id]))
			}
		}
		if !data.Has("components") {
			data.Put("components", nbt.NewCompound())
		}
		return data, c.weigh(saved)
	}
	h.edit = func(change func(*nbt.Compound) error) error {
		data, err := h.read()
		if err != nil {
			return err
		}
		if err := change(data); err != nil {
			return err
		}
		if command.Size(data) > nbt.MaxSize {
			return command.Fail(tooLarge)
		}
		for _, k := range blockKeys {
			data.Delete(k)
		}
		if parts, _ := data.Compound("components"); parts.Len() == 0 {
			data.Delete("components")
		}
		state, _ := l.Blocks.Get(at)
		c.env.Blocks.Place(l, at, command.Block{State: state, Data: data}, true)
		if c.env.Blocks.Saved(l, at) == nil {
			return command.Fail("commands.data.block.invalid")
		}
		return nil
	}
	_, err := h.read()
	return h, err
}

func (c *Commands) entityHolder(src *Source, e *entity.Entity) *holder {
	h := &holder{kind: "entity", name: []any{c.nameFor(src, e)}}
	h.read = func() (*nbt.Compound, error) {
		data := c.savedEntity(e)
		return data, c.weigh(data)
	}
	h.edit = func(change func(*nbt.Compound) error) error {
		// Who is dying must not come back and leave everything a second time.
		if _, player := c.env.Players.Of(e); player || !c.env.Entities.Alive(e) {
			return command.Fail("commands.data.entity.invalid")
		}
		old, err := h.read()
		if err != nil {
			return err
		}
		data := old.Clone()
		if err := change(data); err != nil {
			return err
		}
		if command.Size(data) > nbt.MaxSize {
			return command.Fail(tooLarge)
		}
		err = c.rewrite(e, old, data)
		h.name[0] = c.nameFor(src, e) // which may be new
		return err
	}
	return h
}

// savedEntity is what commands see of e. Unlike its file it has no id, and players show the item in the main hand on its own, too.
func (c *Commands) savedEntity(e *entity.Entity) *nbt.Compound {
	data := c.env.Entities.Save(e)
	data.Delete("id")
	if tags, ok := data.List("Tags"); ok { // the game keeps them in a hash set
		slices.SortStableFunc(tags.Items, func(x, y any) int {
			a, _ := x.(string)
			b, _ := y.(string)
			return cmp.Compare(bucket(a, tags.Len()), bucket(b, tags.Len()))
		})
	}
	if _, player := c.env.Players.Of(e); !player {
		return data
	}
	if c.env.Recipes != nil {
		c.env.Recipes.WriteBook(e, data)
	}
	held, _ := data.Int64("SelectedItemSlot")
	bag, _ := data.List("Inventory")
	for i := range bag.Len() {
		stack, _ := bag.Items[i].(*nbt.Compound)
		if slot, ok := stack.Int64("Slot"); ok && slot == held {
			stack = stack.Clone()
			stack.Delete("Slot")
			return data.Put("SelectedItem", stack)
		}
	}
	return data
}

// weigh counts the work it is to write down what a block or an entity knows.
func (c *Commands) weigh(data *nbt.Compound) error {
	if !c.work(command.Size(data) / copiedPerWork) {
		return errVoid
	}
	return nil
}

const fastest = 10 // blocks per tick in one direction, what is faster becomes 0

// rewrite gives e new data, with its place and speed when they changed.
func (c *Commands) rewrite(e *entity.Entity, old, data *nbt.Compound) error {
	data.Put("id", string(c.env.Data.Entities[e.Type].Key))
	for _, k := range []string{"UUID", "Passengers"} {
		if v, ok := old.Get(k); ok {
			data.Put(k, v)
		} else {
			data.Delete(k)
		}
	}
	pos, moved := changedNumbers(old, data, "Pos", 3)
	rot, turned := changedNumbers(old, data, "Rotation", 2)
	speed, pushed := changedNumbers(old, data, "Motion", 3)
	if v, ok := old.Get("Pos"); ok { // nothing loads without one
		data.Put("Pos", nbt.Clone(v))
	}
	to := Place{Level: c.levelOf(e), Pos: e.Body.Pos, Rot: e.Body.Rot}
	if moved {
		to.Pos = geom.Vec3{X: pos[0], Y: min(max(pos[1], -highest), highest), Z: pos[2]}
	}
	if turned {
		to.Rot = geom.Rot{Yaw: float32(rot[0]), Pitch: float32(rot[1])}
	}
	goes := (moved || turned) && c.env.Mover != nil && to.Level != nil && inBounds(geom.Vec3{X: to.Pos.X, Z: to.Pos.Z})
	if goes && !c.reach(to.Level, to.Pos) {
		return errVoid
	}
	team, named := data.Get(savedTeam)
	data.Delete(savedTeam)
	if err := c.env.Rewriter.Rewrite(e, data); err != nil {
		return command.Fail("argument.resource_or_id.failed_to_parse", err.Error())
	}
	if named {
		c.enlist(e, nbt.NewCompound().Put(savedTeam, team))
	}
	if !pushed {
		v := e.Body.Vel
		speed, pushed = []float64{v.X, v.Y, v.Z}, max(math.Abs(v.X), math.Abs(v.Y), math.Abs(v.Z)) > fastest
	}
	if pushed {
		for i, v := range speed {
			if math.Abs(v) > fastest {
				speed[i] = 0
			}
		}
		c.env.Rewriter.SetVelocity(e, geom.Vec3{X: speed[0], Y: speed[1], Z: speed[2]})
	}
	if hangs := c.env.Data.Entities[e.Type].Is("HangingEntity"); goes && (moved || !hangs && !c.turns(e, to.Rot)) { // these look away from their wall
		c.env.Mover.Teleport(e, to)
	}
	return nil
}

// changedNumbers returns the n numbers under a key when they are not what they were. All are 0 when there are not n numbers.
func changedNumbers(old, data *nbt.Compound, name string, n int) ([]float64, bool) {
	was, _ := old.Get(name)
	now, _ := data.Get(name)
	if nbt.Equal(was, now) {
		return nil, false
	}
	out := make([]float64, n)
	list, _ := command.Elements(now)
	if len(list) != n {
		return out, true
	}
	for i, v := range list {
		x, ok := nbt.AsFloat64(v)
		switch {
		case !ok:
			return make([]float64, n), true
		case x != x:
			return nil, false
		}
		out[i] = x
	}
	return out, true
}
