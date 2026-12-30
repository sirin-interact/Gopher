package loot

import (
	"errors"
	"slices"
	"strings"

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
	if err != nil {
		n.Failf("%v", err)
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		n.Failf("want an object")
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

const (
	villagersHaveTypes = 775 // first protocol with a condition about the types of villagers
	potionsHaveEffects = 777 // first protocol in which a condition about a potion is an object
)

// Component returns the condition about a component of items that a command writes out.
func (t *Tables) Component(kind key.Key, v any) (func(item.Stack) bool, error) {
	n, p := datafile.Of(v), t.parser // of its own, because functions are read side by side
	if !p.hasCondition(bare(string(kind))) {
		wantObject(n)
	}
	test := p.componentTest(bare(string(kind)), n)
	if err := n.Err(); err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "document: "))
	}
	return func(s item.Stack) bool { return test(s, p.partsOf(s)) }, nil
}

func (p *parser) partsOf(s item.Stack) get {
	return func(t registry.ID) (any, bool) { return p.items.Get(s, t) }
}

// componentTest reads a condition about a component. s is empty for a block or an entity.
func (p *parser) componentTest(kind string, n datafile.Node) componentTest {
	c := p.items
	t := c.ID(componentTypes, key.MC(kind))
	value := func(test valueTest) componentTest {
		return func(_ item.Stack, get get) bool {
			v, ok := get(t)
			return ok && test(v)
		}
	}
	if t == registry.None {
		n.Failf("unknown component")
	} else if !n.Present() {
		n.Failf("want a condition")
	}
	switch kind {
	case "enchantments", "stored_enchantments":
		test := p.enchantmentTest(kind == "stored_enchantments", n)
		return func(s item.Stack, get get) bool { _, ok := get(t); return ok && test(s) }
	case "potion_contents":
		if c.Data.Version.Protocol < potionsHaveEffects && n.IsObject() {
			n.Failf("want names")
		} else if c.Data.Version.Protocol >= potionsHaveEffects {
			wantObject(n)
		}
		return value(p.potionTest(n))
	case "custom_data":
		want := dataOf(n)
		return func(_ item.Stack, get get) bool {
			v, _ := get(t)
			have, _ := v.(*nbt.Compound)
			if have == nil { // as good as an empty one
				have = nbt.NewCompound()
			}
			return command.Covers(have, want)
		}
	case "villager/variant":
		if c.Data.Version.Protocol >= villagersHaveTypes || !n.IsObject() { // the trades of 1.21.11 are written as those of later versions
			fits := p.among(n, "minecraft:villager_type")
			return value(func(v any) bool { return fits(field(v, "")) })
		}
	}
	wantObject(n)
	switch kind {
	case "damage":
		used, left := readWholes(n.Field("damage")), readWholes(n.Field("durability"))
		return func(_ item.Stack, get get) bool {
			v, ok := get(t)
			taken, _ := nbt.AsInt32(v)
			most, _ := get(c.Types.MaxDamage)
			full, _ := nbt.AsInt32(most)
			return ok && used.has(float64(taken)) && left.has(float64(full-taken))
		}
	case "container", "bundle_contents":
		items := n.Field("items")
		test := collection(items, p.savedItemTest)
		return value(func(v any) bool { return !items.Present() || test(p.savedItems(v)) })
	case "firework_explosion":
		return value(explosionTest(n))
	case "fireworks":
		test, flight := collection(n.Field("explosions"), explosionTest), readWholes(n.Field("flight_duration"))
		return value(func(v any) bool {
			m, _ := v.(*nbt.Compound)
			long, _ := m.Int32("flight_duration")
			list, _ := m.Get("explosions")
			return flight.has(float64(long)) && test(elements(list))
		})
	case "writable_book_content":
		pages := collection(n.Field("pages"), func(n datafile.Node) valueTest {
			want := n.Text()
			return func(v any) bool { return raw(v) == want }
		})
		return value(func(v any) bool { return pages(pagesOf(v)) })
	case "written_book_content":
		return value(bookTest(n))
	case "attribute_modifiers":
		test := collection(n.Field("modifiers"), p.modifierTest)
		return value(func(v any) bool { return test(elements(v)) })
	case "trim":
		material, pattern := p.among(n.Field("material"), "minecraft:trim_material"), p.among(n.Field("pattern"), "minecraft:trim_pattern")
		return value(func(v any) bool { return material(field(v, "material")) && pattern(field(v, "pattern")) })
	case "jukebox_playable":
		song := p.among(n.Field("song"), "minecraft:jukebox_song")
		return value(func(v any) bool { return song(field(v, "")) })
	}
	if kind != "villager/variant" && p.hasCondition(kind) {
		n.Failf("a condition that is not known here")
	}
	return value(func(any) bool { return true })
}

