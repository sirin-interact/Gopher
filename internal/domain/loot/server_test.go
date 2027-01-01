package loot

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// world is a Server with one creature that is a player.
type world struct {
	absent
	hero *entity.Entity
	food registry.ID // an item in its slot 3
}

func (w world) Score(e *entity.Entity, objective string) (int32, bool) {
	return 7, e == w.hero && objective == "deaths"
}
func (world) ScoreOf(holder, objective string) (int32, bool) {
	return 42, holder == "#fake" && objective == "deaths"
}
func (world) Storage(name key.Key) *nbt.Compound {
	if name != "a:box" {
		return nil
	}
	return nbt.NewCompound().Put("n", int32(5)).Put("list", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "x")))
}
func (w world) Save(e *entity.Entity) *nbt.Compound {
	return nbt.NewCompound().Put("Air", int16(300)).Put("Tags", nbt.NewList(nbt.String, "a", "b"))
}
func (world) Team(*entity.Entity) string { return "red" }
func (world) Name(*entity.Entity) any {
	return "Steve"
}
func (world) Profile(*entity.Entity) *nbt.Compound { return nbt.NewCompound().Put("name", "Steve") }
func (w world) Effect(_ *entity.Entity, id registry.ID) (int32, int32, bool, bool, bool) {
	return 1, 200, false, true, id == 0
}
func (world) Speed(*entity.Entity) (geom.Vec3, float64) { return geom.Vec3{X: 0.5}, 3 }
func (w world) Target(e *entity.Entity) *entity.Entity  { return w.hero }
func (w world) Slot(_ *entity.Entity, n int) (item.Stack, bool) {
	if n == 3 {
		return item.Stack{Item: w.food, Count: 2}, true
	}
	return item.Stack{}, n < 9
}
func (world) Advanced(_ *entity.Entity, name key.Key, criterion string) bool {
	return name == "a:done" && criterion != "last"
}
func (world) Learned(_ *entity.Entity, name key.Key) bool      { return name == "a:cake" }
func (world) Statistic(*entity.Entity, key.Key, key.Key) int32 { return 12 }
func (w world) About(e *entity.Entity) Entity                  { return hero{mob{}, e} }
func (world) Time(_ World, clock key.Key) (int64, bool)        { return 24000*3 + 1000, clock != "a:broken" }
func (world) Light(World, geom.BlockPos) int32                 { return 9 }
func (world) Attribute(_ World, _ geom.Vec3, name key.Key) any {
	return map[key.Key]any{"a:on": true, "a:many": 2.5}[name]
}
func (world) Resolve(text any, as *entity.Entity) any { return "said" }
func (world) BlockData(World, geom.BlockPos) *nbt.Compound {
	return nbt.NewCompound().Put("CustomName", "Box")
}

type hero struct {
	mob
	e *entity.Entity
}

func (h hero) Being() *entity.Entity { return h.e }

