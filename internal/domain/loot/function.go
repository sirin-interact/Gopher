package loot

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// modifier changes a rolled item, which may have a count of 0.
type modifier func(*Context, item.Stack) item.Stack

func unchanged(_ *Context, s item.Stack) item.Stack { return s }

// modifiers reads one function, the name of a file with functions, or a list of them. It returns nil for none.
func (p *parser) modifiers(n datafile.Node) modifier { return p.nest(n, false) }

// changes reads the functions of a table or a part of it, which up to 26.2 may be lists in lists.
func (p *parser) changes(n datafile.Node) modifier {
	return p.nest(p.oldList(p.field(n, "modifier", "functions")), p.form == oldForm)
}

func (p *parser) nest(n datafile.Node, nested bool) modifier {
	if !n.Present() {
		return nil
	}
	if n.IsText() && !isTag(n) {
		if p.form == oldForm {
			n.Failf("want an object")
		}
		return p.modifierFile(n)
	}
	if n.IsObject() {
		return p.modifier(n)
	}
	var list []modifier
	for _, f := range p.several(n, "item_modifier") {
		switch {
		case f.IsText():
			list = append(list, p.modifierFile(f))
		case f.IsList() && (nested || p.form == anyForm):
			list = append(list, p.nest(f, nested))
		default:
			list = append(list, p.modifier(f))
		}
	}
	return func(x *Context, s item.Stack) item.Stack {
		for _, f := range list {
			s = f(x, s)
		}
		return s
	}
}

func (p *parser) modifier(n datafile.Node) modifier {
	var apply modifier
	only := p.only(n)
	p.under(only, func() { apply = p.function(n) })
	when := p.condition(only)
	return func(x *Context, s item.Stack) item.Stack {
		if x.effort += functionEffort; when != nil && !when(x) {
			return s
		}
		return apply(x, s)
	}
}

