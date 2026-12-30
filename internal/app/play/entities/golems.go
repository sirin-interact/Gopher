package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func golems() batch {
	var ironPrey, snowPrey, feared []registry.ID
	var land snowGolemLand
	var boxes copperGolemBoxes
	snowball := *newFlights()["Snowball"]
	return batch{
		kinds: map[string]*species{
			"IronGolem": ironGolem(&ironPrey), "SnowGolem": snowGolem(&snowPrey, &land), "CopperGolem": copperGolem(&boxes), "WanderingTrader": wanderingTrader(&feared),
		},
		flights: map[string]*flight{"Snowball": &snowball},
		learns: func(s *Entities) {
			spared := []string{"Ghast", "SulfurCube", "ZombieNautilus", "CamelHusk", "ZombieHorse"}
			snowPrey, ironPrey = s.golemPrey(spared), s.golemPrey(append(spared, "Creeper"))
			feared = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
				return slices.ContainsFunc([]string{"Zombie", "Zoglin", "AbstractIllager", "Ravager", "Vex"}, x.Is) && !x.Is("ZombifiedPiglin")
			})
			land.read(s)
			boxes.read(s)
		},
		alters: func(s *Entities, _ map[string]*species) {
			if s.has("minecraft:frostbite") {
				snowball.lands = snowballPushes
			}
		},
	}
}

// golemPrey returns all monsters except those of some classes.
func (s *Entities) golemPrey(spared []string) []registry.ID {
	return s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
		return int(x.Category) < len(s.data.Categories) && s.data.Categories[x.Category].Name == "monster" && !slices.ContainsFunc(spared, x.Is)
	})
}