// samples has every type of the five versions, by the registry that names it.
var samples = map[string]map[string]string{
	"loot_condition_type": {
		"inverted": `"term":{"condition":"killed_by_player","type":"killed_by_player"}`, "any_of": `"terms":[]`, "all_of": `"terms":[]`, "random_chance": `"chance":0.5`,
		"random_chance_with_enchanted_bonus": `"enchantment":"looting","unenchanted_chance":0.1,"enchanted_chance":0.2`, "entity_properties": `"entity":"this","predicate":{}`,
		"killed_by_player": ``, "entity_scores": `"entity":"this","scores":{"deaths":{"min":1}}`, "block_state_property": `"block":"stone"`, "match_block": `"blocks":"stone"`,
		"match_tool": `"predicate":{}`, "table_bonus": `"enchantment":"looting","chances":[1]`, "survives_explosion": ``, "damage_source_properties": `"predicate":{}`,
		"location_check": `"predicate":{}`, "weather_check": ``, "reference": `"name":"a:self"`, "time_check": `"value":{"min":5}`, "value_check": `"value":1,"range":1`,
		"int_value_check": `"value":1,"test":1`, "float_value_check": `"value":1,"test":1`, "enchantment_active_check": `"active":true`,
		"environment_attribute_check": `"attribute":"a:on","value":true`,
	},
	"loot_function_type": {
		"set_count": `"count":1`, "set_item": `"item":"apple"`, "enchant_with_levels": `"levels":3`, "enchant_randomly": ``, "set_enchantments": `"enchantments":{}`,
		"set_custom_data": `"tag":"{a:1}"`, "set_components": `"components":{}`, "furnace_smelt": ``, "enchanted_count_increase": `"enchantment":"looting","count":1`,
		"set_damage": `"damage":1`, "set_attributes": `"modifiers":[]`, "set_name": `"name":"x"`, "exploration_map": ``, "set_stew_effect": ``, "copy_name": `"source":"this"`,
		"set_contents": `"component":"container","entries":[]`, "modify_contents": `"component":"container","modifier":[]`, "filtered": `"item_filter":{}`, "limit_count": `"limit":3`,
		"apply_bonus": `"enchantment":"looting","formula":"ore_drops"`, "set_loot_table": `"name":"a:b","type":"chest"`, "explosion_decay": ``, "set_lore": `"lore":["x"],"mode":"append"`,
		"fill_player_head": `"entity":"this"`, "copy_custom_data": `"source":"this","ops":[]`, "copy_state": `"block":"stone","properties":[]`,
		"set_banner_pattern": `"patterns":[],"append":true`, "set_potion": `"id":"water"`, "set_instrument": `"options":[]`, "reference": `"name":"a:self"`, "sequence": `"functions":[]`,
		"copy_components": `"source":"block_entity"`, "set_fireworks": ``, "set_firework_explosion": ``, "set_book_cover": ``, "set_written_book_pages": `"pages":[],"mode":"append"`,
		"set_writable_book_pages": `"pages":[],"mode":"append"`, "toggle_tooltips": `"toggles":{"unbreakable":false}`, "set_ominous_bottle_amplifier": `"amplifier":1`,
		"set_custom_model_data": ``, "discard": ``, "set_random_dyes": `"number_of_dyes":1`, "set_random_potion": `"options":[]`,
	},
	"loot_pool_entry_type": {
		"empty": ``, "item": `"name":"apple"`, "loot_table": `"value":{"pools":[]}`, "dynamic": `"name":"a:b"`, "tag": `"name":"swords"`, "slots": `"slot_source":[]`,
		"alternatives": `"children":[]`, "sequence": `"children":[]`, "group": `"children":[]`,
	},
	"loot_number_provider_type": numberSamples, "context_int_provider_type": numberSamples, "context_float_provider_type": numberSamples,
	"slot_source_type": {
		"group": `"terms":[]`, "filtered": `"slot_source":[],"item_filter":{}`, "limit_slots": `"slot_source":[],"limit":1`, "slot_range": `"source":"this","slots":"hotbar.*"`,
		"contents": `"slot_source":[],"component":"container"`, "empty": ``,
	},
	"data_component_predicate_type": {
		"damage": `"durability":1`, "enchantments": ``, "stored_enchantments": ``, "potion_contents": ``, "custom_data": `"a":1`, "container": `"items":{"size":1}`,
		"bundle_contents": `"items":{"contains":[{"items":"apple"}]}`, "firework_explosion": `"shape":"star"`, "fireworks": `"flight_duration":1`, "writable_book_content": `"pages":{"size":1}`,
		"written_book_content": `"author":"x"`, "attribute_modifiers": `"modifiers":{"size":1}`, "trim": `"pattern":"minecraft:coast"`, "jukebox_playable": `"song":"minecraft:cat"`,
		"villager/variant": ``,
	},
}

var numberSamples = map[string]string{
	"constant": `"value":1`, "uniform": `"min":1,"max":2`, "binomial": `"n":1,"p":0.5`, "score": `"target":"this","score":"deaths"`, "storage": `"storage":"a:box","path":"n"`,
	"enchantment_level": `"amount":1`, "sum": `"summands":[1]`, "environment_attribute": `"attribute":"a:many"`, "abs": `"input":1`, "avg": `"inputs":[1]`,
	"conditional": `"condition":{"condition":"killed_by_player","type":"killed_by_player"},"on_true":1`, "sub": `"left":1,"right":1`, "from_float": `"input":1`, "from_int": `"input":1`,
	"max": `"inputs":[1]`, "min": `"inputs":[1]`, "floor_mod": `"left":1,"right":1`, "floor_div": `"left":1,"right":1`, "mod": `"left":1,"right":1`, "div": `"left":1,"right":1`,
	"negate": `"input":1`, "number_dispatcher": `"cases":[]`, "pow": `"base":1,"exponent":1`, "mul": `"inputs":[1]`, "add": `"inputs":[1]`,
	"weighted_list": `"distribution":[{"data":1,"weight":1}]`, "ceil": `"input":1`, "floor": `"input":1`, "round": `"input":1`, "truncate": `"input":1`, "sin": `"input":1`,
	"cos": `"input":1`, "sqrt": `"input":1`, "length": `"inputs":[1]`,
}

