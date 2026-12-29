package cmds

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func reg(name string, entries ...string) *registry.Registry {
	r := &registry.Registry{Name: key.MC(name), ByKey: map[key.Key]registry.ID{}}
	for i, e := range entries {
		r.Keys = append(r.Keys, key.MC(e))
		r.ByKey[key.MC(e)] = registry.ID(i)
	}
	return r
}

func compound(s string) *nbt.Compound {
	v, err := nbt.Parse(s)
	if err != nil {
		panic(err)
	}
	return v.(*nbt.Compound)
}

const dayTimeline = `{"clock":"minecraft:overworld","period_ticks":24000,"time_markers":{
	"minecraft:day":{"show_in_commands":true,"ticks":1000},"minecraft:noon":{"show_in_commands":true,"ticks":6000},
	"minecraft:night":{"show_in_commands":true,"ticks":13000},"minecraft:midnight":{"show_in_commands":true,"ticks":18000},
	"minecraft:wake_up_from_sleep":0},"tracks":{}}`

// testData is a tiny version of the game with what the recorded lines need.
func testData() *registry.Data {
	d := &registry.Data{Version: registry.Version{Name: "26.4.1", Protocol: 779, Data: 5141}, Reg: map[key.Key]*registry.Registry{}}
	for _, r := range []*registry.Registry{
		reg("block", "air", "stone", "dirt", "oak_log", "chest"),
		reg("item", "air", "stone", "dirt", "oak_log", "diamond_sword", "chest"),
		reg("entity_type", "cow", "pig", "zombie", "player", "fishing_bobber", "lightning_bolt"),
		reg("data_component_type", "custom_data", "max_stack_size", "max_damage", "damage", "unbreakable", "custom_name", "damage_type",
			"item_name", "lore", "rarity", "enchantments", "damage_resistant", "stored_enchantments", "trim"),
		reg("data_component_predicate_type", "damage", "enchantments", "stored_enchantments", "custom_data", "trim"),
		reg("mob_effect", "speed", "slowness", "instant_health"),
		reg("enchantment", "sharpness", "smite", "binding_curse"),
		reg("world_clock", "overworld", "the_end"),
		reg("stat_type", "mined", "custom"),
		reg("custom_stat", "jump"),
		reg("timeline", "day", "moon"),
		reg("dimension_type", "overworld", "the_nether"),
		reg("game_rule", "max_command_sequence_length", "max_command_forks"),
		reg("block_entity_type", "chest"),
		reg("damage_type", "magic"),
		reg("worldgen/biome", "plains", "desert"),
		reg("command_argument_type", "slot_source", "context_int_provider", "context_float_provider"),
	} {
		d.Reg[r.Name] = r
	}
	d.Reg[enchantments].Values = []*nbt.Compound{
		compound(`{description:{translate:"enchantment.minecraft.sharpness"},max_level:5,supported_items:"#minecraft:enchantable/sharp_weapon",exclusive_set:"#minecraft:exclusive_set/damage"}`),
		compound(`{description:{translate:"enchantment.minecraft.smite"},max_level:5,supported_items:"#minecraft:enchantable/sharp_weapon",exclusive_set:"#minecraft:exclusive_set/damage"}`),
		compound(`{description:{translate:"enchantment.minecraft.binding_curse"},max_level:1,supported_items:["minecraft:diamond_sword"]}`),
	}
	d.Reg["minecraft:dimension_type"].Values = []*nbt.Compound{compound(`{default_clock:"minecraft:overworld"}`), compound(`{}`)}
	axis := registry.Property{Name: "axis", Values: []string{"x", "y", "z"}, Stride: 1}
	d.Blocks = []registry.Block{
		{Key: "minecraft:air", First: 0, Default: 0, Item: registry.None, Entity: registry.None},
		{Key: "minecraft:stone", Loot: "minecraft:blocks/stone", First: 1, Default: 1, Item: 1, Entity: registry.None},
		{Key: "minecraft:dirt", Loot: "minecraft:blocks/dirt", First: 2, Default: 2, Item: 2, Entity: registry.None},
		{Key: "minecraft:oak_log", Loot: "minecraft:blocks/oak_log", First: 3, Default: 4, Item: 3, Entity: registry.None, Props: []registry.Property{axis}},
		{Key: "minecraft:chest", Loot: "minecraft:blocks/chest", First: 6, Default: 7, Item: registry.None, Entity: 0, Props: []registry.Property{
			{Name: "facing", Values: []string{"north", "south", "west", "east"}, Stride: 6},
			{Name: "type", Values: []string{"single", "left", "right"}, Stride: 2},
			{Name: "waterlogged", Values: []string{"true", "false"}, Stride: 1},
		}},
	}
	for id, count := range []int{1, 1, 1, 3, 24} {
		for range count {
			d.States = append(d.States, registry.StateInfo{Block: registry.ID(id)})
		}
	}
	for i := range d.States {
		d.States[i].Heightmaps = 1<<world.WorldSurface | 1<<world.OceanFloor | 1<<world.MotionBlocking | 1<<world.MotionBlockingNoLeaves
	}
	d.States[0], d.BiomeSize, d.Shapes = registry.StateInfo{Flags: registry.Air}, 64, make([][]geom.AABB, 1)
	components := d.Reg["minecraft:data_component_type"].ByKey
	for _, k := range d.Reg["minecraft:item"].Keys {
		block := registry.None
		if id, ok := d.Reg["minecraft:block"].ByKey[k]; ok {
			block = id
		}
		size := []registry.Component{{Type: components["minecraft:max_stack_size"], Value: int32(64)}}
		if k == "minecraft:diamond_sword" {
			size = []registry.Component{{Type: components["minecraft:max_stack_size"], Value: int32(1)}, {Type: components["minecraft:max_damage"], Value: int32(1561)}, {Type: components["minecraft:damage"], Value: int32(0)}}
		}
		d.Items = append(d.Items, registry.Item{Key: k, Block: block, Remainder: registry.None, Components: size})
	}
	for i, k := range d.Reg["minecraft:entity_type"].Keys {
		d.Entities = append(d.Entities, registry.EntityType{Key: k, Width: 0.9, Height: 1.4, Eye: 1.3, Summon: i < 3 || i == 5})
	}
	d.Entities[3].Width, d.Entities[3].Height, d.Entities[3].Eye = 0.6, 1.8, 1.62
	d.Tags = map[key.Key]map[key.Key][]registry.ID{
		"minecraft:block":       {"minecraft:logs": {3}, "minecraft:air": {0}, "minecraft:dirt": {2}},
		"minecraft:item":        {"minecraft:logs": {3}, "minecraft:dirt": {2}, "minecraft:enchantable/sharp_weapon": {4}},
		"minecraft:entity_type": {"minecraft:undead": {2}},
		"minecraft:enchantment": {"minecraft:exclusive_set/damage": {0, 1}, "minecraft:curse": {2}},
	}
	itemtest.Files(d, map[string]string{
		"data/minecraft/timeline/day.json":  dayTimeline,
		"data/minecraft/timeline/moon.json": `{"clock":"minecraft:overworld","period_ticks":192000}`,
	})
	return d
}

