package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func golems() batch {
	var ironPrey, snowPrey []registry.ID
	var enemies traderEnemies
	var land snowGolemLand
	var boxes copperGolemBoxes
	return batch{
		kinds: map[string]*species{
			"IronGolem": ironGolem(&ironPrey), "SnowGolem": snowGolem(&snowPrey, &land), "CopperGolem": copperGolem(&boxes), "WanderingTrader": wanderingTrader(&enemies),
		},
		learns: func(s *Entities) {
			snowPrey, ironPrey = s.monstersBut(), s.monstersBut("Creeper")
			enemies.read(s)
			land.read(s)
			boxes.read(s)
		},
	}
}

// monstersBut returns all monsters that golems and shulkers hunt, except those of some classes.
func (s *Entities) monstersBut(spared ...string) []registry.ID {
	spared = append(spared, "Ghast", "SulfurCube", "ZombieNautilus", "CamelHusk", "ZombieHorse")
	return s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
		return int(x.Category) < len(s.data.Categories) && s.data.Categories[x.Category].Name == "monster" && !slices.ContainsFunc(spared, x.Is)
	})
}