func TestEveryTypeIsKnown(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		files := d.Files
		d.Files = func(path string) ([]byte, bool) {
			switch path {
			case "data/a/predicate/self.json":
				return []byte(`{"condition":"killed_by_player","type":"killed_by_player"}`), true
			case "data/a/item_modifier/self.json":
				return []byte(`{"function":"discard","type":"discard"}`), true
			}
			return files(path)
		}
		read := map[string]func(datafile.Node){
			"loot_condition_type": func(n datafile.Node) { l.needed(n) }, "loot_function_type": func(n datafile.Node) { l.modifiers(n) },
			"loot_pool_entry_type": func(n datafile.Node) { l.entry(n) }, "slot_source_type": func(n datafile.Node) { l.slotSource(n) },
			"loot_number_provider_type": func(n datafile.Node) { l.number(n) }, "context_int_provider_type": func(n datafile.Node) { l.count(n) },
			"context_float_provider_type": func(n datafile.Node) { l.number(n) },
		}
		for name, known := range samples {
			r := d.Reg[key.MC(name)]
			if r == nil {
				continue
			}
			for _, k := range r.Keys {
				kind := bare(string(k))
				sample, ok := known[kind]
				if !ok {
					t.Errorf("%s has the new type %s", name, kind)
					continue
				}
				doc := `{"type":"` + kind + `"`
				if former := map[string]string{"loot_condition_type": "condition", "loot_function_type": "function"}[name]; former != "" {
					doc += `,"` + former + `":"` + kind + `"`
				}
				if sample != "" {
					doc += "," + sample
				}
				if doc += "}"; name == "data_component_predicate_type" {
					doc = `{` + sample + `}`
					if strings.HasSuffix(kind, "enchantments") || sample == "" && (kind != "potion_contents" || d.Version.Protocol < potionsHaveEffects) {
						doc = `[]`
					}
				}
				n := parse(t, doc)
				if f := read[name]; f != nil {
					f(n)
				} else {
					l.componentTest(kind, n)
				}
				if n.Err() != nil {
					t.Errorf("%s %s: %v", name, kind, n.Err())
				}
			}
		}
	})
}

