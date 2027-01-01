package feature

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// ints is one random number of a shape, such as the number of blocks of a vein.
type ints interface {
	draw(r random.Source) int32
	span() (low, high int32) // no number lies beyond
}

// floats is one random number of a shape, with no place to count.
type floats interface {
	draw(r random.Source) float32
}

// heights is one random height, which only an area can name.
type heights interface {
	draw(r random.Source, a *Area) int32
}

// clamp32 keeps a number between two others.
func clamp32(v, lo, hi float32) float32 { return min(max(v, lo), hi) }

// A constant is a number that never draws, so that it costs nothing.

type constInt struct{ value int32 }

func (c constInt) draw(random.Source) int32 { return c.value }

type constFloat struct{ value float32 }

func (c constFloat) draw(random.Source) float32 { return c.value }

// The providers of whole numbers.

type intUniform struct{ min, max int32 }

func (v intUniform) draw(r random.Source) int32 { return random.Between(r, v.min, v.max) }

type intBiased struct{ min, max int32 }

func (v intBiased) draw(r random.Source) int32 {
	return v.min + r.IntN(r.IntN(v.max-v.min+1)+1)
}

type intVeryBiased struct{ min, max int32 }

func (v intVeryBiased) draw(r random.Source) int32 {
	all := v.max - v.min + 1
	return v.min + r.IntN(r.IntN(r.IntN(all)+1)+1)
}

type intClamped struct {
	source   ints
	min, max int32
}

func (v intClamped) draw(r random.Source) int32 { return min(max(v.source.draw(r), v.min), v.max) }

type intNormal struct {
	mean, deviation float32
	min, max        int32
}

func (v intNormal) draw(r random.Source) int32 {
	drawn := v.mean + float32(float32(r.Gaussian())*v.deviation)
	return int32(clamp32(drawn, float32(v.min), float32(v.max)))
}

// intTrapezoid draws flat over the plateau and rises to either side of it.
type intTrapezoid struct{ min, max, plateau int32 }

func (v intTrapezoid) draw(r random.Source) int32 {
	all := v.max - v.min
	switch {
	case v.plateau == 0 && v.min == -v.max: // also from 0 to 0, which takes two numbers as the seagrass and the grass of the game show
		return r.IntN(v.max+1) - r.IntN(v.max+1)
	case v.plateau >= all:
		return v.min + r.IntN(all+1)
	default:
		side := (all - v.plateau) / 2
		long := all - side
		return v.min + r.IntN(long+1) + r.IntN(side+1)
	}
}

// The providers of numbers with no place to count.

type floatUniform struct{ min, max float32 }

func (v floatUniform) draw(r random.Source) float32 { return float32(r.Float()*(v.max-v.min)) + v.min }

type floatTrapezoid struct{ min, side, long float32 }

func (v floatTrapezoid) draw(r random.Source) float32 {
	return v.min + float32(r.Float()*v.long) + float32(r.Float()*v.side)
}

type floatNormal struct {
	mean, deviation, min, max float32
}

func (v floatNormal) draw(r random.Source) float32 {
	return clamp32(v.mean+float32(float32(r.Gaussian())*v.deviation), v.min, v.max)
}

// entry is one line of a weighted list.
type entry[T any] struct {
	data   T
	weight int32
}

// weighted is a list of shapes with the weight of each of them.
type weighted[T any] struct {
	entries []entry[T]
	sum     int32
}

// pick draws the number of one of them: the first entry the weight passes, or the last.
func (w weighted[T]) pick(r random.Source) int {
	if len(w.entries) == 0 {
		return 0
	}
	if w.sum <= 0 {
		return len(w.entries) - 1
	}
	k := r.IntN(w.sum)
	for i, e := range w.entries {
		if k < e.weight {
			return i
		}
		k -= e.weight
	}
	return len(w.entries) - 1
}

// anchor is a height that counts from the bottom, the top or the sea of a world, or from zero.
type anchor struct{ value, bottom, top, sea int32 }

// in turns the anchor into a height of an area.
func (a anchor) in(area *Area) int32 {
	return a.value + a.bottom*area.Bottom + a.top*area.Roof + a.sea*area.SeaLevel
}

// anchorKinds are the four forms of an anchor.
var anchorKinds = [...]string{"absolute", "above_bottom", "below_top", "relative_to_sea_level"}

// readAnchor reads a height of any of the four forms, or one that is a number alone.
func readAnchor(raw json.RawMessage) (anchor, error) {
	var plain int32
	if json.Unmarshal(raw, &plain) == nil && string(raw) != "null" {
		return anchor{value: plain}, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return anchor{}, fmt.Errorf("%.60s is no anchor", raw)
	}
	for i, kind := range anchorKinds {
		v, ok := fields[kind]
		if !ok {
			continue
		}
		var n int32
		if err := json.Unmarshal(v, &n); err != nil {
			return anchor{}, fmt.Errorf("the anchor %s: %w", kind, err)
		}
		if len(fields) > 1 {
			return anchor{}, fmt.Errorf("the anchor %s with more", kind)
		}
		return [...]anchor{{value: n}, {value: n, bottom: 1}, {value: -1 - n, top: 1}, {value: n, sea: 1}}[i], nil
	}
	return anchor{}, fmt.Errorf("%w: an anchor", ErrUnsupported)
}

