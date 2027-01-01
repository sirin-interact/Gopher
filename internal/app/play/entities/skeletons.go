package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// How long the arrows and blows of skeletons work, in ticks.
const (
	straySlows            = 600
	boggedPoisons         = 100
	parchedWeaken         = 600
	witherSkeletonWithers = 200
	witherSkeletonFlames  = 2000 // ticks that its arrows burn

	witherSkeletonHits = 4 // points without a weapon
	lavaDared          = 8 // cost of a way through lava for those who do not burn
)

// boggedReload are the ticks between two shots of bogged and parched.
var boggedReload = [2]int32{70, 50}

func stray(skeleton *species) *species {
	k := skeletonArcher(skeleton, "stray", "minecraft:slowness", straySlows)
	k.spawns = strayCold
	return k
}

func bogged(skeleton *species) *species {
	k := skeletonArcher(skeleton, "bogged", "minecraft:poison", boggedPoisons)
	k.reload, k.shears, k.spawns = boggedReload, shearsBogged, inTheDark
	k.nature = func() nature { return &Bogged{} }
	return k
}

func parched(skeleton *species) *species {
	k := skeletonArcher(skeleton, "parched", "minecraft:weakness", parchedWeaken)
	k.reload, k.burns, k.spawns = boggedReload, false, underTheSky
	return k
}

// skeletonArcher is a skeleton that shoots arrows with an effect.
func skeletonArcher(skeleton *species, voice string, effect key.Key, ticks int32) *species {
	k := skeleton.like(voice)
	k.nature = nil // nothing turns it into something else
	k.darts = func(s *Entities, _ *Mob, arrow item.Stack) (item.Stack, int32) {
		return s.dipped(arrow, effect, ticks), 0
	}
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		s.charms(m, b.hard)
		skeletonGains(s, e, m, b)
	}
	return k
}

func witherSkeleton(skeleton *species) *species {
	k := skeleton.like("wither_skeleton")
	k.nature, k.burns, k.spawns = nil, false, inTheDark
	k.costs[path.Lava] = lavaDared
	k.likes = ""
	k.hunts = append(k.hunts, hunts(3, "AbstractPiglin", nil))
	k.darts = func(_ *Entities, _ *Mob, arrow item.Stack) (item.Stack, int32) { return arrow, witherSkeletonFlames }
	k.hit = func(s *Entities, e *entity.Entity, _ *Mob, victim *entity.Entity) {
		s.undeadHurts(e, victim, "minecraft:wither", witherSkeletonWithers)
	}
	k.born = func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
		m.SetBase(s.known.attackDamage, witherSkeletonHits)
		skeletonGains(s, e, m, b)
	}
	return k
}

// strayCold lets strays and frostbites appear under the sky, and in caves of ice without any lamps.
func strayCold(w *worker, d dice, at geom.BlockPos) bool {
	return inTheDark(w, d, at) && (w.room.Open(at) || w.lamps(at) == 0 && w.s.data.Tagged(biomes, "minecraft:spawns_cold_variants_underground", w.room.Biome(at)))
}

// Bogged is what only bogged have.
type Bogged struct{ Sheared bool }

func (x *Bogged) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Sheared, _ = c.Bool("sheared")
}

func (x *Bogged) save(_ *Entities, c *nbt.Compound) {
	note(c, "sheared", switched(x.Sheared), !x.Sheared)
}

func (x *Bogged) rereads(_ *Entities, fresh nature) { *x = *fresh.(*Bogged) }

func (x *Bogged) show(s *Entities, e *entity.Entity) { s.mark(e, "Bogged", "DATA_SHEARED", x.Sheared) }

// shearsBogged cuts off the mushrooms, which never grow again.
func shearsBogged(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool {
	x, ok := m.Nature.(*Bogged)
	if !ok || x.Sheared {
		return false
	}
	r := s.roomOf(e)
	by.Drops = s.roll(e, "minecraft:shearing/bogged", Occasion{Tool: by.Tool})
	if !s.env.Listener.Shearing(e, by) || !s.still(r, e, m) || x.Sheared {
		return false
	}
	s.clipped(e, by, "minecraft:entity.bogged.shear")
	s.noise(e, noise.Shear)
	x.Sheared = true
	x.show(s, e)
	top := e.Body.Pos
	top.Y += float64(e.Body.Size.Height)
	for _, st := range by.Drops {
		s.shed(e, r.Level, top, s.hopping(), st)
	}
	return true
}
