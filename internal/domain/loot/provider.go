package loot

import (
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Folders of numbers that others may name, since 26.3.
const (
	intFolder   = "context_int_provider"
	floatFolder = "context_float_provider"
)

// count reads a number that has to be whole, number any other one. They only differ in where a named one is looked for first.
func (p *parser) count(n datafile.Node) number  { return p.provider(n, intFolder, floatFolder) }
func (p *parser) number(n datafile.Node) number { return p.provider(n, floatFolder, intFolder) }

func (p *parser) numberOr(n datafile.Node, fallback float64) number {
	if !n.Present() {
		return constant(fallback)
	}
	return p.number(n)
}

func (p *parser) provider(n datafile.Node, folder, other string) number {
	if n.IsNumber() {
		return constant(n.Float())
	}
	if n.IsText() {
		if _, ok := p.document(folder, n.Key()); !ok {
			folder = other
		}
		v := number(constant(0))
		p.include(folder, n, func(p *parser, doc datafile.Node) { v = p.provider(doc, folder, other) })
		return v
	}
	of := func(name string) number {
		if !n.Field(name).Present() {
			n.Failf("want %s", name)
			return constant(0)
		}
		return p.provider(n.Field(name), folder, other)
	}
	or := func(name string) number {
		if !n.Field(name).Present() {
			return constant(0)
		}
		return of(name)
	}
	inputs := func() (parts []number) {
		for _, part := range n.Field("inputs", "summands").List() {
			parts = append(parts, p.provider(part, folder, other))
		}
		return parts
	}
	some := func() []number {
		parts := inputs()
		if len(parts) == 0 {
			n.Field("inputs").Failf("want at least one number")
			parts = []number{constant(0)}
		}
		return parts
	}
	kind := "minecraft:uniform" // of an object that says no type, as many datapacks have it
	if t := n.Field("type"); t.Present() || !n.Field("min").Present() || !n.Field("max").Present() {
		kind = t.Name()
	}
	switch kind {
	case "minecraft:constant":
		return constant(n.Field("value").Float())
	case "minecraft:uniform":
		if least := n.Field("min_inclusive"); least.Present() { // as sounds and particles have it
			return uniform{constant(least.Float()), constant(n.Field("max_exclusive", "max_inclusive").Float())}
		}
		return uniform{of("min"), of("max")}
	case "minecraft:binomial":
		return binomial{p.count(n.Field("n")), p.number(n.Field("p"))}
	case "minecraft:enchantment_level":
		p.need(n, "enchantment_level")
		return byLevel{readLevelValue(n.Field("amount"))}
	case "minecraft:sum":
		return sum(inputs())
	case "minecraft:add":
		return added{some()}
	case "minecraft:mul":
		return folded{some(), func(a, b int64) int64 { return a * b }, func(a, b float32) float32 { return a * b }}
	case "minecraft:min":
		return folded{some(), func(a, b int64) int64 { return min(a, b) }, func(a, b float32) float32 { return min(a, b) }}
	case "minecraft:max":
		return folded{some(), func(a, b int64) int64 { return max(a, b) }, func(a, b float32) float32 { return max(a, b) }}
	case "minecraft:avg":
		parts := some()
		return pair{added{parts}, constant(len(parts)), over, func(a, b float32) float32 { return a / b }}
	case "minecraft:length":
		return length(some())
	case "minecraft:sub":
		return pair{of("left"), of("right"), func(a, b int64) (int64, bool) { return a - b, true }, func(a, b float32) float32 { return a - b }}
	case "minecraft:div":
		return pair{of("left"), of("right"), over, func(a, b float32) float32 { return a / b }}
	case "minecraft:mod":
		return pair{of("left"), of("right"), func(a, b int64) (int64, bool) {
			if b == 0 {
				return 0, false
			}
			return a % b, true
		}, func(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) }}
	case "minecraft:floor_div":
		return pair{of("left"), of("right"), floorDiv, func(a, b float32) float32 { return float32(math.Floor(float64(a / b))) }}
	case "minecraft:floor_mod":
		return pair{of("left"), of("right"), func(a, b int64) (int64, bool) {
			q, ok := floorDiv(a, b)
			return a - q*b, ok
		}, func(a, b float32) float32 { return a - b*float32(math.Floor(float64(a/b))) }}
	case "minecraft:pow":
		return pair{of("base"), of("exponent"), wholePower, func(a, b float32) float32 { return float32(math.Pow(float64(a), float64(b))) }}
	case "minecraft:abs":
		return pair{of("input"), constant(0), func(a, _ int64) (int64, bool) { return max(a, -a), true }, func(a, _ float32) float32 { return max(a, -a) }}
	case "minecraft:negate":
		return pair{of("input"), constant(0), func(a, _ int64) (int64, bool) { return -a, true }, func(a, _ float32) float32 { return -a }}
	case "minecraft:ceil":
		return curve{of("input"), math.Ceil}
	case "minecraft:floor":
		return curve{of("input"), math.Floor}
	case "minecraft:truncate":
		return curve{of("input"), math.Trunc}
	case "minecraft:round":
		return curve{of("input"), func(v float64) float64 { return math.Floor(v + 0.5) }}
	case "minecraft:sin":
		return curve{of("input"), math.Sin}
	case "minecraft:cos":
		return curve{of("input"), math.Cos}
	case "minecraft:sqrt":
		return curve{of("input"), math.Sqrt}
	case "minecraft:from_int":
		return fromInt{p.count(n.Field("input"))}
	case "minecraft:from_float":
		return fromFloat{p.number(n.Field("input"))}
	case "minecraft:conditional":
		var yes number
		p.under(n.Field("condition"), func() { yes = of("on_true") })
		return choice{[]choiceCase{{p.needed(n.Field("condition")), yes}}, or("on_false")}
	case "minecraft:number_dispatcher":
		c := choice{otherwise: or("default")}
		for _, one := range n.Field("cases").List() {
			var value number
			p.under(one.Field("condition"), func() { value = p.provider(one.Field("value"), folder, other) })
			c.cases = append(c.cases, choiceCase{p.needed(one.Field("condition")), value})
		}
		return c
	case "minecraft:weighted_list":
		var w weighted
		for _, one := range n.Field("distribution").List() {
			weight := one.Field("weight").IntOr(1)
			if weight < 0 {
				one.Failf("negative weight")
			}
			w.total += int(max(weight, 0))
			w.parts = append(w.parts, weightedPart{p.provider(one.Field("data"), folder, other), int(max(weight, 0))})
		}
		if w.total == 0 {
			n.Failf("want something with a weight")
			return constant(0)
		}
		return w
	case "minecraft:score":
		return p.scoreNumber(n, or("fallback"))
	case "minecraft:storage":
		name, path := n.Field("storage").Key(), p.path(n.Field("path"))
		return asked{or("fallback"), 1, func(*Context) (float64, bool) {
			root := p.server().Storage(name)
			if root == nil || path == nil {
				return 0, false
			}
			found := path.Find(root)
			if len(found) == 0 {
				return 0, false
			}
			return nbt.AsFloat64(found[0])
		}}
	case "minecraft:environment_attribute":
		name := n.Field("attribute").Key()
		return asked{constant(0), 1, func(x *Context) (float64, bool) {
			if x.World == nil {
				return 0, false
			}
			return amount(p.server().Attribute(x.World, x.place(), name))
		}}
	default:
		p.unknown(n, "number", kind)
		return constant(0)
	}
}