// constHeight is a height of an anchor alone, so that it draws nothing.
type constHeight struct{ at anchor }

func (c constHeight) draw(_ random.Source, a *Area) int32 { return c.at.in(a) }

type heightUniform struct{ min, max anchor }

func (v heightUniform) draw(r random.Source, a *Area) int32 {
	lo, hi := v.min.in(a), v.max.in(a)
	if lo > hi {
		return lo
	}
	return random.Between(r, lo, hi)
}

// heightTrapezoid is flat over the plateau and rises to either side of it.
type heightTrapezoid struct {
	min, max anchor
	plateau  int32
}

func (v heightTrapezoid) draw(r random.Source, a *Area) int32 {
	lo, hi := v.min.in(a), v.max.in(a)
	all := hi - lo
	if lo > hi {
		return lo
	}
	if v.plateau >= all {
		return lo + r.IntN(all+1)
	}
	side := (all - v.plateau) / 2
	long := all - side
	return lo + r.IntN(long+1) + r.IntN(side+1)
}

type heightBiased struct {
	min, max anchor
	inner    int32
}

func (v heightBiased) draw(r random.Source, a *Area) int32 {
	lo, hi := v.min.in(a), v.max.in(a)
	all := hi - lo - v.inner + 1
	if all <= 0 {
		return lo
	}
	return lo + r.IntN(r.IntN(all)+v.inner)
}

type heightVeryBiased struct {
	min, max anchor
	inner    int32
}

func (v heightVeryBiased) draw(r random.Source, a *Area) int32 {
	lo, hi := v.min.in(a), v.max.in(a)
	inner := lo + v.inner
	if hi-inner+1 <= 0 {
		return lo
	}
	a1 := inner + r.IntN(hi-inner+1)
	b := lo + r.IntN(a1-1-lo+1)
	return lo + r.IntN(b-1+v.inner-lo+1)
}

// The providers of a list of shapes, each with the weight of its turn.

type intList struct{ weighted[ints] }

func (l intList) draw(r random.Source) int32 { return l.entries[l.pick(r)].data.draw(r) }

type floatList struct{ weighted[floats] }

func (l floatList) draw(r random.Source) float32 { return l.entries[l.pick(r)].data.draw(r) }

type heightList struct{ weighted[heights] }

func (l heightList) draw(r random.Source, a *Area) int32 { return l.entries[l.pick(r)].data.draw(r, a) }

// distribution reads a field as a list of shapes with the weight of each of them.
func distribution[T any](o *object, read func(json.RawMessage) (T, error)) (sum int32, entries []entry[T]) {
	for _, raw := range o.list("distribution") {
		d := open(raw, "")
		var e entry[T]
		if data, err := read(d.raw("data")); err != nil {
			d.fail(err)
		} else {
			e = entry[T]{data: data, weight: d.integer("weight", 1)}
		}
		if err := d.end(); err != nil {
			o.fail(err)
			continue
		}
		if e.weight < 0 {
			o.fail(weights(o))
		}
		entries = append(entries, e)
		sum += e.weight
	}
	if sum <= 0 {
		o.fail(weights(o))
	}
	return sum, entries
}

// readInts reads a number of any of the shapes, or one number alone.
func readInts(raw json.RawMessage) (ints, error) {
	var n int32
	if json.Unmarshal(raw, &n) == nil {
		o := &object{kind: "number"}
		o.within("it", n, n, largest)
		return constInt{n}, o.err
	}
	o := open(raw, "type")
	var v ints
	switch o.kind {
	case "uniform", "biased_to_bottom", "very_biased_to_bottom":
		lo, hi := o.integer("min_inclusive"), o.integer("max_inclusive")
		switch o.kind {
		case "biased_to_bottom":
			v = intBiased{lo, hi}
		case "very_biased_to_bottom":
			v = intVeryBiased{lo, hi}
		default:
			v = intUniform{lo, hi}
		}
	case "clamped":
		v = intClamped{source: o.ints("source"), min: o.integer("min_inclusive"), max: o.integer("max_inclusive")}
	case "weighted_list":
		sum, entries := distribution(o, readInts)
		v = intList{weighted[ints]{entries: entries, sum: sum}}
	case "clamped_normal":
		v = intNormal{mean: float32(o.number("mean")), deviation: float32(o.number("deviation")), min: o.integer("min_inclusive"), max: o.integer("max_inclusive")}
	case "trapezoid":
		v = intTrapezoid{min: o.integer("min"), max: o.integer("max"), plateau: o.integer("plateau", 0)}
	default:
		return nil, o.unknown("int provider")
	}
	if o.err == nil {
		low, high := v.span()
		if o.within("the number", low, high, largest); low > high {
			o.fail(fmt.Errorf("%s: nothing from %d to %d: %w", o.kind, low, high, ErrUnsupported))
		}
	}
	return v, o.end()
}

