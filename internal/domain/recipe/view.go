package recipe

import (
	"cmp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Form is the way a recipe is shown.
type Form uint8

const (
	Shaped Form = iota
	Shapeless
	Cooked
	Cut
	Forged
)

// View is a recipe that players can learn, as the recipe book shows it.
type View struct {
	Name          key.Key
	Category      string // entry of the registry recipe_book_category, "" for what clients never see
	Group         string // recipes of one group share a button
	Quiet         bool   // nobody is told when it is learned
	Form          Form
	Width, Height int
	Inputs        []Choice // row by row when it is shaped, and an empty one is a gap
	Result        item.Stack
	At            Station // for what is cooked
	Ticks         int32
	Experience    float32
	More          []View // further entries of the same recipe
}

// Gap reports whether a cell of a shaped recipe stays empty.
func (c *Choice) Gap() bool { return c.empty() }

// Label is what only the recipe book asks of a recipe file.
type Label struct {
	Group, Category string
	Quiet           bool
	Special         bool // clients know nothing about it
}

// Labels reads what the recipe files say for the recipe book.
func Labels(d *registry.Data) map[key.Key]Label {
	list := map[key.Key]Label{}
	for _, path := range d.List("data/") {
		name, ok := registry.NameOf(path, "recipe", ".json")
		if !ok {
			continue
		}
		doc, _ := d.File(path)
		n, err := datafile.Parse(doc)
		if err != nil {
			continue // the book has reported it
		}
		word := func(field string) string {
			if v := n.Field(field); v.Present() {
				return v.Text()
			}
			return ""
		}
		kind := strings.TrimPrefix(word("type"), "minecraft:")
		list[name] = Label{
			Group: word("group"), Category: word("category"), Quiet: !n.Field("show_notification").BoolOr(true),
			Special: strings.HasPrefix(kind, "crafting_special_") || kind == "crafting_decorated_pot",
		}
	}
	return list
}

// Views lists the recipes that players can learn, by name. Recipes without a label come from plugins.
func (b *Book) Views(labels map[key.Key]Label) []View {
	var list []View
	add := func(name key.Key, v View) {
		if slices.ContainsFunc(v.Inputs, func(c Choice) bool { return c.Items != nil && c.empty() }) {
			return // nothing fits this input, which is not the same as a gap
		}
		b.order(&v)
		l := labels[name]
		v.Name, v.Category, v.Group, v.Quiet = name, category(&v, l.Category), l.Group, l.Quiet
		for i := range v.More {
			m := &v.More[i]
			m.Name, m.Category, m.Group, m.Quiet = v.Name, v.Category, v.Group, v.Quiet
		}
		list = append(list, v)
	}
	for _, e := range b.crafting {
		l := labels[e.Name]
		if l.Special && !isAdded(e.crafter) {
			continue // clients know nothing about it, and nobody can learn it
		}
		if v, ok := b.view(e.crafter); ok {
			add(e.Name, v)
		}
	}
	for _, o := range b.ovens {
		add(o.Name, View{Form: Cooked, Inputs: []Choice{{Items: o.Input, Exact: o.Exact}}, Result: o.Result, At: o.at, Ticks: o.Ticks, Experience: o.Experience})
	}
	for i := range b.cutting {
		add(b.cutting[i].Name, View{Form: Cut, Inputs: []Choice{{Items: b.cutting[i].Input, Exact: b.cutting[i].Exact}}, Result: b.cutting[i].Result})
	}
	for i := range b.smithing {
		r := &b.smithing[i]
		v := View{Form: Forged, Inputs: plainly(r.Template, r.Base, r.Addition), Result: firstOf(r.Base)}
		for k := range v.Inputs {
			v.Inputs[k].Exact = r.Exact[k]
		}
		if len(r.Exact[forgedBase]) > 0 {
			v.Result = r.Exact[forgedBase][0]
		}
		if r.Pattern == "" {
			v.Result = r.Result.from(b.Items, v.Result)
		}
		add(r.Name, v)
	}
	slices.SortStableFunc(list, func(x, y View) int { return cmp.Compare(x.Name, y.Name) })
	return list
}

// order lets clients show ingredients as their files list them.
func (b *Book) order(v *View) {
	for i := range v.Inputs {
		if c := &v.Inputs[i]; len(c.Items) > 0 && b.listed[&c.Items[0]] != nil {
			c.Listed = b.listed[&c.Items[0]]
		}
	}
	for i := range v.More {
		b.order(&v.More[i])
	}
}

var ovens = [...]string{Furnace: "furnace", BlastFurnace: "blast_furnace", Smoker: "smoker", Campfire: "campfire"}

// Item is the name of the block that cooks there.
func (s Station) Item() string { return ovens[s] }

// category names the page of the recipe book. A file may leave its own word out.
func category(v *View, word string) string {
	switch {
	case v.Form == Cut:
		return "stonecutter"
	case v.Form == Forged:
		return "smithing"
	case v.Form != Cooked:
		switch word {
		case "building":
			return "crafting_building_blocks"
		case "equipment", "redstone":
			return "crafting_" + word
		}
		return "crafting_misc"
	case v.At == Campfire:
		return "campfire"
	case v.At == Smoker:
		return "smoker_food"
	case word == "blocks" || word == "food" && v.At == Furnace:
		return ovens[v.At] + "_" + word
	}
	return ovens[v.At] + "_misc"
}

func plainly(parts ...Ingredient) []Choice {
	list := make([]Choice, len(parts))
	for i, p := range parts {
		list[i].Items = p
	}
	return list
}

func firstOf(in Ingredient) item.Stack {
	if len(in) == 0 {
		return item.Stack{}
	}
	return item.Stack{Item: in[0], Count: 1}
}

func isAdded(c crafter) bool {
	switch c.(type) {
	case *chosen, *turned:
		return true
	}
	return false
}

func (b *Book) view(c crafter) (View, bool) {
	switch r := c.(type) {
	case *shaped:
		return View{Form: Shaped, Width: r.width, Height: r.height, Inputs: plainly(r.cells...), Result: r.result}, true
	case *shapeless:
		return View{Form: Shapeless, Inputs: plainly(r.parts...), Result: r.result}, true
	case *chosen:
		if r.width == 0 {
			return View{Form: Shapeless, Inputs: r.cells, Result: r.result}, true
		}
		return View{Form: Shaped, Width: r.width, Height: len(r.cells) / r.width, Inputs: r.cells, Result: r.result}, true
	case *transmute:
		return b.transmuted(r)
	case *turned:
		return View{Form: Shapeless, Inputs: r.parts[:], Result: r.result.from(b.Items, firstOf(r.parts[0].all()))}, true
	case *dye:
		return View{Form: Shapeless, Inputs: plainly(r.target, r.dyes), Result: r.result.from(b.Items, firstOf(r.target))}, true
	case *imbue:
		parts := slices.Repeat([]Ingredient{r.material}, maxCells)
		parts[maxCells/2] = r.source
		return View{Form: Shaped, Width: 3, Height: 3, Inputs: plainly(parts...), Result: r.result}, true
	}
	return View{}, false
}

// transmuted has an entry for each number of the material that makes something.
func (b *Book) transmuted(r *transmute) (v View, ok bool) {
	for n := r.min; n <= r.max; n++ {
		if one, some := b.transmutedBy(r, n); some && !ok {
			v, ok = one, true
		} else if some {
			v.More = append(v.More, one)
		}
	}
	return v, ok
}

func (b *Book) transmutedBy(r *transmute, n int32) (View, bool) {
	made := func(id registry.ID) item.Stack {
		out := r.result.from(b.Items, item.Stack{Item: id, Count: 1})
		if r.addCount {
			out.Count += n
		}
		return out
	}
	// Nothing can be crafted from what would stay as it is.
	input := slices.DeleteFunc(slices.Clone(r.input), func(id registry.ID) bool { return item.Equal(made(id), item.Stack{Item: id, Count: 1}) })
	if len(input) == 0 {
		return View{}, false
	}
	parts := append([]Ingredient{input}, slices.Repeat([]Ingredient{r.material}, int(n))...)
	return View{Form: Shapeless, Inputs: plainly(parts...), Result: made(input[0])}, true
}
