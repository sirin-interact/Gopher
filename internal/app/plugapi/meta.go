package plugapi

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// synced finds a metadata field by its name, and the name of its serializer. The name may have that of its class in front of it,
// as in "Sheep.DATA_WOOL_ID". ok is false when the type has none.
func (a *API) synced(e *entity.Entity, name string) (s entity.Slot, kind string, ok bool) {
	names := a.data.Enums["EntityDataSerializer"]
	about := &a.data.Entities[e.Type]
	class, field, qualified := strings.Cut(name, ".")
	if !qualified {
		field = name
	}
	for i := len(about.Fields) - 1; i >= 0; i-- { // those of the type itself come last and hide those of what it is based on
		if f := &about.Fields[i]; f.Name == field && (!qualified || f.Class == class) && f.Serializer >= 0 && int(f.Serializer) < len(names) {
			return entity.Slot(f.Index), names[f.Serializer], true
		}
	}
	return entity.NoSlot, "", false
}

// variants returns the registry that a serializer takes its values from.
func (a *API) variants(kind string) *registry.Registry { return a.data.Reg[key.MC(kind)] }

func (a *API) savedForm(e *entity.Entity) *nbt.Compound {
	if p, ok := e.Logic.(*entities.Player); ok {
		return a.game.Entities.SavePlayer(p)
	}
	return a.game.Entities.Save(e)
}

// fallback returns the simple values that a field has while nobody changed it. The others count as missing.
func (a *API) fallback(e *entity.Entity, s entity.Slot, kind string) any {
	for i := range a.data.Entities[e.Type].Fields {
		f := &a.data.Entities[e.Type].Fields[i]
		if entity.Slot(f.Index) != s || len(f.Default) == 0 {
			continue
		}
		switch b := f.Default; {
		case kind == "byte" || kind == "boolean":
			return int8(b[0])
		case kind == "float" && len(b) == 4:
			return math.Float32frombits(binary.BigEndian.Uint32(b))
		case kind == "rotations" && len(b) == 12:
			var a [3]float32
			for i := range a {
				a[i] = math.Float32frombits(binary.BigEndian.Uint32(b[4*i:]))
			}
			return a
		case kind == "int" || kind == "long" || kind == "block_state" || slices.Contains(enums, kind):
			if v, n := binary.Uvarint(b); n == len(b) {
				return int32(uint32(v))
			}
		}
	}
	return nil
}

func (a *API) shownValue(e *entity.Entity, s entity.Slot, kind string) (v any, known bool) {
	now := meta[any](e, s)
	if now == nil {
		now = a.fallback(e, s, kind)
	}
	return a.plain(kind, now)
}

// syncedView returns all that clients are told, under the names of the fields with those of their classes. What is not set is missing.
func (a *API) syncedView(e *entity.Entity) any {
	names := a.data.Enums["EntityDataSerializer"]
	all := nbt.NewCompound()
	for i := range a.data.Entities[e.Type].Fields {
		f := &a.data.Entities[e.Type].Fields[i]
		if f.Serializer < 0 || int(f.Serializer) >= len(names) {
			continue
		}
		v, known := a.shownValue(e, entity.Slot(f.Index), names[f.Serializer])
		if none, ok := v.(*nbt.Compound); known && !(ok && none.Len() == 0) {
			all.Put(f.Class+"."+f.Name, v)
		}
	}
	return all
}

