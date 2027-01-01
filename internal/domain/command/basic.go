package command

import (
	"math"
	"strconv"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// number is an argument with optional bounds. T is also the type of its value.
type number[T int32 | float32 | float64] struct {
	name     string
	min, max *T
}

// Int accepts whole numbers. The bounds are optional: none, the smallest, or both.
func Int(bounds ...int32) Type { return bounded("integer", bounds) }

func Float(bounds ...float32) Type { return bounded("float", bounds) }

func Double(bounds ...float64) Type { return bounded("double", bounds) }

func bounded[T int32 | float32 | float64](name string, bounds []T) Type {
	n := number[T]{name: name}
	if len(bounds) > 0 {
		n.min = &bounds[0]
	}
	if len(bounds) > 1 {
		n.max = &bounds[1]
	}
	return n
}

func (n number[T]) Spec() Spec {
	return Spec{Type: key.MC(n.name), Min: widen(n.min), Max: widen(n.max)}
}

func widen[T int32 | float32 | float64](v *T) *float64 {
	if v == nil {
		return nil
	}
	f := float64(*v)
	return &f
}

func (n number[T]) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	v, failure := readNumber[T](r)
	if failure != nil {
		return nil, failure
	}
	if n.min != nil && v < *n.min {
		return nil, r.failAt(start, "argument."+n.name+".low", *n.min, v)
	}
	if n.max != nil && v > *n.max {
		return nil, r.failAt(start, "argument."+n.name+".big", *n.max, v)
	}
	return v, nil
}

func (number[T]) suggest(*Completion) {}

func readNumber[T int32 | float32 | float64](r *Reader) (T, *Error) {
	var (
		v    T
		name string
		err  error
	)
	start := r.pos
	word := r.while(inNumber)
	switch p := any(&v).(type) {
	case *int32:
		var i int64
		i, err = strconv.ParseInt(word, 10, 32)
		*p, name = int32(i), "int"
	case *float32:
		var f float64
		f, err = parseFloat(word, 32)
		*p, name = float32(f), "float"
	case *float64:
		*p, err = parseFloat(word, 64)
		name = "double"
	}
	switch {
	case word == "":
		return 0, r.fail("parsing." + name + ".expected")
	case err != nil:
		return 0, r.failAt(start, "parsing."+name+".invalid", word)
	}
	return v, nil
}

// parseFloat turns numbers that are too large into infinity, as Java does.
func parseFloat(s string, bits int) (float64, error) {
	f, err := strconv.ParseFloat(s, bits)
	if math.IsInf(f, 0) {
		return f, nil
	}
	return f, err
}

type boolean struct{}

func Bool() Type { return boolean{} }

func (boolean) Spec() Spec { return Spec{Type: "minecraft:bool"} }

func (boolean) parse(r *Reader, _ Source) (any, *Error) {
	return readBool(r)
}

func readBool(r *Reader) (bool, *Error) {
	start := r.pos
	word, failure := r.text()
	switch {
	case failure != nil:
		return false, failure
	case word == "":
		return false, r.fail("parsing.bool.expected")
	case word != "true" && word != "false":
		return false, r.failAt(start, "parsing.bool.invalid", word)
	}
	return word == "true", nil
}

func (boolean) suggest(c *Completion) { c.Words("true", "false") }

// AnyTime is the bound of Time that allows negative times.
const AnyTime = math.MinInt32

type ticks struct {
	min  int32
	cuts bool
}

// Time accepts a number of ticks with an optional unit: d, s or t.
func Time(min int32) Type { return ticks{min: min} }

// CutTime is Time that makes the longest time of one that is longer.
func CutTime(min int32) Type { return ticks{min: min, cuts: true} }

func (t ticks) Spec() Spec {
	if t.min == AnyTime {
		return Spec{Type: "minecraft:time"}
	}
	return Spec{Type: "minecraft:time", Min: widen(&t.min)}
}

var ticksPerUnit = map[string]float64{"": 1, "t": 1, "s": 20, "d": 24000}