func (p *parser) function(n datafile.Node) modifier {
	c := p.items
	switch kind := p.kind(n, "function"); kind {
	case "minecraft:sequence":
		if f := p.modifiers(p.oldList(n.Field("functions"))); f != nil {
			return f
		}
		n.Failf("want functions")
		return unchanged
	case "minecraft:reference":
		if p.form == newForm {
			p.unknown(n, "function", kind)
		}
		return p.modifierFile(n.Field("name"))
	case "minecraft:discard":
		return func(*Context, item.Stack) item.Stack { return item.Stack{} }
	case "minecraft:filtered":
		return p.filtered(n)
	case "minecraft:set_count":
		count, add := p.count(n.Field("count")), n.Field("add").BoolOr(false)
		return func(x *Context, s item.Stack) item.Stack {
			before := int32(0)
			if add {
				before = max(s.Count, 0)
			}
			s.Count = before + count.whole(x)
			return s
		}
	case "minecraft:limit_count":
		return p.limitCount(n.Field("limit"))
	case "minecraft:explosion_decay":
		return func(x *Context, s item.Stack) item.Stack {
			if x.Explosion <= 0 {
				return s
			}
			left := int32(0)
			for range min(s.Count, maxTrials) {
				if x.Rand.Float32() <= 1/x.Explosion {
					left++
				}
			}
			s.Count = left
			return s
		}
	case "minecraft:apply_bonus":
		return p.applyBonus(n)
	case "minecraft:enchanted_count_increase":
		p.need(n, "attacking_entity")
		id, count, limit := p.enchantment(n), p.number(n.Field("count")), n.Field("limit").IntOr(0)
		return func(x *Context, s item.Stack) item.Stack {
			level := p.attackerLevel(x, id)
			if level <= 0 {
				return s
			}
			s.Count = max(s.Count, 0) + round(float32(level)*count.real(x))
			if limit > 0 {
				s.Count = min(s.Count, limit)
			}
			return s
		}
	case "minecraft:furnace_smelt":
		return func(_ *Context, s item.Stack) item.Stack {
			if r := p.recipes.Cook(recipe.Furnace, s); r != nil {
				return r.Result.WithCount(s.Count * r.Result.Count)
			}
			return s
		}
	case "minecraft:exploration_map":
		want := Treasure{Destination: "minecraft:on_treasure_maps", Decoration: "minecraft:mansion", Zoom: uint8(min(max(n.Field("zoom").IntOr(2), 0), 4)),
			Radius: n.Field("search_radius").IntOr(50), Fresh: n.Field("skip_existing_chunks").BoolOr(true)}
		if to := n.Field("destination"); to.IsText() {
			want.Destination = strings.TrimPrefix(to.Name(), "#")
		}
		if sign := n.Field("decoration"); sign.Present() {
			want.Decoration = sign.Name()
		}
		return func(x *Context, s item.Stack) item.Stack {
			if x.Treasure == nil || x.World == nil {
				return s
			}
			return x.Treasure(s, want)
		}
	case "minecraft:set_components":
		patch := n.Field("components").Patch(c)
		return func(_ *Context, s item.Stack) item.Stack { return c.Overlay(s, patch) }
	case "minecraft:set_damage":
		left, add := p.number(n.Field("damage")), n.Field("add").BoolOr(false)
		return func(x *Context, s item.Stack) item.Stack {
			if !c.Damageable(s) {
				return s
			}
			full, start := float32(c.MaxDamage(s)), float32(0)
			if add {
				start = 1 - float32(c.Damage(s))/full
			}
			share := 1 - min(max(left.real(x)+start, 0), 1)
			return c.WithDamage(s, int32(math.Floor(float64(share*full))))
		}
	case "minecraft:set_name":
		t := c.Types.CustomName
		if target := n.Field("target"); target.Present() && target.Text() == "item_name" {
			t = c.Types.ItemName
		}
		if !n.Field("name").Present() {
			return unchanged
		}
		plain, as := n.Field("name").NBT(), p.speaker(n)
		if as == nil {
			return p.setComponent(n, t, plain)
		}
		return func(x *Context, s item.Stack) item.Stack { return p.put(s, t, as(x, plain)) }
	case "minecraft:set_potion":
		return p.setComponent(n, c.Types.PotionContents, nbt.NewCompound().Put("potion", n.Field("id").Name()))
	case "minecraft:set_random_potion":
		potions := p.inOrder(n.Field("options"), "minecraft:potion")
		return func(x *Context, s item.Stack) item.Stack {
			if len(potions) == 0 {
				return s
			}
			name := c.Name("minecraft:potion", potions[x.Rand.IntN(len(potions))])
			return c.With(s, c.Types.PotionContents, nbt.NewCompound().Put("potion", string(name)))
		}
	case "minecraft:set_instrument":
		instruments := p.inOrder(n.Field("options"), "minecraft:instrument")
		return func(x *Context, s item.Stack) item.Stack {
			if len(instruments) == 0 {
				return s
			}
			return c.With(s, c.Types.Instrument, string(c.Name("minecraft:instrument", instruments[x.Rand.IntN(len(instruments))])))
		}
	case "minecraft:set_ominous_bottle_amplifier":
		const strongest = 4
		amplifier := p.count(n.Field("amplifier"))
		return func(x *Context, s item.Stack) item.Stack {
			return c.With(s, c.Types.OminousBottleAmplifier, min(max(amplifier.whole(x), 0), strongest))
		}
	case "minecraft:set_random_dyes":
		count, dyes := p.count(n.Field("number_of_dyes")), c.DyeColors()
		return func(x *Context, s item.Stack) item.Stack {
			names := make([]string, 0, 4)
			n := min(max(count.whole(x), 0), maxTrials)
			x.effort += dyeEffort * int(n)
			for range n {
				names = append(names, dyes[x.Rand.IntN(len(dyes))])
			}
			if len(names) == 0 {
				return s
			}
			return recipe.Dye(c, s, names)
		}
	case "minecraft:set_stew_effect":
		return p.stewEffect(n)
	case "minecraft:set_enchantments":
		return p.setEnchantments(n)
	case "minecraft:enchant_randomly":
		return p.enchantRandomly(n)
	case "minecraft:enchant_with_levels":
		return p.enchantWithLevels(n)
	case "minecraft:copy_components":
		return p.copyComponents(n)
	case "minecraft:copy_state":
		return p.copyState(n)
	default:
		if f := p.rarely(kind, n); f != nil {
			return f
		}
		p.unknown(n, "function", kind)
		return unchanged
	}
}

