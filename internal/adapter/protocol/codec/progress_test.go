package codec

import (
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// displays holds the numbers that recipes consist of in each version: three kinds of slots, and the items of the stations.
var displays = [len(releases)]struct{ item, stack, composite, table, furnace, blast, smoker, campfire, cutter, smith string }{
	{"02", "03", "07", "cc02", "ce02", "cc0a", "cb0a", "df0a", "d10a", "d00a"},
	{"04", "05", "0a", "cd02", "cf02", "cd0a", "cc0a", "e00a", "d20a", "d10a"},
	{"04", "05", "0a", "e802", "ea02", "eb0a", "ea0a", "fe0a", "f00a", "ef0a"},
	{"04", "05", "0a", "9503", "9703", "e40b", "e30b", "f70b", "e90b", "e80b"},
	{"04", "05", "0a", "a103", "a303", "fe0b", "fd0b", "910c", "830c", "820c"},
}

type progressVector struct {
	packet  string
	message out.Message
	hex     string
}

const bare = "0000" // an item without components of its own

var worn = item.Stack{Item: 1, Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: 3, Data: int32(5)}}, Removed: []registry.ID{12}}}

func (r release) stack(id, count, patch string) string {
	if r.protocol < 775 {
		return count + id + patch
	}
	return id + count + patch
}

// recipeVectors were written by hand from the layouts of the bots, like advancementVectors.
func recipeVectors(r release) []progressVector {
	d := displays[releaseOf(r.protocol)]
	const gap, fuel = "00", "01"
	first, second := d.item+"01", d.item+"02"
	either := d.composite + "02" + first + second
	result := d.stack + r.stack("03", "04", bare) + d.item
	shapedHex := "01" + "02" + "02" + "04" + first + gap + either + d.stack + r.stack("01", "01", "0101"+"0305"+"0c") + result + d.table
	mixedHex := "00" + "02" + first + d.composite + "02" + second + d.stack + r.stack("01", "01", bare) + result + d.table
	cookedHex := func(station string) string { return "02" + first + fuel + result + station + "c801" + "3eb33333" }
	cutHex := "03" + either + result + d.cutter
	forgedHex := "04" + gap + first + either + result + d.smith

	one, two, made := recipe.Choice{Items: recipe.Ingredient{1}}, recipe.Choice{Items: recipe.Ingredient{1, 2}}, item.Stack{Item: 3, Count: 4}
	shaped := &recipe.View{Form: recipe.Shaped, Category: "crafting_equipment", Width: 2, Height: 2, Inputs: []recipe.Choice{one, {}, two, {Exact: []item.Stack{worn}}}, Result: made}
	tall := &recipe.View{Form: recipe.Shaped, Width: 1, Height: 2, Inputs: []recipe.Choice{one, one}, Result: made}
	mixed := &recipe.View{Form: recipe.Shapeless, Inputs: []recipe.Choice{one, {Items: recipe.Ingredient{2}, Exact: []item.Stack{{Item: 1, Count: 1}}}}, Result: made}
	cooked := func(at recipe.Station) *recipe.View {
		return &recipe.View{Form: recipe.Cooked, Category: "smoker_food", At: at, Inputs: []recipe.Choice{one}, Result: made, Ticks: 200, Experience: 0.35}
	}
	cut := &recipe.View{Form: recipe.Cut, Category: "stonecutter", Inputs: []recipe.Choice{two}, Result: made}
	listed := &recipe.View{Form: recipe.Cut, Inputs: []recipe.Choice{{Items: recipe.Ingredient{1, 2}, Listed: []registry.ID{2, 1}}}, Result: made}
	forged := &recipe.View{Form: recipe.Forged, Category: "smithing", Inputs: []recipe.Choice{{}, one, two}, Result: made}
	return []progressVector{
		{"place_ghost_recipe", &out.GhostRecipe{Container: 300, Recipe: shaped}, "ac02" + shapedHex},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: tall}, "01" + "01" + "01" + "02" + "02" + first + first + result + d.table},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: mixed}, "01" + mixedHex},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: cooked(recipe.Furnace)}, "01" + cookedHex(d.furnace)},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: cooked(recipe.BlastFurnace)}, "01" + cookedHex(d.blast)},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: cooked(recipe.Smoker)}, "01" + cookedHex(d.smoker)},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: cooked(recipe.Campfire)}, "01" + cookedHex(d.campfire)},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: cut}, "01" + cutHex},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: forged}, "01" + forgedHex},
		{"place_ghost_recipe", &out.GhostRecipe{Container: 1, Recipe: listed}, "01" + "03" + d.composite + "02" + second + first + result + d.cutter},
		{"recipe_book_add", &out.RecipeBook{Reset: true, Added: []out.BookRecipe{{ID: 300, Recipe: shaped, Toast: true, New: true},
			{ID: 7, Group: 5, Recipe: cooked(recipe.Smoker), New: true}, {ID: 8, Recipe: forged, Toast: true}, {Recipe: cut}}}, "04" +
			"ac02" + shapedHex + "00" + "02" + "01" + "03" + "0201" + "030102" + "0201" + "03" +
			"07" + cookedHex(d.smoker) + "05" + "09" + "01" + "01" + "0201" + "02" +
			"08" + forgedHex + "00" + "0b" + "01" + "02" + "0201" + "030102" + "01" +
			"00" + cutHex + "00" + "0a" + "01" + "01" + "030102" + "00" +
			"01"},
		{"recipe_book_add", &out.RecipeBook{}, "0000"},
		{"recipe_book_remove", &out.RecipesLost{IDs: []int32{1, 300}}, "0201ac02"},
		{"recipe_book_settings", &out.RecipeSettings{Books: [4]out.BookState{{Open: true}, {Filtering: true}, {Open: true, Filtering: true}}}, "0100000101010000"},
	}
}

