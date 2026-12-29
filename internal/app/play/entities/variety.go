package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Vary gives a new being that is in no level yet the equipment and the look of one that appears by itself. Anything else stays.
func (s *Entities) Vary(e *entity.Entity, l *tick.Level, why Reason) {
	if _, ok := e.Logic.(*Mob); !ok {
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	s.finish(e, l, why)
}

const (
	babyPiglins   = 0.2
	piglinArmor   = 0.1
	foxFinds      = 0.2
	screamers     = 0.02
	strongLlamas  = 0.04
	commonShoals  = 0.9
	drownedArms   = 0.1
	drownedShells = 0.03
)

// carry is what grown monsters always have in their hands.
var carry = map[string]key.Key{
	"Skeleton": bow, "Stray": bow, "Bogged": bow, "Parched": bow, "Illusioner": bow, "WitherSkeleton": "minecraft:stone_sword", "Pillager": "minecraft:crossbow",
	"Vindicator": "minecraft:iron_axe", "Vex": "minecraft:iron_sword", "ZombifiedPiglin": "minecraft:golden_sword", "PiglinBrute": "minecraft:golden_axe",
}

// shoals are the common kinds of tropical fish: the shape, the pattern and the colors of the body and the pattern.
var shoals = [...][4]int32{
	{1, 1, 1, 7}, {1, 0, 7, 7}, {1, 0, 7, 11}, {1, 5, 0, 7}, {0, 1, 11, 7}, {0, 0, 1, 0}, {0, 5, 6, 3}, {1, 3, 10, 4}, {1, 5, 0, 14}, {0, 5, 0, 4}, {1, 2, 0, 7},
	{1, 5, 0, 1}, {0, 3, 9, 6}, {0, 4, 5, 3}, {1, 4, 14, 0}, {0, 2, 7, 14}, {1, 3, 14, 0}, {1, 0, 0, 4}, {0, 0, 14, 0}, {0, 1, 7, 0}, {0, 3, 9, 4}, {1, 0, 4, 4},
}

// vary makes chance decide about the beings without a nature of their own.
func (s *Entities) vary(e *entity.Entity, m *Mob, l *tick.Level, biome registry.ID, harsh float32) {
	class := s.data.Entities[e.Type].Class
	put := func(name string, v any) { e.Extra.Put(name, v) }
	home := func(tag key.Key) bool { return s.data.Tagged(biomes, tag, biome) }
	young := false
	switch class {
	case "Zombie", "Husk", "ZombieVillager", "Drowned", "ZombifiedPiglin":
		if young = s.rand.Float64() < babyZombies; young {
			s.SetGrowth(e, forever)
			m.Modify(s.known.speed, out.Modifier{Key: babyKey, Amount: s.rooms[l.Index].set.BabySpeed, Op: addBase}, true)
		}
	case "Piglin":
		if young = s.rand.Float64() < babyPiglins; young {
			s.SetGrowth(e, forever)
		}
	}
	switch class {
	case "Zombie", "Husk", "ZombieVillager":
		s.arm(m, l, harsh)
	case "Skeleton", "Stray", "Bogged", "Parched":
		s.armor(m, l, harsh)
	case "Drowned":
		if s.rand.Float64() < drownedArms {
			m.Gear[MainHand] = s.one("minecraft:fishing_rod")
			if s.rand.IntN(16) < 10 {
				m.Gear[MainHand] = s.one("minecraft:trident")
			}
		}
		if s.rand.Float64() < drownedShells {
			m.Gear[OffHand] = s.one("minecraft:nautilus_shell")
		}
	case "Piglin":
		if young {
			break
		}
		if m.Gear[MainHand] = s.one("minecraft:golden_sword"); s.rand.IntN(2) == 0 {
			m.Gear[MainHand] = s.one("minecraft:crossbow")
		}
		for _, p := range pieces {
			if s.rand.Float64() < piglinArmor {
				m.Gear[p.slot] = s.one(key.Key("minecraft:golden_" + p.name))
			}
		}
	case "Fox":
		if home("minecraft:spawns_snow_foxes") {
			put("Type", "snow")
		}
		if s.rand.Float64() < foxFinds {
			m.Gear[MainHand] = s.one(foxFind(s.rand.IntN(20)))
		}
	case "Horse":
		put("Variant", s.rand.Int32N(7)|s.rand.Int32N(5)<<8)
		m.SetBase(s.known.speed, (0.45+0.3*(s.rand.Float64()+s.rand.Float64()+s.rand.Float64()))/4)
		s.leaps(m)
		s.thrives(m)
	case "Donkey", "Mule":
		s.thrives(m)
	case "Llama", "TraderLlama":
		s.thrives(m)
		most := int32(3)
		if s.rand.Float64() < strongLlamas {
			most = 5
		}
		put("Variant", s.rand.Int32N(4))
		put("Strength", 1+s.rand.Int32N(most))
	case "SkeletonHorse", "ZombieHorse":
		s.leaps(m)
	case "Rabbit":
		n := s.rand.IntN(100)
		switch {
		case home("minecraft:spawns_white_rabbits"):
			put("RabbitType", int32(map[bool]int{true: 1, false: 3}[n < 80]))
		case home("minecraft:spawns_gold_rabbits"):
			put("RabbitType", int32(4))
		default:
			put("RabbitType", int32(map[bool]int{true: 0, false: map[bool]int{true: 5, false: 2}[n < 90]}[n < 50]))
		}
	case "Axolotl":
		put("Variant", s.rand.Int32N(4))
	case "Parrot":
		put("Variant", s.rand.Int32N(5))
	case "Goat":
		put("IsScreamingGoat", switched(s.rand.Float64() < screamers))
	case "Panda":
		put("MainGene", s.gene())
		put("HiddenGene", s.gene())
	case "Salmon":
		put("type", [...]string{"small", "medium", "large"}[pickWeighted(s.rand.IntN(95), 30, 50, 15)])
	case "TropicalFish":
		x := shoals[s.rand.IntN(len(shoals))]
		if s.rand.Float64() >= commonShoals {
			x = [4]int32{s.rand.Int32N(2), s.rand.Int32N(6), s.rand.Int32N(16), s.rand.Int32N(16)}
		}
		put("Variant", x[0]|x[1]<<8|x[2]<<16|x[3]<<24)
	case "MagmaCube":
		size := s.cubeSize(harsh)
		put("Size", size-1)
		s.bulge(e, m, size)
	}
	if class == "ZombieVillager" {
		var x Villager
		x.settleIn(s, biome)
		trades := s.data.Reg[professions]
		put("VillagerData", job.write(s, [3]int32{int32(x.Type), s.rand.Int32N(int32(len(trades.Keys))), 1}))
	}
	if name := carry[class]; name != "" {
		m.Gear[MainHand] = s.one(name)
	}
}

func foxFind(n int) key.Key {
	switch {
	case n < 1:
		return "minecraft:emerald"
	case n < 4:
		return "minecraft:egg"
	case n < 6:
		return "minecraft:rabbit_foot"
	case n < 8:
		return "minecraft:rabbit_hide"
	case n < 12:
		return "minecraft:wheat"
	case n < 16:
		return "minecraft:leather"
	}
	return "minecraft:feather"
}

// pickWeighted finds the place in a list of weights that n falls on.
func pickWeighted(n int, weights ...int) int {
	for i, w := range weights {
		if n -= w; n < 0 {
			return i
		}
	}
	return len(weights) - 1
}

func (s *Entities) gene() string {
	return []string{"lazy", "worried", "playful", "aggressive", "weak", "brown", "normal"}[pickWeighted(s.rand.IntN(16), 1, 1, 1, 1, 5, 2, 5)]
}

func (s *Entities) cubeSize(harsh float32) int32 {
	size := s.rand.Int32N(mostSpawned)
	if size < mostSpawned-1 && s.rand.Float32() < harsh*0.5 {
		size++
	}
	return 1 << size
}

// thrives and leaps make every horse another one.
func (s *Entities) thrives(m *Mob) {
	m.SetBase(s.known.maxHealth, float64(15+s.rand.IntN(8)+s.rand.IntN(9)))
}

func (s *Entities) leaps(m *Mob) {
	m.SetBase(s.known.jumpStrength, 0.4+0.2*(s.rand.Float64()+s.rand.Float64()+s.rand.Float64()))
}