func TestItemsOfDatapacks(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		c, alice := l.items, &entity.Entity{Age: 40, Tags: []string{"vip"}}
		l.Server = world{hero: alice, food: c.Item("minecraft:bread")}
		x := &Context{Rand: newRand(), This: hero{mob{}, alice}, World: place{}, BlockData: func() *nbt.Compound { return nbt.NewCompound().Put("Lock", "x") },
			BlockEntity: func(id registry.ID) (any, bool) {
				if id == c.Types.CustomName {
					return "Box", true
				}
				return nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("slot", int32(2)).Put("item", nbt.NewCompound().Put("id", "minecraft:egg").Put("count", int32(1)))), id == c.Types.Container
			}}
		for _, v := range []struct{ item, function, component, want string }{
			{"stick", `{"function":"set_lore","lore":["a",{"text":"b"}],"mode":"append"}`, "lore", `["a",{text:"b"}]`},
			{"stick", `[{"function":"set_lore","lore":["a","b"],"mode":"replace_all"},{"function":"set_lore","lore":["c"],"mode":"insert","offset":1}]`, "lore", `["a","c","b"]`},
			{"stick", `[{"function":"set_lore","lore":["a","b","c"]},{"function":"set_lore","lore":["d"],"mode":"replace_section","offset":0,"size":2}]`, "lore", `["d","c"]`},
			{"stick", `{"function":"set_lore","lore":["a"],"mode":"append","entity":"this"}`, "lore", `["said"]`},
			{"stick", `{"function":"set_name","name":{"score":{"name":"@s","objective":"deaths"}},"entity":"this"}`, "custom_name", `"said"`},
			{"stick", `{"function":"set_name","name":{"nbt":"Health","entity":"@s"},"entity":"attacker"}`, "custom_name", `{nbt:"Health",entity:"@s"}`}, // nobody attacks
			{"stick", `{"function":"set_lore","lore":[{"selector":"@s"}],"mode":"append","entity":"attacker"}`, "lore", `[{selector:"@s"}]`},
			{"stick", `{"function":"set_custom_data","tag":"{a:1,b:{c:2}}"}`, "custom_data", `{a:1,b:{c:2}}`},
			{"stick", `[{"function":"set_custom_data","tag":{"b":{"d":3}}},{"function":"set_custom_data","tag":"{b:{c:2}}"}]`, "custom_data", `{b:{d:3b,c:2}}`},
			{"stick", `{"function":"copy_custom_data","source":"this","ops":[{"source":"Air","target":"air","op":"replace"},{"source":"Tags[]","target":"tags","op":"append"}]}`, "custom_data", `{air:300s,tags:["a","b"]}`},
			{"stick", `{"function":"copy_custom_data","source":{"type":"storage","source":"a:box"},"ops":[{"source":"list[0]","target":"x.y","op":"merge"}]}`, "custom_data", `{x:{y:{id:"x"}}}`},
			{"stick", `{"function":"copy_custom_data","source":"block_entity","ops":[{"source":"Lock","target":"lock","op":"replace"}]}`, "custom_data", `{lock:"x"}`},
			{"player_head", `{"function":"fill_player_head","entity":"this"}`, "profile", `{name:"Steve"}`},
			{"stick", `{"function":"copy_name","source":"this"}`, "custom_name", `"Steve"`},
			{"stick", `{"function":"copy_name","source":"block_entity"}`, "custom_name", `"Box"`},
			{"stick", `{"function":"set_attributes","modifiers":[{"attribute":"armor","id":"a:b","amount":{"type":"constant","value":2},"operation":"add_value","slot":"mainhand"}]}`, "attribute_modifiers",
				`[{amount:2.0d,id:"a:b",operation:"add_value",slot:"mainhand",type:"minecraft:armor"}]`},
			{"iron_sword", `{"function":"set_attributes","modifiers":[{"attribute":"armor","id":"a:b","amount":1,"operation":"add_value","slot":"any"}],"replace":false}`, "attribute_modifiers",
				`[{amount:5.0d,id:"minecraft:base_attack_damage",operation:"add_value",slot:"mainhand",type:"minecraft:attack_damage"},{amount:-2.4000000953674316d,id:"minecraft:base_attack_speed",operation:"add_value",slot:"mainhand",type:"minecraft:attack_speed"},{amount:1.0d,id:"a:b",operation:"add_value",type:"minecraft:armor"}]`},
			{"white_banner", `{"function":"set_banner_pattern","patterns":[{"pattern":"creeper","color":"red"}],"append":true}`, "banner_patterns", `[{color:"red",pattern:"minecraft:creeper"}]`},
			{"firework_rocket", `{"function":"set_fireworks","flight_duration":3,"explosions":{"values":[{"shape":"star","colors":[1]}],"mode":"append"}}`, "fireworks", `{explosions:[{colors:[I;1],shape:"star"}],flight_duration:3b}`},
			{"firework_star", `{"function":"set_firework_explosion","shape":"burst","trail":true}`, "firework_explosion", `{has_trail:1b,shape:"burst"}`},
			{"written_book", `[{"function":"set_book_cover","title":"T","author":"A","generation":1},{"function":"set_written_book_pages","pages":["p"],"mode":"append"}]`, "written_book_content",
				`{author:"A",generation:1,pages:[{raw:"p"}],title:{raw:"T"}}`},
			{"writable_book", `{"function":"set_writable_book_pages","pages":["p",{"raw":"q"}],"mode":"replace_all"}`, "writable_book_content", `{pages:[{raw:"p"},{raw:"q"}]}`},
			{"stick", `{"function":"toggle_tooltips","toggles":{"unbreakable":false,"trim":true}}`, "tooltip_display", `{hidden_components:["minecraft:unbreakable"]}`},
			{"stick", `{"function":"set_custom_model_data","floats":{"values":[1,{"type":"constant","value":2}],"mode":"append"},"strings":{"values":["x"],"mode":"replace_all"}}`, "custom_model_data", `{floats:[1.0f,2.0f],strings:["x"]}`},
			{"chest", `{"function":"set_loot_table","name":"a:b","seed":5}`, "container_loot", `{loot_table:"a:b",seed:5L}`},
			{"chest", `{"function":"set_contents","component":"container","entries":[{"type":"item","name":"egg"},{"type":"item","name":"bread","functions":[{"function":"set_count","count":3}]}]}`, "container",
				`[{item:{count:1,id:"minecraft:egg"},slot:0},{item:{count:3,id:"minecraft:bread"},slot:1}]`},
			{"chest", `[{"function":"set_contents","component":"container","entries":[{"type":"item","name":"egg"}]},{"function":"modify_contents","component":"container","modifier":{"function":"set_count","count":4}}]`, "container",
				`[{item:{count:4,id:"minecraft:egg"},slot:0}]`},
			{"bundle", `{"function":"set_contents","component":"bundle_contents","entries":[{"type":"slots","slot_source":{"type":"slot_range","source":"this","slots":"hotbar.*"}},{"type":"slots","slot_source":{"type":"slot_range","source":"block_entity","slots":"container.*"}}]}`,
				"bundle_contents", `[{count:2,id:"minecraft:bread"},{count:1,id:"minecraft:egg"}]`},
		} {
			doc := v.function
			n := parse(t, strings.ReplaceAll(doc, `"function":`, `"type":`)) // as since 26.3
			if d.Version.Protocol < 776 {
				n = parse(t, doc)
			}
			f := l.modifiers(n)
			if n.Err() != nil {
				t.Errorf("%s: %v", doc, n.Err())
				continue
			}
			s := f(x, l.stack(v.item, 1))
			got, _ := c.Get(s, c.ID("minecraft:data_component_type", key.MC(v.component)))
			want, err := nbt.Parse(v.want)
			if err != nil {
				t.Fatal(err)
			}
			plain, _ := c.DecodePatch(nbt.NewCompound().Put(v.component, want))
			if have := c.EncodePatch(s.Patch); plain == nil || !nbt.Equal(got, plain.Set[0].Data) {
				t.Errorf("%s: %s, want %s", doc, nbt.Format(have), v.want)
			}
		}
		if s := l.modifiers(parse(t, `{"function":"set_item","type":"set_item","item":"egg"}`))(x, l.stack("stick", 5)); s.Item != c.Item("minecraft:egg") || s.Count != 5 {
			t.Errorf("another item: %+v", s)
		}
	})
}