func (p *parser) setComponent(n datafile.Node, t registry.ID, data any) modifier {
	saved := nbt.NewCompound().Put(string(p.items.Name("minecraft:data_component_type", t)), data)
	patch, err := p.items.DecodePatch(saved)
	if err != nil {
		n.Failf("%v", err)
	}
	return func(_ *Context, s item.Stack) item.Stack { return p.items.Overlay(s, patch) }
}

func (p *parser) filtered(n datafile.Node) modifier {
	test := p.itemTest(n.Field("item_filter"))
	passed := n.Field("on_pass")
	if p.form == anyForm {
		passed = n.Field("on_pass", "modifier")
	}
	pass, fail := p.modifiers(passed), p.modifiers(n.Field("on_fail"))
	return func(x *Context, s item.Stack) item.Stack {
		f := fail
		if test(s) {
			f = pass
		}
		if f == nil {
			return s
		}
		return f(x, s)
	}
}

func (p *parser) limitCount(n datafile.Node) modifier {
	var least, most number
	if n.IsNumber() || n.IsText() || n.Field("type").Present() {
		least = p.count(n)
		most = least
	} else {
		if low := n.Field("min"); low.Present() {
			least = p.count(low)
		}
		if high := n.Field("max"); high.Present() {
			most = p.count(high)
		}
	}
	return func(x *Context, s item.Stack) item.Stack {
		if least != nil {
			s.Count = max(s.Count, least.whole(x))
		}
		if most != nil {
			s.Count = min(s.Count, most.whole(x))
		}
		return s
	}
}

func (p *parser) applyBonus(n datafile.Node) modifier {
	p.need(n, "tool")
	id, formula, parameters := p.enchantment(n), n.Field("formula"), n.Field("parameters")
	var bonus func(x *Context, count, level int32) int32
	switch formula.Name() {
	case "minecraft:ore_drops":
		bonus = func(x *Context, count, level int32) int32 {
			if level <= 0 {
				return count
			}
			return count * max(int32(x.Rand.IntN(int(level)+2)), 1)
		}
	case "minecraft:binomial_with_bonus_count":
		extra, chance := parameters.Field("extra").Int(), constant(parameters.Field("probability").Float())
		bonus = func(x *Context, count, level int32) int32 {
			return count + binomial{constant(level + extra), chance}.whole(x)
		}
	case "minecraft:uniform_bonus_count":
		factor := parameters.Field("bonusMultiplier", "bonus_multiplier").Int()
		if factor < 0 {
			parameters.Failf("negative bonus")
		}
		bonus = func(x *Context, count, level int32) int32 { return count + int32(x.Rand.IntN(int(factor*level)+1)) }
	default:
		formula.Failf("unknown formula")
	}
	return func(x *Context, s item.Stack) item.Stack {
		s.Count = bonus(x, max(s.Count, 0), p.enchantments.Active(x.Tool, id))
		return s
	}
}

// instantEffects have no duration to convert from seconds.
var instantEffects = []string{"minecraft:instant_health", "minecraft:instant_damage", "minecraft:saturation"}

