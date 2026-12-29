package recipe

import (
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// crafter is one way to use a crafting grid. craft returns the empty stack when the grid does not fit.
type crafter interface {
	craft(b *Book, g *Grid) item.Stack
	// ingredients lists every item that can be in a fitting grid, or is false when that is not known.
	ingredients() ([]Ingredient, bool)
}

// keeper is a crafter that leaves some cells as they are instead of using them up.
type keeper interface {
	keeps(b *Book, s item.Stack) bool
}

type shaped struct {
	width, height int
	cells         []Ingredient // nil: must be empty
	filled        int
	result        item.Stack
}

func (r *shaped) craft(_ *Book, g *Grid) item.Stack {
	if g.Filled != r.filled || g.Width != r.width || g.Height != r.height || !r.fits(g, false) && !r.fits(g, true) {
		return item.Stack{}
	}
	return r.result
}

func (r *shaped) fits(g *Grid, mirrored bool) bool {
	for i, s := range g.used() {
		x := i % r.width
		if mirrored {
			x = r.width - 1 - x
		}
		if want := r.cells[i/r.width*r.width+x]; want == nil && !s.Empty() || want != nil && !want.Has(s) {
			return false
		}
	}
	return true
}

func (r *shaped) ingredients() ([]Ingredient, bool) { return r.cells, true }

type shapeless struct {
	parts  []Ingredient
	result item.Stack
}

func (r *shapeless) ingredients() ([]Ingredient, bool) { return r.parts, true }

func (r *shapeless) craft(_ *Book, g *Grid) item.Stack {
	if g.Filled != len(r.parts) || !assign(len(r.parts), g.used(), func(part int, s item.Stack) bool { return r.parts[part].Has(s) }) {
		return item.Stack{}
	}
	return r.result
}

// assign reports whether every part can get a stack of its own. Ingredients may overlap, so a greedy choice is not enough.
func assign(parts int, cells []item.Stack, has func(part int, s item.Stack) bool) bool {
	var fits [maxCells]uint16
	for i := range parts {
		for k, s := range cells {
			if has(i, s) {
				fits[i] |= 1 << k
			}
		}
		if fits[i] == 0 {
			return false
		}
	}
	var owner [maxCells]int8 // part + 1
	for i := range parts {
		visited := uint16(0)
		if !place(&fits, &owner, &visited, i) {
			return false
		}
	}
	return true
}

func place(fits *[maxCells]uint16, owner *[maxCells]int8, visited *uint16, part int) bool {
	for {
		free := fits[part] &^ *visited
		if free == 0 {
			return false
		}
		cell := bits.TrailingZeros16(free)
		*visited |= 1 << cell
		if owner[cell] == 0 || place(fits, owner, visited, int(owner[cell])-1) {
			owner[cell] = int8(part) + 1
			return true
		}
	}
}

// transmute changes the item of one input and keeps its components.
type transmute struct {
	input, material Ingredient
	min, max        int32
	addCount        bool
	result          Result
}

func (r *transmute) ingredients() ([]Ingredient, bool) {
	return []Ingredient{r.input, r.material}, true
}

func (r *transmute) craft(b *Book, g *Grid) item.Stack {
	in, n, ok := oneAndMany(g, r.input, r.material)
	if !ok || n < r.min || n > r.max {
		return item.Stack{}
	}
	out := r.result.from(b.Items, in)
	if r.addCount {
		out.Count += n
	}
	if item.Same(out, in) && out.Count == 1 {
		return item.Stack{}
	}
	return out
}

// oneAndMany finds a grid with one stack that fits single and any number of others that fit many.
func oneAndMany(g *Grid, single, many Ingredient) (one item.Stack, n int32, ok bool) {
	for _, s := range g.used() {
		switch {
		case s.Empty():
		case single.Has(s) && one.Empty():
			one = s
		case many.Has(s):
			n++
		default:
			return item.Stack{}, 0, false
		}
	}
	return one, n, !one.Empty() && n > 0
}

// imbue surrounds a source with a material that takes over its potion.
type imbue struct {
	source, material Ingredient
	result           item.Stack
}

func (r *imbue) ingredients() ([]Ingredient, bool) { return []Ingredient{r.source, r.material}, true }

func (r *imbue) craft(b *Book, g *Grid) item.Stack {
	const center = 4
	if g.Filled != maxCells {
		return item.Stack{}
	}
	for i, s := range g.used() {
		if i == center && !r.source.Has(s) || i != center && !r.material.Has(s) {
			return item.Stack{}
		}
	}
	potion, ok := b.Items.Get(g.Cells[center], b.Items.Types.PotionContents)
	if !ok {
		return r.result
	}
	return b.Items.With(r.result, b.Items.Types.PotionContents, potion)
}

// never is a recipe that is known but cannot be crafted, because it needs map data.
type never struct{}

func (never) craft(*Book, *Grid) item.Stack     { return item.Stack{} }
func (never) ingredients() ([]Ingredient, bool) { return nil, true }

// Crafted is an outcome of a crafting grid.
type Crafted struct {
	Recipe *Entry
	Item   item.Stack
}

// Craft returns what a grid makes.
func (b *Book) Craft(g *Grid) (Crafted, bool) { return b.CraftIf(g, nil) }

// CraftIf is Craft with only the recipes that may allows. Two recipes can make the same from the same grid.
func (b *Book) CraftIf(g *Grid, may func(recipe key.Key) bool) (Crafted, bool) {
	if g.Filled == 0 {
		return Crafted{}, false
	}
	candidates := b.anyItem
	shortest := -1
	for _, s := range g.used() {
		if s.Empty() {
			continue
		}
		if list := b.byItem[s.Item]; shortest < 0 || len(list) < shortest {
			candidates, shortest = list, len(list)
		}
	}
	for _, list := range [...][]*Entry{candidates, b.anyItem} {
		for _, e := range list {
			if out := e.crafter.craft(b, g); !out.Empty() && (may == nil || may(e.Name)) {
				return Crafted{e, out}, true
			}
		}
	}
	return Crafted{}, false
}

// Leftovers returns what stays in each cell of g besides the items that were not needed.
func (b *Book) Leftovers(e *Entry, g *Grid) [maxCells]item.Stack {
	var out [maxCells]item.Stack
	keep, _ := e.crafter.(keeper)
	for i, s := range g.used() {
		if s.Empty() {
			continue
		}
		if keep != nil && keep.keeps(b, s) {
			out[i] = s.WithCount(1)
		} else if id := b.Items.Data.Items[s.Item].Remainder; id >= 0 {
			out[i] = item.Stack{Item: id, Count: 1}
		}
	}
	return out
}

func union(parts []Ingredient) Ingredient {
	var all Ingredient
	for _, p := range parts {
		all = append(all, p...)
	}
	slices.Sort(all)
	return slices.Compact(all)
}
