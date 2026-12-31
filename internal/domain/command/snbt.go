package command

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// readTag reads one value in the text form of NBT.
func readTag(r *Reader) (any, *Error) {
	v, n, err := nbt.ParsePrefix(r.rest())
	if err == nil {
		r.pos += n
		return v, nil
	}
	at := r.pos
	var syntax *nbt.SyntaxError
	if errors.As(err, &syntax) {
		at += syntax.Pos
	}
	switch c := r.line[at:]; {
	case syntax != nil && syntax.Msg == nbt.EmptyKey:
		return nil, unnamed(r, at)
	case c == "":
		return nil, r.failAt(at, "snbt.parser.expected_unquoted_string")
	case strings.ContainsAny(c[:1], `"'`):
		return nil, r.failAt(at, "snbt.parser.invalid_string_contents")
	}
	return nil, r.failAt(at, "argument.nbt.expected.value")
}

// unfinished are values that could go on, and what the game waits for behind them.
var unfinished = []struct {
	value *regexp.Regexp
	next  string
}{
	{regexp.MustCompile(`^[+-]?\d+$`), "."}, {regexp.MustCompile(`^[+-]?\d+\.\d+$`), "e|E"}, {regexp.MustCompile(`^0x[\da-fA-F]+$`), "u|U"}, {regexp.MustCompile(`^[a-zA-Z_]\w*$`), "("},
}

// unnamed is the failure for a key without a name, whose value ends at a place. The game only says so when the value cannot go on.
func unnamed(r *Reader, at int) *Error {
	last := r.line[strings.LastIndexAny(r.line[:at], "\"'{}[]():;, ")+1 : at]
	for _, x := range unfinished {
		if x.value.MatchString(last) {
			at += len(r.line[at:]) - len(strings.TrimLeft(r.line[at:], " "))
			return r.failAt(at, "argument.literal.incorrect", x.next)
		}
	}
	return r.failAt(at, "snbt.parser.empty_key")
}

func readCompound(r *Reader) (*nbt.Compound, *Error) {
	start := r.pos
	v, failure := readTag(r)
	if failure != nil {
		return nil, failure
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return nil, r.failAt(start, "argument.nbt.expected.compound")
	}
	return c, nil
}

type compound struct{}

// Compound accepts an NBT compound.
func Compound() Type { return compound{} }

func (compound) Spec() Spec { return Spec{Type: "minecraft:nbt_compound_tag"} }

func (compound) parse(r *Reader, _ Source) (any, *Error) {
	c, failure := readCompound(r)
	return c, failure
}

func (compound) suggest(*Completion) {}

// Covers reports whether v has everything pattern has. Lists match when every element of the pattern is somewhere in the list.
func Covers(v, pattern any) bool {
	switch p := pattern.(type) {
	case *nbt.Compound:
		c, ok := v.(*nbt.Compound)
		if !ok {
			return false
		}
		for k, want := range p.All() {
			got, ok := c.Get(k)
			if !ok || !Covers(got, want) {
				return false
			}
		}
		return true
	case *nbt.List:
		l, ok := v.(*nbt.List)
		if !ok || p.Len() == 0 {
			return ok && l.Len() == 0
		}
		for _, want := range p.Items {
			want = nbt.Unwrap(want)
			if !slices.ContainsFunc(l.Items, func(got any) bool { return Covers(nbt.Unwrap(got), want) }) {
				return false
			}
		}
		return true
	}
	return nbt.Equal(v, pattern)
}

// Effort is how many values Covers compares at most. Long texts and arrays count as several.
func Effort(v, pattern any) int {
	n := 1
	switch p := pattern.(type) {
	case *nbt.Compound:
		if c, ok := v.(*nbt.Compound); ok {
			for k, want := range p.All() {
				got, ok := c.Get(k)
				if !ok { // nor does Covers look at the others
					break
				}
				n += Effort(got, want)
			}
		}
	case *nbt.List:
		if l, ok := v.(*nbt.List); ok {
			n += Size(l) / perValue * (Size(p) / perValue)
		}
	default:
		n = Size(p) / perValue
	}
	return n
}