// EntityMeta returns an empty compound for what the entity does not have.
func (o ops) EntityMeta(id int32, name string) (any, error) {
	if v := o.api.visitors.about(id, name); v != nil {
		return v, nil
	}
	if name == "exit" { // also of who is gone
		return o.api.exitOf(id), nil
	}
	e, err := o.api.entity(id)
	if err != nil {
		return nil, err
	}
	if orb, ok := e.Logic.(*entities.Orb); ok && name == "Count" {
		return orb.Count, nil
	}
	if o.api.burnsDown(e, name) {
		name = savedFuse
	}
	if s, kind, ok := o.api.synced(e, name); ok {
		v, known := o.api.shownValue(e, s, kind)
		if !known {
			return nil, fmt.Errorf("%w: field %q", ErrUnsupported, name)
		}
		return v, nil
	}
	// Plugins look at these all the time, and the whole saved form of a player takes long to make.
	p, isPlayer := e.Logic.(*entities.Player)
	if group, ok := strings.CutPrefix(name, cooldownField); ok && isPlayer {
		return p.Cooldown(key.Key(group)), nil
	}
	if x, ok := views[name]; ok {
		if v := x.get(o.api, e); v != nil {
			return v, nil
		}
		return nbt.NewCompound(), nil
	}
	if slot, ok := strings.CutPrefix(name, chanceField); ok {
		return chanceOf(e, slot), nil
	}
	if part, ok := strings.CutPrefix(name, partField); ok {
		all := nbt.NewCompound() // a component may be empty, too
		if v := o.api.game.Entities.About(e).Component(key.Key(part)); v != nil {
			all.Put("value", v)
		}
		return all, nil
	}
	switch {
	case isPlayer && told[name] != nil:
		if s := o.api.game.Sessions.Of(e.ID); s != nil {
			return told[name](p, s, o.api), nil
		}
		return nbt.NewCompound(), nil
	case undone(name):
		return nbt.NewCompound(), nil
	case name == savedTags && len(e.Tags) > 0:
		list := nbt.NewList(nbt.String)
		for _, tag := range e.Tags {
			list.Append(tag)
		}
		return list, nil
	case name == savedTags:
		return nbt.NewCompound(), nil
	case strings.Contains(name, "."): // as in "Paper.SpawnReason", which means nothing to the game
		if v, ok := saved(e).Get(name); ok {
			return v, nil
		}
		if at, ok := entities.OriginOf(e); ok && name == savedOrigin {
			return nbt.NewList(nbt.Double, at.X, at.Y, at.Z), nil
		}
		return nbt.NewCompound(), nil
	}
	all := o.api.savedForm(e)
	if name == "" {
		return all, nil
	}
	if v, ok := blastOf(all, name); ok {
		return v, nil
	}
	if v, ok := all.Get(name); ok {
		if s, known := o.api.stateOf(v); name == savedState && known {
			return int32(s), nil
		}
		return v, nil
	}
	return nbt.NewCompound(), nil
}

// What plugins call the strength of an explosion, and whether it leaves fire.
const (
	blastYield = "yield"
	blastFire  = "incendiary"
)

// blastOf answers for an entity that explodes and whose saved form has other names for that.
func blastOf(saved *nbt.Compound, name string) (any, bool) {
	if _, own := saved.Get(name); own || name != blastYield && name != blastFire {
		return nil, false
	}
	for _, power := range [...]string{"explosion_power", "ExplosionPower"} {
		v, ok := saved.Float64(power)
		switch {
		case !ok:
		case name == blastYield:
			return float32(v), true
		default:
			return truth(power == "ExplosionPower"), true // only fireballs do unless they are told not to
		}
	}
	return nil, false
}

func floats(v ...float32) *nbt.List {
	l := nbt.NewList(nbt.Float)
	for _, x := range v {
		l.Append(x)
	}
	return l
}

// Registries of the parts of what villagers are.
const (
	villagerTypes = "minecraft:villager_type"
	professions   = "minecraft:villager_profession"
)

// plain puts a synced value into NBT.
func (a *API) plain(kind string, v any) (x any, ok bool) {
	switch v := v.(type) {
	case nil:
		return nbt.NewCompound(), true
	case int8, int32, int64, float32, string:
		return v, true
	case *nbt.Compound:
		if v == nil {
			v = nbt.NewCompound()
		}
		return v, true
	case bool:
		return truth(v), true
	case uint8:
		return int32(v), true
	case geom.Face:
		return int32(v), true
	case registry.State:
		return int32(v), true
	case registry.ID:
		return string(a.variants(kind).Key(v)), true
	case [3]int32:
		return nbt.NewCompound().Put("type", string(a.data.Reg[villagerTypes].Key(registry.ID(v[0])))).
			Put("profession", string(a.data.Reg[professions].Key(registry.ID(v[1])))).Put("level", v[2]), true
	case [3]float32:
		return floats(v[:]...), true
	case [4]float32:
		return floats(v[:]...), true
	case geom.BlockPos:
		return []int32{v.X, v.Y, v.Z}, true
	case *geom.BlockPos:
		if v == nil {
			return nbt.NewCompound(), true
		}
		return []int32{v.X, v.Y, v.Z}, true
	case *entity.UUID:
		if v == nil {
			return nbt.NewCompound(), true
		}
		return (*v).Ints(), true
	case item.Stack:
		if v.Empty() {
			return nbt.NewCompound(), true
		}
		return a.game.Items.Encode(v), true
	case text.Text:
		return v.Value, true
	case *text.Text:
		if v == nil {
			return nbt.NewCompound(), true
		}
		return v.Value, true
	}
	return nil, false
}

