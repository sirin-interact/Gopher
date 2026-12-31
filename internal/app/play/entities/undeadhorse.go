package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// SkeletonHorse is a horse that lightning may have brought.
type SkeletonHorse struct{ Steed }

// ZombieHorse is a horse that comes with a zombie.
type ZombieHorse struct {
	Steed
	brings bool // a zombie that will ride on it
}

const undeadPanic = 2 // place of the goal among those of undead horses

func (x *SkeletonHorse) save(s *Entities, c *nbt.Compound) {
	x.Steed.save(s, c)
	on, _ := c.Bool(savedTrap)
	c.PutBool(savedTrap, on).Put(savedTrapTime, number(c, savedTrapTime, 0))
}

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
		staysAfloat(0), steedBucks(1, steedHurry), mountPanics(1, steedHurry), tempted(3, 1.25), followsParent(4, 1), stroll(5, 1), watches(6, 6), glances(7), horseIdles(6),
	}
	k.nature = func() nature { return &Steed{} }
	k.born, k.breeds, k.gills = undeadHorseBorn, false, true
	k.act = func(t *thought) {
		horseLives(t)
		t.staysFoal()
	}
	k.uses = steedUses(steedWays{meals: meals, wild: wild})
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
	k.sound = mountSound("zombie_horse", "", horseLoud)
	k.nature = func() nature { return &ZombieHorse{} }
	lives := k.act
	k.act = func(t *thought) {
		if x := t.m.Nature.(*ZombieHorse); x.brings {
			x.brings = false
			t.plan(deed{do: zombieHorseBringsZombie})
		}
		lives(t)
	}
	k.clings = true
	k.spawns = func(w *worker, d dice, at geom.BlockPos) bool {
		return w.stands(at, "minecraft:animals_spawnable_on") && inTheDark(w, d, at)
	}
	return k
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

func undeadHorseBorn(s *Entities, _ *entity.Entity, m *Mob, b *birth) {
	if x, ok := m.Nature.(*ZombieHorse); ok {
		x.brings = b.why == Naturally && s.env.Rules.Difficulty(b.level) != peaceful
		m.SetBase(s.known.speed, zombieHorseRuns.at(s.luck()))
		m.SetBase(s.known.jumpStrength, zombieHorseJump.at(s.luck()))
	}
}

func zombieHorseBringsZombie(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.bringRider(e, "minecraft:zombie", s.one(ironSpear))
}

const ironSpear key.Key = "minecraft:iron_spear"

// bringRider puts a new being on one that has just appeared itself. Its own weapon gives way to what it shall hold, if anything.
func (s *Entities) bringRider(mount *entity.Entity, kind key.Key, holds item.Stack) {
	r, id := s.roomOf(mount), s.Types.ID(kind)
	if id == registry.None {
		return
	}
	rider := s.newMob(id, mount.Body.Pos)
	s.finish(rider, r.Level, Jockey)
	if holds.Count > 0 {
		s.rearm(rider, rider.Logic.(*Mob), MainHand, holds)
	}
	if s.appear(rider, r.Level, Jockey) && s.in(r, mount) && s.in(r, rider) {
		s.Seat(rider, mount)
	}
}