// testComponents checks the few components the tests use.
type testComponents struct{ data *registry.Data }

func (c testComponents) Check(id registry.ID, v any) (any, error) {
	name := c.data.Reg["minecraft:data_component_type"].Keys[id]
	n, number := nbt.AsInt64(v)
	_, isMap := v.(*nbt.Compound)
	switch name {
	case "minecraft:max_stack_size", "minecraft:damage", "minecraft:max_damage":
		if !number {
			return nil, errors.New("Not a number")
		}
		if name == "minecraft:max_stack_size" && (n < 1 || n > 99) {
			return nil, fmt.Errorf("Value must be within range [1;99]: %d", n)
		}
		if n < 0 {
			return nil, fmt.Errorf("Value must be non-negative: %d", n)
		}
		return int32(n), nil
	case "minecraft:custom_data", "minecraft:unbreakable", "minecraft:enchantments":
		if !isMap {
			return nil, fmt.Errorf("Not a map: %s", nbt.Format(v))
		}
		if name == "minecraft:enchantments" {
			levels := nbt.NewCompound()
			for k, level := range v.(*nbt.Compound).All() {
				full := key.Key("minecraft:" + strings.TrimPrefix(k, "minecraft:"))
				if _, ok := c.data.Reg[enchantments].ByKey[full]; !ok {
					return nil, errors.New("Failed to get element " + string(full))
				}
				levels.Put(string(full), level)
			}
			return levels, nil
		}
	}
	return v, nil
}

func (c testComponents) Get(s item.Stack, id registry.ID) (any, bool) {
	if s.Patch != nil {
		if slices.Contains(s.Patch.Removed, id) {
			return nil, false
		}
		for _, v := range s.Patch.Set {
			if v.Type == id {
				return v.Data, true
			}
		}
	}
	sword := c.data.Items[s.Item].Key == "minecraft:diamond_sword"
	switch c.data.Reg["minecraft:data_component_type"].Keys[id] {
	case "minecraft:max_stack_size":
		if sword {
			return int32(1), true
		}
		return int32(64), true
	case "minecraft:damage":
		return int32(0), sword
	case "minecraft:max_damage":
		return int32(1561), sword
	case "minecraft:enchantments":
		return nbt.NewCompound(), true
	}
	return nil, false
}
