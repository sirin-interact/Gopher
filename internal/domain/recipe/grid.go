package recipe

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const maxCells = 9

// Grid is the used part of a crafting grid. Cells holds Width x Height stacks row by row.
type Grid struct {
	Width, Height int
	Cells         [maxCells]item.Stack
	Filled        int

	left, top, stride int
}

// NewGrid trims empty rows and columns off a grid of up to 3x3 cells that is width cells wide.
func NewGrid(width int, cells []item.Stack) Grid {
	height := len(cells) / width
	g := Grid{left: width, top: height, stride: width}
	right, bottom := -1, -1
	for i, s := range cells {
		if s.Empty() {
			continue
		}
		g.Filled++
		g.left, right = min(g.left, i%width), max(right, i%width)
		g.top, bottom = min(g.top, i/width), max(bottom, i/width)
	}
	if g.Filled == 0 {
		return Grid{}
	}
	g.Width, g.Height = right-g.left+1, bottom-g.top+1
	for i := range g.Width * g.Height {
		g.Cells[i] = cells[g.Origin(i)]
	}
	return g
}

// Origin returns the place that cell i had in the grid before it was trimmed.
func (g *Grid) Origin(i int) int { return (g.top+i/g.Width)*g.stride + g.left + i%g.Width }

func (g *Grid) used() []item.Stack { return g.Cells[:g.Width*g.Height] }

// Ingredient is a sorted set of items. Nil stands for a missing ingredient, unlike an empty set.
type Ingredient []registry.ID

func (in Ingredient) Has(s item.Stack) bool {
	if s.Empty() {
		return false
	}
	_, ok := slices.BinarySearch(in, s.Item)
	return ok
}

// optional is Has for an ingredient a recipe may leave out. Then the place must stay empty.
func (in Ingredient) optional(s item.Stack) bool {
	if in == nil {
		return s.Empty()
	}
	return in.Has(s)
}

// Result describes what comes out of a recipe that keeps something of an input.
type Result struct {
	Item  registry.ID // None: the item of the input
	Count int32
	Patch *item.Patch
}

// from applies r to an input. The changed components of the input stay.
func (r *Result) from(c *item.Catalog, in item.Stack) item.Stack {
	id := r.Item
	if id == registry.None {
		id = in.Item
	}
	return c.Overlay(c.Transmute(in, id, r.Count), r.Patch)
}
