package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	eggsKnowBiomes = 775 // protocol from which on villagers out of eggs look like others
	cureSwapsLooks = 775 // the only protocol in which those who are cured look like others, too
)

// clothes are the biomes whose villagers do not look like those of the plains.
var clothes = map[key.Key]string{
	"minecraft:desert": "desert", "minecraft:badlands": "desert", "minecraft:eroded_badlands": "desert", "minecraft:wooded_badlands": "desert",

	"minecraft:jungle": "jungle", "minecraft:bamboo_jungle": "jungle", "minecraft:sparse_jungle": "jungle",

	"minecraft:savanna": "savanna", "minecraft:savanna_plateau": "savanna", "minecraft:windswept_savanna": "savanna",

	"minecraft:swamp": "swamp", "minecraft:mangrove_swamp": "swamp",

	"minecraft:snowy_plains": "snow", "minecraft:snowy_beach": "snow", "minecraft:snowy_slopes": "snow", "minecraft:snowy_taiga": "snow",
	"minecraft:frozen_ocean": "snow", "minecraft:deep_frozen_ocean": "snow", "minecraft:frozen_river": "snow", "minecraft:frozen_peaks": "snow",
	"minecraft:ice_spikes": "snow", "minecraft:ice_caves": "snow", "minecraft:grove": "snow", "minecraft:jagged_peaks": "snow",

	"minecraft:taiga": "taiga", "minecraft:old_growth_pine_taiga": "taiga", "minecraft:old_growth_spruce_taiga": "taiga",
	"minecraft:windswept_hills": "taiga", "minecraft:windswept_gravelly_hills": "taiga", "minecraft:windswept_forest": "taiga",
}

// settleIn makes a new villager look like those of its biome.
func (x *Villager) settleIn(s *Entities, biome registry.ID, why Reason) {
	if (why == Hatched || why == Dispensed) && s.data.Version.Protocol < eggsKnowBiomes {
		biome = registry.None
	}
	x.Type, x.Job = s.clothesOf(biome), max(s.data.ID(professions, noJob), 0)
	x.Trader.Level = 1
}

// clothesOf returns how villagers of a biome look.
func (s *Entities) clothesOf(biome registry.ID) registry.ID {
	style := "plains"
	if r := s.data.Reg[biomes]; r != nil && biome != registry.None {
		if known, ok := clothes[r.Key(biome)]; ok {
			style = known
		}
	}
	return max(s.data.ID(villagerTypes, key.MC(style)), 0)
}
