package recipe

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// sorted fails when a list in the book is not what sorting all recipes anew gives.
func (b *Book) sorted(t *testing.T, what string) {
	t.Helper()
	fresh := &Book{Items: b.Items, crafting: b.crafting, ovens: b.ovens}
	fresh.reindex()
	if !reflect.DeepEqual(b.byItem, fresh.byItem) || !slices.Equal(b.anyItem, fresh.anyItem) || !reflect.DeepEqual(b.cooking, fresh.cooking) {
		t.Fatalf("%s: %d and %d lists for crafting, %d and %d recipes for any item", what, len(b.byItem), len(fresh.byItem), len(b.anyItem), len(fresh.anyItem))
	}
}

// names returns what Bukkit knows of a book.
func (b *Book) names() []key.Key {
	return slices.Sorted(maps.Keys((&lists{b.crafting, b.ovens, b.cooked, b.cutting, b.smithing, b.brews}).entries()))
}

// changes adds, removes and brings back recipes at random and looks at all lists after each step.
func (b *Book) changes(t *testing.T, rounds int) {
	r := rand.New(rand.NewPCG(1, 2))
	count := len(b.Items.Data.Items)
	some := func() item.Stack { return item.Stack{Item: registry.ID(1 + r.IntN(count-1)), Count: 1} }
	choice := func() (c Choice) {
		for range 1 + r.IntN(4) {
			if r.IntN(4) == 0 {
				c.Exact = append(c.Exact, b.Items.With(some(), b.Items.Types.CustomName, "special"))
			} else {
				c.Items = append(c.Items, some().Item)
			}
		}
		if c.Items = union([]Ingredient{c.Items}); r.IntN(8) == 0 {
			c.Test = func(item.Stack) bool { return true }
		}
		return c
	}
	var gone []key.Key
	for i := range rounds {
		name, what := key.Key(fmt.Sprintf("my:%d", i)), ""
		names := b.names()
		var err error
		switch r.IntN(6) {
		case 0:
			what, err = "shaped", b.AddCrafting(name, 2, []Choice{choice(), {}, choice(), choice()}, some())
		case 1:
			what, err = "shapeless", b.AddCrafting(name, 0, []Choice{choice(), choice()}, some())
		case 2:
			c := choice()
			what, err = "cooking", b.AddCooking(Station(r.IntN(int(stations))), Cooking{Name: name, Input: c.Items, Exact: c.Exact, Result: some(), Ticks: 1})
		case 3:
			if what = "turned"; r.IntN(8) == 0 {
				what = "restored"
				b.Restore()
				gone = nil
			} else {
				err = b.AddTransmute(name, choice(), choice(), Result{Item: some().Item, Count: 1})
			}
		case 4:
			if len(gone) > 0 {
				what = "returned"
				n := r.IntN(len(gone))
				had := b.Has(gone[n])
				if err = b.Return(gone[n]); err != nil && !had && slices.ContainsFunc(b.first.crafting, func(e *Entry) bool { return e.Name == gone[n] }) {
					t.Fatal(err)
				}
				err = nil
			}
		default:
			if len(names) > 0 {
				what = "removed"
				name = names[r.IntN(len(names))]
				if gone = append(gone, name); !b.Remove(name) || b.Has(name) {
					t.Fatalf("%s is still there", name)
				}
			}
		}
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		b.sorted(t, fmt.Sprintf("round %d, %s", i, what))
	}
	for _, name := range b.names() {
		b.Remove(name)
	}
	b.sorted(t, "cleared")
	if left := b.names(); len(left)+len(b.byItem)+len(b.anyItem) > 0 {
		t.Errorf("%v are left", left)
	}
	for i := range b.cooking {
		if len(b.cooking[i]) > 0 {
			t.Errorf("station %d still cooks", i)
		}
	}
	b.Restore()
	b.sorted(t, "restored")
}

func TestListsFollowChanges(t *testing.T) { smallBook(t).changes(t, 2000) }

func TestPackListsFollowChanges(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		b, err := load(t, d)
		if err != nil {
			t.Fatal(err)
		}
		before := b.names()
		b.changes(t, 200)
		if !slices.Equal(b.names(), before) {
			t.Error("not all recipes of the game came back")
		}
	})
}

// largeBook has as many recipes as the game.
func largeBook(b *testing.B) *Book {
	specs, files := make([]itemtest.Spec, 1000), map[string]string{}
	for i := range specs {
		specs[i].Name = fmt.Sprintf("i%d", i)
	}
	for i := range 1200 {
		files[fmt.Sprintf("data/minecraft/recipe/c%d.json", i)] =
			fmt.Sprintf(`{"type":"crafting_shaped","key":{"#":["i%d","i%d"],"|":"i%d"},"pattern":["## ","#| "," | "],"result":{"id":"i1"}}`, i%900+1, i%900+2, i%50+1)
	}
	for i, kind := range []string{"smelting", "blasting", "smoking", "campfire_cooking"} {
		for n := range 50 {
			files[fmt.Sprintf("data/minecraft/recipe/f%d_%d.json", i, n)] = fmt.Sprintf(`{"type":%q,"ingredient":"i%d","result":{"id":"i1"}}`, kind, n*7+1)
		}
	}
	d := itemtest.Data(specs...)
	itemtest.Files(d, files)
	book, err := load(b, d)
	if err != nil {
		b.Fatal(err)
	}
	return book
}

func BenchmarkRemoveAll(b *testing.B) {
	book := largeBook(b)
	names := book.names()
	b.ReportAllocs()
	for b.Loop() {
		for _, name := range names {
			book.Remove(name)
		}
		book.Restore()
	}
}

func BenchmarkAddCooking(b *testing.B) {
	book := largeBook(b)
	in, out := Ingredient{book.stack("i3", 1).Item}, book.stack("i1", 1)
	b.ReportAllocs()
	for b.Loop() {
		for i := range 100 {
			if err := book.AddCooking(Furnace, Cooking{Name: key.Key(fmt.Sprint("my:", i)), Input: in, Result: out, Ticks: 1}); err != nil {
				b.Fatal(err)
			}
		}
		book.Restore()
	}
}