// hasCondition reports whether there is more to ask about a component than whether it is there.
func (p *parser) hasCondition(kind string) bool {
	return p.items.ID("minecraft:data_component_predicate_type", key.MC(kind)) != registry.None
}

const componentTypes = "minecraft:data_component_type"

func wantObject(n datafile.Node) {
	if !n.IsObject() {
		n.Failf("want an object")
	}
}

// listed returns the elements of a list, which has to be one when it is there.
func listed(n datafile.Node) []datafile.Node {
	if n.Present() && !n.IsList() {
		n.Failf("want a list")
	}
	return n.List()
}

// oneOf returns text that has to be one of some words, or "" when it is not there.
func oneOf(n datafile.Node, words ...string) string {
	if !n.Present() {
		return ""
	}
	s := n.Text()
	if !slices.Contains(words, s) {
		n.Failf("want one of %s", strings.Join(words, ", "))
	}
	return s
}

// set reads a name, a tag or a list of names without any tag.
func (p *parser) set(n datafile.Node, reg key.Key) []registry.ID {
	if n.IsList() {
		for _, one := range n.List() {
			if one.IsText() && strings.HasPrefix(one.Text(), "#") {
				one.Failf("a tag has to be alone")
			}
		}
	}
	return n.Set(p.items, reg)
}

// among reports whether a full name is in a set. When none is written every name is.
func (p *parser) among(n datafile.Node, reg key.Key) func(string) bool {
	if !n.Present() {
		return func(string) bool { return true }
	}
	ids := p.set(n, reg)
	return func(name string) bool { return has(ids, p.items.ID(reg, key.Key(name))) }
}