func advancementVectors(r release) []progressVector {
	const a, b, c, d, e = "046d793a61", "046d793a62", "046d793a63", "046d793a64", "046d793a65"
	shown, last := "", "3f800000"+"40200000"
	if r.protocol < 777 {
		shown, last = last, shown
	}
	title, about := text.Plain("t"), text.Plain("d")
	head := "01" + "08000174" + "08000164"
	root := &out.Advancement{Name: "my:a", X: 1, Y: 2.5, Telemetry: true, Requirements: [][]string{{"a", "b"}, {"c"}},
		Display: &out.AdvancementDisplay{Title: title, Description: about, Icon: worn, Frame: 2, Background: "my:b", Toast: true, Hidden: true}}
	rootHex := a + "00" + head + r.stack("01", "01", "0101"+"0305"+"0c") + "02" + "00000007" + b + shown + "02" + "0201610162" + "010163" + "01" + last
	undrawn := &out.Advancement{Name: "my:c", Parent: "my:a", X: 1, Y: 2.5, Requirements: [][]string{{"a"}}}
	undrawnHex := c + "01" + a + "00" + "01" + "010161" + "00" + last
	leaf := &out.Advancement{Name: "my:d", Parent: "my:c", X: 1, Y: 2.5,
		Display: &out.AdvancementDisplay{Title: title, Description: about, Icon: item.Stack{Item: 3, Count: 1}, Frame: 1, Hidden: true}}
	leafHex := d + "01" + c + head + r.stack("03", "01", bare) + "01" + "00000004" + shown + "00" + "00" + last
	plain := func(background key.Key, toast bool, flags string) progressVector {
		x := &out.Advancement{Name: "my:e", X: 1, Y: 2.5, Display: &out.AdvancementDisplay{Title: title, Description: about, Icon: item.Stack{Item: 3, Count: 1}, Background: background, Toast: toast}}
		return progressVector{"update_advancements", &out.Advancements{Added: []*out.Advancement{x}},
			"00" + "01" + e + "00" + head + r.stack("03", "01", bare) + "00" + flags + shown + "00" + "00" + last + "00" + "00" + "00"}
	}
	return []progressVector{
		plain("my:b", false, "00000001"+b), plain("", true, "00000002"),
		{"update_advancements", &out.Advancements{Reset: true, Toasts: true, Added: []*out.Advancement{root, undrawn, leaf}, Removed: []key.Key{"my:e"},
			Progress: []out.AdvancementProgress{{Name: "my:a", Criteria: []out.Criterion{{Name: "a", At: 1700000000000}, {Name: "b"}}}, {Name: "my:d"}}},
			"01" + "03" + rootHex + undrawnHex + leafHex + "01" + e + "02" + a + "02" + "0161" + "01" + "0000018bcfe56800" + "0162" + "00" + d + "00" + "01"},
		{"update_advancements", &out.Advancements{}, "0000000000"},
		{"select_advancements_tab", &out.AdvancementTab{Tab: "my:a"}, "01" + a},
		{"select_advancements_tab", &out.AdvancementTab{}, "00"},
	}
}

func checkProgress(t *testing.T, r release, c *Codec) {
	t.Helper()
	_, packets := smallDataOf(r)
	for _, v := range append(recipeVectors(r), advancementVectors(r)...) {
		want := hex.EncodeToString(wireVarInt(int32(slices.Index(packets["play.clientbound"], v.packet)))) + v.hex
		if b, err := c.Append(nil, v.message); err != nil || hex.EncodeToString(b) != want {
			t.Errorf("%s %s: got %x, %v, want %s", r.name, v.packet, b, err, want)
		}
	}
}

