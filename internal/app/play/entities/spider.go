package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	spiderRiders = 0.01 // share that brings a skeleton
	spiderCharms = 0.1  // share of the groups with an effect where a hard world is hardest

	bySpider Dose = "SPIDER_SPAWN"
)

// spiderEffects are as likely as the numbers say.
var spiderEffects = [...]struct {
	name  key.Key
	share float64
}{{"minecraft:speed", 0.4}, {"minecraft:strength", 0.2}, {"minecraft:regeneration", 0.2}, {"minecraft:invisibility", 0.2}}

// Spider is what only spiders know, but not those in caves. It is born with both, and gets them once it is in the world.
type Spider struct {
	brings bool    // a skeleton that will ride on it
	charm  key.Key // the effect that it has for ever, or ""
}

func (*Spider) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*Spider) save(*Entities, *nbt.Compound)                 {}
func (*Spider) show(*Entities, *entity.Entity)                {}
func (*Spider) rereads(*Entities, nature)                     {}

func altersSpider(k *species) {
	k.nature, k.born, k.lands = func() nature { return &Spider{} }, spiderBorn, spiderLands
}

func spiderBorn(s *Entities, _ *entity.Entity, m *Mob, b *birth) {
	x := m.Nature.(*Spider)
	x.brings = s.rand.Float64() < spiderRiders
	if s.env.Rules.Difficulty(b.level) != hard {
		return
	}
	n := b.lot
	if n == alone {
		n = s.rand.Float64()
	}
	n /= spiderCharms * float64(b.hard)
	for i := 0; i < len(spiderEffects) && n < 1; i++ {
		if n -= spiderEffects[i].share; n < 0 {
			x.charm = spiderEffects[i].name
			return
		}
	}
}

func spiderLands(s *Entities, e *entity.Entity, m *Mob) {
	x := m.Nature.(*Spider)
	if x.charm != "" {
		s.AddEffect(e, Effect{ID: s.data.ID(effectTypes, x.charm), Ticks: Endless, Flags: Visible | Icon}, bySpider, nil)
	}
	if x.brings && alive(e) {
		s.bringRider(e, "minecraft:skeleton", item.Stack{})
	}
}
