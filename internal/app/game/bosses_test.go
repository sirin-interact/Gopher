package game

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// addBosses gives a small version everything that raids, withers and dragons cannot do without.
func addBosses(d *registry.Data) {
	add := func(in string, names ...string) (fresh []string) {
		r := d.Reg[key.MC(in)]
		for _, name := range names {
			if _, ok := r.ByKey[key.MC(name)]; !ok {
				r.ByKey[key.MC(name)] = registry.ID(len(r.Keys))
				r.Keys, fresh = append(r.Keys, key.MC(name)), append(fresh, name)
			}
		}
		return fresh
	}
	blocks := []string{
		"wither_skeleton_skull", "wither_skeleton_wall_skull", "iron_bars", "bedrock", "end_stone", "end_portal", "end_gateway", "dragon_egg", "wall_torch", "bell", "barrel", "blast_furnace", "brewing_stand",
		"cartography_table", "cauldron", "water_cauldron", "lava_cauldron", "powder_snow_cauldron", "fletching_table", "grindstone", "lectern", "loom", "smithing_table", "smoker", "stonecutter",
	}
	for _, name := range add("block", blocks...) {
		b := registry.Block{Key: key.MC(name), Class: "Block", First: registry.State(len(d.States)), Item: registry.None, Entity: registry.None, Friction: 0.6, Speed: 1, Jump: 1, FallDamage: 1}
		b.Default = b.First
		states := 1
		if name == "wall_torch" {
			b.Props = []registry.Property{{Name: "facing", Values: []string{"north", "south", "west", "east"}, Stride: 1}}
			states = 4
		}
		for range states {
			d.States = append(d.States, registry.StateInfo{Block: registry.ID(len(d.Blocks))})
		}
		d.Blocks = append(d.Blocks, b)
	}
	for _, name := range []string{"wither_summon_base_blocks", "wither_immune", "dragon_immune", "dragon_transparent"} {
		itemtest.Tag(d, "block", name)
	}
	itemtest.Tag(d, "block", "beds", "white_bed")

	fields := map[string][]registry.MetaField{
		"wither":       {{Class: "WitherBoss", Name: "DATA_TARGET_A"}, {Class: "WitherBoss", Name: "DATA_TARGET_B"}, {Class: "WitherBoss", Name: "DATA_TARGET_C"}, {Class: "WitherBoss", Name: "DATA_ID_INV"}},
		"wither_skull": {{Class: "WitherSkull", Name: "DATA_DANGEROUS"}}, "ender_dragon": {{Class: "EnderDragon", Name: "DATA_PHASE"}},
		"end_crystal": {{Class: "EndCrystal", Name: "DATA_BEAM_TARGET"}, {Class: "EndCrystal", Name: "DATA_SHOW_BOTTOM"}},
	}
	like := func(name string) registry.EntityType { return d.Entities[d.ID("minecraft:entity_type", key.MC(name))] }
	zombie, ball := like("zombie"), like("wind_charge")
	for _, name := range add("entity_type", "wither", "wither_skull", "ender_dragon", "dragon_fireball", "end_crystal", "pillager", "vindicator", "evoker", "witch", "ravager", "ghast") {
		e := zombie
		if name == "wither_skull" || name == "dragon_fireball" || name == "end_crystal" {
			e = ball
		}
		e.Key, e.Fields = key.MC(name), slices.Clone(e.Fields)
		for _, f := range fields[name] {
			f.Index = uint8(len(e.Fields))
			e.Fields = append(e.Fields, f)
		}
		d.Entities = append(d.Entities, e)
	}
	itemtest.Tag(d, "entity_type", "wither_friends")

	for range add("mob_effect", "bad_omen", "raid_omen", "hero_of_the_village") {
		d.Effects = append(d.Effects, registry.EffectType{Sound: registry.None})
	}
	for _, name := range []string{"always_hurts_ender_dragons", "wither_immune_to"} {
		itemtest.Tag(d, "damage_type", name)
	}
	add("data_component_type", "ominous_bottle_amplifier")
	for _, name := range add("item", "ominous_bottle", "end_crystal", "nether_star") {
		d.Items = append(d.Items, registry.Item{Key: key.MC(name), Remainder: registry.None, Dye: registry.None})
	}
	d.LevelEvents = map[string]registry.LevelEvent{}
	for i, name := range []string{
		"SOUND_WITHER_BLOCK_BREAK", "SOUND_WITHER_BOSS_SPAWN", "SOUND_WITHER_BOSS_SHOOT", "SOUND_DRAGON_FIREBALL", "SOUND_DRAGON_DEATH", "PARTICLES_DRAGON_BLOCK_BREAK",
		"ANIMATION_DRAGON_SUMMON_ROAR", "PARTICLES_DRAGON_FIREBALL_SPLASH", "ANIMATION_END_GATEWAY_SPAWN",
	} {
		d.LevelEvents[name] = registry.LevelEvent{Number: int32(5000 + i)}
	}
}
