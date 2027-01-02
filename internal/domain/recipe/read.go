package recipe

import (
	"fmt"
	"slices"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	// Before this protocol the special recipes had no parameters in their files.
	specialsInFiles = 775
	// Since this protocol cooking files always name their time, and faster stations burn hotter instead.
	cookingTimeInFiles = 777
)

// oldSpecials gives the special recipes of versions without parameters the form of the newer files.
var oldSpecials = map[string]string{
	"minecraft:crafting_decorated_pot": `{"back":"#decorated_pot_ingredients","left":"#decorated_pot_ingredients","right":"#decorated_pot_ingredients",
		"front":"#decorated_pot_ingredients","result":{"id":"decorated_pot"}}`,
	"minecraft:crafting_special_armordye":           `{"target":"#dyeable","result":{}}`,
	"minecraft:crafting_special_bannerduplicate":    `{"banner":"#banners"}`,
	"minecraft:crafting_special_bookcloning":        `{"source":"written_book","material":"#book_cloning_target","result":{}}`,
	"minecraft:crafting_special_firework_rocket":    `{"shell":"paper","fuel":"gunpowder","star":"firework_star","result":{"id":"firework_rocket","count":3}}`,
	"minecraft:crafting_special_firework_star_fade": `{"target":"firework_star","result":{}}`,
	"minecraft:crafting_special_firework_star": `{"fuel":"gunpowder","trail":"diamond","twinkle":"glowstone_dust","result":{"id":"firework_star"},
		"shapes":{"large_ball":"fire_charge","star":"gold_nugget","burst":"feather","creeper":"#skulls"}}`,
	"minecraft:crafting_special_mapcloning": `{"input":"filled_map","material":"map","material_count":{"min":1,"max":8},
		"add_material_count_to_result":true,"result":{}}`,
	"minecraft:crafting_special_mapextending":     `{"map":"filled_map","material":"paper","result":{}}`,
	"minecraft:crafting_special_shielddecoration": `{"banner":"#banners","target":"shield","result":{}}`,
	"minecraft:crafting_special_tippedarrow":      `{"source":"lingering_potion","material":"arrow","result":{"id":"tipped_arrow","count":8}}`,
}

func (b *Book) read(name key.Key, doc []byte) error {
	n, err := datafile.Parse(doc)
	if err != nil {
		return err
	}
	kind := n.Field("type").Name()
	if old := oldSpecials[kind]; old != "" && b.Items.Data.Version.Protocol < specialsInFiles {
		if n, err = datafile.Parse([]byte(old)); err != nil {
			return err
		}
	}
	add := b.reader(name, kind, n)
	if add == nil {
		return fmt.Errorf("unknown recipe type %q", kind)
	}
	if n.Err() == nil {
		add()
	}
	return n.Err()
}

