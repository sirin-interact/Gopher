// Package recipe knows what can be crafted, cooked, cut, forged and brewed.
package recipe

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const itemRegistry = "minecraft:item"

// Entry is a crafting recipe.
type Entry struct {
	Name    key.Key
	crafter crafter
}

// Station is a kind of place that cooks.
type Station uint8

const (
	Furnace Station = iota
	BlastFurnace
	Smoker
	Campfire
	stations
)

// Cooking turns one item into another with heat.
type Cooking struct {
	Name       key.Key
	Input      Ingredient
	Result     item.Stack
	Experience float32
	Ticks      int32
}

// Cutting is one choice of a stonecutter.
type Cutting struct {
	Name   key.Key
	Input  Ingredient
	Result item.Stack
}

// Smithing upgrades or trims a piece of equipment. Pattern is set for trims.
type Smithing struct {
	Name                     key.Key
	Template, Base, Addition Ingredient
	Result                   Result
	Pattern                  string
}

type brew struct {
	input  registry.ID
	potion string // "" takes any
	output item.Stack
	keep   bool // the potion stays the same
}

// Book holds the recipes of a server. It never changes after Load.
type Book struct {
	Items        *item.Catalog
	Enchantments *enchant.Table

	crafting   []*Entry
	byItem     map[registry.ID][]*Entry
	anyItem    []*Entry
	cooking    [stations]map[registry.ID]*Cooking
	cutting    []Cutting
	smithing   []Smithing
	brews      map[registry.ID][]brew // by reagent
	bottles    Ingredient
	fuels      map[registry.ID]registry.Fuel
	brewFuels  map[registry.ID]registry.BrewFuel
	brewsFiled bool
}

// Load reads the recipes among the given data files. A file with a mistake is left out and named in the error, the
// book works without it.
func Load(c *item.Catalog, enchantments *enchant.Table, paths []string) (*Book, error) {
	b := &Book{
		Items: c, Enchantments: enchantments,
		byItem: map[registry.ID][]*Entry{}, brews: map[registry.ID][]brew{},
		fuels: map[registry.ID]registry.Fuel{}, brewFuels: map[registry.ID]registry.BrewFuel{},
	}
	for i := range b.cooking {
		b.cooking[i] = map[registry.ID]*Cooking{}
	}
	var problems []error
	paths = slices.Clone(paths)
	slices.Sort(paths)
	for _, path := range paths {
		name, ok := recipeName(path)
		if !ok {
			continue
		}
		doc, ok := c.Data.Files(path)
		if !ok {
			problems = append(problems, fmt.Errorf("%s: no such file", path))
			continue
		}
		if err := b.read(name, doc); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
	}
	b.index()
	b.addTables()
	return b, errors.Join(problems...)
}

// recipeName turns data/minecraft/recipe/brewing/x.json into minecraft:brewing/x.
func recipeName(path string) (key.Key, bool) {
	rest, ok := strings.CutPrefix(path, "data/")
	namespace, rest, found := strings.Cut(rest, "/")
	name, isRecipe := strings.CutPrefix(rest, "recipe/")
	name, isJSON := strings.CutSuffix(name, ".json")
	return key.Key(namespace + ":" + name), ok && found && isRecipe && isJSON
}

func (b *Book) index() {
	for _, e := range b.crafting {
		parts, known := e.crafter.ingredients()
		if !known {
			b.anyItem = append(b.anyItem, e)
			continue
		}
		for _, id := range union(parts) {
			b.byItem[id] = append(b.byItem[id], e)
		}
	}
}

func (b *Book) addTables() {
	d := b.Items.Data
	for _, f := range d.Fuels {
		b.fuels[f.Item] = f
	}
	for _, f := range d.BrewFuels {
		b.brewFuels[f.Item] = f
	}
	if !b.brewsFiled {
		for _, r := range d.Brews {
			row := brew{input: r.Input, output: item.Stack{Item: r.Output, Count: 1}, keep: r.ResultingPotion == registry.None}
			if r.Potion != registry.None {
				row.potion = string(b.Items.Name("minecraft:potion", r.Potion))
			}
			if !row.keep {
				row.output = b.withPotion(row.output, string(b.Items.Name("minecraft:potion", r.ResultingPotion)))
			}
			b.brews[r.Reagent] = append(b.brews[r.Reagent], row)
		}
	}
	bottles := Ingredient{}
	if id := b.Items.Item("minecraft:glass_bottle"); id != registry.None {
		bottles = append(bottles, id)
	}
	for _, rows := range b.brews {
		for _, r := range rows {
			bottles = append(bottles, r.input, r.output.Item)
		}
	}
	b.bottles = union([]Ingredient{bottles})
}

func (b *Book) withPotion(s item.Stack, name string) item.Stack {
	return b.Items.With(s, b.Items.Types.PotionContents, nbt.NewCompound().Put("potion", name))
}

// Potion names the potion in s, or returns "".
func (b *Book) Potion(s item.Stack) string {
	v, _ := b.Items.Get(s, b.Items.Types.PotionContents)
	c, _ := v.(*nbt.Compound)
	name, _ := c.String("potion")
	return item.Canonical(name)
}

