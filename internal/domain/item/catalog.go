package item

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	itemRegistry      = "minecraft:item"
	componentRegistry = "minecraft:data_component_type"

	// Since this protocol a single item inside another component is saved without its count.
	singleCountOmitted = 775
)

// Types holds the ids of the components the game logic uses. A component the version lacks is None.
type Types struct {
	MaxStackSize, MaxDamage, Damage, Unbreakable, CustomName, Lore, RepairCost, Rarity     registry.ID
	Enchantments, StoredEnchantments, Enchantable, Repairable, Equippable                  registry.ID
	BundleContents, Container, ContainerLoot, Bees, ChargedProjectiles                     registry.ID
	PotionContents, SuspiciousStewEffects, OminousBottleAmplifier, Instrument              registry.ID
	BannerPatterns, BaseColor, ProvidesBannerPatterns, Dye, DyedColor, PotDecorations      registry.ID
	ProvidesTrimMaterial, Trim, FireworkExplosion, Fireworks, WrittenBookContent, ItemName registry.ID
	MapID, MapDecorations, MapPostProcessing, BlockState, WritableBookContent              registry.ID
	JukeboxPlayable                                                                        registry.ID
	CookingFuel, BrewingFuel, Compostable, DispenseBehavior, BlockTransformer, Lock        registry.ID
}

// Catalog answers questions about the items of one version. It never changes after NewCatalog.
type Catalog struct {
	Data  *registry.Data
	Types Types

	defaults   [][]Value
	models     map[registry.ID][]model
	stackSizes []int32
	dyes       []string
	shapes     []shape
	air        registry.ID
}

func NewCatalog(d *registry.Data) (*Catalog, error) {
	c := &Catalog{Data: d}
	types, items := d.Reg[componentRegistry], d.Reg[itemRegistry]
	if types == nil || items == nil {
		return nil, fmt.Errorf("item catalog: version %s lacks the item or component registry", d.Version.Name)
	}
	ids := reflect.ValueOf(&c.Types).Elem()
	for i := range ids.NumField() {
		id, ok := types.ByKey[key.MC(componentName(ids.Type().Field(i).Name))]
		if !ok {
			id = registry.None
		}
		ids.Field(i).SetInt(int64(id))
	}
	c.air = c.ID(itemRegistry, "minecraft:air")
	for _, constant := range d.Enums["DyeColor"] {
		c.dyes = append(c.dyes, strings.ToLower(constant))
	}
	c.shapes = componentShapes(c)
	c.readDefaults()
	return c, nil
}

// componentName turns MaxStackSize into max_stack_size.
func componentName(field string) string {
	var b strings.Builder
	lower := false
	for _, r := range field {
		upper := r >= 'A' && r <= 'Z'
		if upper {
			if lower {
				b.WriteByte('_')
			}
			r += 'a' - 'A'
		}
		lower = !upper
		b.WriteRune(r)
	}
	return b.String()
}

// ID returns the id of an entry, or None.
func (c *Catalog) ID(reg, name key.Key) registry.ID { return c.Data.ID(reg, name) }

// Name returns the key of an entry, or "" when the registry has no such id.
func (c *Catalog) Name(reg key.Key, id registry.ID) key.Key { return c.Data.Reg[reg].Key(id) }

// Item returns the id of an item, or None.
func (c *Catalog) Item(name key.Key) registry.ID { return c.ID(itemRegistry, name) }

// Tagged reports whether an entry carries a tag.
func (c *Catalog) Tagged(reg, tag key.Key, id registry.ID) bool { return c.Data.Tagged(reg, tag, id) }

// Entries returns the ids behind a name or a "#tag". It is false when there is no such entry or tag.
func (c *Catalog) Entries(reg key.Key, name string) ([]registry.ID, bool) {
	if tag, ok := strings.CutPrefix(name, "#"); ok {
		ids, ok := c.Data.TagsOf(reg)[key.Key(Canonical(tag))]
		return ids, ok
	}
	id := c.ID(reg, key.Key(Canonical(name)))
	return []registry.ID{id}, id != registry.None
}

// Set returns the sorted ids of a saved set: a name, a "#tag" or a list of names.
func (c *Catalog) Set(reg key.Key, v any) ([]registry.ID, error) {
	if name, ok := v.(string); ok {
		ids, ok := c.Entries(reg, name)
		if !ok {
			return nil, fmt.Errorf("%s has no %q", reg, name)
		}
		return ids, nil
	}
	n := Length(v)
	if n < 0 {
		return nil, fmt.Errorf("want names from %s", reg)
	}
	var all []registry.ID
	seen := map[string]bool{} // a long tag may be there again and again
	for i := range n {
		name, _ := Element(v, i).(string)
		if seen[name] {
			continue
		}
		seen[name] = true
		ids, ok := c.Entries(reg, name)
		if !ok {
			return nil, fmt.Errorf("%s has no %q", reg, name)
		}
		all = append(all, ids...)
	}
	slices.Sort(all)
	return slices.Compact(all), nil
}

