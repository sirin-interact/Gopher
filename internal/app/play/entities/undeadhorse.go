package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// SkeletonHorse is a horse that lightning may have brought.
type SkeletonHorse struct{ Steed }

const undeadPanic = 2 // place of the goal among those of undead horses

// show also tames those that a trap has brought, which only say so in what is saved of them.
func (x *SkeletonHorse) show(s *Entities, e *entity.Entity) {
	if tame, _ := e.Extra.Bool("Tame"); tame {
		x.Tamed = true
	}
	x.Steed.show(s, e)
}

func undeadHorseKind(voice string, meals []steedMeal, diet key.Key, wild bool) *species {
	k := mountable(animal(voice, 1.2, 1.25, 1, diet), &riding{holds: steedHolds, pace: horsePace, leaps: horseLeaps})
	k.goals = []goal{
		staysAfloat(0), steedBucks(1, steedHurry), mountPanics(1, steedHurry), tempted(3, 1.25), heels(4, 1), followsParent(4, 1), stroll(5, 1), watches(6, 6), glances(7), horseIdles(6),
	}
	k.nature = func() nature { return &Steed{} }
	k.born, k.breeds, k.gills = undeadHorseBorn, false, true
	k.act = func(t *thought) {
		horseLives(t)
		t.staysFoal()
	}
	k.uses = steedUses(steedWays{meals: meals, wild: wild, picky: true})
	return k
}

func skeletonHorseKind() *species {
	k := undeadHorseKind("skeleton_horse", nil, "", false)
	k.goals[0].begin = func(*thought) bool { return false } // it sinks
	k.nature = func() nature { return &SkeletonHorse{} }
	usual := mountSound("skeleton_horse", "", horseLoud)
	k.sound = func(m *Mob, sound string) (key.Key, float32, float32) {
		if sound == "ambient" && m.fluids.EyesWet {
			sound = "ambient_water"
		}
		return usual(m, sound)
	}
	return k
}

func zombieHorseKind() *species {
	k := undeadHorseKind("zombie_horse", zombieHorseMeals[:], "minecraft:zombie_horse_food", true)
	k.burns, k.shade, k.balks = true, BodyArmor, monsterRides
	usual := mountSound("zombie_horse", "", horseLoud)
	k.sound = func(m *Mob, sound string) (key.Key, float32, float32) {
		name, volume, pitch := usual(m, sound)
		if sound == "angry" {
			volume = 1
		}
		return name, volume, pitch
	}
	k.uses = monsterMount(k.uses)
	k.spawns = func(w *worker, d dice, at geom.BlockPos) bool {
		return w.stands(at, "minecraft:animals_spawnable_on") && underTheSky(w, d, at)
	}
	return k
}

// monsterMount keeps a mount that would vanish like a monster once a player has touched it.
func monsterMount(uses func(*Entities, *click) (bool, bool)) func(*Entities, *click) (bool, bool) {
	return func(s *Entities, c *click) (bool, bool) {
		c.m.Stays = true
		return uses(s, c)
	}
}

// undeadHorsesAlter takes from undead horses what they do no more in newer versions.
func undeadHorsesAlter(s *Entities, kinds map[string]*species) {
	kinds["ZombieHorse"].gentle = s.has("minecraft:sulfur_cube")
	kinds["Horse"].sound = mountSound("horse", s.mountVoiceOf("baby_horse"), horseLoud)
	kind := s.Types.ID("minecraft:zombie_horse")
	if kind == registry.None || s.Types.Of(kind, "AgeableMob", "AGE_LOCKED") == entity.NoSlot {
		return
	}
	for _, class := range [...]string{"SkeletonHorse", "ZombieHorse"} {
		goals := kinds[class].goals
		kinds[class].goals = append(goals[:undeadPanic:undeadPanic], goals[undeadPanic+1:]...)
	}
}

// modernMounts reports whether a mount follows the rules of 26.1 and later.
func (s *Entities) modernMounts(e *entity.Entity) bool { return s.locks[e.Type] != entity.NoSlot }

// staysFoal keeps the foals of undead horses from growing up in newer versions.
func (t *thought) staysFoal() {
	if t.m.Baby() && t.m.Growth > forever/2 && t.w.s.modernMounts(t.e) {
		t.plan(deed{do: steedStaysFoal})
	}
}

func steedStaysFoal(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.SetGrowth(e, forever) }

func undeadHorseBorn(s *Entities, e *entity.Entity, m *Mob, _ *birth) {
	if s.data.Entities[e.Type].Class == "ZombieHorse" {
		m.SetBase(s.known.speed, zombieHorseRuns.at(s.luck()))
		m.SetBase(s.known.jumpStrength, zombieHorseJump.at(s.luck()))
	}
}
