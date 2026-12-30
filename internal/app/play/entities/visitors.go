package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// visits is when those that look for players come next, by level.
type visits []visitorTimes

type visitorTimes struct {
	phantoms, patrol int32 // ticks until the next try
	cats             int32
	trader           arrivals
	siege            siege
}

// visitorsOf returns when visitors come to a level next.
func (s *Entities) visitorsOf(level int) *visitorTimes {
	for len(s.visits) <= level {
		s.visits = append(s.visits, visitorTimes{})
	}
	v := &s.visits[level]
	if *v == (visitorTimes{}) { // a new level
		*v = visitorTimes{phantoms: s.phantomsPause(), patrol: s.patrolsPause(), cats: catsEvery, trader: arrivals{arrivalMinute, arrivalEvery, arrivalFirst}}
	}
	return v
}

// visited reports whether visitors know a level. They only come to worlds of the kind of the overworld, or to that one alone.
func (s *Entities) visited(l *tick.Level) bool {
	if l.Dim.Key == "minecraft:overworld" {
		return true
	}
	return l.Dim.Type == s.data.ID("minecraft:dimension_type", "minecraft:overworld") && !s.rooms[l.Index].set.OneOverworld
}

// tickVisitors lets phantoms, wandering traders, patrols, cats and sieges come.
func (s *Entities) tickVisitors(*tick.Tick) {
	for i, r := range s.rooms {
		if r == nil || !s.visited(r.Level) || r.set.NoArrivals {
			continue
		}
		v := s.visitorsOf(i)
		if v.phantoms--; v.phantoms <= 0 {
			v.phantoms = s.phantomsPause()
			s.phantomsCome(r)
		}
		if v.patrol--; v.patrol <= 0 {
			v.patrol = s.patrolsPause()
			s.patrolsCome(r)
		}
		if v.cats--; v.cats <= 0 {
			v.cats = catsEvery
			s.catsCome(r)
		}
		s.awaitTrader(r, &v.trader)
		s.siegeComes(r, &v.siege)
	}
}

// visitorKind returns a type, and whether its beings have a will of their own.
func (s *Entities) visitorKind(name key.Key) (registry.ID, bool) {
	kind := s.Types.ID(name)
	return kind, kind != registry.None && s.kinds[kind] != nil
}

// visitorFoes reports whether monsters may come to a level that also have a rule of their own.
func (s *Entities) visitorFoes(r *room, rule key.Key) bool {
	return r.difficulty != peaceful && s.rule(r.Level, "minecraft:spawn_mobs") && s.rule(r.Level, "minecraft:spawn_monsters") && s.rule(r.Level, rule)
}

// visitorHost returns a random living player of a level for whom beings appear, or nil.
func (s *Entities) visitorHost(r *room) (chosen *Player) {
	seen := int32(0)
	for _, p := range r.players {
		if !p.Dead() && !p.Unnoticed {
			if seen++; s.rand.Int32N(seen) == 0 {
				chosen = p
			}
		}
	}
	return chosen
}

// visitorSpot returns the place at the top of the ground of a column, and whether a type that lives on the ground has room there.
func (s *Entities) visitorSpot(r *room, kind registry.ID, x, z int32, ground uint8) (at geom.BlockPos, spot geom.Vec3, ok bool) {
	at = geom.BlockPos{X: x, Z: z}
	c := r.Blocks.Column(at.Chunk())
	if c == nil {
		return at, spot, false
	}
	at.Y = c.Height(ground, x, z)
	spot = middle(at)
	spot.Y = r.floorBelow(s, spot)
	return at, spot, r.ends.Holds(at) && s.roomy(r, kind, at) && r.space.Free(s.sizeOf(kind).At(spot), entity.Stance{})
}
