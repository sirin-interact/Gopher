package entities

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const eggsKnowBiomes = 775 // protocol from which on villagers out of eggs look like others

// settleIn makes a new villager look like those of its biome.
func (x *Villager) settleIn(s *Entities, biome registry.ID, why Reason) {
	name := ""
	if r := s.data.Reg[biomes]; r != nil && biome != registry.None && (why != Hatched && why != Dispensed || s.data.Version.Protocol >= eggsKnowBiomes) {
		name = string(r.Key(biome))
	}
	style := "plains"
	for _, known := range [...][2]string{
		{"desert", "desert"}, {"badlands", "desert"}, {"jungle", "jungle"}, {"savanna", "savanna"}, {"swamp", "swamp"}, {"cherry", "plains"},
		{"snowy", "snow"}, {"frozen", "snow"}, {"ice_", "snow"}, {"grove", "snow"}, {"jagged", "snow"}, {"taiga", "taiga"}, {"windswept", "taiga"},
	} {
		if strings.Contains(name, known[0]) {
			style = known[1]
			break
		}
	}
	x.Type, x.Job = max(s.data.ID(villagerTypes, key.MC(style)), 0), max(s.data.ID(professions, noJob), 0)
	x.Trader.Level = 1
}
