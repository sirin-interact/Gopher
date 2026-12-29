package command

import (
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// simple is an argument type that needs nothing but its reader. expect may be nil.
type simple struct {
	spec   Spec
	read   func(*Reader) (any, *Error)
	expect func(*Completion)
}

func (t simple) Spec() Spec                              { return t.spec }
func (t simple) parse(r *Reader, _ Source) (any, *Error) { return t.read(r) }

func (t simple) suggest(c *Completion) {
	if t.expect != nil {
		t.expect(c)
	}
}

// IntRange accepts 5, 5.., ..5 or 1..5. The value is a Bounds[int32], that of FloatRange a Bounds[float64].
func IntRange() Type   { return ranged[int32]("minecraft:int_range") }
func FloatRange() Type { return ranged[float64]("minecraft:float_range") }

func ranged[T int32 | float64](name key.Key) Type {
	return simple{spec: Spec{Type: name}, read: func(r *Reader) (any, *Error) {
		b, failure := readBounds[T](r, false)
		return b, failure
	}}
}

// Axes is a set of axes: 1 is x, 2 is y and 4 is z.
type Axes uint8

func Swizzle() Type {
	return simple{spec: Spec{Type: "minecraft:swizzle"}, read: func(r *Reader) (any, *Error) {
		var set Axes
		for r.more() && r.peek() != ' ' {
			c := r.peek()
			if c < 'x' || c > 'z' || set&(1<<(c-'x')) != 0 {
				return nil, r.fail("arguments.swizzle.invalid")
			}
			set |= 1 << (c - 'x')
			r.pos++
		}
		return set, nil
	}}
}

// HexColor accepts three or six digits. The value is RGB as int32.
func HexColor() Type {
	return simple{spec: Spec{Type: "minecraft:hex_color"}, read: func(r *Reader) (any, *Error) {
		start := r.pos
		word := r.word()
		digits := word
		if len(word) == 3 {
			digits = string([]byte{word[0], word[0], word[1], word[1], word[2], word[2]})
		}
		n, err := strconv.ParseUint(digits, 16, 32)
		if err != nil || len(digits) != 6 {
			return nil, r.failAt(start, "argument.hexcolor.invalid", word)
		}
		return int32(n), nil
	}}
}

// Dimensions accepts the name of a dimension without checking it. The value is a key.Key.
func Dimensions(names func() []key.Key) Type {
	return simple{Spec{Type: "minecraft:dimension"}, func(r *Reader) (any, *Error) {
		k, failure := readKey(r)
		return k, failure
	}, func(c *Completion) { c.Keys(names()) }}
}

// Heightmaps accepts the name of a height map. The value is its index in HeightmapNames.
func Heightmaps() Type {
	return choice{name: "minecraft:heightmap", values: HeightmapNames, key: "argument.enum.invalid", reset: true}
}

var HeightmapNames = []string{"world_surface", "ocean_floor", "motion_blocking", "motion_blocking_no_leaves"}

// Whole turns a number into a whole one the way Java does: too large ones become the largest, and what is no number 0.
func Whole(v float64) int64 {
	switch {
	case math.IsNaN(v):
		return 0
	case v >= math.MaxInt64:
		return math.MaxInt64
	case v <= math.MinInt64:
		return math.MinInt64
	}
	return int64(v)
}

// Floor is the whole number below v as commands return it.
func Floor(v float64) int { return int(min(max(Whole(math.Floor(v)), math.MinInt32), math.MaxInt32)) }

// Named accepts a namespaced key without checking it, and suggests those there are.
func Named(names func() []key.Key) Type {
	return asking{simple{Spec{Type: "minecraft:resource_location"}, func(r *Reader) (any, *Error) {
		k, failure := readKey(r)
		return k, failure
	}, func(c *Completion) { c.Keys(names()) }}}
}

// TemplateTurns and TemplateMirrors accept how a structure is put down. The values are the numbers of the wire.
func TemplateTurns() Type {
	return choice{name: "minecraft:template_rotation", values: []string{"none", "clockwise_90", "180", "counterclockwise_90"}, key: "argument.enum.invalid", reset: true}
}

func TemplateMirrors() Type {
	return choice{name: "minecraft:template_mirror", values: []string{"none", "left_right", "front_back"}, key: "argument.enum.invalid", reset: true}
}

// Quotable accepts one word, or anything in quotes. The value is a string.
func Quotable() Type {
	return simple{spec: Spec{Type: "minecraft:quoted_string"}, read: func(r *Reader) (any, *Error) {
		s, failure := r.text()
		return s, failure
	}}
}

// Quoted suggests a string, in quotes when it needs them.
func (c *Completion) Quoted(s string) {
	word := s
	if s == "" || strings.ContainsFunc(s, func(r rune) bool { return r > 127 || !inWord(byte(r)) }) {
		word = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
	}
	if input := strings.ToLower(strings.TrimLeft(c.Input(), `"`)); fits(input, strings.ToLower(s)) {
		c.add(c.start, word, nil)
	}
}

// UUID accepts the number of an entity or account in its usual form. The value is a [16]byte.
func UUID() Type {
	return simple{spec: Spec{Type: "minecraft:uuid"}, read: func(r *Reader) (any, *Error) {
		start := r.pos
		word := r.while(func(c byte) bool { return digit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' || c == '-' })
		parts, id, n := strings.Split(word, "-"), [16]byte{}, 0
		if len(parts) != 5 {
			return nil, r.failAt(start, "argument.uuid.invalid")
		}
		for i, digits := range [...]int{8, 4, 4, 4, 12} {
			v, err := strconv.ParseUint(parts[i], 16, 64)
			if err != nil || len(parts[i]) > digits {
				return nil, r.failAt(start, "argument.uuid.invalid")
			}
			for shift := digits*4 - 8; shift >= 0; shift -= 8 {
				id[n], n = byte(v>>shift), n+1
			}
		}
		return id, nil
	}}
}
