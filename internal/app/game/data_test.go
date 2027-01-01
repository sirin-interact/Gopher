package game

import (
	"maps"

	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const lang = `{
	"commands.list.players": "There are %s of a max of %s players online: %s", "commands.setblock.success": "Changed the block at %s, %s, %s",
	"commands.save.success": "Saved the game", "commands.gamerule.set": "Gamerule %s is now set to: %s", "commands.weather.set.rain": "Set the weather to rain",
	"chat.type.announcement": "[%s] %s", "commands.message.display.incoming": "%s whispers to you: %s", "multiplayer.player.joined": "%s joined the game", "multiplayer.player.left": "%s left the game",
	"commands.op.success": "Made %s a server operator", "commands.time.set.absolute": "Set %s to %s", "commands.experience.query.levels": "%s has %s levels"
}`

// ruleDefaults has every rule that the game asks for.
var ruleDefaults = []struct {
	name string
	rule registry.GameRule
}{
	{"advance_time", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"advance_weather", registry.GameRule{Switch: true, Max: 1}},
	{"block_drops", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"fall_damage", registry.GameRule{Switch: true, Default: 1, Max: 1}},
	{"immediate_respawn", registry.GameRule{Switch: true, Max: 1}}, {"limited_crafting", registry.GameRule{Switch: true, Max: 1}},
	{"reduced_debug_info", registry.GameRule{Switch: true, Max: 1}}, {"respawn_radius", registry.GameRule{Max: 100}},
	{"send_command_feedback", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"log_admin_commands", registry.GameRule{Switch: true, Default: 1, Max: 1}},
	{"pvp", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"mob_drops", registry.GameRule{Switch: true, Default: 1, Max: 1}},
	{"max_minecart_speed", registry.GameRule{Hidden: true, Default: 8, Max: 100}}, {"max_block_modifications", registry.GameRule{Default: 100, Max: 100}},
	{"pvp", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"show_death_messages", registry.GameRule{Switch: true, Default: 1, Max: 1}},
	{"show_advancement_messages", registry.GameRule{Switch: true, Default: 1, Max: 1}}, {"entity_drops", registry.GameRule{Switch: true, Default: 1, Max: 1}},
}

func register(d *registry.Data, name string, entries ...string) { itemtest.Registry(d, name, entries) }

// testData is a small version: entitytest has the blocks and beings, itemtest the items. more has files besides its own.
func testData(more ...map[string]string) *registry.Data {
	d := entitytest.New()
	things := itemtest.Data(itemtest.Spec{Name: "stone"}, itemtest.Spec{Name: "glass"}, itemtest.Spec{Name: "chest"}, itemtest.Spec{Name: "leather_boots", Stack: 1},
		itemtest.Spec{Name: "oak_stairs"}, itemtest.Spec{Name: "iron_pickaxe", Durability: 250, Components: map[string]any{"tool": nbt.NewCompound().Put("default_mining_speed", float32(50))}},
		itemtest.Spec{Name: "snowball", Stack: 16}, itemtest.Spec{Name: "map"}, itemtest.Spec{Name: "filled_map"})
	d.Items, d.Enums["DyeColor"] = things.Items, things.Enums["DyeColor"]
	for _, name := range []key.Key{"minecraft:item", "minecraft:data_component_type"} {
		d.Reg[name] = things.Reg[name]
	}
	addBosses(d)
	kinds := d.Reg["minecraft:data_component_type"]
	kinds.ByKey["minecraft:tool"] = registry.ID(len(kinds.Keys))
	kinds.Keys = append(kinds.Keys, "minecraft:tool")
	pick := &d.Items[d.ID("minecraft:item", "minecraft:iron_pickaxe")]
	for i := range pick.Components {
		if pick.Components[i].Type == 0 && i > 2 {
			pick.Components[i].Type = kinds.ByKey["minecraft:tool"]
		}
	}
	files := map[string]string{
		"assets/minecraft/lang/en_us.json":                   lang,
		"data/minecraft/loot_table/blocks/stone.json":        `{"type":"minecraft:block","pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:stone"}]}]}`,
		"data/minecraft/worldgen/noise_settings/nether.json": `{"sea_level":32}`,
		"data/minecraft/dimension_type/overworld.json":       `{"timelines":["minecraft:day"]}`,
		"data/minecraft/timeline/day.json": `{"period_ticks":24000,"tracks":{"minecraft:gameplay/sky_light_level":{"modifier":"multiply",
			"keyframes":[{"ticks":133,"value":1},{"ticks":11867,"value":1},{"ticks":13670,"value":0.26666668},{"ticks":22330,"value":0.26666668}]}}}`,
	}
	for _, list := range more {
		maps.Copy(files, list)
	}
	itemtest.Files(d, files)
	for i := range d.Items {
		it := &d.Items[i]
		it.Block, it.Entity = d.ID("minecraft:block", it.Key), registry.None
		if it.Block > 0 {
			d.Blocks[it.Block].Item = registry.ID(i)
		}
	}
	register(d, "minecraft:block_entity_type", "chest")
	block := func(name key.Key) *registry.Block { return &d.Blocks[d.ID("minecraft:block", name)] }
	block("minecraft:chest").Entity = 0
	block("minecraft:stone").Loot = "minecraft:blocks/stone"
	d.States[0].Flags |= registry.Replaceable
	for i := range d.States {
		d.States[i].Hardness, d.States[i].Outline = 0.1, d.States[i].Collision
	}
	d.States[block("minecraft:glass").Default].Hardness = -1
	d.Sounds = []registry.BlockSound{{Volume: 1, Pitch: 1, Break: registry.None, Step: registry.None, Hit: registry.None, Fall: registry.None}}
	d.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"] = registry.LevelEvent{Number: 2001}
	d.EntityEvents = maps.Clone(d.EntityEvents)
	for i, name := range []string{"REDUCED_DEBUG_INFO", "FULL_DEBUG_INFO", "PERMISSION_LEVEL_ALL", "PERMISSION_LEVEL_MODERATORS", "PERMISSION_LEVEL_GAMEMASTERS",
		"PERMISSION_LEVEL_ADMINS", "PERMISSION_LEVEL_OWNERS"} {
		d.EntityEvents[name] = registry.EntityEvent{Number: int8(22 + i)}
	}
	d.Enums["MobCategory"] = []string{"creature"}
	for i := range d.Entities {
		d.Entities[i].TrackRange, d.Entities[i].Interval = 5, 1
	}

	var names []string
	for _, r := range ruleDefaults {
		names, d.GameRules = append(names, r.name), append(d.GameRules, r.rule)
	}
	register(d, "minecraft:game_rule", names...)
	register(d, "minecraft:world_clock", "overworld", "the_end")
	register(d, "minecraft:worldgen/biome", "plains")
	register(d, "minecraft:menu", "generic_9x3")
	register(d, "minecraft:stat_type", "mined", "custom")
	register(d, "minecraft:custom_stat", "play_time", "walk_one_cm", "sneak_time", "time_since_death")
	params := func(name string, parts ...any) *nbt.Compound {
		return nbt.NewCompound().Put("chat", nbt.NewCompound().Put("translation_key", name).Put("parameters", nbt.NewList(nbt.String, parts...)))
	}
	itemtest.Registry(d, "minecraft:chat_type", []string{"chat", "say_command", "msg_command_incoming", "msg_command_outgoing"},
		params("chat.type.text", "sender", "content"), params("chat.type.announcement", "sender", "content"),
		params("commands.message.display.incoming", "sender", "content"), params("commands.message.display.outgoing", "target", "content"))
	types := d.Reg["minecraft:dimension_type"]
	for i := range types.Values {
		types.Values[i] = types.Values[i].Clone().Put("default_clock", "minecraft:overworld")
	}
	return d
}

func stateOf(d *registry.Data, name key.Key) registry.State {
	return d.Blocks[d.ID("minecraft:block", name)].Default
}

func itemOf(d *registry.Data, name key.Key) registry.ID { return d.ID("minecraft:item", name) }
