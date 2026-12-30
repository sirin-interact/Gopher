package loot

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dataOf reads NBT that is written as an object or as text.
func dataOf(n datafile.Node) *nbt.Compound {
	if !n.IsText() {
		return n.Compound()
	}
	v, err := nbt.Parse(n.Text())
	c, ok := v.(*nbt.Compound)
	if err != nil || !ok {
		n.Failf("want a compound: %v", err)
		return nbt.NewCompound()
	}
	return c
}

// get returns a component of an item or a block. valueTest looks at one value, which nobody may change.
type (
	get           func(registry.ID) (any, bool)
	componentTest func(s item.Stack, get get) bool
	valueTest     func(any) bool
)

// componentTest reads a condition about a component. s is empty for a block.
func (p *parser) componentTest(kind string, n datafile.Node) componentTest {
	c := p.items
	t := c.ID("minecraft:data_component_type", key.MC(kind))
	value := func(test valueTest) componentTest {
		return func(_ item.Stack, get get) bool {
			v, ok := get(t)
			return ok && test(v)
		}
	}
	switch kind {
	case "enchantments", "stored_enchantments":
		test := p.enchantmentTest(kind == "stored_enchantments", n)
		return func(s item.Stack, _ get) bool { return test(s) }
	case "damage":
		used, left := readBounds(n.Field("damage")), readBounds(n.Field("durability"))
		return func(s item.Stack, _ get) bool {
			return c.Damageable(s) && used.has(float64(c.Damage(s))) && left.has(float64(c.MaxDamage(s)-c.Damage(s)))
		}
	case "potion_contents":
		return value(p.potionTest(n))
	case "custom_data":
		want := dataOf(n)
		return value(func(v any) bool { return command.Covers(v, want) })
	case "container", "bundle_contents":
		test := collection(n.Field("items"), p.savedItemTest)
		return value(func(v any) bool { return test(elements(v)) })
	case "firework_explosion":
		return value(explosionTest(n))
	case "fireworks":
		test, flight := collection(n.Field("explosions"), explosionTest), readBounds(n.Field("flight_duration"))
		return value(func(v any) bool {
			m, _ := v.(*nbt.Compound)
			long, _ := m.Int32("flight_duration")
			list, _ := m.Get("explosions")
			return flight.has(float64(long)) && test(elements(list))
		})
	case "writable_book_content", "written_book_content":
		return value(bookTest(n))
	case "attribute_modifiers":
		test := collection(n.Field("modifiers"), p.modifierTest)
		return value(func(v any) bool { return test(elements(v)) })
	case "trim":
		tests := map[string][]string{}
		for part, reg := range map[string]key.Key{"material": "minecraft:trim_material", "pattern": "minecraft:trim_pattern"} {
			if want := n.Field(part); want.Present() {
				tests[part] = p.names(want, reg)
			}
		}
		return value(func(v any) bool {
			for part, names := range tests {
				if !slices.Contains(names, field(v, part)) {
					return false
				}
			}
			return true
		})
	case "jukebox_playable":
		want := n.Field("song")
		var names []string
		if want.Present() {
			names = p.names(want, "minecraft:jukebox_song")
		}
		return value(func(v any) bool { return names == nil || slices.Contains(names, field(v, "")) })
	case "villager/variant":
		names := p.names(n, "minecraft:villager_type")
		return value(func(v any) bool { return slices.Contains(names, field(v, "")) })
	}
	if names, _ := n.Fields(); t == registry.None || len(names) > 0 {
		n.Failf("unknown component condition")
	}
	return value(func(any) bool { return true })
}

// potionTest reads names, or since 26.3 also what the effects have to be.
func (p *parser) potionTest(n datafile.Node) valueTest {
	names, effects := n, func([]any) bool { return true }
	if n.IsObject() {
		names, effects = n.Field("potions"), collection(n.Field("effects"), p.potionEffectTest)
	}
	var known []string
	if names.Present() {
		known = p.names(names, "minecraft:potion")
	}
	return func(v any) bool {
		return (!names.Present() || slices.Contains(known, field(v, "potion"))) && effects(p.potionEffects(v))
	}
}