// path reads the way to values in NBT data, or returns nil.
func (p *parser) path(n datafile.Node) *command.Path {
	path, err := command.ParsePath(n.Text())
	if err != nil {
		n.Failf("%v", err)
	}
	return path
}

func (p *parser) scoreNumber(n datafile.Node, fallback number) number {
	objective, scale := n.Field("score").Text(), float32(n.Field("scale").FloatOr(1))
	target := n.Field("target")
	if target.IsObject() && strings.TrimPrefix(target.Field("type").Text(), "minecraft:") == "fixed" {
		name := target.Field("name").Text()
		return asked{fallback, scale, func(*Context) (float64, bool) {
			v, ok := p.server().ScoreOf(name, objective)
			return float64(v), ok
		}}
	}
	if target.IsObject() {
		target = target.Field("target")
	}
	who := p.entity(target)
	return asked{fallback, scale, func(x *Context) (float64, bool) {
		e := beingOf(who(x))
		if e == nil {
			return 0, false
		}
		v, ok := p.server().Score(e, objective)
		return float64(v), ok
	}}
}

// asked is a number that somebody else knows, or else the fallback.
type asked struct {
	fallback number
	scale    float32
	ask      func(*Context) (float64, bool)
}

func (n asked) whole(x *Context) int32 {
	if v, ok := n.ask(x); ok {
		return clampInt(math.Floor(v*float64(n.scale) + 0.5))
	}
	return n.fallback.whole(x)
}

func (n asked) real(x *Context) float32 {
	if v, ok := n.ask(x); ok {
		return float32(v) * n.scale
	}
	return n.fallback.real(x)
}

func clampInt(v float64) int32 {
	if math.IsNaN(v) {
		return 0
	}
	return int32(min(max(v, math.MinInt32), math.MaxInt32))
}

// keep turns a whole result into a number of the game. One that does not fit spoils what it is part of.
func (x *Context) keep(v int64, ok bool) int32 {
	if x.invalid = x.invalid || !ok || v != int64(int32(v)); !ok {
		return 0
	}
	return int32(v)
}

