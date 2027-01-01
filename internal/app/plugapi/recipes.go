package plugapi

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// draft reads a recipe of a plugin. The first problem is kept.
type draft struct {
	*nbt.Compound
	items *item.Catalog
	host  func() Host
	err   error
}

func (d *draft) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf("%w: "+format, append([]any{ErrArgument}, args...)...)
	}
}

func (d *draft) stack(v any) item.Stack {
	c, _ := v.(*nbt.Compound)
	s, err := d.items.Decode(c)
	if err != nil {
		d.fail("%v", err)
	} else if s.Empty() {
		d.fail("no item")
	}
	return s
}

// choice reads the names of items, or stacks that have to be met exactly. Lists that have both wrap them.
func (d *draft) choice(v any) (c recipe.Choice) {
	v = nbt.Unwrap(v)
	names, ok := v.(*nbt.List)
	if exact, isExact := v.(*nbt.Compound); isExact {
		if number, asks := exact.Int32("test"); asks {
			return d.asked(number)
		}
		stacks, _ := exact.List("items")
		for i := range stacks.Len() {
			c.Exact = append(c.Exact, d.stack(stacks.Items[i]).WithCount(1))
		}
		if len(c.Exact) == 0 {
			d.fail("an ingredient without items")
		}
		return c
	}
	if !ok || names.Len() == 0 {
		d.fail("%v is no ingredient", v)
		return c
	}
	for _, x := range names.Items {
		name, _ := x.(string)
		id := d.items.Item(key.Key(name))
		if id == registry.None {
			d.fail("no item %q", name)
			return c
		}
		c.Items = append(c.Items, id)
	}
	slices.Sort(c.Items)
	c.Items = slices.Compact(c.Items)
	return c
}

// asked is an ingredient about which a plugin decides.
func (d *draft) asked(number int32) recipe.Choice {
	known := map[item.Stack]bool{}
	test := func(s item.Stack) bool {
		s = s.WithCount(1)
		fits, ok := known[s]
		if !ok {
			var err error
			if fits, err = d.host().Fits(number, s); err != nil {
				return false
			}
			if len(known) == mostKnown {
				clear(known)
			}
			known[s] = fits
		}
		return fits
	}
	c := recipe.Choice{Test: test}
	for id := range d.items.Data.Items {
		if test(item.Stack{Item: registry.ID(id), Count: 1}) {
			c.Items = append(c.Items, registry.ID(id))
		}
	}
	return c
}

const mostKnown = 1 << 12 // answers about an ingredient that are kept

func (d *draft) input(field string) recipe.Choice {
	v, _ := d.Get(field)
	return d.choice(v)
}

// settled is input for recipes that cannot ask a plugin.
func (d *draft) settled(field string) (recipe.Ingredient, []item.Stack) {
	if v, _ := d.Get(field); v == nil {
		return nil, nil
	}
	c := d.input(field)
	if c.Test != nil && d.err == nil {
		d.err = fmt.Errorf("%w: a recipe of this type with a condition of its own", ErrUnsupported)
	}
	return c.Items, c.Exact
}

func (d *draft) smithing(name key.Key) recipe.Smithing {
	r := recipe.Smithing{Name: name}
	r.Template, r.Exact[0] = d.settled("template")
	r.Base, r.Exact[1] = d.settled("base")
	r.Addition, r.Exact[2] = d.settled("addition")
	return r
}

func (d *draft) result() item.Stack {
	v, _ := d.Get("result")
	return d.stack(v)
}

const (
	side       = 3 // of a crafting table
	forgeSlots = 3 // of a smithing table: template, base and addition
)

func (d *draft) shape() (width int, cells []recipe.Choice) {
	keys, _ := d.Compound.Compound("key")
	rows, _ := d.List("pattern")
	if rows.Len() == 0 || rows.Len() > side {
		d.fail("%d rows", rows.Len())
		return 0, nil
	}
	choices := map[rune]recipe.Choice{' ': {}}
	for letter, v := range keys.All() {
		if r := []rune(letter); len(r) == 1 && r[0] != ' ' {
			choices[r[0]] = d.choice(v)
		}
	}
	for i, x := range rows.Items {
		row, _ := x.(string)
		letters := []rune(row)
		if i == 0 {
			width = len(letters)
		}
		if len(letters) != width || width == 0 || width > side {
			d.fail("row %q", row)
			return 0, nil
		}
		for _, letter := range letters {
			c, known := choices[letter]
			if !known {
				d.fail("%q is not in the key", letter)
			}
			cells = append(cells, c)
		}
	}
	return width, cells
}

var stations = map[string]recipe.Station{
	"smelting": recipe.Furnace, "blasting": recipe.BlastFurnace, "smoking": recipe.Smoker, "campfire_cooking": recipe.Campfire,
}