// potionEffects returns the effects of a potion and those that its item adds, each as a registry.PotionEffect.
func (p *parser) potionEffects(v any) (list []any) {
	d := p.items.Data
	if id := d.ID("minecraft:potion", key.Key(field(v, "potion"))); id >= 0 && int(id) < len(d.Potions) {
		for _, x := range d.Potions[id] {
			list = append(list, x)
		}
	}
	c, _ := v.(*nbt.Compound)
	own, _ := c.Get("custom_effects")
	for _, x := range elements(own) {
		c, _ := x.(*nbt.Compound)
		level, _ := c.Int32("amplifier")
		ticks, _ := c.Int32("duration")
		ambient, _ := c.Bool("ambient")
		visible, told := c.Bool("show_particles")
		list = append(list, registry.PotionEffect{Effect: d.ID("minecraft:mob_effect", key.Key(field(x, "id"))), Level: level, Ticks: ticks, Ambient: ambient, Visible: visible || !told})
	}
	return list
}

func (p *parser) potionEffectTest(n datafile.Node) valueTest {
	tests := p.eachEffect(n)
	return func(v any) bool {
		x := v.(registry.PotionEffect)
		for id, fits := range tests {
			if id != x.Effect || !fits(x.Level, x.Ticks, x.Ambient, x.Visible) {
				return false
			}
		}
		return true
	}
}

// names returns what a set of entries stands for.
func (p *parser) names(n datafile.Node, reg key.Key) (names []string) {
	for _, id := range n.Set(p.items, reg) {
		names = append(names, string(p.items.Name(reg, id)))
	}
	return names
}

// field returns the full name in a field of a compound, or the one that the value itself is.
func field(v any, name string) string {
	if c, ok := v.(*nbt.Compound); ok && name != "" {
		v, _ = c.Get(name)
	}
	if s, ok := v.(string); ok {
		return item.Canonical(s)
	}
	return ""
}

func elements(v any) []any {
	list, _ := command.Elements(v)
	return list
}

// collection reads a condition about the elements of a list: that some are in it, how many of a kind there are, and how many at all.
func collection(n datafile.Node, read func(datafile.Node) valueTest) func([]any) bool {
	type counted struct {
		test  valueTest
		count bounds
	}
	var contains []valueTest
	var counts []counted
	for _, one := range n.Field("contains").List() {
		contains = append(contains, read(one))
	}
	for _, one := range n.Field("count").List() {
		counts = append(counts, counted{read(one.Field("test")), readBounds(one.Field("count"))})
	}
	size := readBounds(n.Field("size"))
	return func(list []any) bool {
		if !size.has(float64(len(list))) {
			return false
		}
		for _, test := range contains {
			if !slices.ContainsFunc(list, test) {
				return false
			}
		}
		for _, c := range counts {
			hits := 0
			for _, v := range list {
				if c.test(v) {
					hits++
				}
			}
			if !c.count.has(float64(hits)) {
				return false
			}
		}
		return true
	}
}

// savedItemTest is a condition about an item inside of another one.
func (p *parser) savedItemTest(n datafile.Node) valueTest {
	test := p.itemTest(n)
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		if inner, ok := m.Compound("item"); ok { // with its slot
			m = inner
		}
		if m == nil {
			return false
		}
		s, err := p.items.Decode(m)
		return err == nil && test(s)
	}
}

func explosionTest(n datafile.Node) valueTest {
	shape := n.Field("shape")
	wanted := ""
	if shape.Present() {
		wanted = shape.Text()
	}
	flags := map[string]bool{}
	for _, name := range [...]string{"has_twinkle", "has_trail"} {
		if v := n.Field(name); v.Present() {
			flags[name] = v.BoolOr(false)
		}
	}
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		if have, _ := m.String("shape"); wanted != "" && have != wanted {
			return false
		}
		for name, want := range flags {
			if have, _ := m.Bool(name); have != want {
				return false
			}
		}
		return true
	}
}

func bookTest(n datafile.Node) valueTest {
	pages := collection(n.Field("pages"), func(n datafile.Node) valueTest {
		want := n.NBT()
		return func(v any) bool {
			if m, ok := v.(*nbt.Compound); ok && m.Has("raw") {
				v, _ = m.Get("raw")
			}
			return nbt.Equal(v, want)
		}
	})
	generation, texts := readBounds(n.Field("generation")), map[string]string{}
	for _, name := range [...]string{"author", "title"} {
		if v := n.Field(name); v.Present() {
			texts[name] = v.Text()
		}
	}
	resolved, wantsResolved := n.Field("resolved"), n.Field("resolved").BoolOr(false)
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		for name, want := range texts {
			have, _ := m.Get(name)
			if raw, ok := have.(*nbt.Compound); ok {
				have, _ = raw.Get("raw")
			}
			if have != want {
				return false
			}
		}
		is, _ := m.Bool("resolved")
		copies, _ := m.Int32("generation")
		list, _ := m.Get("pages")
		return generation.has(float64(copies)) && (!resolved.Present() || is == wantsResolved) && pages(elements(list))
	}
}

