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
}

func (c *Choice) empty() bool { return len(c.Items) == 0 && len(c.Exact) == 0 }

func (c *Choice) has(s item.Stack) bool { return c.Items.Has(s) || isOneOf(c.Exact, s) }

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

func (r *chosen) ingredients() ([]Ingredient, bool) {
	list := make([]Ingredient, len(r.cells))
	for i := range r.cells {
		list[i] = r.cells[i].all()
	}
	return list, true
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
}

// keep remembers the recipes of the game before the first change.
func (b *Book) keep() {
	if b.first == nil {
		b.first = &lists{slices.Clone(b.crafting), slices.Clone(b.ovens), maps.Clone(b.cooked), slices.Clone(b.cutting), slices.Clone(b.smithing)}
	}
}

// Restore undoes all changes.
func (b *Book) Restore() {
	if b.first == nil {
		return
	}
	b.crafting, b.ovens, b.cooked, b.cutting, b.smithing = b.first.crafting, b.first.ovens, b.first.cooked, b.first.cutting, b.first.smithing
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
		slices.ContainsFunc(b.smithing, func(r Smithing) bool { return r.Name == name })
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
	b.keep()
	e := &Entry{Name: name, crafter: r}
	b.crafting = slices.Insert(b.crafting, 0, e)
	parts, _ := r.ingredients()
	for _, id := range union(parts) {
		b.byItem[id] = slices.Insert(slices.Clone(b.byItem[id]), 0, e)
	}
	return nil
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
	b.indexCooking()
	return nil
}

func (b *Book) AddCutting(r Cutting) error {
	if err := b.mayAdd(r.Name, r.Result); err != nil {
		return err
	}
	if len(r.Input) == 0 {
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
	if len(r.Base) == 0 || r.Result.Count < 1 {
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
	b.crafting = slices.DeleteFunc(b.crafting, func(e *Entry) bool { return e.Name == name })
	b.cutting = slices.DeleteFunc(slices.Clone(b.cutting), func(r Cutting) bool { return r.Name == name })
	b.smithing = slices.DeleteFunc(b.smithing, func(r Smithing) bool { return r.Name == name })
	b.ovens = slices.DeleteFunc(b.ovens, func(o oven) bool { return o.Name == name })
	delete(b.cooked, name)
	b.reindex()
	return true
}
