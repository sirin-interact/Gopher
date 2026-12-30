package loot

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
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

// Several reads tables that a file names or writes out, or a tag of them. Each is a key.Key or a *Table.
func (t *Tables) Several(n datafile.Node) (list []any) {
	if n.IsText() && strings.HasPrefix(n.Text(), "#") {
		for _, name := range t.tagged(n, "loot_table", n.Key()[1:], nil, 0) {
			list = append(list, key.Key(name))
		}
		return list
	}
	for _, x := range n.List() {
		if x.IsObject() {
			p := t.parser
			list = append(list, p.table(x))
			continue
		}
		if strings.HasPrefix(x.Text(), "#") {
			x.Failf("a tag has to be alone")
		}
		list = append(list, x.Key())
	}
	return list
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

// BlockTest reports whether the block at a place is one of those that a component names.
type BlockTest func(World, geom.BlockPos) bool

// Blocks returns the test of a component such as can_break, which is one condition or a list of which any may fit.
func (t *Tables) Blocks(v any) (BlockTest, error) {
	n, p := datafile.Of(v), t.parser
	var tests []BlockTest
	for _, one := range n.List() {
		tests = append(tests, p.blockTest(one))
	}
	return func(w World, at geom.BlockPos) bool {
		return slices.ContainsFunc(tests, func(test BlockTest) bool { return test(w, at) })
	}, n.Err()
}

// Key returns the condition about an item that opens a lock.
func (t *Tables) Key(v any) (func(item.Stack) bool, error) {
	n := datafile.Of(v)
	fits := t.Item(n)
	return fits, n.Err()
}

// Number returns a number that a command writes out, or names in a folder of the datapacks, whole and as a fraction.
func (t *Tables) Number(v any, folder string) (whole func(*Context) int32, real func(*Context) float32, err error) {
	p := t.parser
	var n datafile.Node
	if name, ok := v.(key.Key); ok {
		n, err = p.file(folder, name)
	} else {
		n = datafile.Of(v)
	}
	if err != nil {
		return nil, nil, err
	}
	x := p.number(n)
	if folder == intFolder {
		x = p.count(n)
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