// What is copied goes where /data modify would put it, but only lists are appended to and only compounds are merged with.
func TestCopiesOfData(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		custom := l.items.ID("minecraft:data_component_type", "minecraft:custom_data")
		read := func(text string) *nbt.Compound {
			v, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			return v.(*nbt.Compound)
		}
		x := &Context{Rand: newRand(), BlockData: func() *nbt.Compound { return read(`{t:"x",c:{d:1},l:[8,9]}`) }}
		for _, v := range []struct{ data, from, how, to, want string }{
			{`{a:[1]}`, "t", "replace", "a[{c:1}]", `{a:[1]}`}, {`{a:[]}`, "t", "replace", "a[{c:1}]", `{a:["x"]}`}, {`{a:5}`, "c", "replace", "{}", `{a:5}`},
			{`{a:[1]}`, "l[]", "append", "a", `{a:[1,8,9]}`}, {`{a:[I;1]}`, "t", "append", "a", `{a:[I;1]}`}, {`{a:5}`, "t", "append", "a", `{a:5}`}, {`{a:{b:1}}`, "t", "append", "a", `{a:{b:1}}`}, {`{}`, "t", "append", "a", `{a:["x"]}`},
			{`{a:{b:1}}`, "c", "merge", "a", `{a:{b:1,d:1}}`}, {`{a:[1]}`, "c", "merge", "a", `{a:[1]}`}, {`{}`, "t", "merge", "a", `{a:{}}`}, {`{a:5}`, "c", "merge", "{}", `{a:5,d:1}`}, {`{}`, "t", "merge", "a{b:1}[]", `{a:{b:1}}`},
			{`{}`, "t", "replace", "a{b:1}", "nothing"}, {`{}`, "none", "replace", "a", `{}`},
		} {
			f := l.copyData(parse(t, `{"source":"block_entity","ops":[{"source":"`+v.from+`","target":"`+v.to+`","op":"`+v.how+`"}]}`))
			got := "nothing"
			if data, has := l.items.Get(f(x, l.items.With(l.stack("stick", 1), custom, read(v.data))), custom); has {
				got = nbt.Format(data)
			}
			if got != v.want {
				t.Errorf("%s %s to %s of %s: %s, want %s", v.how, v.from, v.to, v.data, got, v.want)
			}
		}
		for _, bare := range []item.Stack{l.stack("stick", 1), l.items.With(l.stack("stick", 1), custom, nbt.NewCompound())} {
			if data, has := l.items.Get(l.mergeData(nbt.NewCompound())(x, bare), custom); has {
				t.Errorf("no data set to no data: %v", data)
			}
		}
	})
}