type folded struct {
	parts []number
	ints  func(a, b int64) int64
	reals func(a, b float32) float32
}

func (n folded) whole(x *Context) int32 {
	v := int64(n.parts[0].whole(x))
	for _, part := range n.parts[1:] {
		v = int64(x.keep(n.ints(v, int64(part.whole(x))), true))
	}
	return int32(v)
}

func (n folded) real(x *Context) float32 {
	v := n.parts[0].real(x)
	for _, part := range n.parts[1:] {
		v = n.reals(v, part.real(x))
	}
	return v
}

type pair struct {
	left, right number
	ints        func(a, b int64) (int64, bool)
	reals       func(a, b float32) float32
}

func (n pair) whole(x *Context) int32 {
	left, right := int64(n.left.whole(x)), int64(n.right.whole(x))
	return x.keep(n.ints(left, right))
}

func (n pair) real(x *Context) float32 {
	left, right := n.left.real(x), n.right.real(x)
	return n.reals(left, right)
}

func over(a, b int64) (int64, bool) {
	if b == 0 {
		return 0, false
	}
	return a / b, true
}

func floorDiv(a, b int64) (int64, bool) {
	q, ok := over(a, b)
	if ok && q*b != a && (a < 0) != (b < 0) {
		q--
	}
	return q, ok
}

func wholePower(a, b int64) (int64, bool) {
	if b < 0 {
		return 0, false
	}
	v := math.Pow(float64(a), float64(b))
	if math.Abs(v) > math.MaxInt32+1 {
		return 0, false
	}
	return int64(v), true
}

type curve struct {
	input number
	bend  func(float64) float64
}

func (n curve) whole(x *Context) int32  { return clampInt(math.Trunc(float64(n.real(x)))) }
func (n curve) real(x *Context) float32 { return float32(n.bend(float64(n.input.real(x)))) }

type length []number

func (n length) whole(x *Context) int32 { return round(n.real(x)) }

func (n length) real(x *Context) float32 {
	total := 0.0
	for _, part := range n {
		v := float64(part.real(x))
		total += v * v
	}
	return float32(math.Sqrt(total))
}

type fromInt struct{ input number }

func (n fromInt) whole(x *Context) int32  { return n.input.whole(x) }
func (n fromInt) real(x *Context) float32 { return float32(n.input.whole(x)) }

type fromFloat struct{ input number }

func (n fromFloat) whole(x *Context) int32  { return clampInt(math.Trunc(float64(n.input.real(x)))) }
func (n fromFloat) real(x *Context) float32 { return float32(n.whole(x)) }

type choiceCase struct {
	when  condition
	value number
}

type choice struct {
	cases     []choiceCase
	otherwise number
}

func (n choice) pick(x *Context) number {
	for _, c := range n.cases {
		if c.when(x) {
			return c.value
		}
	}
	return n.otherwise
}

func (n choice) whole(x *Context) int32  { return n.pick(x).whole(x) }
func (n choice) real(x *Context) float32 { return n.pick(x).real(x) }

type weightedPart struct {
	value  number
	weight int
}

type weighted struct {
	parts []weightedPart
	total int
}

func (n weighted) pick(x *Context) number {
	at := x.Rand.IntN(n.total)
	for _, part := range n.parts {
		if at -= part.weight; at < 0 {
			return part.value
		}
	}
	return constant(0)
}

func (n weighted) whole(x *Context) int32  { return n.pick(x).whole(x) }
func (n weighted) real(x *Context) float32 { return n.pick(x).real(x) }

// span is a range with ends that are rolled anew for every use.
type span struct{ least, most number }

func (p *parser) span(n datafile.Node, read func(datafile.Node) number) span {
	if !n.Present() {
		n.Failf("want a number or a range")
		return span{}
	}
	if n.IsNumber() || n.IsText() || n.Field("type").Present() {
		v := read(n)
		return span{v, v}
	}
	var s span
	if least := n.Field("min"); least.Present() {
		s.least = read(least)
	}
	if most := n.Field("max"); most.Present() {
		s.most = read(most)
	}
	return s
}

func (s span) hasWhole(x *Context, v int32) bool {
	return (s.least == nil || v >= s.least.whole(x)) && (s.most == nil || v <= s.most.whole(x))
}

func (s span) hasReal(x *Context, v float32) bool {
	return (s.least == nil || v >= s.least.real(x)) && (s.most == nil || v <= s.most.real(x))
}

// Provider reads a number of a datapack, whole or not.
func (t *Tables) Provider(n datafile.Node, whole bool) (func(*Context) int32, func(*Context) float32) {
	v := t.number
	if whole {
		v = t.count
	}
	x := v(n)
	return x.whole, x.real
}
