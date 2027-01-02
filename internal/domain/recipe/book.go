// Package recipe knows what can be crafted, cooked, cut, forged and brewed.
package recipe

import (
	"errors"
	"fmt"
	"slices"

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
	Exact      []item.Stack // inputs that also need the right components
	Result     item.Stack
	Experience float32
	Ticks      int32
}

// inputs returns the items that may be cooked, whatever their components are.
func (r *Cooking) inputs() Ingredient {
	return union([]Ingredient{(&Choice{Items: r.Input, Exact: r.Exact}).all()})
}

// Cutting is one choice of a stonecutter.
type Cutting struct {
	Name   key.Key
	Input  Ingredient
	Exact  []item.Stack // inputs that also need the right components
	Result item.Stack
}

// Fits reports whether a stack can be cut like this. Shows is also true for one with the wrong components, which clients cannot tell.
func (r *Cutting) Fits(s item.Stack) bool { return r.Input.Has(s) || isOneOf(r.Exact, s) }

func (r *Cutting) Shows(s item.Stack) bool { return r.Inputs().Has(s) }

// Inputs are the items that clients offer it for.
func (r *Cutting) Inputs() Ingredient {
	if len(r.Exact) == 0 {
		return r.Input
	}
	return union([]Ingredient{(&Choice{Items: r.Input, Exact: r.Exact}).all()})
}

// Smithing upgrades or trims a piece of equipment. Pattern is set for trims.
type Smithing struct {
	Name                     key.Key
	Template, Base, Addition Ingredient
	Exact                    [3][]item.Stack // of the three inputs, those that also need the right components
	Result                   Result
	Pattern                  string
}

const forgedBase = 1 // among the inputs

type brew struct {
	name   key.Key // "" for those of a version without recipes for it
	input  registry.ID
	potion string // "" takes any
	output item.Stack
	keep   bool // the potion stays the same
}

type oven struct {
	at Station
	*Cooking
}

// Book holds the recipes of a server. Only the tick goroutine may change it, while nobody else looks at it.
type Book struct {
	Items        *item.Catalog
	Enchantments *enchant.Table
	// Grows reports whether there can be a map with more land than one has. Nil stands for never.
	Grows func(item.Stack) bool
	// Finish completes what somebody takes out of a crafting grid. It may be nil.
	Finish func(item.Stack) item.Stack

	crafting   []*Entry
	byItem     map[registry.ID][]*Entry
	anyItem    []*Entry
	ovens      []oven // the first one that fits wins
	cooking    [stations]map[registry.ID][]*Cooking
	cooked     map[key.Key]*Cooking
	cutting    []Cutting
	smithing   []Smithing
	first      *lists                 // before the first change, nil until then
	brews      map[registry.ID][]brew // by reagent
	mixes      []Mix
	bottles    Ingredient
	listed     map[*registry.ID][]registry.ID // ingredients by their first item, those whose files have another order
	brewsFiled bool
	rev        uint64
}

// Rev grows when recipes or mixes come or go.
func (b *Book) Rev() uint64 { return b.rev }

// Load reads the recipe files of a version and its datapacks. A file with a mistake is left out and named in the error,
// the book works without it.
func Load(c *item.Catalog, enchantments *enchant.Table) (*Book, error) {
	b := &Book{
		Items: c, Enchantments: enchantments,
		byItem: map[registry.ID][]*Entry{}, brews: map[registry.ID][]brew{}, cooked: map[key.Key]*Cooking{},
		listed: map[*registry.ID][]registry.ID{},
	}
	var problems []error
	for _, path := range c.Data.List("data/") {
		name, ok := registry.NameOf(path, "recipe", ".json")
		if !ok {
			continue
		}
		doc, _ := c.Data.File(path)
		if err := b.read(name, doc); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
	}
	b.index()
	b.addBrewing()
	return b, errors.Join(problems...)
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
	b.indexCooking()
}