func TestConditionsOfDatapacks(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		l := tables(t, d)
		c, alice := l.items, &entity.Entity{Age: 40, Tags: []string{"vip"}}
		l.Server = world{hero: alice, food: c.Item("minecraft:bread")}
		on, sword := true, l.stack("iron_sword", 1)
		sword = c.WithDamage(sword, 50)
		stone := d.Blocks[c.ID("minecraft:block", "minecraft:stone")].Default
		x := &Context{Rand: newRand(), This: hero{mob{details: map[string]any{"player/level": int32(30), "player/gamemode": "creative", "player/food_level": int32(12)}}, alice},
			World: place{state: stone}, Tool: sword, Active: &on, State: &stone, BlockData: func() *nbt.Compound { return nbt.NewCompound().Put("Lock", "x") }}
		who := func(predicate string) string {
			return `{"condition":"entity_properties","entity":"this","predicate":{` + predicate + `}}`
		}
		speed := string(c.Name("minecraft:mob_effect", 0))
		for doc, want := range map[string]bool{
			`{"condition":"entity_scores","entity":"this","scores":{"deaths":7}}`:                                                                   true,
			`{"condition":"entity_scores","entity":"this","scores":{"deaths":{"min":8}}}`:                                                           false,
			`{"condition":"entity_scores","entity":"this","scores":{"deaths":7,"other":7}}`:                                                         false,
			`{"condition":"entity_scores","entity":"attacker","scores":{"deaths":7}}`:                                                               false,
			`{"condition":"time_check","value":{"min":70000}}`:                                                                                      true,
			`{"condition":"time_check","value":{"min":900,"max":1100},"period":24000}`:                                                              true,
			`{"condition":"time_check","clock":"a:broken","value":{}}`:                                                                              false,
			`{"condition":"value_check","value":{"type":"score","target":{"type":"fixed","name":"#fake"},"score":"deaths","scale":0.5},"range":21}`: true,
			`{"condition":"int_value_check","value":{"type":"score","target":"this","score":"deaths"},"test":{"max":6}}`:                            false,
			`{"condition":"float_value_check","value":{"type":"storage","storage":"a:box","path":"n"},"test":{"min":4.5,"max":5.5}}`:                true,
			`{"condition":"enchantment_active_check","active":false}`:                                                                               false,
			`{"condition":"environment_attribute_check","attribute":"a:on","value":true}`:                                                           true,
			`{"condition":"environment_attribute_check","attribute":"a:many","value":3}`:                                                            false,
			`{"condition":"match_block","blocks":"stone","nbt":"{Lock:\"x\"}"}`:                                                                     true,
			`{"condition":"match_block","blocks":"stone","nbt":{"Lock":"y"}}`:                                                                       false,
			`{"condition":"location_check","predicate":{"block":{"blocks":"stone","nbt":"{CustomName:\"Box\"}"},"light":{"light":{"min":9}}}}`:      true,
			`{"condition":"location_check","predicate":{"light":{"light":{"max":8}}}}`:                                                              false,
			`{"condition":"location_check","predicate":{"fluid":{"fluids":"empty"}}}`:                                                               true,
			`{"condition":"location_check","predicate":{"fluid":{"fluids":"water"}}}`:                                                               false,
			`{"condition":"match_tool","predicate":{"predicates":{"damage":{"damage":50,"durability":{"min":200}}}}}`:                               true,
			`{"condition":"match_tool","predicate":{"predicates":{"damage":{"damage":{"max":49}}}}}`:                                                false,
			`{"condition":"match_tool","predicate":{"predicates":{"custom_data":"{a:1}"}}}`:                                                         false,
			`{"condition":"match_tool","predicate":{"predicates":{"custom_data":"{}"}}}`:                                                            true,
			`{"condition":"match_tool","predicate":{"predicates":{"attribute_modifiers":{"modifiers":{"contains":[{"id":"base_attack_speed"}]}}}}}`: true,
			`{"condition":"match_tool","predicate":{"predicates":{"max_damage":{},"rarity":{}}}}`:                                                   true,
			`{"condition":"match_tool","predicate":{"predicates":{"unbreakable":{}}}}`:                                                              false,
			`{"condition":"match_tool","predicate":{"components":{"damage":50,"max_stack_size":1}}}`:                                                true,
			`{"condition":"match_tool","predicate":{"components":{"damage":51}}}`:                                                                   false,
			`{"condition":"location_check","predicate":{"block":{"components":{}}}}`:                                                                true,
			who(`"predicates":{"custom_name":{}}`):                                                                                                  false,
			who(`"predicates":{"custom_data":{}}`):                                                                                                  true,
			who(`"effects":{"` + speed + `":{"amplifier":1,"duration":{"max":300},"visible":true}}`):                                                true,
			who(`"effects":{"` + speed + `":{"amplifier":2}}`):                                                                                      false,
			who(`"nbt":"{Air:300s}"`): true,
			who(`"nbt":"{Air:200s}"`): false,
			who(`"team":"red"`):       true,
			who(`"team":"blue"`):      false,
			who(`"movement":{"x":10,"horizontal_speed":{"min":9},"fall_distance":3}`): true,
			who(`"movement":{"vertical_speed":{"min":1}}`):                            false,
			who(`"targeted_entity":{"team":"red"}`):                                   true,
			who(`"periodic_tick":20`):                                                 true,
			who(`"periodic_tick":19`):                                                 false,
			who(`"slots":{"hotbar.*":{"items":"bread","count":2}}`):                   true,
			who(`"slots":{"hotbar.2":{"items":"bread"}}`):                             false,
			who(`"entity_tags":{"any_of":["vip","x"],"none_of":["y"]}`):               true,
			who(`"entity_tags":{"all_of":["vip","x"]}`):                               false,
			who(`"type_specific":{"type":"player","level":{"min":30},"gamemode":["creative"],"recipes":{"a:cake":true},"advancements":{"a:done":{"first":true,"last":false}}}`): true,
			who(`"type_specific/player":{"gamemode":["survival"]}`):                                                                  false,
			who(`"type_specific/player":{"food":{"level":{"min":10}},"stats":[{"type":"custom","stat":"jump","value":{"max":12}}]}`): true,
		} {
			if d.Version.Protocol >= wholeNumbers && strings.Contains(doc, `"scale"`) {
				continue // only sums and products are left for that
			}
			p, n := l.parser, parse(t, strings.ReplaceAll(doc, `"condition":`, `"type":`))
			if d.Version.Protocol < 776 {
				n = parse(t, doc)
			}
			holds := p.needed(n)
			if n.Err() != nil {
				t.Errorf("%s: %v", doc, n.Err())
			} else if got := holds(x); got != want {
				t.Errorf("%s is %v", doc, got)
			}
		}
	})
}

