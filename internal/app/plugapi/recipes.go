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
	if wrap, ok := v.(*nbt.Compound); ok && wrap.Len() == 1 {
		if inner, ok := wrap.Get(""); ok {
			v = inner
		}
	}
	names, ok := v.(*nbt.List)
	if exact, isExact := v.(*nbt.Compound); isExact {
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

func (d *draft) input(field string) recipe.Choice {
	v, _ := d.Get(field)
	return d.choice(v)
}

// plain is input for recipes that do not look at components.
func (d *draft) plain(field string) recipe.Ingredient {
	c := d.input(field)
	if len(c.Exact) > 0 && d.err == nil {
		d.err = fmt.Errorf("%w: a recipe of this type that asks for exact items", ErrUnsupported)
	}
	return c.Items
}

func (d *draft) optional(field string) recipe.Ingredient {
	if v, _ := d.Get(field); v == nil {
		return nil
	}
	return d.plain(field)
}

func (d *draft) result() item.Stack {
	v, _ := d.Get("result")
	return d.stack(v)
}

const side = 3 // of a crafting table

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
	id, d := key.Key(name), &draft{Compound: c, items: o.api.game.Items}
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
		in, result := d.plain("ingredient"), d.result()
		add = func() error { return book.AddCutting(recipe.Cutting{Name: id, Input: in, Result: result}) }
	case kind == "smithing_transform":
		made := d.result()
		r := recipe.Smithing{Name: id, Template: d.optional("template"), Base: d.plain("base"), Addition: d.optional("addition"),
			Result: recipe.Result{Item: made.Item, Count: made.Count, Patch: made.Patch}}
		add = func() error { return book.AddSmithing(r) }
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
