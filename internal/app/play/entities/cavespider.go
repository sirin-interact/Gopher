package entities

import "github.com/sirin-interact/gopher/internal/domain/entity"

// caveSpiderVenom is how many ticks the bite of a cave spider poisons, by difficulty.
var caveSpiderVenom = [...]int32{peaceful: 0, easy: 0, normal: 140, hard: 300}

func caveSpider(spider *species) *species {
	k := spider.like("spider")
	k.spawns, k.alike = inTheDark, true
	k.hit = func(s *Entities, e *entity.Entity, _ *Mob, victim *entity.Entity) {
		s.undeadHurts(e, victim, "minecraft:poison", caveSpiderVenom[min(s.env.Rules.Difficulty(s.Level(e)), hard)])
	}
	return k
}