func (c constInt) span() (low, high int32)      { return c.value, c.value }
func (v intUniform) span() (low, high int32)    { return v.min, v.max }
func (v intBiased) span() (low, high int32)     { return v.min, v.max }
func (v intVeryBiased) span() (low, high int32) { return v.min, v.max }
func (v intClamped) span() (low, high int32)    { return v.min, v.max }
func (v intNormal) span() (low, high int32)     { return v.min, v.max }
func (v intTrapezoid) span() (low, high int32)  { return v.min, v.max }

func (v intList) span() (low, high int32) {
	low, high = math.MaxInt32, math.MinInt32
	for i := range v.entries {
		l, h := v.entries[i].data.span()
		low, high = min(low, l), max(high, h)
	}
	return low, high
}

// readFloats reads a number with no place to count of any of the shapes, or one number alone.
func readFloats(raw json.RawMessage) (floats, error) {
	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return constFloat{float32(n)}, nil
	}
	o := open(raw, "type")
	var v floats
	switch o.kind {
	case "uniform":
		v = floatUniform{min: float32(o.number("min_inclusive")), max: float32(o.number("max_exclusive"))}
	case "trapezoid":
		lo, hi, plateau := float32(o.number("min")), float32(o.number("max")), float32(o.number("plateau", 0))
		all := hi - lo
		side := (all - plateau) / 2
		v = floatTrapezoid{min: lo, side: side, long: all - side}
	case "clamped_normal":
		v = floatNormal{mean: float32(o.number("mean")), deviation: float32(o.number("deviation")), min: float32(o.number("min")), max: float32(o.number("max"))}
	default:
		return nil, o.unknown("float provider")
	}
	if u, ok := v.(floatUniform); ok && u.min > u.max {
		o.fail(fmt.Errorf("%s: nothing from %v to %v: %w", o.kind, u.min, u.max, ErrUnsupported))
	}
	return v, o.end()
}

// readHeights reads a height of any of the shapes, or an anchor alone.
func readHeights(raw json.RawMessage) (heights, error) {
	if len(raw) > 0 && raw[0] == '{' {
		var keys map[string]json.RawMessage
		if json.Unmarshal(raw, &keys) == nil {
			for _, kind := range anchorKinds {
				if _, ok := keys[kind]; ok {
					at, err := readAnchor(raw)
					return constHeight{at}, err
				}
			}
		}
	}
	o := open(raw, "type")
	var v heights
	switch o.kind {
	case "uniform":
		v = heightUniform{min: o.anchor("min_inclusive"), max: o.anchor("max_inclusive")}
	case "trapezoid":
		v = heightTrapezoid{min: o.anchor("min_inclusive"), max: o.anchor("max_inclusive"), plateau: o.integer("plateau", 0)}
	case "biased_to_bottom":
		v = heightBiased{min: o.anchor("min_inclusive"), max: o.anchor("max_inclusive"), inner: o.integer("inner", 1)}
	case "very_biased_to_bottom":
		v = heightVeryBiased{min: o.anchor("min_inclusive"), max: o.anchor("max_inclusive"), inner: o.integer("inner", 1)}
	case "weighted_list":
		sum, entries := distribution(o, readHeights)
		v = heightList{weighted[heights]{entries: entries, sum: sum}}
	default:
		return nil, o.unknown("height provider")
	}
	return v, o.end()
}

// The methods below take a field of one shape. A value after the name stands for a missing field.

func (o *object) ints(name string, usual ...int32) ints {
	if len(usual) > 0 && !o.has(name) {
		return constInt{usual[0]}
	}
	raw := o.raw(name)
	if o.err != nil {
		return nil
	}
	v, err := readInts(raw)
	o.fail(err)
	return v
}

func (o *object) floats(name string, usual ...float32) floats {
	if len(usual) > 0 && !o.has(name) {
		return constFloat{usual[0]}
	}
	raw := o.raw(name)
	if o.err != nil {
		return nil
	}
	v, err := readFloats(raw)
	o.fail(err)
	return v
}

func (o *object) heights(name string) heights {
	raw := o.raw(name)
	if o.err != nil {
		return nil
	}
	v, err := readHeights(raw)
	o.fail(err)
	return v
}

func (o *object) anchor(name string) anchor {
	at, err := readAnchor(o.raw(name))
	o.fail(err)
	return at
}