// potionTest reads names, or an object that has them and what the effects have to be.
func (p *parser) potionTest(n datafile.Node) valueTest {
	if !n.IsObject() {
		fits := p.among(n, "minecraft:potion")
		return func(v any) bool { return fits(field(v, "potion")) }
	}
	fits, effects := p.among(n.Field("potions"), "minecraft:potion"), collection(n.Field("effects"), p.potionEffectTest)
	return func(v any) bool { return fits(field(v, "potion")) && effects(p.potionEffects(v)) }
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

// potionEffectTest holds for an effect that is as any of the names in the condition wants it.
func (p *parser) potionEffectTest(n datafile.Node) valueTest {
	tests := p.eachEffect(n)
	return func(v any) bool {
		x := v.(registry.PotionEffect)
		fits := tests[x.Effect]
		return fits != nil && fits(x.Level, x.Ticks, x.Ambient, x.Visible)
	}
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
	if !n.Present() {
		return func([]any) bool { return true }
	}
	wantObject(n)
	var contains []valueTest
	var counts []counted
	for _, one := range listed(n.Field("contains")) {
		contains = append(contains, read(one))
	}
	for _, one := range listed(n.Field("count")) {
		test, count := one.Field("test"), one.Field("count")
		if !test.Present() || !count.Present() {
			one.Failf("want test and count")
			continue
		}
		counts = append(counts, counted{read(test), readWholes(count)})
	}
	size := readWholes(n.Field("size"))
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

// savedItems returns the items inside of another one as stacks, empty for what is none.
func (p *parser) savedItems(v any) []any {
	list := elements(v)
	for i, x := range list {
		m, _ := x.(*nbt.Compound)
		if inner, ok := m.Compound("item"); ok { // with its slot
			m = inner
		}
		var s item.Stack
		if m != nil {
			s, _ = p.items.Decode(m)
		}
		list[i] = s
	}
	return list
}

func (p *parser) savedItemTest(n datafile.Node) valueTest {
	test := p.itemTest(n)
	return func(v any) bool { s := v.(item.Stack); return !s.Empty() && test(s) }
}

func explosionTest(n datafile.Node) valueTest {
	wantObject(n)
	wanted := oneOf(n.Field("shape"), "small_ball", "large_ball", "star", "creeper", "burst")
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

// raw returns the words of a book as they were written, without what a filter made of them.
func raw(v any) any {
	if m, ok := v.(*nbt.Compound); ok && m.Has("raw") {
		v, _ = m.Get("raw")
	}
	return v
}

func pagesOf(book any) []any {
	m, _ := book.(*nbt.Compound)
	list, _ := m.Get("pages")
	return elements(list)
}

func bookTest(n datafile.Node) valueTest {
	pages := collection(n.Field("pages"), func(n datafile.Node) valueTest {
		written := n.NBT()
		want, ok := item.Text(written)
		if !ok {
			if want = written; !item.Foreign(written) {
				n.Failf("want a text")
			}
		}
		return func(v any) bool { return item.AlikeText(raw(v), want) }
	})
	generation, texts := readWholes(n.Field("generation")), map[string]string{}
	for _, name := range [...]string{"author", "title"} {
		if v := n.Field(name); v.Present() {
			texts[name] = v.Text()
		}
	}
	resolved, wantsResolved := n.Field("resolved"), n.Field("resolved").BoolOr(false)
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		for name, want := range texts {
			if have, _ := m.Get(name); raw(have) != want {
				return false
			}
		}
		is, _ := m.Bool("resolved")
		copies, _ := m.Int32("generation")
		return generation.has(float64(copies)) && (!resolved.Present() || is == wantsResolved) && pages(pagesOf(v))
	}
}

func (p *parser) modifierTest(n datafile.Node) valueTest {
	wantObject(n)
	attribute, amounts := p.among(n.Field("attribute"), "minecraft:attribute"), readReals(n.Field("amount"))
	texts := map[string]string{
		"operation": oneOf(n.Field("operation"), "add_value", "add_multiplied_base", "add_multiplied_total"),
		"slot":      oneOf(n.Field("slot"), "any", "mainhand", "offhand", "hand", "feet", "legs", "chest", "head", "armor", "body", "saddle"),
	}
	if id := n.Field("id"); id.Present() {
		name, ok := command.ParseKey(id.Text())
		if texts["id"] = string(name); !ok {
			id.Failf("want a name")
		}
	}
	return func(v any) bool {
		m, _ := v.(*nbt.Compound)
		if !attribute(field(m, "type")) {
			return false
		}
		for name, want := range texts {
			have, ok := m.String(name)
			if name == "slot" && !ok {
				have = "any"
			}
			if want != "" && have != want {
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

// insideTest reads conditions about what is inside of a block, or returns nil when there are none. They fail without a block entity.
func (p *parser) insideTest(n datafile.Node) func(holding) bool {
	var tests []func(holding) bool
	if v := n.Field("nbt"); v.Present() {
		want := dataOf(v)
		tests = append(tests, func(h holding) bool { return h.data != nil && command.Covers(h.data(), want) })
	}
	for _, want := range p.partsWanted(n.Field("components")) {
		tests = append(tests, func(h holding) bool { return h.components != nil && want(h.components) })
	}
	kinds, wanted := n.Field("predicates").Fields()
	for i, kind := range kinds {
		test := p.componentTest(bare(kind), wanted[i])
		tests = append(tests, func(h holding) bool { return h.components != nil && test(item.Stack{}, h.components) })
	}
	if len(tests) == 0 {
		return nil
	}
	holds := all(tests)
	return func(h holding) bool { return (h.data == nil || h.data() != nil) && holds(h) }
}

// partsWanted reads components that have to be there exactly so.
func (p *parser) partsWanted(n datafile.Node) (tests []func(get) bool) {
	names, values := n.Fields()
	for i, name := range names {
		if strings.HasPrefix(name, "!") {
			values[i].Failf("want the name of a component")
		}
	}
	patch := n.Patch(p.items)
	if patch == nil {
		return nil
	}
	for _, want := range patch.Set {
		kind := p.items.Name(componentTypes, want.Type)
		tests = append(tests, func(get get) bool {
			have, ok := get(want.Type)
			return ok && item.Alike(kind, have, want.Data)
		})
	}
	return tests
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
		wantObject(v)
		level, ticks := readWholes(v.Field("amplifier")), readWholes(v.Field("duration"))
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
			v.Ignore()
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