func (t ticks) parse(r *Reader, _ Source) (any, *Error) {
	read := readNumber[float64]
	if t.cuts { // the versions that do so read a number of less precision
		read = func(r *Reader) (float64, *Error) {
			f, failure := readNumber[float32](r)
			return float64(f), failure
		}
	}
	amount, failure := read(r)
	if failure != nil {
		return nil, failure
	}
	unit, ok := ticksPerUnit[r.word()]
	if !ok {
		return nil, r.fail("argument.time.invalid_unit")
	}
	total := int64(min(max(math.Floor(amount*unit+0.5), math.MinInt64), 1<<62))
	switch {
	case total < int64(t.min):
		return nil, r.fail("argument.time.tick_count_too_low", t.min, total)
	case total > math.MaxInt32 && t.cuts:
		return int32(math.MaxInt32), nil
	case total > math.MaxInt32:
		return nil, r.fail("argument.time.tick_count_too_high", int32(math.MaxInt32), total)
	}
	return int32(total), nil
}

func (ticks) suggest(c *Completion) {
	r := Reader{line: c.Line, pos: c.start}
	if _, failure := readNumber[float64](&r); failure == nil {
		c.words(r.pos, "d", "s", "t")
	}
}

type plain struct{ greedy bool }

// Name accepts one word without quotes, Rest everything up to the end of the line.
func Name() Type { return plain{} }
func Rest() Type { return plain{greedy: true} }

func (p plain) Spec() Spec {
	if p.greedy {
		return Spec{Type: "minecraft:greedy_string"}
	}
	return Spec{Type: "minecraft:word"}
}

func (p plain) parse(r *Reader, _ Source) (any, *Error) {
	if !p.greedy {
		return r.word(), nil
	}
	s := r.rest()
	r.pos = len(r.line)
	return s, nil
}

func (plain) suggest(*Completion) {}

type choice struct {
	name   key.Key
	values []string
	key    string
	reset  bool // failures point to the start of the word
}

// GameModes accepts a game mode by name. The value is its number.
func GameModes() Type {
	return choice{name: "minecraft:gamemode", values: gameModes, key: "argument.gamemode.invalid"}
}

// Anchors accepts the part of an entity that directions are measured from. The value is 0 for feet and 1 for eyes.
func Anchors() Type {
	return choice{name: "minecraft:entity_anchor", values: []string{"feet", "eyes"}, key: "argument.anchor.invalid", reset: true}
}

// SwingAnimations accepts how an arm moves. The value is the number of the wire.
func SwingAnimations() Type {
	return choice{name: "minecraft:swing_animation", values: []string{"none", "whack", "stab"}, key: "argument.swing_animation.invalid"}
}

var gameModes = registry.GameModes[:]

// GameModeName is the name of a game mode in commands and translation keys.
func GameModeName(mode uint8) string {
	if int(mode) < len(gameModes) {
		return gameModes[mode]
	}
	return gameModes[0]
}

func (e choice) Spec() Spec { return Spec{Type: e.name} }

func (e choice) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	word := r.word()
	for i, v := range e.values {
		if v == word {
			return uint8(i), nil
		}
	}
	at := r.pos
	if e.reset {
		at = start
	}
	return nil, r.failAt(at, e.key, word)
}

func (e choice) suggest(c *Completion) { c.Words(e.values...) }

const maxMessage = 256

// Message is free text with the selectors that were found in it.
type Message struct {
	Text      string
	Selectors []Mention
}

// Mention is a selector at Text[Start:End].
type Mention struct {
	Start, End int
	Who        *Selector
}

type message struct{ data *registry.Data }

// Messages accepts text for other players. Selectors in it are replaced by names for sources that may use them.
func Messages(d *registry.Data) Type { return message{d} }

func (message) Spec() Spec { return Spec{Type: "minecraft:message"} }

func (m message) parse(r *Reader, src Source) (any, *Error) {
	out := Message{Text: r.rest()}
	if n := text.Units(out.Text); n > maxMessage {
		return nil, &Error{Key: "argument.message.too_long", Args: []any{n, maxMessage}, Line: r.line, At: -1}
	}
	base := r.pos
	for maySelect(src) && r.more() {
		if r.peek() != '@' {
			r.pos++
			continue
		}
		start := r.pos
		who, failure := readSelector(r, m.data)
		switch {
		case failure == nil:
			out.Selectors = append(out.Selectors, Mention{start - base, r.pos - base, who})
		case failure.Key == "argument.entity.selector.missing" || failure.Key == "argument.entity.selector.unknown":
			r.pos = start + 1
		default:
			return nil, failure
		}
	}
	r.pos = len(r.line)
	return out, nil
}

func (message) suggest(*Completion) {}