// reader parses one recipe and returns the function that adds it, or nil for an unknown type.
func (b *Book) reader(name key.Key, kind string, n datafile.Node) func() {
	part := func(field string) Ingredient { return b.ingredient(n.Field(field)) }
	stack := func(field string) item.Stack { return n.Field(field).Stack(b.Items) }
	craft := func(c crafter) func() {
		return func() { b.crafting = append(b.crafting, &Entry{Name: name, crafter: c}) }
	}
	switch kind {
	case "minecraft:crafting_shaped":
		return craft(b.readShaped(n))
	case "minecraft:crafting_shapeless":
		r := &shapeless{result: stack("result")}
		for _, p := range n.Field("ingredients").List() {
			r.parts = append(r.parts, b.ingredient(p))
		}
		if len(r.parts) == 0 || len(r.parts) > maxCells {
			n.Field("ingredients").Failf("%d ingredients", len(r.parts))
		}
		return craft(r)
	case "minecraft:crafting_transmute", "minecraft:crafting_special_mapcloning":
		least, most := bounds(n.Field("material_count"), 1, 1)
		if least < 1 || most >= maxCells || least > most {
			n.Field("material_count").Failf("want a range within 1 and %d", maxCells-1)
		}
		return craft(&transmute{
			input: part("input"), material: part("material"), min: least, max: most,
			addCount: n.Field("add_material_count_to_result").BoolOr(false), result: b.result(n.Field("result")),
		})
	case "minecraft:crafting_dye", "minecraft:crafting_special_armordye":
		return craft(&dye{target: part("target"), dyes: b.dyes(n), result: b.result(n.Field("result"))})
	case "minecraft:crafting_imbue", "minecraft:crafting_special_tippedarrow":
		return craft(&imbue{source: part("source"), material: part("material"), result: stack("result")})
	case "minecraft:crafting_decorated_pot":
		return craft(&decoratedPot{back: part("back"), left: part("left"), right: part("right"), front: part("front"), result: stack("result")})
	case "minecraft:crafting_special_bannerduplicate":
		return craft(&bannerDuplicate{banner: part("banner")})
	case "minecraft:crafting_special_bookcloning":
		return craft(&bookCloning{source: part("source"), material: part("material"), result: b.result(n.Field("result"))})
	case "minecraft:crafting_special_firework_rocket":
		return craft(&fireworkRocket{shell: part("shell"), fuel: part("fuel"), star: part("star"), result: stack("result")})
	case "minecraft:crafting_special_firework_star":
		r := &fireworkStar{dyes: b.dyes(n), fuel: part("fuel"), trail: part("trail"), twinkle: part("twinkle"), shapes: map[string]Ingredient{}, result: stack("result")}
		names, values := n.Field("shapes").Fields()
		for i, shape := range names {
			r.shapes[shape] = b.ingredient(values[i])
		}
		return craft(r)
	case "minecraft:crafting_special_firework_star_fade":
		return craft(&fireworkFade{target: part("target"), dyes: b.dyes(n), result: b.result(n.Field("result"))})
	case "minecraft:crafting_special_shielddecoration":
		return craft(&shieldDecoration{banner: part("banner"), target: part("target"), result: b.result(n.Field("result"))})
	case "minecraft:crafting_special_repairitem":
		return craft(repair{})
	case "minecraft:crafting_special_mapextending":
		return craft(&mapExtending{chart: part("map"), material: part("material"), result: b.result(n.Field("result"))})
	case "minecraft:smelting":
		return b.cook(name, Furnace, n)
	case "minecraft:blasting":
		return b.cook(name, BlastFurnace, n)
	case "minecraft:smoking":
		return b.cook(name, Smoker, n)
	case "minecraft:campfire_cooking":
		return b.cook(name, Campfire, n)
	case "minecraft:stonecutting":
		r := Cutting{Name: name, Input: part("ingredient"), Result: stack("result")}
		return func() { b.cutting = append(b.cutting, r) }
	case "minecraft:smithing_transform":
		r := Smithing{Name: name, Template: b.optional(n.Field("template")), Base: part("base"), Addition: b.optional(n.Field("addition")), Result: b.result(n.Field("result"))}
		return func() { b.smithing = append(b.smithing, r) }
	case "minecraft:smithing_trim":
		r := Smithing{Name: name, Template: part("template"), Base: part("base"), Addition: part("addition"), Pattern: n.Field("pattern").Name()}
		return func() { b.smithing = append(b.smithing, r) }
	case "minecraft:brewing":
		return b.readBrew(name, n)
	}
	return nil
}

func (b *Book) ingredient(n datafile.Node) Ingredient {
	if set := n.Set(b.Items, itemRegistry); set != nil {
		if listed, _ := b.Items.Listed(itemRegistry, n.NBT()); len(set) > 0 && !slices.Equal(listed, set) {
			b.listed[&set[0]] = listed
		}
		return set
	}
	return Ingredient{}
}

func (b *Book) optional(n datafile.Node) Ingredient {
	if !n.Present() {
		return nil
	}
	return b.ingredient(n)
}

// dyes reads the field dye. Versions without it take every dye.
func (b *Book) dyes(n datafile.Node) Ingredient {
	if in := n.Field("dye"); in.Present() {
		return b.ingredient(in)
	}
	var all Ingredient
	for i := range b.Items.Data.Items {
		if s := (item.Stack{Item: registry.ID(i), Count: 1}); b.Items.Color(s) != "" {
			all = append(all, s.Item)
		}
	}
	return all
}