// EntitySetMeta takes what EntityMeta returns. An empty compound takes a value away.
func (o ops) EntitySetMeta(id int32, name string, v any) error {
	e, err := o.api.entity(id)
	if err != nil {
		return err
	}
	// Rebuilding an orb from its saved form loses its current target and motion.
	if orb, ok := e.Logic.(*entities.Orb); ok && name == "Count" {
		if n, ok := v.(int32); ok {
			orb.Count = n
			return nil
		}
	}
	do := orders[name]
	if group, ok := strings.CutPrefix(name, cooldownField); ok {
		do = func(a *API, e *entity.Entity, v any) (bool, error) { return a.coolDown(e, group, v) }
	}
	if do != nil {
		if ok, err := do(o.api, e, v); !ok || err != nil {
			return cmp.Or(err, fmt.Errorf("%w: %v for the field %q", ErrArgument, v, name))
		}
		return nil
	}
	if x, ok := views[name]; ok && x.set != nil {
		if !x.set(o.api, e, asked(v)) {
			return fmt.Errorf("%w: %v for the field %q", ErrArgument, v, name)
		}
		return nil
	}
	if undone(name) || told[name] != nil || views[name].get != nil {
		return fmt.Errorf("%w: field %q", ErrUnsupported, name)
	}
	c, isCompound := v.(*nbt.Compound)
	clear := v == nil || isCompound && c.Len() == 0
	if n, isInt := nbt.AsInt64(v); isInt && o.api.burnsDown(e, name) {
		slot, _, _ := o.api.synced(e, name)
		e.Replace(slot, int32(n))
		return o.api.setSaved(e, savedFuse, int16(min(max(n, 0), math.MaxInt16)), false)
	}
	s, kind, ok := o.api.synced(e, name)
	if !ok {
		return o.api.setSaved(e, name, v, clear)
	}
	var x any
	if !clear {
		if x, ok = o.api.syncedValue(kind, v); !ok {
			return fmt.Errorf("%w: field %q takes a %s, not %v", ErrArgument, name, kind, v)
		}
	}
	return o.api.replaceSynced(e, s, x)
}

const savedFuse = "fuse"

// burnsDown reports whether a field is the fuse of lit TNT. Clients count that down themselves, so it says nothing about now.
func (a *API) burnsDown(e *entity.Entity, name string) bool {
	return name == "DATA_FUSE_ID" && a.data.Entities[e.Type].Class == "PrimedTnt"
}

// replaceSynced also changes what the game goes by where a field only shows it.
func (a *API) replaceSynced(e *entity.Entity, s entity.Slot, x any) error {
	if a.game.Entities.Show(e, s, x) {
		return nil
	}
	switch e.Logic.(type) {
	case *entities.Projectile:
		if s == a.known.kinds[e.Type].item {
			st, _ := x.(item.Stack)
			if a.game.Entities.Wrap(e, st) {
				return nil
			}
		}
		a.game.Entities.Fasten(e, s, x)
	case *entities.Item:
		if s == a.known.kinds[e.Type].item {
			st, _ := x.(item.Stack)
			a.game.Entities.SetStack(e, st)
			return nil
		}
	case *entities.Orb:
		if s == a.known.orb {
			points, _ := x.(int32)
			_, err := a.setThing(e, NumExperience, float64(points))
			return err
		}
	}
	a.game.Entities.Paint(e, s, x)
	return nil
}

const (
	savedTags   = "Tags"
	savedOrigin = "Paper.Origin"
)

// setSaved changes a key of the saved form, or all of it. What the game models changes with it, except for players,
// whose state has ops of its own.
func (a *API) setSaved(e *entity.Entity, name string, v any, clear bool) error {
	if name == savedTags {
		list, _ := v.(*nbt.List)
		e.Tags = nil
		for i := range list.Len() {
			if t, ok := list.Items[i].(string); ok {
				e.Tags = append(e.Tags, t)
			}
		}
		return nil
	}
	if _, ok := e.Logic.(*entities.Player); ok {
		if name == "" {
			return fmt.Errorf("%w: a player cannot be replaced", ErrUnsupported)
		}
		if clear {
			kept(e).Delete(name)
		} else {
			kept(e).Put(name, v)
		}
		return nil
	}
	c := a.game.Entities.Save(e)
	switch whole, _ := v.(*nbt.Compound); {
	case name == "" && whole != nil:
		id, _ := c.String("id")
		pos, _ := c.List("Pos")
		c = whole.Clone().Put("id", id).Put("Pos", pos).Put("UUID", e.UUID.Ints())
	case name == "":
		return fmt.Errorf("%w: an entity is a compound, not a %T", ErrArgument, v)
	case clear:
		c.Delete(name)
	default:
		c.Put(name, v)
	}
	if err := a.game.Entities.Rewrite(e, a.named(c)); err != nil {
		return fmt.Errorf("%w: %w", ErrArgument, err)
	}
	// Falling blocks and lit TNT belong to the blocks, which show them again.
	if l := a.game.Entities.Level(e); a.game.Entered != nil && l != nil && l.Ents.ByID(e.ID) == e {
		a.game.Entered(l, e)
	}
	return nil
}