// Cook returns what a station makes of s, or nil.
func (b *Book) Cook(at Station, s item.Stack) *Cooking {
	if s.Empty() {
		return nil
	}
	return b.cooking[at][s.Item]
}

// Cuttings returns every stonecutter recipe in the order clients number them.
func (b *Book) Cuttings() []Cutting { return b.cutting }

// Cut returns the choices a stonecutter offers for s.
func (b *Book) Cut(dst []*Cutting, s item.Stack) []*Cutting {
	for i := range b.cutting {
		if b.cutting[i].Input.Has(s) {
			dst = append(dst, &b.cutting[i])
		}
	}
	return dst
}

// Forge returns what a smithing table makes.
func (b *Book) Forge(template, base, addition item.Stack) (item.Stack, *Smithing) {
	for i := range b.smithing {
		r := &b.smithing[i]
		if !r.Template.Has(template) || !r.Base.Has(base) || !r.Addition.Has(addition) {
			continue
		}
		if r.Pattern == "" {
			return r.Result.from(b.Items, base.WithCount(1)), r
		}
		if out := b.trim(base, addition, r.Pattern); !out.Empty() {
			return out, r
		}
	}
	return item.Stack{}, nil
}

func (b *Book) trim(base, addition item.Stack, pattern string) item.Stack {
	material, ok := b.Items.Get(addition, b.Items.Types.ProvidesTrimMaterial)
	if _, raw := material.(item.Opaque); !ok || raw {
		return item.Stack{}
	}
	trim := nbt.NewCompound().Put("material", material).Put("pattern", pattern)
	out := b.Items.With(base.WithCount(1), b.Items.Types.Trim, trim)
	if item.Same(out, base) {
		return item.Stack{}
	}
	return out
}

// SmithingSlot returns which of the three smithing slots s belongs to: 0 template, 1 base, 2 addition, or -1.
func (b *Book) SmithingSlot(s item.Stack) int {
	for slot := range 3 {
		for i := range b.smithing {
			if b.smithing[i].slot(slot).Has(s) {
				return slot
			}
		}
	}
	return -1
}

func (b *Book) FitsSmithing(slot int, s item.Stack) bool {
	return slices.ContainsFunc(b.smithing, func(r Smithing) bool { return r.slot(slot).Has(s) })
}

func (r *Smithing) slot(n int) Ingredient { return [...]Ingredient{r.Template, r.Base, r.Addition}[n] }

func (b *Book) Fuel(s item.Stack) (registry.Fuel, bool) {
	f, ok := b.fuels[s.Item]
	return f, ok && !s.Empty()
}

func (b *Book) BrewFuel(s item.Stack) (registry.BrewFuel, bool) {
	f, ok := b.brewFuels[s.Item]
	return f, ok && !s.Empty()
}

// Reagent reports whether s can go on top of a brewing stand.
func (b *Book) Reagent(s item.Stack) bool { return !s.Empty() && b.brews[s.Item] != nil }

// Bottle reports whether s can go below a brewing stand.
func (b *Book) Bottle(s item.Stack) bool { return b.bottles.Has(s) }

// Brew returns what a reagent makes of one bottle.
func (b *Book) Brew(bottle, reagent item.Stack) (item.Stack, bool) {
	if bottle.Empty() || reagent.Empty() {
		return item.Stack{}, false
	}
	potion := b.Potion(bottle)
	if potion == "" {
		return item.Stack{}, false
	}
	for _, r := range b.brews[reagent.Item] {
		if r.input != bottle.Item || r.potion != "" && r.potion != potion {
			continue
		}
		if r.keep {
			return b.withPotion(r.output, potion), true
		}
		return r.output, true
	}
	return item.Stack{}, false
}

// Sets returns the items that fit certain input slots, by the names clients know the sets under.
func (b *Book) Sets() map[key.Key][]registry.ID {
	cooked := func(at Station) []registry.ID {
		var ids Ingredient
		for id := range b.cooking[at] {
			ids = append(ids, id)
		}
		return union([]Ingredient{ids})
	}
	forged := func(slot int) []registry.ID {
		var parts []Ingredient
		for i := range b.smithing {
			parts = append(parts, b.smithing[i].slot(slot))
		}
		return union(parts)
	}
	sets := map[key.Key][]registry.ID{
		"minecraft:furnace_input": cooked(Furnace), "minecraft:blast_furnace_input": cooked(BlastFurnace),
		"minecraft:smoker_input": cooked(Smoker), "minecraft:campfire_input": cooked(Campfire),
		"minecraft:smithing_template": forged(0), "minecraft:smithing_base": forged(1), "minecraft:smithing_addition": forged(2),
	}
	if b.brewsFiled {
		var reagents, bottles Ingredient
		for id, rows := range b.brews {
			reagents = append(reagents, id)
			for _, r := range rows {
				bottles = append(bottles, r.input)
			}
		}
		sets["minecraft:brewing_reagent"], sets["minecraft:brewing_input"] = union([]Ingredient{reagents}), union([]Ingredient{bottles})
	}
	return sets
}
