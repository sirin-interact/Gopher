package command

import (
	"errors"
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
	case c == "":
		return nil, r.failAt(at, "snbt.parser.expected_unquoted_string")
	case strings.ContainsAny(c[:1], `"'`):
		return nil, r.failAt(at, "snbt.parser.invalid_string_contents")
	}
	return nil, r.failAt(at, "argument.nbt.expected.value")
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
			found := false
			for _, got := range l.Items {
				found = found || Covers(got, want)
			}
			if !found {
				return false
			}
		}
		return true
	}
	return nbt.Equal(v, pattern)
}