func TestProgressOut(t *testing.T) {
	for _, r := range releases {
		checkProgress(t, r, smallOf(t, r))
	}
}

func TestInvalidProgress(t *testing.T) {
	one, made := recipe.Choice{Items: recipe.Ingredient{1}}, item.Stack{Item: 3, Count: 1}
	ghost := func(v recipe.View) out.Message { return &out.GhostRecipe{Recipe: &v} }
	three := []recipe.Choice{one, one, one}
	messages := map[string]out.Message{
		"a cell too few":        ghost(recipe.View{Form: recipe.Shaped, Width: 2, Height: 2, Inputs: three, Result: made}),
		"a cell too many":       ghost(recipe.View{Form: recipe.Shaped, Width: 1, Height: 2, Inputs: three, Result: made}),
		"nothing to cook":       ghost(recipe.View{Form: recipe.Cooked, Result: made}),
		"two things to cook":    ghost(recipe.View{Form: recipe.Cooked, Inputs: three[:2], Result: made}),
		"nothing to cut":        ghost(recipe.View{Form: recipe.Cut, Result: made}),
		"no addition":           ghost(recipe.View{Form: recipe.Forged, Inputs: three[:2], Result: made}),
		"no result":             ghost(recipe.View{Form: recipe.Shapeless, Inputs: three}),
		"an unknown input":      ghost(recipe.View{Form: recipe.Cut, Inputs: []recipe.Choice{{Items: recipe.Ingredient{5000}}}, Result: made}),
		"a page without a name": &out.RecipeBook{Added: []out.BookRecipe{{Recipe: &recipe.View{Form: recipe.Cut, Inputs: three[:1], Result: made}}}},
		"an unknown page":       &out.RecipeBook{Added: []out.BookRecipe{{Recipe: &recipe.View{Form: recipe.Cut, Category: "x", Inputs: three[:1], Result: made}}}},
		"a malformed tab":       &out.AdvancementTab{Tab: "My Tab"},
		"no icon":               &out.Advancements{Added: []*out.Advancement{{Name: "my:a", Display: &out.AdvancementDisplay{}}}},
	}
	for _, r := range releases {
		c := smallOf(t, r)
		for name, m := range messages {
			if b, err := c.Append([]byte{7}, m); err == nil || len(b) != 1 {
				t.Errorf("%s: %s gives %x, %v", r.name, name, b, err)
			}
		}
	}
}

func TestProgressIn(t *testing.T) {
	const settings, seen, tab = "recipe_book_change_settings", "recipe_book_seen_recipe", "seen_advancements"
	for _, r := range releases {
		c := smallOf(t, r)
		for _, v := range []struct {
			packet, hex string
			message     in.Message
			err         error
		}{
			{settings, "000100", in.RecipeBook{Open: true}, nil},
			{settings, "010001", in.RecipeBook{Book: 1, Filtering: true}, nil},
			{settings, "020101", in.RecipeBook{Book: 2, Open: true, Filtering: true}, nil},
			{settings, "030000", in.RecipeBook{Book: 3}, nil},
			{settings, "040000", nil, ErrOrdinal},
			{settings, "ffffffff0f0000", nil, ErrOrdinal},
			{settings, "0000", nil, wire.ErrTruncated},
			{settings, "00000000", nil, wire.ErrTrailing},
			{seen, "ac02", in.RecipeSeen{Display: 300}, nil},
			{seen, "", nil, wire.ErrTruncated},
			{tab, "00046d793a61", in.AdvancementTab{Tab: "my:a"}, nil},
			{tab, "01", in.AdvancementTab{}, nil},
			{tab, "02", nil, ErrOrdinal},
			{tab, "02046d793a61", nil, ErrOrdinal},
			{tab, "ffffffff0f", nil, ErrOrdinal},
			{tab, "00", nil, wire.ErrTruncated},
			{tab, "0004413a6263", nil, ErrKey},
			{tab, "01046d793a61", nil, wire.ErrTrailing},
		} {
			id := slices.IndexFunc(c.in, func(b boundIn) bool { return b.name == v.packet })
			if m, err := c.Decode(append(wireVarInt(int32(id)), unhex(t, v.hex)...)); !errors.Is(err, v.err) || m != v.message {
				t.Errorf("%s %s %s: got %+v, %v, want %+v, %v", r.name, v.packet, v.hex, m, err, v.message, v.err)
			}
		}
	}
}
