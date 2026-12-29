package command

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func literal(s string) *nbt.Compound { return nbt.NewCompound().Put("text", s) }

// Translate builds a text the client translates. Arguments are strings, keys, numbers, booleans or texts.
func Translate(k string, args ...any) text.Text {
	c := nbt.NewCompound().Put("translate", k)
	if len(args) == 0 {
		return text.Text{Value: c}
	}
	with, plain := make([]any, len(args)), true
	for i, a := range args {
		if t, ok := a.(text.Text); ok {
			with[i] = t.Value
		} else {
			with[i] = plainArg(a)
		}
		_, str := with[i].(string)
		plain = plain && str
	}
	if plain {
		return text.Text{Value: c.Put("with", nbt.NewList(nbt.String, with...))}
	}
	return text.Text{Value: c.Put("with", texts(with))}
}

// Join concatenates texts.
func Join(parts ...text.Text) text.Text {
	values := make([]any, len(parts))
	for i, p := range parts {
		values[i] = p.Value
	}
	return text.Text{Value: literal("").Put("extra", texts(values))}
}

// texts makes a list of one kind, because NBT lists cannot mix strings with compounds.
func texts(values []any) *nbt.List {
	for i, v := range values {
		switch v := v.(type) {
		case string:
			values[i] = literal(v)
		case *nbt.List:
			values[i] = literal("").Put("extra", v)
		}
	}
	return nbt.NewList(nbt.CompoundKind, values...)
}

func plainArg(a any) string {
	switch a := a.(type) {
	case string:
		return a
	case key.Key:
		return string(a)
	case float32:
		return nbt.Decimal(float64(a), 32)
	case float64:
		return nbt.Decimal(a, 64)
	case text.Text:
		return new(Lang).Plain(a)
	}
	return fmt.Sprint(a)
}
