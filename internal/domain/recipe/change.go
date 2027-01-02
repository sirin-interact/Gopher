package recipe

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Choice is what fits an input of an added recipe: some items whatever their components are, or items with exactly the
// components of some stacks. An empty choice wants an empty place.
type Choice struct {
	Items Ingredient
	Exact []item.Stack
	// Test decides alone when it is there. Items are then only those that fit without any components.
	Test func(item.Stack) bool
	// Listed are Items in the order in which clients show them, nil if it is the same.
	Listed []registry.ID
}

func (c *Choice) empty() bool { return len(c.Items) == 0 && len(c.Exact) == 0 && c.Test == nil }

func (c *Choice) has(s item.Stack) bool {
	if c.Test != nil {
		return !s.Empty() && c.Test(s)
	}
	return c.Items.Has(s) || isOneOf(c.Exact, s)
}

func isOneOf(list []item.Stack, s item.Stack) bool {
	return !s.Empty() && slices.ContainsFunc(list, func(x item.Stack) bool { return item.Same(x, s) })
}

func (c *Choice) all() Ingredient {
	ids := slices.Clone(c.Items)
	for _, s := range c.Exact {
		ids = append(ids, s.Item)
	}
	return ids
}

// chosen is an added crafting recipe. The width is 0 when the order does not matter.
type chosen struct {
	width  int
	cells  []Choice
	filled int
	result item.Stack
}

func (r *chosen) ingredients() ([]Ingredient, bool) { return itemsOf(r.cells) }

func itemsOf(cells []Choice) ([]Ingredient, bool) {
	list := make([]Ingredient, len(cells))
	for i := range cells {
		if cells[i].Test != nil {
			return nil, false
		}
		list[i] = cells[i].all()
	}
	return list, true
}

// turned is an added recipe that changes the item of an input and keeps its components.
type turned struct {
	parts  [2]Choice // the input and the material
	result Result
}

func (r *turned) ingredients() ([]Ingredient, bool) { return itemsOf(r.parts[:]) }

func (r *turned) craft(b *Book, g *Grid) item.Stack {
	var in [2]item.Stack
	if g.Filled != len(in) {
		return item.Stack{}
	}
	n := 0
	for _, s := range g.used() {
		if !s.Empty() {
			in[n] = s
			n++
		}
	}
	for i := range in {
		if r.parts[0].has(in[i]) && r.parts[1].has(in[1-i]) {
			if out := r.result.from(b.Items, in[i]); !item.Same(out, in[i]) || out.Count > 1 {
				return out
			}
		}
	}
	return item.Stack{}
}

func (r *chosen) craft(_ *Book, g *Grid) item.Stack {
	if g.Filled != r.filled {
		return item.Stack{}
	}
	fits := r.fits(g, false) || r.fits(g, true)
	if r.width == 0 {
		fits = assign(len(r.cells), g.used(), func(part int, s item.Stack) bool { return r.cells[part].has(s) })
	}
	if !fits {
		return item.Stack{}
	}
	return r.result
}

func (r *chosen) fits(g *Grid, mirrored bool) bool {
	if g.Width != r.width || g.Width*g.Height != len(r.cells) {
		return false
	}
	for i, s := range g.used() {
		x := i % r.width
		if mirrored {
			x = r.width - 1 - x
		}
		want := &r.cells[i/r.width*r.width+x]
		if want.empty() != s.Empty() || !s.Empty() && !want.has(s) {
			return false
		}
	}
	return true
}

var (
	ErrTaken = errors.New("there is a recipe with this name already")
	errShape = errors.New("the recipe does not fit a crafting table")
	errVague = errors.New("the recipe lacks an input or a result")
)

// lists are what a book is made of.
type lists struct {
	crafting []*Entry
	ovens    []oven
	cooked   map[key.Key]*Cooking
	cutting  []Cutting
	smithing []Smithing
	brews    map[registry.ID][]brew
}

// keep comes before every change and remembers the recipes of the game before the first one.
func (b *Book) keep() {
	b.rev++
	if b.first == nil {
		b.first = &lists{slices.Clone(b.crafting), slices.Clone(b.ovens), maps.Clone(b.cooked), slices.Clone(b.cutting), slices.Clone(b.smithing), b.brews}
	}
}

