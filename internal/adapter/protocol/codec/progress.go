package codec

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	recipeDisplays = "minecraft:recipe_display"
	slotDisplays   = "minecraft:slot_display"
	bookCategories = "minecraft:recipe_book_category"
)

const (
	recipeBooks = 4 // kinds of books a client has
	tabActions  = 2 // it opened a tab or closed the screen
)

var errRecipe = errors.New("a recipe without the inputs of its form")

type writeStack = func(*Encoder, item.Stack)

func addProgress(t *Table) {
	counted, plain := (*Encoder).CountedTemplate, (*Encoder).Template
	Out(t, 774, func(e *Encoder, m *out.Advancements) { e.advancements(m, counted, false) }, "update_advancements")
	Out(t, 775, func(e *Encoder, m *out.Advancements) { e.advancements(m, plain, false) }, "update_advancements")
	Out(t, 777, func(e *Encoder, m *out.Advancements) { e.advancements(m, plain, true) }, "update_advancements")
	for _, since := range []int32{774, 775, 777} {
		stack := plain
		if since == 774 {
			stack = counted
		}
		Out(t, since, func(e *Encoder, m *out.RecipeBook) { newRecipeWriter(e, stack).book(m) }, "recipe_book_add")
		Out(t, since, func(e *Encoder, m *out.GhostRecipe) {
			e.VarInt(m.Container)
			newRecipeWriter(e, stack).view(m.Recipe)
		}, "place_ghost_recipe")
	}
	Out(t, 774, func(e *Encoder, m *out.AdvancementTab) {
		if e.Bool(m.Tab != ""); m.Tab != "" {
			e.Key(m.Tab)
		}
	}, "select_advancements_tab")
	Out(t, 774, func(e *Encoder, m *out.RecipesLost) { e.VarInts(m.IDs) }, "recipe_book_remove")
	Out(t, 774, func(e *Encoder, m *out.RecipeSettings) {
		for _, b := range m.Books {
			e.Bool(b.Open)
			e.Bool(b.Filtering)
		}
	}, "recipe_book_settings")

	t.In(774, "recipe_book_change_settings", func(d *Decoder) in.Message {
		return in.RecipeBook{Book: constant(d, recipeBooks), Open: d.Bool(), Filtering: d.Bool()}
	})
	t.In(774, "recipe_book_seen_recipe", func(d *Decoder) in.Message { return in.RecipeSeen{Display: d.VarInt()} })
	t.In(774, "seen_advancements", func(d *Decoder) in.Message {
		if constant(d, tabActions) != 0 {
			return in.AdvancementTab{}
		}
		return in.AdvancementTab{Tab: d.Key()}
	})
}

// constant reads an enum with n constants. Unlike with Choice, a number outside of it is an error.
func constant(d *Decoder, n int32) uint8 {
	v := d.VarInt()
	if v < 0 || v >= n {
		d.Fail(ErrOrdinal)
		return 0
	}
	return uint8(v)
}

// advancements writes the place in the tab behind the display, or behind the whole advancement.
func (e *Encoder) advancements(m *out.Advancements, stack writeStack, placeLast bool) {
	e.Bool(m.Reset)
	e.VarInt(int32(len(m.Added)))
	for _, a := range m.Added {
		e.Key(a.Name)
		if e.Bool(a.Parent != ""); a.Parent != "" {
			e.Key(a.Parent)
		}
		if e.Bool(a.Display != nil); a.Display != nil {
			d := a.Display
			e.Component(d.Title)
			e.Component(d.Description)
			stack(e, d.Icon)
			e.VarInt(int32(d.Frame))
			if e.I32(int32(flag(d.Background != "") | flag(d.Toast)<<1 | flag(d.Hidden)<<2)); d.Background != "" {
				e.Key(d.Background)
			}
			if !placeLast {
				e.F32(a.X)
				e.F32(a.Y)
			}
		}
		e.VarInt(int32(len(a.Requirements)))
		for _, group := range a.Requirements {
			e.VarInt(int32(len(group)))
			for _, name := range group {
				e.String(name)
			}
		}
		if e.Bool(a.Telemetry); placeLast {
			e.F32(a.X)
			e.F32(a.Y)
		}
	}
	e.VarInt(int32(len(m.Removed)))
	for _, name := range m.Removed {
		e.Key(name)
	}
	e.VarInt(int32(len(m.Progress)))
	for i := range m.Progress {
		p := &m.Progress[i]
		e.Key(p.Name)
		e.VarInt(int32(len(p.Criteria)))
		for _, c := range p.Criteria {
			e.String(c.Name)
			if e.Bool(c.At != 0); c.At != 0 {
				e.I64(c.At)
			}
		}
	}
	e.Bool(m.Toasts)
}

