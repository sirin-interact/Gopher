package loot

import (
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Read returns the table that a command names or writes out.
func (t *Tables) Read(v any) (*Table, error) {
	if name, ok := v.(key.Key); ok {
		return t.Table(name)
	}
	n, p := datafile.Of(v), t.parser
	table := p.table(n)
	return table, n.Err()
}

// Predicate returns the condition that a command names or writes out.
func (t *Tables) Predicate(v any) (func(*Context) bool, error) {
	if name, ok := v.(key.Key); ok {
		v = string(name)
	}
	n, p := datafile.Of(v), t.parser
	holds := p.condition(n)
	return holds, n.Err()
}

// Key returns the condition about an item that opens a lock.
func (t *Tables) Key(v any) (func(item.Stack) bool, error) {
	n := datafile.Of(v)
	fits := t.Item(n)
	return fits, n.Err()
}

// Number returns a number that a command writes out, or names in a folder of the datapacks, whole and as a fraction.
func (t *Tables) Number(v any, folder string) (whole func(*Context) int32, real func(*Context) float32, err error) {
	var n datafile.Node
	if name, ok := v.(key.Key); ok {
		p := t.parser
		n, err = p.file(folder, name)
	} else {
		n = datafile.Of(v)
	}
	if err != nil {
		return nil, nil, err
	}
	x := t.number(n)
	if folder == intFolder {
		x = t.count(n)
	}
	return x.whole, x.real, n.Err()
}

// Modifier returns what changes stacks, which a command names or writes out.
func (t *Tables) Modifier(v any) (func(*Context, item.Stack) item.Stack, error) {
	p := t.parser
	var n datafile.Node
	if name, ok := v.(key.Key); !ok {
		n = datafile.Of(v)
	} else {
		var err error
		if n, err = p.file("item_modifier", name); err != nil {
			return nil, err
		}
	}
	apply := p.modifiers(n)
	if apply == nil {
		apply = unchanged
	}
	return apply, n.Err()
}
