package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
)

const (
	pillagerLoads  = 8.0 // blocks to its target
	pillagerPierce = 300 // one of so many crossbows goes through several
	pillagerLight  = 8   // the most light of blocks where they appear
)

func pillagerSpecies(x *illagerKit) *species {
	hunts := raiderHunts(2)
	hunts[2] = remembers(hunts[2]) // villagers; vindicators and ravagers forget them
	k := illagerSpecies("pillager", 15, hunts, []goal{
		staysAfloat(0), shuns(1, "Creaking", 8, 1, 1.2), x.fetchesBanner(1, bannerRun), raiderHoldsGround(2), firesCrossbow(3, 1, pillagerLoads, crossbowSure, true),
	})
	k.act, k.robed, k.choosy = x.takesBanners(raiderHops), robedAlways, true
	k.spawns = func(w *worker, _ dice, at geom.BlockPos) bool { return w.lamps(at) <= pillagerLight }
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		st := forge(s, m.Gear[MainHand], b.hard)
		if spells := s.smith.spells; spells != nil && s.rand.IntN(pillagerPierce) == 0 {
			st = spells.Enchant(st, []enchant.Level{{ID: x.pierce, Level: 1}})
		}
		m.Gear[MainHand] = st
		raiderBorn(s, e, b, Naturally, Hatched, Dispensed, FromCage, FromTrial, Summoned)
	}
	return k
}