// Listed returns what Set does in the order in which clients show it: a tag as its files have it, and a list as it is written.
func (c *Catalog) Listed(reg key.Key, v any) ([]registry.ID, error) {
	ids, err := c.Set(reg, v)
	if err != nil {
		return nil, err
	}
	if name, ok := v.(string); ok {
		if tag, ok := strings.CutPrefix(name, "#"); ok {
			ids = c.Data.InOrder(reg, key.Key(Canonical(tag)))
		}
		return ids, nil
	}
	listed := make([]registry.ID, 0, len(ids))
	for i := range Length(v) {
		name, _ := Element(v, i).(string)
		more, _ := c.Entries(reg, name)
		for _, id := range more {
			if !slices.Contains(listed, id) {
				listed = append(listed, id)
			}
		}
	}
	return listed, nil
}

func (c *Catalog) known(id registry.ID) bool {
	return id >= 0 && int(id) < len(c.defaults) && id != c.air
}

// Clean returns s, or the empty stack when s is air or no item of this version.
func (c *Catalog) Clean(s Stack) Stack {
	if s.Empty() || !c.known(s.Item) {
		return Stack{}
	}
	return s
}

// Default returns what an item has for a component without a patch. Data that is only known in its network form is Opaque.
func (c *Catalog) Default(id, t registry.ID) (any, bool) {
	if !c.known(id) {
		return nil, false
	}
	for i := range c.defaults[id] {
		if v := &c.defaults[id][i]; v.Type == t {
			return v.Data, true
		}
	}
	return nil, false
}

// Get returns the data of a component of s.
func (c *Catalog) Get(s Stack, t registry.ID) (any, bool) {
	if s.Empty() || t == registry.None {
		return nil, false
	}
	data, set, removed := s.Patch.Lookup(t)
	if set || removed {
		return data, set
	}
	return c.Default(s.Item, t)
}

// model is the first item that has some data of a component by default.
type model struct {
	data any
	item registry.ID
}

// Like returns an item that works as s does, as far as one component decides: the item of s when its patch leaves the
// component alone, otherwise one that has the same data by default. It is None when there is no such item.
func (c *Catalog) Like(s Stack, t registry.ID) registry.ID {
	if s.Empty() {
		return registry.None
	}
	if t == registry.None || s.Patch == nil {
		return s.Item
	}
	data, set, removed := s.Patch.Lookup(t)
	switch {
	case removed:
		return registry.None
	case !set:
		return s.Item
	}
	for _, m := range c.models[t] {
		if equalData(m.data, data) {
			return m.item
		}
	}
	return registry.None
}

// Named returns an item whose component t has a field with that name by default, or None.
func (c *Catalog) Named(t registry.ID, field string, name any) registry.ID {
	for _, m := range c.models[t] {
		if own, ok := m.data.(*nbt.Compound); ok {
			if v, ok := own.Get(field); ok && nbt.Equal(v, name) {
				return m.item
			}
		}
	}
	return registry.None
}

func (c *Catalog) Has(s Stack, t registry.ID) bool {
	_, ok := c.Get(s, t)
	return ok
}

// Int returns a numeric component, or 0.
func (c *Catalog) Int(s Stack, t registry.ID) int32 {
	v, _ := c.Get(s, t)
	n, _ := nbt.AsInt64(v)
	return int32(n)
}

// KeepsChoice reports whether an item with a component that was chosen is not the same as one that has it by default. In 1.21.11 that
// counts for the sounds of horns.
func KeepsChoice(d *registry.Data, t registry.ID) bool {
	return d.Version.Protocol < 775 && t == d.ID(componentRegistry, "minecraft:instrument")
}

// With returns s with a component set. Data equal to the default of the item leaves no trace in the patch.
func (c *Catalog) With(s Stack, t registry.ID, data any) Stack {
	if s.Empty() || t == registry.None {
		return s
	}
	s.Patch = s.Patch.with(t, c.unlessDefault(s.Item, t, data), false)
	return s
}

// unlessDefault returns data, or nil when the item has it anyway.
func (c *Catalog) unlessDefault(id, t registry.ID, data any) any {
	if v, ok := c.Default(id, t); ok && equalData(v, data) && !KeepsChoice(c.Data, t) {
		return nil
	}
	return data
}

