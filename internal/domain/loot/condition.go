package loot

import (
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

type condition func(*Context) bool

func never(*Context) bool { return false }

func wholeText(n datafile.Node) float64 {
	v := textNumber(n.Text())
	if math.IsNaN(v) {
		n.Failf("want a number")
	}
	return v
}

func textNumber(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

// condition reads one condition, the name of a predicate file, or a list of which all must hold.
func (p *parser) condition(n datafile.Node) condition {
	if !n.Present() {
		return nil
	}
	if n.IsList() {
		if p.form == newForm {
			n.Failf("want one condition")
		}
		return p.every(n)
	}
	if n.IsText() {
		if p.form == oldForm {
			n.Failf("want an object")
		}
		return p.predicateFile(n)
	}
	kind := p.kind(n, "condition")
	if p.foreign(kind) {
		p.unknown(n, "condition", kind)
		return never
	}
	switch kind {
	case "minecraft:all_of":
		return p.every(p.oldList(n.Field("terms")))
	case "minecraft:any_of":
		terms := p.terms(p.oldList(n.Field("terms")))
		return func(x *Context) bool {
			for _, t := range terms {
				if t(x) {
					return true
				}
			}
			return false
		}
	case "minecraft:inverted":
		term := p.needed(n.Field("term"))
		return func(x *Context) bool { return !term(x) }
	case "minecraft:reference":
		return p.predicateFile(n.Field("name"))
	case "minecraft:random_chance":
		chance := p.number(n.Field("chance"))
		return func(x *Context) bool { return x.Rand.Float32() < chance.real(x) }
	case "minecraft:random_chance_with_enchanted_bonus":
		id, plain, enchanted := p.enchantment(n), float32(n.Field("unenchanted_chance").Float()), readLevelValue(n.Field("enchanted_chance"))
		return func(x *Context) bool {
			chance := plain
			if level := p.attackerLevel(x, id); level > 0 {
				chance = enchanted(level)
			}
			return x.Rand.Float32() < chance
		}
	case "minecraft:survives_explosion":
		return func(x *Context) bool { return x.Explosion <= 0 || x.Rand.Float32() <= 1/x.Explosion }
	case "minecraft:killed_by_player":
		return func(x *Context) bool { return x.ByPlayer }
	case "minecraft:match_tool":
		test := p.itemTest(n.Field("predicate"))
		return func(x *Context) bool { return (x.Bare || !x.Tool.Empty()) && test(x.Tool) }
	case "minecraft:block_state_property", "minecraft:match_block":
		if block := n.Field("block"); p.form == oldForm && !block.Present() {
			block.Failf("want a block")
		}
		test, inside := p.stateTest(p.field(n, "blocks", "block"), p.field(n, "state", "properties")), p.insideTest(n)
		return func(x *Context) bool {
			return x.State != nil && test(*x.State) && (inside == nil || inside(holding{x.BlockData, x.BlockEntity}))
		}
	case "minecraft:table_bonus":
		return p.tableBonus(n)
	case "minecraft:entity_properties":
		pick, wanted := p.someone(n.Field("entity")), n.Field("predicate")
		if !wanted.Present() {
			return func(*Context) bool { return true } // also when there is no such entity
		}
		test := p.entityTest(wanted)
		return func(x *Context) bool { e := pick(x); return e != nil && test(e) }
	case "minecraft:damage_source_properties":
		return p.damageSource(n.Field("predicate"))
	case "minecraft:weather_check":
		rain, thunder := n.Field("raining"), n.Field("thundering")
		wet, loud := rain.BoolOr(false), thunder.BoolOr(false)
		return func(x *Context) bool {
			return (!rain.Present() || x.Rain == wet) && (!thunder.Present() || x.Thunder == loud)
		}
	case "minecraft:location_check":
		test := p.placeTest(n.Field("predicate"))
		offset := geom.BlockPos{X: n.Field("offsetX").IntOr(0), Y: n.Field("offsetY").IntOr(0), Z: n.Field("offsetZ").IntOr(0)}
		return func(x *Context) bool {
			at := x.place()
			return x.World != nil && test(x.World, geom.Vec3{X: at.X + float64(offset.X), Y: at.Y + float64(offset.Y), Z: at.Z + float64(offset.Z)})
		}
	case "minecraft:entity_scores":
		return p.scores(n)
	case "minecraft:value_check":
		value, test := p.number(n.Field("value")), p.span(n.Field("range"), p.number)
		return func(x *Context) bool { return test.hasWhole(x, value.whole(x)) }
	case "minecraft:int_value_check":
		value, test := p.count(n.Field("value")), p.span(p.field(n, "test", "range"), p.count)
		return func(x *Context) bool { return test.hasWhole(x, value.whole(x)) }
	case "minecraft:float_value_check":
		value, test := p.number(n.Field("value")), p.span(p.field(n, "test", "range"), p.number)
		return func(x *Context) bool { return test.hasReal(x, value.real(x)) }
	case "minecraft:time_check":
		clock, period, test := key.Key(""), int64(n.Field("period").FloatOr(0)), p.span(n.Field("value"), p.count)
		if named := n.Field("clock"); named.Present() {
			clock = named.Key()
		}
		return func(x *Context) bool {
			if x.World == nil {
				return false
			}
			now, ok := p.server().Time(x.World, clock)
			if period > 0 {
				now %= period
			}
			return ok && test.hasWhole(x, int32(now))
		}
	case "minecraft:enchantment_active_check":
		want := n.Field("active").BoolOr(true)
		return func(x *Context) bool { return x.Active != nil && *x.Active == want }
	case "minecraft:environment_attribute_check":
		name, want := n.Field("attribute").Key(), n.Field("value").NBT()
		return func(x *Context) bool {
			if x.World == nil {
				return false
			}
			have := p.server().Attribute(x.World, x.place(), name)
			a, numeric := amount(have)
			b, number := amount(want)
			return sameValue(have, want) || numeric && number && a == b
		}
	default:
		p.unknown(n, "condition", kind)
		return never
	}
}

func (p *parser) scores(n datafile.Node) condition {
	who := p.someone(n.Field("entity"))
	type wanted struct {
		objective string
		test      span
	}
	var list []wanted
	names, values := n.Field("scores").Fields()
	for i, name := range names {
		list = append(list, wanted{name, p.span(values[i], p.count)})
	}
	return func(x *Context) bool {
		e := beingOf(who(x))
		if e == nil {
			return false
		}
		for _, w := range list {
			if v, ok := p.server().Score(e, w.objective); !ok || !w.test.hasWhole(x, v) {
				return false
			}
		}
		return true
	}
}

// needed reads a condition where nothing is a mistake.
func (p *parser) needed(n datafile.Node) condition {
	if !n.Present() {
		n.Failf("want a condition")
		return never
	}
	return p.condition(n)
}

func (p *parser) terms(n datafile.Node) (terms []condition) {
	if !n.Present() {
		n.Failf("want conditions")
	}
	for _, t := range p.several(n, "predicate") {
		terms = append(terms, p.needed(t))
	}
	return terms
}

func (p *parser) every(n datafile.Node) condition {
	terms := p.terms(n)
	return func(x *Context) bool {
		for _, t := range terms {
			if !t(x) {
				return false
			}
		}
		return true
	}
}

// someone reads who a condition is about. The names of older versions are for files only.
func (p *parser) someone(n datafile.Node) func(*Context) Entity {
	if _, ok := entityParameters[n.Text()]; !ok && p.form != anyForm {
		n.Failf("unknown entity")
	}
	return entityOf(n)
}

func entityOf(n datafile.Node) func(*Context) Entity {
	switch n.Text() {
	case "this":
		return func(x *Context) Entity { return x.This }
	case "attacker", "killer":
		return func(x *Context) Entity { return x.Attacker }
	case "direct_attacker", "direct_killer":
		return func(x *Context) Entity { return x.Direct }
	case "attacking_player", "last_damage_player", "killer_player":
		return func(x *Context) Entity { return x.Player }
	case "attacking_entity":
		return func(x *Context) Entity { return x.Attacker }
	case "target_entity":
		return func(x *Context) Entity { return x.Target }
	case "interacting_entity":
		return func(x *Context) Entity { return x.Toucher }
	}
	n.Failf("unknown entity")
	return func(*Context) Entity { return nil }
}

func (p *parser) enchantment(n datafile.Node) registry.ID {
	name := n.Field("enchantment")
	id := p.items.ID(enchant.Registry, name.Key())
	if id == registry.None {
		name.Failf("unknown enchantment")
	}
	return id
}

func (p *parser) attackerLevel(x *Context, id registry.ID) int32 {
	if x.Attacker == nil {
		return 0
	}
	return p.enchantments.Active(x.Attacker.Equipment("mainhand"), id)
}

func (p *parser) tableBonus(n datafile.Node) condition {
	id := p.enchantment(n)
	var chances []float32
	for _, c := range n.Field("chances").List() {
		chances = append(chances, float32(c.Float()))
	}
	if len(chances) == 0 {
		n.Failf("no chances")
		return never
	}
	return func(x *Context) bool {
		level := p.enchantments.Active(x.Tool, id)
		return x.Rand.Float32() < chances[min(int(level), len(chances)-1)]
	}
}

func (p *parser) damageSource(n datafile.Node) condition {
	var tests []condition
	names, values := n.Fields()
	for i, name := range names {
		v := values[i]
		switch name {
		case "tags":
			for _, t := range v.List() {
				tag, want := strings.TrimPrefix(t.Field("id").Name(), "#"), t.Field("expected").BoolOr(true)
				ids, _ := p.items.Entries("minecraft:damage_type", "#"+tag) // nothing is in a tag that is not there
				tests = append(tests, func(x *Context) bool { return has(ids, x.DamageType) == want })
			}
		case "source_entity":
			test := p.entityTest(v)
			tests = append(tests, func(x *Context) bool { return x.Attacker != nil && test(x.Attacker) })
		case "is_direct":
			want := v.BoolOr(true)
			tests = append(tests, func(x *Context) bool { return (x.Attacker == x.Direct) == want })
		case "direct_entity":
			test := p.entityTest(v)
			tests = append(tests, func(x *Context) bool { return x.Direct != nil && test(x.Direct) })
		default:
			v.Ignore()
		}
	}
	return func(x *Context) bool {
		for _, test := range tests {
			if !test(x) {
				return false
			}
		}
		return x.Damage
	}
}