func TestProviders(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"})
	itemtest.Files(d, map[string]string{"data/a/context_int_provider/three.json": `3`, "data/a/context_float_provider/half.json": `{"type":"div","left":1,"right":2}`})
	l := tables(t, d)
	l.Server = world{}
	for doc, want := range map[string]struct {
		whole int32
		real  float32
	}{
		`{"type":"mul","inputs":[2,3.5]}`: {6, 7}, `{"type":"sub","left":2,"right":5}`: {-3, -3}, `{"type":"div","left":-7,"right":2}`: {-3, -3.5}, `{"type":"mod","left":-7,"right":3}`: {-1, -1},
		`{"type":"floor_div","left":-7,"right":2}`: {-4, -4}, `{"type":"floor_mod","left":-7,"right":3}`: {2, 2}, `{"type":"pow","base":2,"exponent":10}`: {1024, 1024},
		`{"type":"abs","input":-3}`: {3, 3}, `{"type":"negate","input":3}`: {-3, -3}, `{"type":"avg","inputs":[1,2,6]}`: {3, 3}, `{"type":"min","inputs":[4,2,6]}`: {2, 2},
		`{"type":"max","inputs":[4,2,6]}`: {6, 6}, `{"type":"length","inputs":[3,4]}`: {5, 5}, `{"type":"ceil","input":1.2}`: {2, 2}, `{"type":"floor","input":1.8}`: {1, 1},
		`{"type":"truncate","input":-1.8}`: {-1, -1}, `{"type":"round","input":2.5}`: {3, 3}, `{"type":"sqrt","input":16}`: {4, 4}, `{"type":"cos","input":0}`: {1, 1}, `{"type":"sin","input":0}`: {0, 0},
		`{"type":"from_float","input":2.9}`: {2, 2}, `{"type":"from_int","input":2}`: {2, 2}, `"a:three"`: {3, 3}, `"a:half"`: {0, 0.5},
		`{"type":"conditional","condition":{"type":"killed_by_player"},"on_true":4,"on_false":5}`:                {4, 4},
		`{"type":"conditional","condition":{"type":"inverted","term":{"type":"killed_by_player"}},"on_true":4}`:  {0, 0},
		`{"type":"number_dispatcher","cases":[{"condition":{"type":"killed_by_player"},"value":2}],"default":9}`: {2, 2},
		`{"type":"weighted_list","distribution":[{"data":5,"weight":3},{"data":6,"weight":0}]}`:                  {5, 5},
		`{"type":"score","target":{"type":"fixed","name":"#none"},"score":"deaths","fallback":8}`:                {8, 8},
		`{"type":"storage","storage":"a:box","path":"gone.x"}`:                                                   {0, 0},
	} {
		n, x := parse(t, doc), &Context{Rand: newRand(), ByPlayer: true}
		p := l.parser
		whole, real := p.count(n), p.number(n)
		if n.Err() != nil {
			t.Errorf("%s: %v", doc, n.Err())
		} else if a, b := whole.whole(x), real.real(x); a != want.whole || b != want.real {
			t.Errorf("%s is %d and %v", doc, a, b)
		}
	}
}