// formNames are the entries of the registry recipe_display.
var formNames = [...]string{
	recipe.Shaped: "crafting_shaped", recipe.Shapeless: "crafting_shapeless", recipe.Cooked: "furnace", recipe.Cut: "stonecutter", recipe.Forged: "smithing",
}

// recipeWriter knows the numbers of what every recipe needs, because a book has thousands of recipes.
type recipeWriter struct {
	*Encoder
	stack writeStack
	items int // how many there are
	forms [len(formNames)]int32

	item, itemStack, composite, empty, fuel int32 // kinds of slots
}

func newRecipeWriter(e *Encoder, stack writeStack) *recipeWriter {
	number := func(reg key.Key, name string) int32 {
		id, ok := e.codec.lookup(reg, name)
		if !ok {
			e.Fail(fmt.Errorf("%s has no entry %s", reg, name))
		}
		return int32(id)
	}
	w := &recipeWriter{
		Encoder: e, stack: stack, items: len(e.codec.data.Reg[items].Keys),
		item: number(slotDisplays, "item"), itemStack: number(slotDisplays, "item_stack"), composite: number(slotDisplays, "composite"),
		empty: number(slotDisplays, "empty"), fuel: number(slotDisplays, "any_fuel"),
	}
	for form, name := range formNames {
		w.forms[form] = number(recipeDisplays, name)
	}
	return w
}

func (w *recipeWriter) book(m *out.RecipeBook) {
	w.VarInt(int32(len(m.Added)))
	for i := range m.Added {
		r := &m.Added[i]
		w.VarInt(r.ID)
		w.view(r.Recipe)
		w.VarInt(r.Group)
		w.Named(bookCategories, r.Recipe.Category)
		needed := int32(0)
		for k := range r.Recipe.Inputs {
			if !r.Recipe.Inputs[k].Gap() {
				needed++
			}
		}
		w.Bool(true)
		w.VarInt(needed)
		for k := range r.Recipe.Inputs {
			if c := &r.Recipe.Inputs[k]; !c.Gap() {
				w.set(c)
			}
		}
		w.U8(uint8(flag(r.Toast) | flag(r.New)<<1))
	}
	w.Bool(m.Reset)
}

func (w *recipeWriter) id(id registry.ID) {
	if id < 0 || int(id) >= w.items {
		w.Fail(fmt.Errorf("there is no item %d", id))
	}
	w.VarInt(int32(id))
}

// set writes a set of items that has no tag.
func (w *recipeWriter) set(c *recipe.Choice) {
	w.VarInt(int32(len(c.Items)+len(c.Exact)) + 1)
	for _, id := range c.Items {
		w.id(id)
	}
	for _, s := range c.Exact {
		w.id(s.Item)
	}
}

func (w *recipeWriter) view(v *recipe.View) {
	inputs, station := len(v.Inputs), "crafting_table"
	w.VarInt(w.forms[v.Form])
	switch v.Form {
	case recipe.Shaped:
		w.VarInt(int32(v.Width))
		w.VarInt(int32(v.Height))
		w.VarInt(int32(len(v.Inputs)))
		inputs = v.Width * v.Height
	case recipe.Shapeless:
		w.VarInt(int32(len(v.Inputs)))
	case recipe.Cooked:
		inputs, station = 1, v.At.Item()
	case recipe.Cut:
		inputs, station = 1, "stonecutter"
	case recipe.Forged:
		inputs, station = 3, "smithing_table"
	}
	if inputs != len(v.Inputs) {
		w.Fail(errRecipe)
		return
	}
	for i := range v.Inputs {
		w.choice(&v.Inputs[i])
	}
	if v.Form == recipe.Cooked {
		w.VarInt(w.fuel)
	}
	w.shownStack(v.Result)
	w.VarInt(w.item)
	w.Named(items, station)
	if v.Form == recipe.Cooked {
		w.VarInt(v.Ticks)
		w.F32(v.Experience)
	}
}

func (w *recipeWriter) shownStack(s item.Stack) {
	w.VarInt(w.itemStack)
	w.stack(w.Encoder, s)
}

// choice makes the client show every item that fits, one after the other and as tags list them. Their own form differs in every version.
func (w *recipeWriter) choice(c *recipe.Choice) {
	switch n := len(c.Items) + len(c.Exact); n {
	case 0:
		w.VarInt(w.empty)
	case 1:
	default:
		w.VarInt(w.composite)
		w.VarInt(int32(n))
	}
	shown := []registry.ID(c.Items)
	if len(c.Listed) == len(shown) {
		shown = c.Listed
	}
	for _, id := range shown {
		w.VarInt(w.item)
		w.id(id)
	}
	for _, s := range c.Exact {
		w.shownStack(s)
	}
}
