package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// undead are zombies and skeletons of all kinds, and with them cave spiders and giants.
func undead() batch {
	var turtles []registry.ID
	var remedies []registry.State
	onLand := func(t *thought, o *entity.Entity, m *Mob) bool { return m.Baby() && !t.w.wet(blockAt(o.Body.Pos)) }
	return batch{
		kinds: map[string]*species{"Giant": giant()},
		learns: func(s *Entities) {
			turtles = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Class == "Turtle" })
			remedies = s.statesOf(s.cureHelped)
		},
		alters: func(s *Entities, kinds map[string]*species) {
			zombie, skeleton, villager := kinds["Zombie"], kinds["Skeleton"], kinds["Villager"]
			for _, k := range [...]*species{zombie, skeleton} {
				k.hunts = append(k.hunts, hunts(3, "IronGolem", nil), huntsAny(5, 10, &turtles, onLand))
			}
			kinds["Spider"].hunts = append(kinds["Spider"].hunts, onlyWhen(dim, hunts(3, "IronGolem", nil)))
			zombie.goals = append(zombie.goals, battersAtOnce(1))
			zombie.born, zombie.wounded, zombie.act = zombieGains, zombieCallsAnother, zombieActs
			skeleton.born, skeleton.act, skeleton.likes = skeletonGains, skeletonActs, skeletonLikes
			zombie.nature = func() nature { return newTurning(true, "FrostbiteConversionTime") }
			skeleton.nature = func() nature { return newTurning(false, "StrayConversionTime") }
			villager.goals, villager.wounded = append(villager.goals, opensDoors(1)), func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
				remembersBlow(s, e, m, h)
				deadInfects(s, e, m, h)
			}

			kinds["Husk"], kinds["Frostbite"] = husk(zombie), frostbite(zombie)
			kinds["ZombieVillager"] = zombieVillager(zombie, &remedies)
			kinds["Stray"], kinds["Bogged"], kinds["Parched"] = stray(skeleton), bogged(skeleton), parched(skeleton)
			kinds["WitherSkeleton"] = witherSkeleton(skeleton)
			kinds["CaveSpider"] = caveSpider(kinds["Spider"])
			for _, name := range [...]string{"Zombie", "Husk", "Frostbite", "ZombieVillager"} {
				breaksThrough(kinds[name])
			}
			// Those that are like them are not fooled, and only their own kind helps them.
			zombie.fooled, skeleton.fooled, kinds["Creeper"].fooled = "minecraft:zombie_head", "minecraft:skeleton_skull", "minecraft:creeper_head"
			zombie.helped = []key.Key{"minecraft:husk", "minecraft:zombie_villager", "minecraft:drowned"}
		},
	}
}

// undeadBecomes is turnInto with a sound, for beings that also keep some of what their file says.
func (s *Entities) undeadBecomes(e *entity.Entity, m *Mob, kind registry.ID, why Reason, event string, keeps ...string) *entity.Entity {
	to := s.turnInto(e, m, kind, why)
	if to == nil {
		return nil
	}
	for _, name := range keeps {
		if v, ok := e.Extra.Get(name); ok {
			to.Extra.Put(name, v)
		}
	}
	if quiet, _ := to.Meta[s.known.silent].(bool); !quiet {
		s.happen(s.Level(to), blockAt(to.Body.Pos), event, 0)
	}
	return to
}

// undeadHurts gives an effect to the victim of a hit.
func (s *Entities) undeadHurts(e, victim *entity.Entity, effect key.Key, ticks int32) {
	s.AddEffect(victim, Effect{ID: s.data.ID(effectTypes, effect), Ticks: ticks, Flags: Visible | Icon}, ByHit, e)
}
