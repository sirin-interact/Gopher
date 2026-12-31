package enchant_test

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

func TestSeeded(t *testing.T) {
	r := enchant.NewSeeded(42)
	for i, bound := range []int{100, 100, 100, 100, 64, 64, 64, 64} {
		if got, want := r.IntN(bound), []int{30, 63, 48, 84, 19, 60, 17, 45}[i]; got != want {
			t.Errorf("number %d is %d, want %d", i, got, want)
		}
	}
	for i, want := range []float32{0.6655489, 0.09132457, 0.9033722} {
		if got := r.Float32(); got != want {
			t.Errorf("float %d is %v, want %v", i, got, want)
		}
	}
	if got := r.IntN(1<<30 | 5); got != 969067502 {
		t.Errorf("large bound gives %d", got)
	}
	for _, bound := range []int{1 << 31, 1<<31 + 7, 1 << 32} { // more than Java has
		high := false
		for range 100 {
			got := r.IntN(bound)
			if got < 0 || got >= bound {
				t.Fatalf("%d is out of %d", got, bound)
			}
			high = high || got >= bound/2
		}
		if !high {
			t.Errorf("nothing in the upper half of %d", bound)
		}
	}
}

func smallTable(t *testing.T) (*item.Catalog, *enchant.Table) {
	t.Helper()
	enchantable := map[string]any{"enchantable": nbt.NewCompound().Put("value", int32(10))}
	d := itemtest.Data(
		itemtest.Spec{Name: "book", Components: enchantable}, itemtest.Spec{Name: "enchanted_book", Stack: 1, Components: map[string]any{"stored_enchantments": nbt.NewCompound()}},
		itemtest.Spec{Name: "sword", Durability: 100, Components: enchantable}, itemtest.Spec{Name: "stone"},
	)
	entry := func(levels int32, items, exclusive string) *nbt.Compound {
		cost := func(base int32) *nbt.Compound {
			return nbt.NewCompound().Put("base", base).Put("per_level_above_first", int32(10))
		}
		return nbt.NewCompound().Put("max_level", levels).Put("weight", int32(5)).Put("anvil_cost", int32(1)).
			Put("min_cost", cost(1)).Put("max_cost", cost(40)).Put("supported_items", items).Put("exclusive_set", exclusive)
	}
	itemtest.Registry(d, "enchantment", []string{"mending", "sharpness", "smite"},
		entry(1, "sword", "#none"), entry(5, "sword", "#damage"), entry(5, "sword", "#damage"))
	itemtest.Tag(d, "enchantment", "damage", "sharpness", "smite")
	itemtest.Tag(d, "enchantment", "none")
	c, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	table, err := enchant.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, table
}

func TestTable(t *testing.T) {
	c, table := smallTable(t)
	id := func(name string) registry.ID { return c.ID(enchant.Registry, key.MC(name)) }
	sword := item.Stack{Item: c.Item("minecraft:sword"), Count: 1}
	if !table.Compatible(id("mending"), id("smite")) || table.Compatible(id("sharpness"), id("smite")) || table.Compatible(id("smite"), id("smite")) {
		t.Error("wrong compatibility")
	}
	if !table.Fits(id("smite"), sword) || table.Fits(id("smite"), item.Stack{Item: c.Item("minecraft:stone"), Count: 1}) || table.Fits(99, sword) {
		t.Error("wrong items")
	}
	sharp := table.Enchant(sword, []enchant.Level{{ID: id("sharpness"), Level: 3}})
	sharp = table.Enchant(sharp, []enchant.Level{{ID: id("sharpness"), Level: 2}, {ID: id("mending"), Level: 1}})
	if got := table.On(sharp); !slices.Equal(got, []enchant.Level{{ID: id("mending"), Level: 1}, {ID: id("sharpness"), Level: 3}}) {
		t.Errorf("sword has %v", got)
	}
	if table.Active(sharp, id("sharpness")) != 3 || table.Active(sharp, id("smite")) != 0 {
		t.Error("wrong active levels")
	}
	if back := table.With(sharp, nil); back.Patch != nil {
		t.Errorf("a clean sword has the patch %+v", back.Patch)
	}
	book := table.Enchant(item.Stack{Item: c.Item("minecraft:book"), Count: 1}, []enchant.Level{{ID: id("smite"), Level: 2}})
	if book.Item != c.Item("minecraft:enchanted_book") || table.Active(book, id("smite")) != 0 || len(table.On(book)) != 1 {
		t.Errorf("book became %+v", book)
	}
}

func TestSelectIsCompatible(t *testing.T) {
	c, table := smallTable(t)
	sword := item.Stack{Item: c.Item("minecraft:sword"), Count: 1}
	r := rand.New(rand.NewPCG(1, 2))
	all := []registry.ID{0, 1, 2}
	several := false
	for range 2000 {
		got := table.Select(r, sword, 30, all)
		several = several || len(got) > 1
		for i, a := range got {
			for _, b := range got[:i] {
				if !table.Compatible(a.ID, b.ID) {
					t.Fatalf("incompatible roll %v", got)
				}
			}
		}
	}
	if !several {
		t.Error("never more than one enchantment")
	}
	if got := table.Select(r, item.Stack{Item: c.Item("minecraft:stone"), Count: 1}, 30, all); got != nil {
		t.Errorf("stone was enchanted with %v", got)
	}
}