// enums are the serializers whose values are places in a list of constants.
var enums = []string{"pose", "sniffer_state", "armadillo_state", "copper_golem_state", "weathering_copper_state", "humanoid_arm", "dye_color"}

func readFloats(v any, n int) ([]float32, bool) {
	list, ok := v.(*nbt.List)
	if !ok || list.Len() != n {
		return nil, false
	}
	r := make([]float32, n)
	for i := range r {
		f, ok := nbt.AsFloat64(list.Items[i])
		if !ok || !finite(f) {
			return nil, false
		}
		r[i] = float32(f)
	}
	return r, true
}

// syncedValue turns NBT into the type that the codec has for a serializer.
func (a *API) syncedValue(kind string, v any) (x any, ok bool) {
	n, isInt := nbt.AsInt64(v)
	ints, _ := v.([]int32)
	if slices.Contains(enums, kind) {
		return uint8(n), isInt && int64(uint8(n)) == n
	}
	switch kind {
	case "byte":
		return int8(n), isInt && int64(int8(n)) == n
	case "boolean":
		return n != 0, isInt
	case "int", "optional_unsigned_int":
		return int32(n), isInt && int64(int32(n)) == n
	case "long":
		return n, isInt
	case "float":
		f, isFloat := nbt.AsFloat64(v)
		return float32(f), isFloat && finite(f)
	case "string":
		x, ok = v.(string)
		return x, ok
	case "component", "optional_component":
		_, plain := v.(string)
		_, rich := v.(*nbt.Compound)
		t := text.Text{Value: v}
		if kind == "component" {
			return t, plain || rich
		}
		return &t, plain || rich
	case "block_state", "optional_block_state":
		return registry.State(n), isInt && n >= 0 && int(n) < len(a.data.States)
	case "direction":
		return geom.Face(n), isInt && n >= 0 && n <= int64(geom.East)
	case "villager_data":
		return a.villager(v)
	case "rotations", "vector3":
		if r, ok := readFloats(v, 3); ok {
			return [3]float32(r), true
		}
		return nil, false
	case "quaternion":
		if r, ok := readFloats(v, 4); ok {
			return [4]float32(r), true
		}
		return nil, false
	case "block_pos", "optional_block_pos":
		if len(ints) != 3 {
			return nil, false
		}
		p := geom.BlockPos{X: ints[0], Y: ints[1], Z: ints[2]}
		if kind == "block_pos" {
			return p, true
		}
		return &p, true
	case "optional_living_entity_reference":
		id, ok := entity.ReadUUID(ints)
		if !ok {
			return nil, false
		}
		return &id, true
	case "particle":
		c, _ := v.(*nbt.Compound)
		name, _ := c.String("type")
		return c, a.data.ID("minecraft:particle_type", key.Key(name)) != registry.None
	case "resolvable_profile":
		_, named := v.(string)
		_, whole := v.(*nbt.Compound)
		return v, named || whole
	case "item_stack":
		c, _ := v.(*nbt.Compound)
		s, err := a.game.Items.Decode(c)
		return s, err == nil
	}
	if name, isName := v.(string); isName {
		if id := a.variants(kind).ID(key.Key(name)); id != registry.None {
			return id, true
		}
	}
	return nil, false
}

func (a *API) villager(v any) (any, bool) {
	c, _ := v.(*nbt.Compound)
	kind, _ := c.String("type")
	job, _ := c.String("profession")
	level, ok := c.Int32("level")
	r := [3]int32{int32(a.data.ID(villagerTypes, key.Key(kind))), int32(a.data.ID(professions, key.Key(job))), level}
	return r, ok && r[0] >= 0 && r[1] >= 0
}
