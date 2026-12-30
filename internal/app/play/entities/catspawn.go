package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	catsEvery  = 1200 // ticks between two tries
	catsNear   = 8    // blocks from the player along both axes, and less than catsFar
	catsFar    = 32
	catsReach  = 2 // sections from a village
	catsSide   = 48
	catsUp     = 8
	catsBeds   = 5 // claimed ones around them, at least
	catsAtMost = 5 // others around them that keep them away

	catsHuts key.Key = "minecraft:cats_spawn_in"
)

// catsCome lets a cat appear at the height of a player, in a village or in a hut that has none.
func (s *Entities) catsCome(r *room) {
	kind, ok := s.visitorKind("minecraft:cat")
	p := s.visitorHost(r)
	if !ok || p == nil || !s.rule(r.Level, "minecraft:spawn_mobs") {
		return
	}
	at := blockAt(p.Body.Pos)
	at.X += s.catsAway()
	at.Z += s.catsAway()
	spot := middle(at)
	if !s.active(r, at.Chunk()) || !s.roomy(r, kind, at) || !r.space.Free(s.sizeOf(kind).At(spot), entity.Stance{}) {
		return
	}
	low := geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
	here := geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}
	others, beds := 0, 0
	r.ents.InBox(entity.Grow(here, catsSide, catsUp, catsSide), func(e *entity.Entity) bool {
		if e.Type == kind {
			others++
		}
		return true
	})
	const around = catsSide + claimReach
	r.ents.InBox(entity.Grow(here, around, around, around), func(e *entity.Entity) bool {
		if bed := ClaimsOf(e)[claimHome]; bed.Dim == r.Dim.Key && between(middle(bed.Pos), spot) <= catsSide*catsSide {
			beds++
		}
		return true
	})
	village := beds >= catsBeds && s.env.Village != nil && s.env.Village(r.Level, at, catsReach)
	if village && others < catsAtMost || others == 0 && s.within(r.Level, at, s.data.TagsOf(structures)[catsHuts]) {
		s.Spawn(r.Level, kind, spot, Naturally)
	}
}

// catsAway is how far from a player a cat appears along one axis.
func (s *Entities) catsAway() int32 {
	away := catsNear + s.rand.Int32N(catsFar-catsNear)
	if s.rand.IntN(2) == 0 {
		return -away
	}
	return away
}