// RecipeAdd takes the form of a datapack, in which an ingredient may also be {items: [stacks]}.
func (o ops) RecipeAdd(name string, form any) error {
	c, ok := form.(*nbt.Compound)
	book := o.api.game.Recipes
	if book == nil {
		return ErrUnsupported
	}
	if !ok {
		return fmt.Errorf("%w: a recipe is a compound, not a %T", ErrArgument, form)
	}
	kind, _ := c.String("type")
	kind = strings.TrimPrefix(kind, "minecraft:")
	id, d := key.Key(name), &draft{Compound: c, items: o.api.game.Items, host: o.api.opt.Host}
	var add func() error
	switch at, cooks := stations[kind]; {
	case cooks:
		experience, _ := c.Float64("experience")
		ticks, _ := c.Int32("cookingtime")
		in, result := d.input("ingredient"), d.result()
		if !finite(experience) || math.Abs(experience) > math.MaxFloat32 {
			d.fail("an experience of %v", experience)
		}
		add = func() error {
			return book.AddCooking(at, recipe.Cooking{Name: id, Input: in.Items, Exact: in.Exact, Result: result, Experience: float32(experience), Ticks: ticks})
		}
	case kind == "crafting_shaped":
		width, cells := d.shape()
		result := d.result()
		add = func() error { return book.AddCrafting(id, width, cells, result) }
	case kind == "crafting_shapeless":
		parts, _ := c.List("ingredients")
		cells := make([]recipe.Choice, 0, side*side)
		for i := range min(parts.Len(), cap(cells)+1) {
			cells = append(cells, d.choice(parts.Items[i]))
		}
		result := d.result()
		add = func() error { return book.AddCrafting(id, 0, cells, result) }
	case kind == "stonecutting":
		in, exact := d.settled("ingredient")
		result := d.result()
		add = func() error {
			return book.AddCutting(recipe.Cutting{Name: id, Input: in, Exact: exact, Result: result})
		}
	case kind == "smithing_transform":
		made, r := d.result(), d.smithing(id)
		r.Result = recipe.Result{Item: made.Item, Count: made.Count, Patch: made.Patch}
		add = func() error { return book.AddSmithing(r) }
	case kind == "smithing_trim":
		r := d.smithing(id)
		if r.Pattern, _ = c.String("pattern"); d.items.ID("minecraft:trim_pattern", key.Key(r.Pattern)) == registry.None {
			d.fail("no trim pattern %q", r.Pattern)
		}
		add = func() error { return book.AddSmithing(r) }
	case kind == "crafting_transmute":
		in, material, made := d.input("input"), d.input("material"), d.result()
		add = func() error {
			return book.AddTransmute(id, in, material, recipe.Result{Item: made.Item, Count: made.Count, Patch: made.Patch})
		}
	case kind == "usual":
		add = func() error { return book.Return(id) }
	default:
		return fmt.Errorf("%w: recipes of the type %q", ErrUnsupported, kind)
	}
	if d.err != nil {
		return d.err
	}
	if err := add(); err != nil {
		return fmt.Errorf("%w: %w", ErrArgument, err)
	}
	if o.api.game.Progress != nil {
		group, _ := c.String("group")
		category, _ := c.String("category")
		o.api.game.Progress.Label(id, recipe.Label{Group: group, Category: category})
	}
	o.api.recipesChanged()
	return nil
}

func (o ops) RecipeRemove(name string) error {
	if o.api.game.Recipes == nil {
		return ErrUnsupported
	}
	if !o.api.game.Recipes.Remove(key.Key(name)) {
		return fmt.Errorf("%w: no recipe %q", ErrArgument, name)
	}
	o.api.recipesChanged()
	return nil
}

// RecipeMix changes what brewing stands make.
func (o ops) RecipeMix(name string, mix any) error {
	book := o.api.game.Recipes
	switch {
	case book == nil:
		return ErrUnsupported
	case name == "":
		book.ClearMixes()
	case mix == nil:
		if !book.RemoveMix(key.Key(name)) {
			return fmt.Errorf("%w: no brewing recipe %q", ErrArgument, name)
		}
	default:
		c, _ := mix.(*nbt.Compound)
		if c == nil {
			return fmt.Errorf("%w: a brewing recipe is a compound", ErrArgument)
		}
		d := &draft{Compound: c, items: o.api.game.Items, host: o.api.opt.Host}
		m := recipe.Mix{Name: key.Key(name), Input: d.input("input"), Reagent: d.input("ingredient"), Result: d.result()}
		if d.err != nil {
			return d.err
		}
		if err := book.AddMix(m); err != nil {
			return fmt.Errorf("%w: %w", ErrArgument, err)
		}
	}
	o.api.recipesChanged()
	return nil
}

func (o ops) RecipeCraft(grid []item.Stack) (Crafted, error) {
	book := o.api.game.Recipes
	if book == nil {
		return Crafted{}, ErrUnsupported
	}
	if len(grid) == forgeSlots {
		made, r := book.Forge(grid[0], grid[1], grid[2])
		if r == nil {
			return Crafted{}, nil
		}
		return Crafted{Recipe: string(r.Name), Result: made}, nil
	}
	width := side
	if len(grid) == 4 {
		width = 2
	}
	if len(grid) != width*width {
		return Crafted{}, fmt.Errorf("%w: a grid of %d places", ErrArgument, len(grid))
	}
	g := recipe.NewGrid(width, grid)
	made, ok := book.Craft(&g)
	if !ok {
		return Crafted{}, nil
	}
	return Crafted{Recipe: string(made.Recipe.Name), Result: made.Item}, nil
}