// Restore undoes all changes.
func (b *Book) Restore() {
	b.rev++
	b.mixes = nil
	if b.first == nil {
		return
	}
	b.crafting, b.ovens, b.cooked, b.cutting, b.smithing = b.first.crafting, b.first.ovens, b.first.cooked, b.first.cutting, b.first.smithing
	b.brews = b.first.brews
	b.first = nil
	b.reindex()
}

func (b *Book) reindex() {
	b.byItem, b.anyItem = map[registry.ID][]*Entry{}, nil
	b.index()
}

func (b *Book) mayAdd(name key.Key, result item.Stack) error {
	if b.Has(name) {
		return fmt.Errorf("%w: %s", ErrTaken, name)
	}
	if result.Empty() {
		return errVague
	}
	return nil
}

// Has reports whether there is a recipe with this name.
func (b *Book) Has(name key.Key) bool {
	return slices.ContainsFunc(b.crafting, func(e *Entry) bool { return e.Name == name }) || b.cooked[name] != nil ||
		slices.ContainsFunc(b.cutting, func(r Cutting) bool { return r.Name == name }) ||
		slices.ContainsFunc(b.smithing, func(r Smithing) bool { return r.Name == name }) ||
		len(brewsWith(b.brews, func(x key.Key) bool { return x == name })) > 0
}

// brewsWith returns those whose name fits, in a new map.
func brewsWith(all map[registry.ID][]brew, fits func(key.Key) bool) map[registry.ID][]brew {
	found := map[registry.ID][]brew{}
	for reagent, rows := range all {
		for _, r := range rows {
			if fits(r.name) {
				found[reagent] = append(found[reagent], r)
			}
		}
	}
	return found
}

// AddCrafting adds a crafting recipe. Cells are given row by row for a width above 0, otherwise their order does not matter.
// Like the other methods that add something, it lets the new recipe win where several fit.
func (b *Book) AddCrafting(name key.Key, width int, cells []Choice, result item.Stack) error {
	if err := b.mayAdd(name, result); err != nil {
		return err
	}
	r := &chosen{width: width, cells: cells, result: result}
	for i := range cells {
		if !cells[i].empty() {
			r.filled++
		} else if width == 0 {
			return errVague
		}
	}
	const side = 3
	if len(cells) == 0 || r.filled == 0 || len(cells) > maxCells || width > side || width > 0 && (len(cells)%width != 0 || len(cells)/width > side) {
		return errShape
	}
	b.enter(&Entry{Name: name, crafter: r})
	return nil
}

// AddTransmute adds a crafting recipe that keeps the components of its input.
func (b *Book) AddTransmute(name key.Key, input, material Choice, result Result) error {
	if b.Has(name) {
		return fmt.Errorf("%w: %s", ErrTaken, name)
	}
	if input.empty() || material.empty() || result.Item == registry.None {
		return errVague
	}
	b.enter(&Entry{Name: name, crafter: &turned{[2]Choice{input, material}, result}})
	return nil
}

func (b *Book) enter(e *Entry) {
	b.keep()
	b.crafting = slices.Insert(b.crafting, 0, e)
	b.file(e, func(list []*Entry) []*Entry { return slices.Insert(slices.Clone(list), 0, e) })
}

// file changes the lists that a crafting recipe belongs in. Each change makes a new list, because somebody may go through the old one.
func (b *Book) file(e *Entry, change func([]*Entry) []*Entry) {
	parts, known := e.crafter.ingredients()
	if !known {
		b.anyItem = change(b.anyItem)
		return
	}
	refile(b.byItem, union(parts), change)
}

// refile changes the lists of some items. Those that are empty then go.
func refile[T any](index map[registry.ID][]*T, items Ingredient, change func([]*T) []*T) {
	for _, id := range items {
		if list := change(index[id]); len(list) > 0 {
			index[id] = list
		} else {
			delete(index, id)
		}
	}
}

// without returns a list that lacks a recipe.
func without[T any](r *T) func([]*T) []*T {
	return func(list []*T) []*T { return slices.DeleteFunc(slices.Clone(list), func(x *T) bool { return x == r }) }
}