func (b *Book) indexCooking() {
	for i := range b.cooking {
		b.cooking[i] = map[registry.ID][]*Cooking{}
	}
	for _, o := range b.ovens {
		for _, id := range o.inputs() {
			b.cooking[o.at][id] = append(b.cooking[o.at][id], o.Cooking)
		}
	}
}

// addBrewing files the brewing table of versions that have no brewing recipes.
func (b *Book) addBrewing() {
	if !b.brewsFiled {
		for _, r := range b.Items.Data.Brewing {
			row := brew{input: r.Container, output: item.Stack{Item: r.Result, Count: 1}, keep: r.ResultPotion == registry.None}
			if r.Potion != registry.None {
				row.potion = string(b.Items.Name("minecraft:potion", r.Potion))
			}
			if !row.keep {
				row.output = b.withPotion(row.output, string(b.Items.Name("minecraft:potion", r.ResultPotion)))
			}
			b.brews[r.Reagent] = append(b.brews[r.Reagent], row)
		}
	}
	bottles, tagged := b.Items.Entries(itemRegistry, "#brewing_potion_inputs")
	if !tagged {
		bottles, _ = b.Items.Entries(itemRegistry, "glass_bottle")
	}
	bottles = slices.Clone(bottles)
	for _, rows := range b.brews {
		for _, r := range rows {
			if bottles = append(bottles, r.input); !tagged {
				bottles = append(bottles, r.output.Item)
			}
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
	for _, r := range b.cooking[at][s.Item] {
		if r.Input.Has(s) || isOneOf(r.Exact, s) {
			return r
		}
	}
	return nil
}

// Cooking returns a recipe by name, or nil.
func (b *Book) Cooking(name key.Key) *Cooking { return b.cooked[name] }

// Cuttings returns every stonecutter recipe in the order clients number them.
func (b *Book) Cuttings() []Cutting { return b.cutting }

// Cut returns the choices that clients see in a stonecutter for s. Some of them may not fit.
func (b *Book) Cut(dst []*Cutting, s item.Stack) []*Cutting {
	for i := range b.cutting {
		if b.cutting[i].Shows(s) {
			dst = append(dst, &b.cutting[i])
		}
	}
	return dst
}

// Cuttable reports whether a stonecutter offers anything for s.
func (b *Book) Cuttable(s item.Stack) bool {
	return slices.ContainsFunc(b.cutting, func(r Cutting) bool { return r.Fits(s) })
}

// Forge returns what a smithing table makes.
func (b *Book) Forge(template, base, addition item.Stack) (item.Stack, *Smithing) {
	for i := range b.smithing {
		r := &b.smithing[i]
		if !r.takes(0, template) || !r.takes(forgedBase, base) || !r.takes(2, addition) {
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

func (b *Book) FitsSmithing(slot int, s item.Stack) bool {
	return slices.ContainsFunc(b.smithing, func(r Smithing) bool { return r.input(slot).Has(s) || isOneOf(r.Exact[slot], s) })
}

func (r *Smithing) input(n int) Ingredient { return [...]Ingredient{r.Template, r.Base, r.Addition}[n] }

// slot returns the items that may lie in a slot, whatever their components are.
func (r *Smithing) slot(n int) Ingredient {
	if len(r.Exact[n]) == 0 {
		return r.input(n)
	}
	return union([]Ingredient{(&Choice{Items: r.input(n), Exact: r.Exact[n]}).all()})
}

// takes reports whether s is right for an input. Only the base has to be there when a recipe names nothing.
func (r *Smithing) takes(n int, s item.Stack) bool {
	if len(r.Exact[n]) > 0 {
		return r.input(n).Has(s) || isOneOf(r.Exact[n], s)
	}
	return n == forgedBase && r.Base.Has(s) || n != forgedBase && r.input(n).optional(s)
}

func (b *Book) Fuel(s item.Stack) (registry.Fuel, bool) {
	t, data := b.Items.Types.CookingFuel, b.Items.Data
	if like := b.Items.Like(s, t); like != registry.None {
		return data.Fuel(like)
	}
	ticks, fastTicks, burns := b.provided(s, t, "burn_time", func(id registry.ID) (float64, float64) {
		f, _ := data.Fuel(id)
		return float64(f.Ticks), float64(f.FastTicks)
	})
	speed, fastSpeed, _ := b.provided(s, t, "speed_multiplier", func(id registry.ID) (float64, float64) {
		f, _ := data.Fuel(id)
		return float64(f.Speed), float64(f.FastSpeed)
	})
	return registry.Fuel{Item: s.Item, Ticks: int32(ticks), FastTicks: int32(fastTicks), Speed: float32(speed), FastSpeed: float32(fastSpeed)}, burns
}

// Burns reports whether s is fuel for furnaces, however long it lasts there.
func (b *Book) Burns(s item.Stack) bool {
	_, ok := b.Fuel(s)
	return ok || !s.Empty() && b.Items.Has(s, b.Items.Types.CookingFuel)
}

// Heats reports whether s is fuel for brewing stands, however often it can be used there.
func (b *Book) Heats(s item.Stack) bool {
	_, ok := b.BrewingFuel(s)
	return ok || !s.Empty() && b.Items.Has(s, b.Items.Types.BrewingFuel)
}

func (b *Book) BrewingFuel(s item.Stack) (registry.BrewingFuel, bool) {
	t, data := b.Items.Types.BrewingFuel, b.Items.Data
	if like := b.Items.Like(s, t); like != registry.None {
		return data.BrewingFuel(like)
	}
	_, uses, burns := b.provided(s, t, "uses", func(id registry.ID) (float64, float64) {
		f, _ := data.BrewingFuel(id)
		return 0, float64(f.Uses)
	})
	_, speed, _ := b.provided(s, t, "speed_multiplier", func(id registry.ID) (float64, float64) {
		f, _ := data.BrewingFuel(id)
		return 0, float64(f.Speed)
	})
	return registry.BrewingFuel{Item: s.Item, Uses: int32(uses), Speed: float32(speed)}, burns
}

// provided returns a number of a component that only this stack has, for a furnace and for the faster ones. The number
// is there itself, or by the name that an item of the game uses too.
func (b *Book) provided(s item.Stack, t registry.ID, field string, of func(registry.ID) (float64, float64)) (usual, fast float64, ok bool) {
	own, _ := b.Items.Get(s, t)
	about, _ := own.(*nbt.Compound)
	v, _ := about.Get(field)
	if n, ok := nbt.AsFloat64(v); ok {
		return n, n, n > 0
	}
	id := b.Items.Named(t, field, v)
	if id == registry.None {
		return 0, 0, false
	}
	usual, fast = of(id)
	return usual, fast, true
}

// Reagent reports whether s can go on top of a brewing stand.
func (b *Book) Reagent(s item.Stack) bool {
	return !s.Empty() && (b.brews[s.Item] != nil || slices.ContainsFunc(b.mixes, func(m Mix) bool { return m.Reagent.has(s) }))
}

// Bottle reports whether s can go below a brewing stand.
func (b *Book) Bottle(s item.Stack) bool {
	return b.bottles.Has(s) || slices.ContainsFunc(b.mixes, func(m Mix) bool { return m.Input.has(s) })
}

// Brew returns what a reagent makes of one bottle.
func (b *Book) Brew(bottle, reagent item.Stack) (item.Stack, bool) {
	if bottle.Empty() || reagent.Empty() {
		return item.Stack{}, false
	}
	for i := range b.mixes {
		if m := &b.mixes[i]; m.Reagent.has(reagent) && m.Input.has(bottle) {
			return m.Result, true
		}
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
		for i := range b.mixes {
			reagents, bottles = append(reagents, b.mixes[i].Reagent.all()...), append(bottles, b.mixes[i].Input.all()...)
		}
		sets["minecraft:brewing_reagent"], sets["minecraft:brewing_input"] = union([]Ingredient{reagents}), union([]Ingredient{bottles})
	}
	return sets
}