func TestPackTables(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		table, err := enchant.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		id := func(name string) registry.ID { return c.ID(enchant.Registry, key.MC(name)) }
		sharpness := table.Get(id("sharpness"))
		if sharpness.Levels != 5 || sharpness.Weight != 10 || sharpness.Min.At(3) != 23 || sharpness.Max.At(1) != 21 {
			t.Errorf("sharpness is %+v", sharpness)
		}
		sword := item.Stack{Item: c.Item("minecraft:diamond_sword"), Count: 1}
		if !table.Fits(id("sharpness"), sword) || table.Fits(id("protection"), sword) || !table.Curse(id("vanishing_curse")) || table.Compatible(id("sharpness"), id("smite")) {
			t.Error("wrong enchantment rules")
		}
		offered := c.Data.Tags[enchant.Registry]["minecraft:in_enchanting_table"]
		for seed := range int64(300) {
			offers := table.Offers(enchant.NewSeeded(seed), 15, sword)
			if offers[2] != 30 || offers[0] < 2 || offers[0] > 10 || offers[1] < 6 || offers[1] > 21 {
				t.Fatalf("seed %d with 15 shelves offers %v", seed, offers)
			}
			if got := table.Select(enchant.NewSeeded(seed), sword, offers[2], offered); len(got) == 0 {
				t.Errorf("seed %d gives nothing", seed)
			}
		}
	})
}

func TestLevelsHaveALimit(t *testing.T) {
	c, table := smallTable(t)
	sharp := c.ID(enchant.Registry, "minecraft:sharpness")
	if sharp == registry.None {
		t.Fatal("the test data has no sharpness")
	}
	sword := c.With(item.Stack{Item: c.Item("minecraft:sword"), Count: 1}, c.Types.Enchantments, nbt.NewCompound().Put("minecraft:sharpness", int32(1<<20)))
	if got := table.Active(sword, sharp); got != enchant.MaxLevel {
		t.Errorf("the level that works is %d", got)
	}
	if got := table.On(sword); len(got) != 1 || got[0].Level != enchant.MaxLevel {
		t.Errorf("the levels are %v", got)
	}
}

// TestLevelsAreAsWritten reads random enchantments of all items and compares them with a list that is made and sorted anew.
func TestLevelsAreAsWritten(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		c, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		table, err := enchant.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		plainly := func(s item.Stack, component registry.ID) (levels []enchant.Level) {
			v, _ := c.Get(s, component)
			saved, _ := v.(*nbt.Compound)
			for name, v := range saved.All() {
				n, _ := nbt.AsInt64(v)
				if id := c.ID(enchant.Registry, key.Full(name)); id != registry.None && n > 0 {
					levels = append(levels, enchant.Level{ID: id, Level: int32(min(n, enchant.MaxLevel))})
				}
			}
			slices.SortFunc(levels, func(a, b enchant.Level) int { return cmp.Compare(a.ID, b.ID) })
			return levels
		}
		r, names := rand.New(rand.NewPCG(5, 6)), d.Reg[enchant.Registry].Keys
		random := func() any {
			all := nbt.NewCompound()
			for range r.IntN(12) {
				name := string(names[r.IntN(len(names))])
				switch r.IntN(6) {
				case 0:
					name = strings.TrimPrefix(name, "minecraft:")
				case 1:
					name = "my:" + name
				}
				all.Put(name, int32(r.IntN(300)-10))
			}
			return all
		}
		for id := range d.Items {
			for i := range 20 {
				s := item.Stack{Item: registry.ID(id), Count: 1}
				if i > 0 {
					s = c.With(c.With(s, c.Types.Enchantments, random()), c.Types.StoredEnchantments, random())
				}
				on, stored := plainly(s, c.Types.Enchantments), plainly(s, c.Types.StoredEnchantments)
				before := []enchant.Level{{ID: 99, Level: 1}}
				if got := table.AppendAttached(before, s); !slices.Equal(got, append(before, on...)) {
					t.Fatalf("%+v has %v, want %v", s.Patch, got, on)
				}
				if got := table.Attached(s); !slices.Equal(got, on) {
					t.Fatalf("%+v has %v, want %v", s.Patch, got, on)
				}
				if got := table.Stored(s); !slices.Equal(got, stored) {
					t.Fatalf("%+v stores %v, want %v", s.Patch, got, stored)
				}
				if id == int(c.Item("minecraft:enchanted_book")) {
					on = stored
				}
				if got := table.On(s); !slices.Equal(got, on) {
					t.Fatalf("%+v shows %v, want %v", s.Patch, got, on)
				}
			}
		}
	})
}
