package loot

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestSmith has the files that the official 1.21.11 and 26.4.1 were asked with.
func TestSmith(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		files := map[string]string{
			"silk":  `{"type":"minecraft:single","enchantment":"minecraft:silk_touch","level":{"type":"minecraft:uniform","min_inclusive":1,"max_inclusive":3}}`,
			"quick": `{"type":"single","enchantment":"quick_charge","level":5}`, "none": `{"type":"single","enchantment":"quick_charge","level":0}`,
			"bolts":  `{"type":"minecraft:by_cost","enchantments":["minecraft:quick_charge","minecraft:multishot","minecraft:sharpness"],"cost":{"type":"minecraft:uniform","min_inclusive":20,"max_inclusive":40}}`,
			"hard":   `{"type":"minecraft:by_cost_with_difficulty","enchantments":"minecraft:power","min_cost":1,"max_cost_span":50}`,
			"tagged": `{"type":"by_cost","enchantments":"#on_mob_spawn_equipment","cost":30}`, "broken": `{"type":"single","enchantment":"other:thing","level":1}`, "odd": `{"type":"other:kind"}`,
		}
		read := d.Files
		d.Files = func(path string) ([]byte, bool) {
			name, ok := strings.CutPrefix(path, "data/minecraft/enchantment_provider/")
			if text, mine := files[strings.TrimSuffix(name, ".json")]; ok && mine {
				return []byte(text), true
			}
			return read(path)
		}
		l := tables(t, d)
		names := []string{"missing", "mob_spawn_equipment", "pillager_spawn_crossbow", "enderman_loot_drop"}
		for name := range files {
			names = append(names, name)
		}
		s, err := NewSmith(l.items, l.enchantments, names...)
		if err == nil || !strings.Contains(err.Error(), "broken") || !strings.Contains(err.Error(), "odd") || strings.Count(err.Error(), "\n") != 1 {
			t.Errorf("problems: %v", err)
		}
		r := rand.New(rand.NewPCG(5, 6))
		forged := func(name, thing string, harsh float32) (most map[key.Key]int32, plain int) {
			most = map[key.Key]int32{}
			for range 400 {
				list := l.enchantments.On(s.Enchant(r, name, item.Stack{Item: d.ID("minecraft:item", key.MC(thing)), Count: 1}, harsh))
				if len(list) == 0 {
					plain++
				}
				for _, x := range list {
					k := d.Reg[enchant.Registry].Key(x.ID)
					most[k] = max(most[k], x.Level)
				}
			}
			return most, plain
		}
		one := func(name, thing, spell string, level int32) {
			t.Helper()
			if most, plain := forged(name, thing, 1); len(most) != 1 || most[key.MC(spell)] != level || plain > 0 {
				t.Errorf("%s makes %v of a %s, and %d times nothing", name, most, thing, plain)
			}
		}
		one("silk", "bow", "silk_touch", 1)
		one("quick", "crossbow", "quick_charge", 3)
		one("none", "crossbow", "quick_charge", 1)
		one("pillager_spawn_crossbow", "crossbow", "piercing", 1)
		one("enderman_loot_drop", "diamond_axe", "silk_touch", 1)
		if most, _ := forged("bolts", "crossbow", 0); len(most) != 2 || most["minecraft:quick_charge"] < 2 || most["minecraft:multishot"] != 1 {
			t.Errorf("crossbows have %v", most)
		}
		if most, _ := forged("tagged", "iron_chestplate", 0); most["minecraft:protection"] == 0 || most["minecraft:mending"] != 0 {
			t.Errorf("chestplates have %v", most)
		}
		easy, _ := forged("hard", "bow", 0)
		if most, _ := forged("hard", "bow", 1); easy["minecraft:power"] > 2 || most["minecraft:power"] < 4 {
			t.Errorf("bows have %v, and %v in the hardest places", easy, most)
		}
		for _, name := range []string{"missing", "broken", "odd", "never asked for"} {
			if most, plain := forged(name, "bow", 1); plain != 400 {
				t.Errorf("%s makes %v", name, most)
			}
		}
		if st := s.Enchant(r, "quick", item.Stack{}, 1); !st.Empty() {
			t.Errorf("nothing becomes %+v", st)
		}
	})
}