func (p *parser) stewEffect(n datafile.Node) modifier {
	type effect struct {
		name     string
		duration number
		instant  bool
	}
	var effects []effect
	for _, e := range n.Field("effects").List() {
		name := e.Field("type").Name()
		effects = append(effects, effect{name, p.count(e.Field("duration")), slices.Contains(instantEffects, name)})
	}
	c := p.items
	return func(x *Context, s item.Stack) item.Stack {
		const ticksPerSecond = 20
		if len(effects) == 0 {
			return s
		}
		e := effects[x.Rand.IntN(len(effects))]
		ticks := e.duration.whole(x)
		if !e.instant {
			ticks *= ticksPerSecond
		}
		added := nbt.NewCompound().Put("id", e.name).Put("duration", ticks)
		list := &nbt.List{}
		if old, _ := c.Get(s, c.Types.SuspiciousStewEffects); old != nil {
			if l, ok := old.(*nbt.List); ok && l.Kind == nbt.CompoundKind {
				x.effort += effectEffort * l.Len()
				list = l.Clone()
			}
		}
		list.Append(added)
		return p.put(s, c.Types.SuspiciousStewEffects, list)
	}
}

func (p *parser) setEnchantments(n datafile.Node) modifier {
	type entry struct {
		id    registry.ID
		level number
	}
	var entries []entry
	names, values := n.Field("enchantments").Fields()
	for i, name := range names {
		id := p.items.ID(enchant.Registry, key.Key(item.Canonical(name)))
		if id == registry.None {
			values[i].Failf("unknown enchantment")
		}
		entries = append(entries, entry{id, p.count(values[i])})
	}
	add := n.Field("add").BoolOr(false)
	return func(x *Context, s item.Stack) item.Stack {
		levels := p.enchantments.On(s)
		for _, e := range entries {
			at := slices.IndexFunc(levels, func(l enchant.Level) bool { return l.ID == e.id })
			if at < 0 {
				at, levels = len(levels), append(levels, enchant.Level{ID: e.id})
			}
			if level := e.level.whole(x); add {
				levels[at].Level += level
			} else {
				levels[at].Level = level
			}
		}
		if s.Item == p.book {
			return p.enchantments.Enchant(s, levels)
		}
		return p.enchantments.With(s, levels)
	}
}

// inOrder reads the entries of a registry that a field names, in the order of the field and of the files of its tags. Whoever chooses
// one by a random number needs it, for the tags of the version are sorted.
func (p *parser) inOrder(n datafile.Node, reg key.Key) []registry.ID {
	ids := n.Set(p.items, reg)
	_, folder, _ := strings.Cut(string(reg), ":")
	list, seen := make([]registry.ID, 0, len(ids)), map[string]bool{}
	var add func([]datafile.Node)
	add = func(values []datafile.Node) {
		for _, v := range values {
			if v.IsObject() {
				v = v.Field("id")
			}
			name := v.Name()
			if seen[name] {
				continue
			}
			seen[name] = true
			if tag, ok := strings.CutPrefix(name, "#"); !ok {
				if id := p.items.ID(reg, key.Key(name)); has(ids, id) {
					list = append(list, id)
				}
			} else if doc, err := p.file("tags/"+folder, key.Key(tag)); err == nil {
				add(doc.Field("values").List())
			}
		}
	}
	if add(n.List()); len(list) < len(ids) {
		return ids // without the files
	}
	return list
}

// options reads the enchantments a function may use. Without the field it may use all of them.
func (p *parser) options(n datafile.Node) []registry.ID {
	if o := n.Field("options"); o.Present() {
		return p.inOrder(o, enchant.Registry)
	}
	ids := make([]registry.ID, len(p.items.Data.Reg[enchant.Registry].Keys))
	for i := range ids {
		ids[i] = registry.ID(i)
	}
	return ids
}