func TestUnknownTypesSpoilOnlyThemselves(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"}, itemtest.Spec{Name: "stick"})
	itemtest.Files(d, map[string]string{
		"data/minecraft/loot_table/odd.json": `{"pools":[{"rolls":1,"entries":[{"type":"item","name":"apple","modifier":[{"type":"mod:shine"},{"type":"set_count","count":3}]}]},
			{"rolls":1,"entries":[{"type":"mod:thing"},{"type":"item","name":"stick","condition":{"type":"mod:mood"}}]}]}`,
	})
	d.Files = func(files func(string) ([]byte, bool)) func(string) ([]byte, bool) {
		return func(path string) ([]byte, bool) {
			if path == "data/a/item_modifier/three.json" {
				return []byte(`{"function":"set_count","count":3}`), true
			}
			return files(path)
		}
	}(d.Files)
	l := tables(t, d)
	if three, err := l.Modifier(key.Key("a:three")); err != nil || three(&Context{Rand: newRand()}, l.stack("stick", 1)).Count != 3 {
		t.Errorf("a modifier that a command names: %v", err)
	}
	var said []string
	l.Warn = func(err error) { said = append(said, err.Error()) }
	if got := tally(t, l, "odd", Context{}, 5); got["apple"] != 15 || got["stick"] != 0 {
		t.Errorf("it gave %v", got)
	}
	slices.Sort(said)
	if want := []string{
		`loot table minecraft:odd: unknown condition "mod:mood", the rest still counts`, `loot table minecraft:odd: unknown entry "mod:thing", the rest still counts`,
		`loot table minecraft:odd: unknown function "mod:shine", the rest still counts`,
	}; !slices.Equal(said, want) {
		t.Errorf("it said %q", said)
	}
	if _, err := l.Modifier(nbt.NewCompound().Put("function", "mod:shine")); err == nil {
		t.Error("a command does not hear of its mistake")
	}
}

// TestMissingTablesAreEmpty lets the other entries of a table count, as the game does.
func TestMissingTablesAreEmpty(t *testing.T) {
	d := itemtest.Data(itemtest.Spec{Name: "apple"})
	itemtest.Files(d, map[string]string{
		"data/minecraft/loot_table/odd.json": `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"a:gone"}]},
			{"rolls":1,"entries":[{"type":"loot_table","value":"minecraft:broken"}]},{"rolls":1,"entries":[{"type":"loot_table","value":"minecraft:empty"}]},
			{"rolls":1,"entries":[{"type":"item","name":"apple"}]}]}`,
		"data/minecraft/loot_table/broken.json": `{"pools":[{"rolls":"many"}]}`,
	})
	l := tables(t, d)
	var said []string
	l.Warn = func(err error) { said = append(said, err.Error()) }
	if got := tally(t, l, "odd", Context{}, 5); got["apple"] != 5 {
		t.Errorf("it gave %v", got)
	}
	if len(said) != 2 || said[0] != "loot table minecraft:odd: there is no loot table a:gone, the rest still counts" || !strings.HasPrefix(said[1], "loot table minecraft:broken: ") {
		t.Errorf("it said %q", said)
	}
	written := parse(t, `{"pools":[{"rolls":1,"entries":[{"type":"loot_table","value":"a:gone"}]}]}`)
	if l.table(written); written.Err() == nil {
		t.Error("a command does not hear of its mistake")
	}
}
