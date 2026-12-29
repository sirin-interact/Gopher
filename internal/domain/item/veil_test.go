package item_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestOthersSeeOnlyTheLook(t *testing.T) {
	load := func(pack, bundle string) (*registry.Data, error) {
		return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
	}
	itemtest.EachPack(t, load, func(t *testing.T, d *registry.Data) {
		c, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		tint := func(item.Stack) int32 { return 77 }
		usual := item.Hidden{Less: []string{"minecraft:lodestone_tracker"}, Count: true}
		v, unknown := c.NewVeil(usual, map[string]item.Hidden{"minecraft:elytra": {Less: []string{"damage"}, Count: true}, "paper": {More: []string{"dyed_color", "nonsense"}}}, tint)
		if len(unknown) != 1 || unknown[0] != "nonsense" {
			t.Errorf("unknown: %q", unknown)
		}
		for source, want := range map[string]string{
			`{id:"minecraft:diamond_sword",count:1,components:{"minecraft:damage":7,"minecraft:custom_name":"Bane","minecraft:enchantments":{"minecraft:sharpness":5}}}`: `{id:"minecraft:diamond_sword",count:1,components:{"minecraft:enchantment_glint_override":true}}`,
			`{id:"minecraft:diamond_sword",count:1,components:{"minecraft:enchantment_glint_override":false,"minecraft:enchantments":{"minecraft:sharpness":5}}}`:        `{id:"minecraft:diamond_sword",count:1,components:{"minecraft:enchantment_glint_override":false}}`,
			`{id:"minecraft:golden_apple",count:64}`:                                                                                                      `{id:"minecraft:golden_apple",count:1}`,
			`{id:"minecraft:elytra",count:1,components:{"minecraft:damage":431,"minecraft:lore":["x"]}}`:                                                  `{id:"minecraft:elytra",count:1,components:{"minecraft:damage":431}}`,
			`{id:"minecraft:paper",count:5,components:{"minecraft:dyed_color":5}}`:                                                                        `{id:"minecraft:paper",count:5}`,
			`{id:"minecraft:leather_boots",count:1,components:{"minecraft:dyed_color":5,"!minecraft:attribute_modifiers":{}}}`:                            `{id:"minecraft:leather_boots",count:1,components:{"minecraft:dyed_color":5}}`,
			`{id:"minecraft:splash_potion",count:1,components:{"minecraft:potion_contents":{potion:"minecraft:strong_healing"}}}`:                         `{id:"minecraft:splash_potion",count:1,components:{"minecraft:potion_contents":{custom_color:77}}}`,
			`{id:"minecraft:shulker_box",count:1,components:{"minecraft:container":[{slot:0,item:{id:"minecraft:stone",count:1}}]}}`:                      `{id:"minecraft:shulker_box",count:1}`,
			`{id:"minecraft:compass",count:1,components:{"minecraft:lodestone_tracker":{tracked:true}}}`:                                                  `{id:"minecraft:compass",count:1,components:{"minecraft:lodestone_tracker":{tracked:true}}}`,
			`{id:"minecraft:crossbow",count:1,components:{"minecraft:charged_projectiles":[{id:"minecraft:arrow",components:{"minecraft:lore":["x"]}}]}}`: `{id:"minecraft:crossbow",count:1,components:{"minecraft:charged_projectiles":[{id:"minecraft:arrow"}]}}`,
		} {
			got := v.Over(savedStack(t, c, source))
			if !item.Equal(got, savedStack(t, c, want)) {
				t.Errorf("%s is seen as %s, want %s", source, nbt.Format(c.Encode(got)), want)
			}
		}
	})
}

func savedStack(t *testing.T, c *item.Catalog, source string) item.Stack {
	t.Helper()
	v, err := nbt.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	st, err := c.Decode(v.(*nbt.Compound))
	if err != nil {
		t.Fatalf("%s: %v", source, err)
	}
	return st
}