// Return brings back a recipe of the game that was removed.
func (b *Book) Return(name key.Key) error {
	if b.Has(name) {
		return fmt.Errorf("%w: %s", ErrTaken, name)
	}
	if b.first != nil {
		if i := slices.IndexFunc(b.first.crafting, func(e *Entry) bool { return e.Name == name }); i >= 0 {
			e := b.first.crafting[i]
			b.crafting = append(slices.Clone(b.crafting), e)
			b.file(e, func(list []*Entry) []*Entry { return append(slices.Clone(list), e) })
			return nil
		}
		if i := slices.IndexFunc(b.first.smithing, func(r Smithing) bool { return r.Name == name }); i >= 0 {
			b.smithing = append(slices.Clone(b.smithing), b.first.smithing[i])
			return nil
		}
		if back := brewsWith(b.first.brews, func(x key.Key) bool { return x == name }); len(back) > 0 {
			b.brews = brewsWith(b.first.brews, func(x key.Key) bool { return x == name || b.Has(x) })
			b.rev++
			return nil
		}
	}
	return errVague
}

// Mix is a brewing recipe of a plugin. It wins over those of the game.
type Mix struct {
	Name           key.Key
	Input, Reagent Choice
	Result         item.Stack
}

func (b *Book) AddMix(m Mix) error {
	if slices.ContainsFunc(b.mixes, func(x Mix) bool { return x.Name == m.Name }) {
		return fmt.Errorf("%w: %s", ErrTaken, m.Name)
	}
	if m.Input.empty() || m.Reagent.empty() || m.Result.Empty() {
		return errVague
	}
	b.mixes = slices.Insert(slices.Clone(b.mixes), 0, m)
	b.rev++
	return nil
}

// RemoveMix reports whether there was a mix of this name.
func (b *Book) RemoveMix(name key.Key) bool {
	b.rev++
	n := len(b.mixes)
	b.mixes = slices.DeleteFunc(slices.Clone(b.mixes), func(m Mix) bool { return m.Name == name })
	return len(b.mixes) < n
}

func (b *Book) ClearMixes() {
	b.rev++
	b.mixes = nil
}

// AddCooking adds what a station makes of an input. Exact stacks come in addition to its items.
func (b *Book) AddCooking(at Station, r Cooking) error {
	if err := b.mayAdd(r.Name, r.Result); err != nil {
		return err
	}
	if at >= stations || r.Ticks < 1 || len(r.Input) == 0 && len(r.Exact) == 0 {
		return errVague
	}
	b.keep()
	b.cooked[r.Name] = &r
	b.ovens = slices.Insert(b.ovens, 0, oven{at, &r})
	refile(b.cooking[at], r.inputs(), func(list []*Cooking) []*Cooking { return slices.Insert(slices.Clone(list), 0, &r) })
	return nil
}

func (b *Book) AddCutting(r Cutting) error {
	if err := b.mayAdd(r.Name, r.Result); err != nil {
		return err
	}
	if len(r.Input) == 0 && len(r.Exact) == 0 {
		return errVague
	}
	b.keep()
	b.cutting = append(slices.Clone(b.cutting), r)
	return nil
}

func (b *Book) AddSmithing(r Smithing) error {
	if b.Has(r.Name) {
		return fmt.Errorf("%w: %s", ErrTaken, r.Name)
	}
	if len(r.Base) == 0 && len(r.Exact[forgedBase]) == 0 || r.Pattern == "" && r.Result.Count < 1 {
		return errVague
	}
	b.keep()
	b.smithing = slices.Insert(b.smithing, 0, r)
	return nil
}

// Remove reports whether there was such a recipe.
func (b *Book) Remove(name key.Key) bool {
	if !b.Has(name) {
		return false
	}
	b.keep()
	b.crafting = slices.DeleteFunc(b.crafting, func(e *Entry) bool {
		gone := e.Name == name
		if gone {
			b.file(e, without(e))
		}
		return gone
	})
	if slices.ContainsFunc(b.cutting, func(r Cutting) bool { return r.Name == name }) {
		b.cutting = slices.DeleteFunc(slices.Clone(b.cutting), func(r Cutting) bool { return r.Name == name })
	}
	b.smithing = slices.DeleteFunc(b.smithing, func(r Smithing) bool { return r.Name == name })
	b.ovens = slices.DeleteFunc(b.ovens, func(o oven) bool {
		gone := o.Name == name
		if gone {
			refile(b.cooking[o.at], o.inputs(), without(o.Cooking))
		}
		return gone
	})
	delete(b.cooked, name)
	if len(brewsWith(b.brews, func(x key.Key) bool { return x == name })) > 0 {
		b.brews = brewsWith(b.brews, func(x key.Key) bool { return x != name })
	}
	return true
}