// Without returns s without a component, even when the item has it by default.
func (c *Catalog) Without(s Stack, t registry.ID) Stack {
	if s.Empty() || t == registry.None {
		return s
	}
	_, byDefault := c.Default(s.Item, t)
	s.Patch = s.Patch.with(t, nil, byDefault)
	return s
}

// Transmute returns a stack of another item that keeps the changed components of s.
func (c *Catalog) Transmute(s Stack, id registry.ID, count int32) Stack {
	return c.Overlay(Stack{Item: id, Count: count}, s.Patch)
}

// Overlay applies the patch of over on top of s.
func (c *Catalog) Overlay(s Stack, over *Patch) Stack {
	if over.empty() || s.Empty() {
		return s
	}
	p := s.Patch.copied(len(over.Set))
	for _, v := range over.Set {
		p.change(v.Type, c.unlessDefault(s.Item, v.Type, v.Data), false)
	}
	for _, t := range over.Removed {
		_, byDefault := c.Default(s.Item, t)
		p.change(t, nil, byDefault)
	}
	s.Patch = p.settled()
	return s
}

// StackSize returns how many items of the kind of s fit into one stack.
func (c *Catalog) StackSize(s Stack) int32 {
	if s.Empty() || !c.known(s.Item) {
		return 1
	}
	if s.Patch == nil {
		return c.stackSizes[s.Item]
	}
	return clampStackSize(c.Int(s, c.Types.MaxStackSize))
}

const mostInStack = 99

func clampStackSize(n int32) int32 { return min(max(n, 1), mostInStack) }

func (c *Catalog) MaxDamage(s Stack) int32 { return c.Int(s, c.Types.MaxDamage) }

func (c *Catalog) Damageable(s Stack) bool {
	return c.MaxDamage(s) > 0 && !c.Has(s, c.Types.Unbreakable) && c.Has(s, c.Types.Damage)
}

// Damage returns the durability s has lost.
func (c *Catalog) Damage(s Stack) int32 { return min(max(c.Int(s, c.Types.Damage), 0), c.MaxDamage(s)) }

func (c *Catalog) WithDamage(s Stack, n int32) Stack {
	return c.With(s, c.Types.Damage, min(max(n, 0), c.MaxDamage(s)))
}

var equipmentSlots = [...]string{"mainhand", "feet", "legs", "chest", "head", "offhand", "body", "saddle"}

// EquipmentSlot names the slot a piece of equipment belongs to, or returns "".
func (c *Catalog) EquipmentSlot(s Stack) string {
	v, _ := c.Get(s, c.Types.Equippable)
	switch v := v.(type) {
	case *nbt.Compound:
		name, _ := v.String("slot")
		return name
	case Opaque:
		if len(v) > 0 && int(v[0]) < len(equipmentSlots) {
			return equipmentSlots[v[0]]
		}
	}
	return ""
}

// Color names the dye colour of a dye, or returns "".
func (c *Catalog) Color(s Stack) string {
	if c.Types.Dye != registry.None {
		v, _ := c.Get(s, c.Types.Dye)
		name, _ := v.(string)
		return name
	}
	if s.Empty() || !c.known(s.Item) {
		return ""
	}
	if dye := c.Data.Items[s.Item].Dye; dye >= 0 && int(dye) < len(c.dyes) {
		return c.dyes[dye]
	}
	return ""
}

// DyeColors returns the names of all dye colours. Nothing may write to the result.
func (c *Catalog) DyeColors() []string { return c.dyes }

// BlockColor names the colour of the block s places, for banners and the like, or returns "".
func (c *Catalog) BlockColor(s Stack) string {
	if s.Empty() || !c.known(s.Item) {
		return ""
	}
	block := c.Data.Items[s.Item].Block
	if block < 0 || int(block) >= len(c.Data.Blocks) {
		return ""
	}
	name, _ := c.Data.Blocks[block].Extra["color"].(string)
	return name
}

// PlainName returns the custom name of s without formatting.
func (c *Catalog) PlainName(s Stack) (string, bool) {
	v, ok := c.Get(s, c.Types.CustomName)
	if !ok {
		return "", false
	}
	return string(appendPlain(nil, v, 0)), true
}

func appendPlain(dst []byte, v any, depth int) []byte {
	if depth > 16 {
		return dst
	}
	switch v := v.(type) {
	case string:
		return append(dst, v...)
	case *nbt.List:
		for i := range v.Items {
			dst = appendPlain(dst, v.Items[i], depth+1)
		}
	case *nbt.Compound:
		for _, name := range [...]string{"", "text", "extra"} {
			if part, ok := v.Get(name); ok {
				dst = appendPlain(dst, part, depth+1)
			}
		}
	}
	return dst
}
