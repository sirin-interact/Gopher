package loot

import (
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Folders of numbers that others may name, since 26.3.
const (
	intFolder   = "context_int_provider"
	floatFolder = "context_float_provider"
)

// wholeNumbers is the first protocol in which whole numbers are a kind of their own, that drops what is behind the point.
const wholeNumbers = 777

// count reads a number that has to be whole, number any other one.
func (p *parser) count(n datafile.Node) number  { return settled(p.whole(n)) }
func (p *parser) number(n datafile.Node) number { return settled(p.fraction(n)) }

// whole and fraction read parts of numbers, whose mistakes spoil the whole. They look for a named one in different folders first.
func (p *parser) whole(n datafile.Node) number    { return p.provider(n, intFolder, floatFolder) }
func (p *parser) fraction(n datafile.Node) number { return p.provider(n, floatFolder, intFolder) }

func (p *parser) cuts(folder string) bool {
	return folder == intFolder && p.items.Data.Version.Protocol >= wholeNumbers
}

func (p *parser) numberOr(n datafile.Node, fallback float64) number {
	if !n.Present() {
		return constant(fallback)
	}
	return p.number(n)
}

func (p *parser) provider(n datafile.Node, folder, other string) number {
	if n.IsNumber() {
		return p.literal(n, folder)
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
		if !n.Field("inputs", "summands").Present() {
			n.Failf("want inputs")
		}
		return inputs()
	}
	kind := "minecraft:uniform" // of an object that says no type, as many datapacks have it
	if t := n.Field("type"); t.Present() || !n.Field("min").Present() || !n.Field("max").Present() {
		kind = t.Name()
	}
	if p.within == "" && p.missing(folder, kind) {
		p.unknown(n, "number", kind)
		return constant(0)
	}
	switch kind {
	case "minecraft:constant":
		return p.literal(n.Field("value"), folder)
	case "minecraft:uniform":
		if least := n.Field("min_inclusive"); least.Present() { // as sounds and particles have it
			return uniform{constant(least.Float()), constant(n.Field("max_exclusive", "max_inclusive").Float())}
		}
		return uniform{of("min"), of("max")}
	case "minecraft:binomial":
		return binomial{p.whole(n.Field("n")), p.fraction(n.Field("p"))}
	case "minecraft:enchantment_level":
		p.need(n, "enchantment_level")
		return byLevel{readLevelValue(n.Field("amount"))}
	case "minecraft:sum":
		return sum(inputs())
	case "minecraft:add":
		return folded{some(), 0, 0, func(a, b int64) int64 { return a + b }, func(a, b float32) float32 { return a + b }}
	case "minecraft:mul":
		return folded{some(), 1, 1, func(a, b int64) int64 { return a * b }, func(a, b float32) float32 { return a * b }}
	case "minecraft:min":
		return folded{some(), math.MaxInt32, math.MaxFloat32, func(a, b int64) int64 { return min(a, b) }, func(a, b float32) float32 { return min(a, b) }}
	case "minecraft:max":
		return folded{some(), math.MinInt32, -math.MaxFloat32, func(a, b int64) int64 { return max(a, b) }, func(a, b float32) float32 { return max(a, b) }}
	case "minecraft:avg":
		return mean(some())
	case "minecraft:length":
		return length(some())
	case "minecraft:sub":
		return pair{of("left"), of("right"), func(a, b int64) (int64, string) { return a - b, "" }, func(a, b float32) float32 { return a - b }}
	case "minecraft:div":
		return pair{of("left"), of("right"), over, func(a, b float32) float32 { return a / b }}
	case "minecraft:mod":
		return pair{of("left"), of("right"), func(a, b int64) (int64, string) {
			if b == 0 {
				return 0, byZero
			}
			return a % b, ""
		}, func(a, b float32) float32 { return float32(math.Mod(float64(a), float64(b))) }}
	case "minecraft:floor_div":
		return pair{of("left"), of("right"), floorDiv, func(a, b float32) float32 { return float32(math.Floor(float64(a / b))) }}
	case "minecraft:floor_mod":
		return pair{of("left"), of("right"), func(a, b int64) (int64, string) {
			q, wrong := floorDiv(a, b)
			return a - q*b, wrong
		}, func(a, b float32) float32 { return a - b*float32(math.Floor(float64(a/b))) }}
	case "minecraft:pow":
		return pair{of("base"), of("exponent"), wholePower, realPower}
	case "minecraft:abs":
		return pair{of("input"), constant(0), func(a, _ int64) (int64, string) {
			if a == math.MinInt32 {
				return 0, "Overflow to represent absolute value of Integer.MIN_VALUE"
			}
			return max(a, -a), ""
		}, func(a, _ float32) float32 { return max(a, -a) }}
	case "minecraft:negate":
		return pair{of("input"), constant(0), func(a, _ int64) (int64, string) { return -a, "" }, func(a, _ float32) float32 { return -a }}
	case "minecraft:ceil": // like round, it goes through a whole number
		return curve{of("input"), func(v float64) float64 { return float64(clampInt(math.Ceil(v))) }}
	case "minecraft:floor":
		return curve{of("input"), math.Floor}
	case "minecraft:truncate":
		return curve{of("input"), math.Trunc}
	case "minecraft:round":
		return curve{of("input"), func(v float64) float64 { return float64(round(v)) }}
	case "minecraft:sin":
		return curve{of("input"), p.wave(false)}
	case "minecraft:cos":
		return curve{of("input"), p.wave(true)}
	case "minecraft:sqrt":
		return curve{of("input"), math.Sqrt}
	case "minecraft:from_int":
		return fromInt{p.whole(n.Field("input"))}
	case "minecraft:from_float":
		return fromFloat{p.fraction(n.Field("input"))}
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
		return p.scoreNumber(n, or("fallback"), folder)
	case "minecraft:storage":
		name, path := n.Field("storage").Key(), p.path(n.Field("path"))
		return stored{or("fallback"), func() any {
			root := p.server().Storage(name)
			if root == nil || path == nil {
				return nil
			}
			found := path.Find(root)
			if len(found) != 1 {
				return nil
			}
			return found[0]
		}}
	case "minecraft:environment_attribute":
		name := n.Field("attribute").Key()
		if ambience.Switch(p.items.Data.Version.Protocol, name) {
			n.Failf("%s cannot be converted to a float", name)
		}
		return asked{constant(0), 1, false, func(x *Context) (float64, bool) {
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

// missing reports whether the game has no such kind among its whole numbers, or among the others.
func (p *parser) missing(folder, kind string) bool {
	kinds := p.items.Data.Reg[key.MC(folder+"_type")]
	return kinds != nil && kinds.ID(key.Key(kind)) == registry.None
}

// literal is a number as the file has it.
func (p *parser) literal(n datafile.Node, folder string) number {
	v := constant(n.Float())
	if p.cuts(folder) {
		return literal{v, cut(n.NBT())}
	}
	return v
}

type literal struct {
	constant
	cut int32
}

func (n literal) whole(*Context) int32 { return n.cut }

// cut makes a whole number of one in NBT data, the way Java does. It drops what is behind the point.
func cut(v any) int32 {
	switch v := v.(type) {
	case float32:
		return clampInt(math.Trunc(float64(v)))
	case float64:
		return clampInt(math.Trunc(v))
	}
	n, _ := nbt.AsInt64(v)
	return int32(n)
}

// path reads the way to values in NBT data, or returns nil.
func (p *parser) path(n datafile.Node) *command.Path {
	path, err := command.ParsePath(n.Text())
	if err != nil {
		n.Failf("%v", err)
	}
	return path
}

func (p *parser) scoreNumber(n datafile.Node, fallback number, folder string) number {
	objective, scale := n.Field("score").Text(), float32(n.Field("scale").FloatOr(1))
	target := n.Field("target")
	if target.IsObject() && strings.TrimPrefix(target.Field("type").Text(), "minecraft:") == "fixed" {
		name := target.Field("name").Text()
		return asked{fallback, scale, p.cuts(folder), func(*Context) (float64, bool) {
			v, ok := p.server().ScoreOf(name, objective)
			return float64(v), ok
		}}
	}
	if target.IsObject() {
		target = target.Field("target")
	}
	who := p.entity(target)
	return asked{fallback, scale, p.cuts(folder), func(x *Context) (float64, bool) {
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
	plain    bool // a whole number is not scaled
	ask      func(*Context) (float64, bool)
}

func (n asked) whole(x *Context) int32 {
	v, ok := n.ask(x)
	switch {
	case !ok:
		return n.fallback.whole(x)
	case n.plain:
		return round(v)
	}
	return round(v * float64(n.scale))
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

// stored is a number in the data of commands, or else the fallback.
type stored struct {
	fallback number
	find     func() any
}

func (n stored) whole(x *Context) int32 {
	v := n.find()
	if _, ok := nbt.AsFloat64(v); !ok {
		return n.fallback.whole(x)
	}
	return cut(v)
}

func (n stored) real(x *Context) float32 {
	v, ok := nbt.AsFloat64(n.find())
	if !ok {
		return n.fallback.real(x)
	}
	return float32(v)
}

// These are the reasons why a whole number cannot be worked out, in the words of Java.
const (
	byZero   = "/ by zero"
	overflow = "integer overflow"
)

// spoil notes why the present number cannot be worked out. The first reason counts.
func (x *Context) spoil(reason string) int32 {
	if x.wrong == "" {
		x.wrong = reason
	}
	return 0
}

// fit turns the result of a long calculation into a whole number.
func (x *Context) fit(v int64) int32 {
	if v != int64(int32(v)) {
		return x.unsafe(strconv.FormatInt(v, 10))
	}
	return int32(v)
}

func (x *Context) unsafe(v string) int32 {
	return x.spoil("Value " + v + " can't be safely converted to int")
}

func endless(v float32) bool { return math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) }

// sure is a number that is 0 when it cannot be worked out, so what asks for it goes on.
type sure struct{ number }

func settled(n number) number {
	switch n.(type) {
	case constant, literal:
		return n
	}
	return sure{n}
}

func (n sure) whole(x *Context) int32 {
	v, _ := try(x, n.number.whole)
	return v
}

func (n sure) real(x *Context) float32 {
	v, _ := try(x, n.number.real)
	return v
}

// try works out a number, or returns 0 and why that is not possible.
func try[T int32 | float32](x *Context, roll func(*Context) T) (T, error) {
	before := x.wrong
	x.wrong = ""
	v := roll(x)
	if f := float32(v); endless(f) {
		x.spoil(nbt.Decimal(float64(f), 32))
	}
	wrong := x.wrong
	if x.wrong = before; wrong != "" {
		return 0, errors.New(wrong)
	}
	return v, nil
}

// folded goes through its parts from a start that changes nothing. Whole numbers only have to fit in the end.
type folded struct {
	parts     []number
	start     int64
	realStart float32
	ints      func(a, b int64) int64
	reals     func(a, b float32) float32
}

func (n folded) whole(x *Context) int32 {
	v := n.start
	for _, part := range n.parts {
		v = n.ints(v, int64(part.whole(x)))
	}
	return x.fit(v)
}

func (n folded) real(x *Context) float32 {
	v := n.realStart
	for _, part := range n.parts {
		v = n.reals(v, part.real(x))
	}
	return v
}

type mean []number

func (n mean) whole(x *Context) int32 {
	total := int64(0)
	for _, part := range n {
		total += int64(part.whole(x))
	}
	if len(n) == 0 {
		return x.spoil(byZero)
	}
	return x.fit(total / int64(len(n)))
}

func (n mean) real(x *Context) float32 { return sum(n).real(x) / float32(len(n)) }

type pair struct {
	left, right number
	ints        func(a, b int64) (v int64, wrong string)
	reals       func(a, b float32) float32
}

func (n pair) whole(x *Context) int32 {
	left, right := int64(n.left.whole(x)), int64(n.right.whole(x))
	v, wrong := n.ints(left, right)
	if wrong == "" && v != int64(int32(v)) {
		wrong = overflow
	}
	if wrong != "" {
		return x.spoil(wrong)
	}
	return int32(v)
}

func (n pair) real(x *Context) float32 {
	left, right := n.left.real(x), n.right.real(x)
	return n.reals(left, right)
}

func over(a, b int64) (int64, string) {
	if b == 0 {
		return 0, byZero
	}
	return a / b, ""
}

func floorDiv(a, b int64) (int64, string) {
	q, wrong := over(a, b)
	if wrong == "" && q*b != a && (a < 0) != (b < 0) {
		q--
	}
	return q, wrong
}

func wholePower(a, b int64) (int64, string) {
	switch {
	case b < 0:
		return 0, "negative exponent"
	case a == 0 && b == 0:
		return 0, "Result of 0 to the power of 0 is undefined"
	}
	v := math.Pow(float64(a), float64(b))
	if math.Abs(v) > math.MaxInt32+1 {
		return 0, overflow
	}
	return int64(v), ""
}

func realPower(a, b float32) float32 {
	if a == 0 && b == 0 || b != b || max(a, -a) == 1 && endless(b) {
		return float32(math.NaN())
	}
	return float32(math.Pow(float64(a), float64(b)))
}

// circle is how many steps a whole turn has in the table that the game looks sines up in.
const circle = 1 << 16

// nearestStep is the first protocol that takes the step next to an angle. Before, it is the last one that the angle has reached.
const nearestStep = 779

// wave is the sine or the cosine as the game has it.
func (p *parser) wave(cosine bool) func(float64) float64 {
	const steps float64 = circle / (2 * math.Pi)
	nearest := p.items.Data.Version.Protocol >= nearestStep
	return func(v float64) float64 {
		at := v * steps
		if cosine && nearest {
			at = math.Abs(at)
		}
		if cosine {
			at += circle / 4
		}
		if nearest {
			at = math.Floor(at + 0.5)
		}
		step := command.Whole(at) & (circle - 1)
		if nearest && step%(circle/2) == 0 {
			return 0
		}
		return math.Sin(float64(step) * math.Pi * 2 / circle)
	}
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
	total := float32(0)
	for _, part := range n {
		v := part.real(x)
		total += v * v
	}
	return float32(math.Sqrt(float64(total)))
}

type fromInt struct{ input number }

func (n fromInt) whole(x *Context) int32  { return n.input.whole(x) }
func (n fromInt) real(x *Context) float32 { return float32(n.input.whole(x)) }

type fromFloat struct{ input number }

func (n fromFloat) real(x *Context) float32 { return float32(n.whole(x)) }

func (n fromFloat) whole(x *Context) int32 {
	v := n.input.real(x)
	switch {
	case endless(v):
		return x.unsafe(nbt.Decimal(float64(v), 32))
	case v >= math.MaxInt64:
		return x.fit(math.MaxInt64)
	case v <= math.MinInt64:
		return x.fit(math.MinInt64)
	}
	return x.fit(int64(v))
}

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
