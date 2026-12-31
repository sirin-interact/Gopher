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
			spared := []string{"Ghast", "SulfurCube", "ZombieNautilus", "CamelHusk", "ZombieHorse"}
			snowPrey, ironPrey = s.golemPrey(spared), s.golemPrey(append(spared, "Creeper"))
			enemies.read(s)
			land.read(s)
			boxes.read(s)
		},
	}
}

// golemPrey returns all monsters except those of some classes.
func (s *Entities) golemPrey(spared []string) []registry.ID {
	return s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
		return int(x.Category) < len(s.data.Categories) && s.data.Categories[x.Category].Name == "monster" && !slices.ContainsFunc(spared, x.Is)
	})
}