func (p *parser) modifierTest(n datafile.Node) valueTest {
	var attributes []string
	if want := n.Field("attribute"); want.Present() {
		attributes = p.names(want, "minecraft:attribute")
	}
	amounts, texts := readBounds(n.Field("amount")), map[string]string{}
	for _, name := range [...]string{"id", "operation", "slot"} {
		if v := n.Field(name); v.Present() {
			if texts[name] = v.Text(); name == "id" {
				texts[name] = v.Name()
			}
		}
	}
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		if attributes != nil && !slices.Contains(attributes, field(m, "type")) {
			return false
		}
		for name, want := range texts {
			have, ok := m.String(name)
			if name == "slot" && !ok {
				have = "any"
			}
			if have != want {
				return false
			}
		}
		by, _ := m.Get("amount")
		amount, _ := nbt.AsFloat64(by)
		return amounts.has(amount)
	}
}

// holding is what a block entity has.
type holding struct {
	data       func() *nbt.Compound
	components get
}

func (p *parser) holdingAt(w World, at geom.BlockPos) holding {
	data := func() *nbt.Compound { return p.server().BlockData(w, at) }
	return holding{data, func(t registry.ID) (any, bool) {
		c, _ := data().Compound("components")
		return c.Get(string(p.items.Name("minecraft:data_component_type", t)))
	}}
}

// insideTest reads conditions about what is inside of a block, or returns nil when there are none.
func (p *parser) insideTest(n datafile.Node) func(holding) bool {
	var tests []func(holding) bool
	if v := n.Field("nbt"); v.Present() {
		want := dataOf(v)
		tests = append(tests, func(h holding) bool { return h.data != nil && command.Covers(h.data(), want) })
	}
	if v := n.Field("components"); v.Present() {
		patch := v.Patch(p.items)
		tests = append(tests, func(h holding) bool {
			if h.components == nil {
				return false
			}
			for _, want := range patch.Set {
				if have, ok := h.components(want.Type); !ok || !nbt.Equal(have, want.Data) {
					return false
				}
			}
			return true
		})
	}
	kinds, wanted := n.Field("predicates").Fields()
	for i, kind := range kinds {
		test := p.componentTest(bare(kind), wanted[i])
		tests = append(tests, func(h holding) bool { return h.components != nil && test(item.Stack{}, h.components) })
	}
	if len(tests) == 0 {
		return nil
	}
	return all(tests)
}

func (p *parser) fluidTest(n datafile.Node) placeTest {
	d := p.items.Data
	var ids []registry.ID
	fluids := n.Field("fluids", "fluid", "tag")
	if fluids.Present() {
		ids = fluids.Set(p.items, "minecraft:fluid")
	}
	level, falling := n.Field("state").Field("level"), n.Field("state").Field("falling")
	return func(w World, at geom.Vec3) bool {
		s, ok := w.Block(blockAt(at))
		if !ok || int(s) >= len(d.States) {
			return false
		}
		f := d.Fluids[d.States[s].Fluid]
		return (!fluids.Present() || has(ids, f.Fluid)) && (!level.Present() || level.Text() == string('0'+rune(f.Amount))) &&
			(!falling.Present() || (falling.Text() == "true") == f.Falling)
	}
}

// about makes a condition for an entity that says who it is.
func (p *parser) about(test func(*entity.Entity) bool) func(Entity) bool {
	return func(e Entity) bool {
		x := beingOf(e)
		return x != nil && test(x)
	}
}

func (p *parser) effectTests(n datafile.Node) (tests []func(Entity) bool) {
	for id, fits := range p.eachEffect(n) {
		tests = append(tests, p.about(func(e *entity.Entity) bool {
			level, ticks, ambient, visible, ok := p.server().Effect(e, id)
			return ok && fits(level, ticks, ambient, visible)
		}))
	}
	return tests
}

// eachEffect reads what the effects with a name have to be.
func (p *parser) eachEffect(n datafile.Node) map[registry.ID]func(level, ticks int32, ambient, visible bool) bool {
	tests := map[registry.ID]func(level, ticks int32, ambient, visible bool) bool{}
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		id := p.items.ID("minecraft:mob_effect", key.Key(item.Canonical(name)))
		if id == registry.None {
			v.Failf("unknown status effect")
		}
		level, ticks := readBounds(v.Field("amplifier")), readBounds(v.Field("duration"))
		ambient, visible := v.Field("ambient"), v.Field("visible")
		faint, seen := ambient.BoolOr(false), visible.BoolOr(false)
		tests[id] = func(l, t int32, a, s bool) bool {
			return level.has(float64(l)) && ticks.has(float64(t)) && (!ambient.Present() || a == faint) && (!visible.Present() || s == seen)
		}
	}
	return tests
}

