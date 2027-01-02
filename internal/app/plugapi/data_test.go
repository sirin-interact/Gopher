package plugapi

import (
	"maps"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// serializerOf says how the synced fields of the test version are written.
var serializerOf = map[string]string{
	"DATA_SHARED_FLAGS_ID": "byte", "DATA_AIR_SUPPLY_ID": "int", "DATA_CUSTOM_NAME": "optional_component", "DATA_CUSTOM_NAME_VISIBLE": "boolean",
	"DATA_SILENT": "boolean", "DATA_NO_GRAVITY": "boolean", "DATA_POSE": "pose", "DATA_TICKS_FROZEN": "int", "DATA_LIVING_ENTITY_FLAGS": "byte",
	"DATA_HEALTH_ID": "float", "DATA_EFFECT_PARTICLES": "particles", "DATA_EFFECT_AMBIENCE_ID": "boolean", "DATA_ARROW_COUNT_ID": "int",
	"DATA_STINGER_COUNT_ID": "int", "SLEEPING_POS_ID": "optional_block_pos", "DATA_PLAYER_MAIN_HAND": "humanoid_arm",
	"DATA_PLAYER_MODE_CUSTOMISATION": "byte", "DATA_PLAYER_ABSORPTION_ID": "float", "DATA_SCORE_ID": "int", "DATA_VALUE": "int", "DATA_ITEM": "item_stack",
	"DATA_MOB_FLAGS_ID": "byte", "DATA_BABY_ID": "boolean", "DATA_VARIANT_ID": "cow_variant", "DATA_HEAD": "rotations",
	"DATA_DIRECTION": "direction", "DATA_ROTATION": "int", "DATA_PAINTING_VARIANT_ID": "painting_variant", "DATA_CLIENT_FLAGS": "byte", "DATA_HEAD_POSE": "rotations",
}

const testRules = `{"commands.gamemode.success.self":"Set own game mode to %s","commands.time.set.absolute":"Set %s to %s"}`

// testData is a small version: entitytest has the blocks and beings, itemtest the items.
func testData() *registry.Data {
	d := entitytest.New()
	things := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "written_book", Stack: 1}, itemtest.Spec{Name: "leather_boots", Stack: 1}, itemtest.Spec{Name: "fishing_rod", Stack: 1})
	d.Items, d.Enums["DyeColor"] = things.Items, things.Enums["DyeColor"]
	for _, name := range []key.Key{"minecraft:item", "minecraft:data_component_type"} {
		d.Reg[name] = things.Reg[name]
	}
	itemtest.Files(d, map[string]string{"assets/minecraft/lang/en_us.json": testRules, "data/minecraft/dimension_type/the_nether.json": `{"attributes": {
		"minecraft:gameplay/fast_lava": true, "minecraft:gameplay/water_evaporates": true, "minecraft:gameplay/respawn_anchor_works": true,
		"minecraft:gameplay/piglins_zombify": false, "minecraft:gameplay/can_start_raid": false}}`})
	var menu []string
	for name := range menus {
		menu = append(menu, string(name[vanillaPrefix:]))
	}
	slices.Sort(menu)
	for name, entries := range map[string][]string{
		"menu": menu, "worldgen/biome": {"plains", "desert"}, "world_clock": {"overworld", "the_end"}, "particle_type": {"block", "flame"},
		"mob_effect": {"speed", "slowness"}, "cow_variant": {"cold", "warm"}, "chat_type": {"chat"}, "block_entity_type": {"chest"}, "dialog": {"server_links"},
	} {
		itemtest.Registry(d, "minecraft:"+name, entries)
	}
	d.Blocks = slices.Clone(d.Blocks)
	for i := range d.Blocks {
		d.Blocks[i].Entity = d.ID("minecraft:block_entity_type", d.Blocks[i].Key)
	}
	for i := range d.States {
		d.States[i].Outline = d.States[i].Collision
	}
	types := d.Reg["minecraft:dimension_type"]
	types.Values[0] = nbt.NewCompound().Put("default_clock", "minecraft:overworld")
	types.Values[1] = nbt.NewCompound().PutBool("has_fixed_time", true).PutBool("has_ceiling", true).Put("infiniburn", "#minecraft:infiniburn_nether")
	d.Features = []key.Key{"minecraft:vanilla", "minecraft:trade_rebalance"}

	serializers := slices.Sorted(maps.Values(serializerOf))
	serializers = slices.Compact(serializers)
	d.Enums["EntityDataSerializer"] = serializers
	var measures []string
	for _, k := range d.Reg["minecraft:attribute"].Keys {
		measures = append(measures, string(k[vanillaPrefix:]))
	}
	itemtest.Registry(d, "minecraft:attribute", append(measures, "scale"))
	d.Attributes = append(slices.Clone(d.Attributes), registry.Attribute{Default: 1, Min: 0.0625, Max: 16, Synced: true})
	health, scale := d.ID("minecraft:attribute", "minecraft:max_health"), d.ID("minecraft:attribute", "minecraft:scale")
	for i := range d.Entities {
		about := &d.Entities[i]
		about.TrackRange, about.Interval = 5, 1
		if about.Key == "minecraft:cow" {
			about.Attributes = map[registry.ID]float64{health: 10, scale: 1}
			for i := range about.Fields {
				if f := &about.Fields[i]; f.Class == "Mob" || f.Class == "AgeableMob" {
					f.Default = []byte{0}
				}
			}
			for _, f := range []registry.MetaField{{Class: "Cow", Name: "DATA_VARIANT_ID"}, {Class: "Cow", Name: "DATA_HEAD"}} {
				f.Index = uint8(len(about.Fields))
				about.Fields = append(about.Fields, f)
			}
		}
		if about.Key == "minecraft:player" {
			about.Attributes[health], about.Attributes[scale] = 20, 1
		}
		for k := range about.Fields {
			about.Fields[k].Serializer = registry.ID(slices.Index(serializers, serializerOf[about.Fields[k].Name]))
		}
	}
	d.EntityEvents = maps.Clone(d.EntityEvents)
	for i, name := range []string{"ALL", "MODERATORS", "GAMEMASTERS", "ADMINS", "OWNERS"} {
		d.EntityEvents["PERMISSION_LEVEL_"+name] = registry.EntityEvent{Number: int8(24 + i)}
	}
	return d
}

func (r *rig) state(name key.Key) registry.State {
	return r.data.Blocks[r.data.ID("minecraft:block", name)].Default
}

func (r *rig) item(name key.Key) registry.ID { return r.data.ID("minecraft:item", name) }

func dimension(d *registry.Data, name key.Key) *world.Dimension {
	return &world.Dimension{Key: name, Type: d.ID("minecraft:dimension_type", name), MinY: -16, Sections: 4, SkyLight: name == "minecraft:overworld", Coord: 1}
}
