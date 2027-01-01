package cmds

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// What is shown of data at most. Every part of a text is shorter than what NBT can hold, also in its encoding.
const (
	shownParts = 1 << 12
	shownBytes = 1 << 15
	shownDepth = 1 << 6
)

const (
	keyColor    = "aqua"
	stringColor = "green"
	numberColor = "gold"
	suffixColor = "red"
)

// show prints data in the colours of the game.
func show(v any) text.Text { return (&dataPrinter{gap: " "}).print(v) }

// excerpt is the data in the message of a failure, without colours. It is empty when nobody will read it.
func excerpt(src *Source, v any) string {
	if src.mute || src.forked {
		return ""
	}
	s := nbt.Sorted(withoutWrappers(v))
	if len(s) > shownBytes {
		s = strings.ToValidUTF8(s[:shownBytes], "") + "..."
	}
	return s
}

func (p *dataPrinter) print(v any) text.Text {
	p.value(v, 1)
	p.flush()
	return text.Text{Value: nbt.NewCompound().Put("text", "").Put("extra", nbt.NewList(nbt.CompoundKind, p.parts...))}
}

// dataPrinter collects one part for each piece of text in the same colour.
type dataPrinter struct {
	gap   string // behind commas and colons
	loud  bool   // bytes in arrays have a capital letter
	plain bool   // without colours
	parts []any
	piece strings.Builder
	color string
	size  int
	full  bool
}

func (p *dataPrinter) write(color, s string) {
	if p.full {
		return
	}
	if p.plain {
		color = ""
	}
	if color != p.color {
		p.flush()
		p.color = color
	}
	if room := shownBytes - p.size; len(s) > room || len(p.parts) >= shownParts {
		end := min(room, len(s))
		for end > 0 && end < len(s) && !utf8.RuneStart(s[end]) {
			end--
		}
		s, p.full = s[:end]+"...", true
	}
	p.size += len(s)
	p.piece.WriteString(s)
}

func (p *dataPrinter) flush() {
	if p.piece.Len() == 0 {
		return
	}
	part := nbt.NewCompound().Put("text", p.piece.String())
	if p.color != "" {
		part.Put("color", p.color)
	}
	p.parts = append(p.parts, part)
	p.piece.Reset()
}

func (p *dataPrinter) value(v any, depth int) {
	switch v := v.(type) {
	case string:
		p.quoted(stringColor, v)
	case *nbt.Compound:
		p.compound(v, depth)
	case *nbt.List:
		p.list("", len(v.Items), depth, func(i int) any { return nbt.Unwrap(v.Items[i]) })
	case []byte:
		p.list("B", len(v), depth, func(i int) any {
			if p.loud {
				return loudByte(v[i])
			}
			return int8(v[i])
		})
	case loudByte:
		p.write(numberColor, strconv.Itoa(int(v)))
		p.write(suffixColor, "B")
	case []int32:
		p.list("I", len(v), depth, func(i int) any { return v[i] })
	case []int64:
		p.list("L", len(v), depth, func(i int) any { return v[i] })
	default:
		digits, suffix := numberText(v)
		p.write(numberColor, digits)
		if suffix != "" {
			p.write(suffixColor, suffix)
		}
	}
}

type loudByte int8

func (p *dataPrinter) quoted(color, s string) {
	s = nbt.Format(s)
	p.write("", s[:1])
	p.write(color, s[1:len(s)-1])
	p.write("", s[len(s)-1:])
}

func (p *dataPrinter) compound(c *nbt.Compound, depth int) {
	if depth > shownDepth {
		p.write("", "{<...>}")
		return
	}
	p.write("", "{")
	for i, at := range hashed(c) {
		if p.full {
			break
		}
		if i > 0 {
			p.write("", ","+p.gap)
		}
		k, v := c.At(at)
		if bareKey(k) {
			p.write(keyColor, k)
		} else {
			p.quoted(keyColor, k)
		}
		p.write("", ":"+p.gap)
		p.value(v, depth+1)
	}
	p.write("", "}")
}

// hashed returns the places of the entries of c in the order of a hash map of Java, in which the game shows them.
func hashed(c *nbt.Compound) []int {
	places, at := make([]int, c.Len()), make([]uint32, c.Len())
	for i := range places {
		k, _ := c.At(i)
		places[i], at[i] = i, bucket(k, c.Len())
	}
	slices.SortStableFunc(places, func(x, y int) int { return cmp.Compare(at[x], at[y]) })
	return places
}

// list prints a list, or an array when its kind has a letter.
func (p *dataPrinter) list(letter string, n, depth int, at func(int) any) {
	if depth > shownDepth {
		p.write("", "[<...>]")
		return
	}
	p.write("", "[")
	if letter != "" {
		p.write(suffixColor, letter)
		p.write("", ";")
		if n > 0 {
			p.write("", p.gap)
		}
	}
	for i := 0; i < n && !p.full; i++ {
		if i > 0 {
			p.write("", ","+p.gap)
		}
		p.value(at(i), depth+1)
	}
	p.write("", "]")
}

func bareKey(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || strings.ContainsRune("_-.+", r))
	})
}

var suffixes = map[nbt.Kind]string{nbt.Byte: "b", nbt.Short: "s", nbt.Long: "L", nbt.Float: "f", nbt.Double: "d"}

// numberText writes a number the way Java does, with the letter that tells its kind.
func numberText(v any) (digits, suffix string) {
	kind, _ := nbt.KindOf(v)
	return new(command.Lang).Plain(text.Text{Value: v}), suffixes[kind]
}