// slotTests: in one of the slots with a name there has to be a fitting item.
func (p *parser) slotTests(n datafile.Node) (tests []func(Entity) bool) {
	names, values := n.Fields()
	for i, name := range names {
		slots, test := p.slotNumbers(values[i], name), p.itemTest(values[i])
		tests = append(tests, p.about(func(e *entity.Entity) bool {
			return slices.ContainsFunc(slots, func(slot int) bool {
				s, ok := p.server().Slot(e, slot)
				return ok && test(s)
			})
		}))
	}
	return tests
}

func (p *parser) slotNumbers(at datafile.Node, name string) []int {
	slots, ok := command.SlotsNamed(p.items.Data, name)
	if !ok {
		at.Failf("unknown slots %q", name)
	}
	return slots
}

func (p *parser) tagTests(n datafile.Node) func(Entity) bool {
	list := func(name string) (tags []string) {
		for _, v := range n.Field(name).List() {
			tags = append(tags, v.Text())
		}
		return tags
	}
	some, every, none, asksSome := list("any_of"), list("all_of"), list("none_of"), n.Field("any_of").Present()
	return p.about(func(e *entity.Entity) bool {
		has := func(tag string) bool { return slices.Contains(e.Tags, tag) }
		return (!asksSome || slices.ContainsFunc(some, has)) && !slices.ContainsFunc(none, has) &&
			!slices.ContainsFunc(every, func(tag string) bool { return !has(tag) })
	})
}

var modes = [...]string{"survival", "creative", "adventure", "spectator"}

func (p *parser) playerTests(n datafile.Node) (tests []func(Entity) bool) {
	detail := func(name string, test func(any) bool) {
		tests = append(tests, func(e Entity) bool { v := e.Detail("player", name); return v != nil && test(v) })
	}
	within := func(v datafile.Node) func(any) bool {
		want := readBounds(v)
		return func(have any) bool { n, ok := amount(have); return ok && want.has(n) }
	}
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		switch name {
		case "type":
		case "level":
			detail(name, within(v))
		case "gamemode":
			var wanted []string
			for _, mode := range v.List() {
				wanted = append(wanted, mode.Text())
				if !slices.Contains(modes[:], mode.Text()) {
					mode.Failf("unknown game mode")
				}
			}
			detail(name, func(have any) bool {
				return len(wanted) == 0 || slices.ContainsFunc(wanted, func(w string) bool { return w == have })
			})
		case "food":
			parts, wanted := v.Fields()
			for k, part := range parts {
				detail("food_"+part, within(wanted[k]))
			}
		case "input":
			keys, wanted := v.Fields()
			for k, pressed := range keys {
				want := wanted[k].BoolOr(true)
				detail("input_"+pressed, func(have any) bool { return have == want })
			}
		case "looking_at":
			test := p.entityTest(v)
			tests = append(tests, func(e Entity) bool {
				seen, _ := e.Detail("player", "looking_at").(Entity)
				return seen != nil && test(seen)
			})
		case "recipes":
			recipes, wanted := v.Fields()
			for k, recipe := range recipes {
				want := wanted[k].BoolOr(true)
				tests = append(tests, p.about(func(e *entity.Entity) bool { return p.server().Learned(e, key.Key(item.Canonical(recipe))) == want }))
			}
		case "advancements":
			tests = append(tests, p.advancementTests(v)...)
		case "stats":
			for _, one := range v.List() {
				kind, stat, value := one.Field("type").Key(), one.Field("stat").Key(), readBounds(one.Field("value"))
				tests = append(tests, p.about(func(e *entity.Entity) bool { return value.has(float64(p.server().Statistic(e, kind, stat))) }))
			}
		default:
			v.Failf("unknown player condition")
		}
	}
	return tests
}

func (p *parser) advancementTests(n datafile.Node) (tests []func(Entity) bool) {
	done := func(name, criterion string, want bool) {
		tests = append(tests, p.about(func(e *entity.Entity) bool {
			return p.server().Advanced(e, key.Key(item.Canonical(name)), criterion) == want
		}))
	}
	names, values := n.Fields()
	for i, name := range names {
		if v := values[i]; v.IsObject() {
			criteria, wanted := v.Fields()
			for k, criterion := range criteria {
				done(name, criterion, wanted[k].BoolOr(true))
			}
		} else {
			done(name, "", v.BoolOr(true))
		}
	}
	return tests
}