func (b *Book) result(n datafile.Node) Result {
	r := Result{Item: registry.None, Count: n.Field("count").IntOr(1), Patch: n.Field("components").Patch(b.Items)}
	id := n.Field("id")
	if n.IsText() {
		id = n
	}
	if id.Present() {
		if r.Item = b.Items.Item(id.Key()); r.Item == registry.None {
			id.Failf("unknown item")
		}
	}
	if r.Count < 1 {
		n.Failf("count %d", r.Count)
	}
	return r
}

func bounds(n datafile.Node, least, most int32) (int32, int32) {
	if n.IsNumber() {
		return n.Int(), n.Int()
	}
	return n.Field("min").IntOr(least), n.Field("max").IntOr(most)
}

func (b *Book) readShaped(n datafile.Node) *shaped {
	names, values := n.Field("key").Fields()
	keys := map[rune]Ingredient{}
	for i, name := range names {
		symbol, size := utf8.DecodeRuneInString(name)
		if size != len(name) || symbol == ' ' {
			values[i].Failf("the key must be one character")
			continue
		}
		keys[symbol] = b.ingredient(values[i])
	}
	var rows [][]rune
	for _, row := range n.Field("pattern").List() {
		rows = append(rows, []rune(row.Text()))
	}
	r := &shaped{result: n.Field("result").Stack(b.Items)}
	rows = trimRows(rows)
	if len(rows) == 0 || len(rows) > 3 || len(rows[0]) > 3 {
		n.Field("pattern").Failf("want one to three rows of one to three characters")
		return r
	}
	r.width, r.height = len(rows[0]), len(rows)
	for _, row := range rows {
		if len(row) != r.width {
			n.Field("pattern").Failf("rows of different length")
			return r
		}
		for _, symbol := range row {
			in := keys[symbol]
			if in == nil && symbol != ' ' {
				n.Field("pattern").Failf("%q is not in the key", symbol)
			}
			if in != nil {
				r.filled++
			}
			r.cells = append(r.cells, in)
		}
	}
	return r
}

// trimRows drops empty rows and columns at the edges.
func trimRows(rows [][]rune) [][]rune {
	used := func(row []rune) bool { return slices.ContainsFunc(row, func(r rune) bool { return r != ' ' }) }
	first := slices.IndexFunc(rows, used)
	if first < 0 {
		return nil
	}
	last := first
	left, right := len(rows[first]), 0
	for i, row := range rows {
		if !used(row) {
			continue
		}
		last = i
		for x, symbol := range row {
			if symbol != ' ' {
				left, right = min(left, x), max(right, x+1)
			}
		}
	}
	out := make([][]rune, 0, 3)
	for _, row := range rows[first : last+1] {
		out = append(out, row[min(left, len(row)):min(right, len(row))])
	}
	return out
}

func (b *Book) cook(name key.Key, at Station, n datafile.Node) func() {
	ticks := int32(200)
	if at != Furnace && b.Items.Data.Version.Protocol < cookingTimeInFiles {
		ticks = 100
	}
	r := &Cooking{
		Name: name, Input: b.ingredient(n.Field("ingredient")), Result: n.Field("result").Stack(b.Items),
		Experience: float32(n.Field("experience").FloatOr(0)), Ticks: n.Field("cookingtime").IntOr(ticks),
	}
	if r.Ticks < 1 {
		n.Field("cookingtime").Failf("%d ticks", r.Ticks)
	}
	return func() {
		b.cooked[name] = r
		b.ovens = append(b.ovens, oven{at, r})
	}
}

func (b *Book) readBrew(name key.Key, n datafile.Node) func() {
	input, reagent := n.Field("input"), n.Field("reagent")
	output := n.Field("output").Stack(b.Items)
	bottles, reagents := b.ingredient(input.Field("item")), b.ingredient(reagent.Field("item"))
	potions := []string{""}
	if wanted := input.Field("potion_contents").Field("potions"); wanted.Present() {
		potions = potions[:0]
		for _, id := range wanted.Set(b.Items, "minecraft:potion") {
			potions = append(potions, string(b.Items.Name("minecraft:potion", id)))
		}
	}
	return func() {
		b.brewsFiled = true
		for _, r := range reagents {
			for _, bottle := range bottles {
				for _, potion := range potions {
					b.brews[r] = append(b.brews[r], brew{name: name, input: bottle, potion: potion, output: output})
				}
			}
		}
	}
}
