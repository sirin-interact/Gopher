package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
)

const (
	pillagerLoads  = 8.0 // blocks to its target
	pillagerPierce = 300 // one of so many crossbows goes through several
)

func pillagerSpecies(x *illagerKit) *species {
	k := illagerSpecies("pillager", 15, raiderHunts(2), []goal{
		staysAfloat(0), shuns(1, "Creaking", 8, 1, 1.2), raiderHoldsGround(2), firesCrossbow(3, 1, pillagerLoads),
	})
	k.act = raiderHops
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		st := x.forge(s, m.Gear[MainHand], b.hard)
		if x.spells != nil && s.rand.IntN(pillagerPierce) == 0 {
			st = x.spells.Enchant(st, []enchant.Level{{ID: x.pierce, Level: 1}})
		}
		m.Gear[MainHand] = st
		raiderBorn(s, e, b, Naturally, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}
