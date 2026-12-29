package loot

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
)

// number is a value that is rolled anew for every use. Whole numbers are rolled differently from fractions.
type number interface {
	whole(*Context) int32
	real(*Context) float32
}

type constant float64

func (n constant) whole(*Context) int32  { return round(n) }
func (n constant) real(*Context) float32 { return float32(n) }

type uniform struct{ least, most number }

func (n uniform) whole(x *Context) int32 {
	least, most := n.least.whole(x), n.most.whole(x)
	if least >= most {
		return least
	}
	return least + int32(x.Rand.IntN(int(most)-int(least)+1))
}

func (n uniform) real(x *Context) float32 {
	least, most := n.least.real(x), n.most.real(x)
	if least >= most {
		return least
	}
	return least + x.Rand.Float32()*(most-least)
}

const maxTrials = 1 << 12

type binomial struct{ trials, chance number }

func (n binomial) whole(x *Context) int32 {
	hits, chance := int32(0), n.chance.real(x)
	trials := min(max(n.trials.whole(x), 0), maxTrials)
	if x.effort > maxEffort {
		return 0
	}
	x.effort += int(trials)
	for range trials {
		if x.Rand.Float32() < chance {
			hits++
		}
	}
	return hits
}

func (n binomial) real(x *Context) float32 { return float32(n.whole(x)) }

type sum []number

func (n sum) whole(x *Context) int32 { return round(n.real(x)) }

func (n sum) real(x *Context) float32 {
	total := float32(0)
	for _, part := range n {
		total += part.real(x)
	}
	return total
}

// added is a sum whose steps are whole, too, when the result has to be. It has to fit then. That is how it is since 26.3.
type added struct{ sum }

func (n added) whole(x *Context) int32 {
	total := int64(0)
	for _, part := range n.sum {
		total += int64(part.whole(x))
	}
	x.invalid = x.invalid || total != int64(int32(total))
	return round(float64(total))
}

func round[T ~float32 | ~float64](v T) int32 {
	f := math.Floor(float64(v) + 0.5)
	if math.IsNaN(f) {
		return 0
	}
	return int32(min(max(f, math.MinInt32), math.MaxInt32))
}

func readNumber(n datafile.Node) number {
	if n.IsNumber() {
		return constant(n.Float())
	}
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:constant":
		return constant(n.Field("value").Float())
	case "minecraft:uniform":
		return uniform{readNumber(n.Field("min", "min_inclusive")), readNumber(n.Field("max", "max_exclusive"))}
	case "minecraft:binomial":
		return binomial{readNumber(n.Field("n")), readNumber(n.Field("p"))}
	case "minecraft:enchantment_level":
		return byLevel{readLevelValue(n.Field("amount"))}
	case "minecraft:sum", "minecraft:add":
		var parts sum
		for _, part := range n.Field("inputs", "summands").List() {
			parts = append(parts, readNumber(part))
		}
		if kind == "minecraft:add" {
			if len(parts) == 0 {
				n.Field("inputs").Failf("want at least one number")
			}
			return added{parts}
		}
		return parts
	default:
		n.Failf("unknown number %q", kind)
		return constant(0)
	}
}

// perLevel grows with the level of an enchantment.
type perLevel struct{ base, step float32 }

func (p perLevel) at(level int32) float32 { return p.base + p.step*float32(level-1) }

func readPerLevel(n datafile.Node) perLevel {
	if n.IsNumber() {
		return perLevel{base: float32(n.Float())}
	}
	if kind := n.Field("type").Name(); kind != "minecraft:linear" {
		n.Failf("unknown level value %q", kind)
		return perLevel{}
	}
	return perLevel{float32(n.Field("base").Float()), float32(n.Field("per_level_above_first").Float())}
}

// levelValue is a number that depends on the level of an enchantment.
type levelValue func(level int32) float32

type byLevel struct{ value levelValue }

func (n byLevel) whole(x *Context) int32  { return round(n.real(x)) }
func (n byLevel) real(x *Context) float32 { return n.value(x.level) }

func readLevelValue(n datafile.Node) levelValue {
	if n.IsNumber() {
		v := float32(n.Float())
		return func(int32) float32 { return v }
	}
	of := func(name string) levelValue { return readLevelValue(n.Field(name)) }
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:linear":
		return readPerLevel(n).at
	case "minecraft:levels_squared":
		added := float32(n.Field("added").Float())
		return func(level int32) float32 { return float32(level*level) + added }
	case "minecraft:fraction":
		above, below := of("numerator"), of("denominator")
		return func(level int32) float32 {
			if by := below(level); by != 0 {
				return above(level) / by
			}
			return 0
		}
	case "minecraft:clamped":
		value, least, most := of("value"), float32(n.Field("min").Float()), float32(n.Field("max").Float())
		return func(level int32) float32 { return min(max(value(level), least), most) }
	case "minecraft:exponent":
		base, power := of("base"), of("power")
		return func(level int32) float32 { return float32(math.Pow(float64(base(level)), float64(power(level)))) }
	case "minecraft:lookup":
		var values []float32
		for _, v := range n.Field("values").List() {
			values = append(values, float32(v.Float()))
		}
		fallback := of("fallback")
		return func(level int32) float32 {
			if level >= 1 && int(level) <= len(values) {
				return values[level-1]
			}
			return fallback(level)
		}
	default:
		n.Failf("unknown level value %q", kind)
		return func(int32) float32 { return 0 }
	}
}

// bounds is a range where a missing end is open.
type bounds struct {
	least, most       float64
	hasLeast, hasMost bool
}

func (b bounds) has(v float64) bool {
	return (!b.hasLeast || v >= b.least) && (!b.hasMost || v <= b.most)
}

func readBounds(n datafile.Node) bounds {
	if n.IsNumber() {
		v := n.Float()
		return bounds{v, v, true, true}
	}
	if n.Present() && !n.IsObject() {
		n.Failf("want a number or a range")
	}
	least, most := n.Field("min"), n.Field("max")
	return bounds{least.FloatOr(0), most.FloatOr(0), least.Present(), most.Present()}
}