func (p *parser) enchantRandomly(n datafile.Node) modifier {
	options, compatible := p.options(n), n.Field("only_compatible").BoolOr(true)
	surcharge := n.Field("include_additional_cost_component").BoolOr(false)
	if surcharge {
		p.need(n, "additional_cost_component_allowed")
	}
	return func(x *Context, s item.Stack) item.Stack {
		fitting := options
		if compatible && s.Item != p.book {
			fitting = nil
			for _, id := range options {
				if p.enchantments.Fits(id, s) {
					fitting = append(fitting, id)
				}
			}
		}
		if len(fitting) == 0 {
			return s
		}
		id := fitting[x.Rand.IntN(len(fitting))]
		level := int32(1)
		if most := p.enchantments.Get(id).Levels; most > 1 { // or the game takes no random number
			level += int32(x.Rand.IntN(int(most)))
		}
		if surcharge {
			x.surcharge = 2 + int32(x.Rand.IntN(5+int(level)*10)) + 3*level
		}
		return p.enchantments.Enchant(s, []enchant.Level{{ID: id, Level: level}})
	}
}

func (p *parser) enchantWithLevels(n datafile.Node) modifier {
	options, levels := p.options(n), p.count(n.Field("levels"))
	surcharge := n.Field("include_additional_cost_component").BoolOr(false)
	if surcharge {
		p.need(n, "additional_cost_component_allowed")
	}
	return func(x *Context, s item.Stack) item.Stack {
		cost := levels.whole(x)
		if surcharge {
			x.surcharge = cost
		}
		return p.enchantments.Enchant(s, p.enchantments.Select(x.Rand, s, cost, options))
	}
}

func (p *parser) copyComponents(n datafile.Node) modifier {
	const types = "minecraft:data_component_type"
	named := func(field string) (list []registry.ID) {
		for _, name := range n.Field(field).List() {
			t := p.items.ID(types, name.Key())
			if t == registry.None {
				name.Failf("unknown component")
			}
			list = append(list, t)
		}
		return list
	}
	include, exclude := named("include"), named("exclude")
	if !n.Field("include").Present() {
		for i := range p.items.Data.Reg[types].Keys {
			include = append(include, registry.ID(i))
		}
	}
	include = slices.DeleteFunc(include, func(t registry.ID) bool { return slices.Contains(exclude, t) })
	var from func(*Context) get
	switch source := n.Field("source"); source.Text() {
	case "block_entity":
		p.need(source, "block_entity")
		from = func(x *Context) get { return x.BlockEntity }
	case "tool":
		p.need(source, "tool")
		from = func(x *Context) get {
			return func(t registry.ID) (any, bool) { return p.items.Get(x.Tool, t) }
		}
	default:
		who := p.entity(source)
		from = func(x *Context) get {
			e := who(x)
			if e == nil {
				return nil
			}
			return func(t registry.ID) (any, bool) { v := e.Component(p.items.Name(types, t)); return v, v != nil }
		}
	}
	return func(x *Context, s item.Stack) item.Stack {
		get := from(x)
		if get == nil {
			return s
		}
		for _, t := range include {
			if v, ok := get(t); ok {
				s = p.items.With(s, t, v)
			}
		}
		return s
	}
}

func (p *parser) copyState(n datafile.Node) modifier {
	p.need(n, "block_state")
	c := p.items
	block := n.Field("block").Set(c, "minecraft:block")
	var names []string
	for _, name := range n.Field("properties").List() {
		names = append(names, name.Text())
	}
	return func(x *Context, s item.Stack) item.Stack {
		if x.State == nil || int(*x.State) >= len(c.Data.States) || !has(block, c.Data.States[*x.State].Block) {
			return s
		}
		state := nbt.NewCompound()
		if old, _ := c.Get(s, c.Types.BlockState); old != nil {
			if m, ok := old.(*nbt.Compound); ok {
				state = m.Clone()
			}
		}
		for _, name := range names {
			if v, ok := c.Data.BlockOf(*x.State).Value(*x.State, name); ok {
				state.Put(name, v)
			}
		}
		if state.Len() == 0 {
			return s
		}
		return c.With(s, c.Types.BlockState, state)
	}
}
