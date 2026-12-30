package entities

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	patrolsEvery  = 12000 // ticks between two tries, and less than patrolsMore on top of them
	patrolsMore   = 1200
	patrolsOdds   = 5   // one try in so many
	patrolsNear   = 24  // blocks from the player along both axes, and less than twice as many
	patrolsRoom   = 10  // blocks around the captain that have to be loaded
	patrolsSpread = 4   // blocks from one to the next along both axes
	patrolsLamps  = 8   // most light of blocks
	patrolsShun   = 2   // sections from a village
	patrolsGoal   = 500 // most blocks along both axes to where they go
)

func (s *Entities) patrolsPause() int32 { return patrolsEvery + s.rand.Int32N(patrolsMore) }

// patrolsCome lets a captain with some pillagers appear not far from a player.
func (s *Entities) patrolsCome(r *room) {
	kind, ok := s.visitorKind("minecraft:pillager")
	if !ok || r.set.NoPatrols || r.darkness >= sunset || !s.visitorFoes(r, "minecraft:spawn_patrols") || s.rand.IntN(patrolsOdds) != 0 {
		return
	}
	p := s.visitorHost(r)
	if p == nil || p.Mode == Spectator {
		return
	}
	at := blockAt(p.Body.Pos)
	if s.env.Village != nil && s.env.Village(r.Level, at, patrolsShun) {
		return
	}
	at.X += s.patrolsAway()
	at.Z += s.patrolsAway()
	for x := at.X - patrolsRoom; x <= at.X+patrolsRoom; x += patrolsRoom {
		for z := at.Z - patrolsRoom; z <= at.Z+patrolsRoom; z += patrolsRoom {
			if r.Blocks.Column(geom.ChunkPos{X: x >> 4, Z: z >> 4}) == nil {
				return
			}
		}
	}
	on, spot, ok := s.patrolsSpot(r, kind, at)
	if !ok || !s.patrolsMay(r, on) {
		return
	}
	goal := on
	goal.X += s.rand.Int32N(2*patrolsGoal+1) - patrolsGoal
	goal.Z += s.rand.Int32N(2*patrolsGoal+1) - patrolsGoal
	others := int(math.Ceil(float64(s.adversity(r.Level, on))))
	captain := s.Spawn(r.Level, kind, spot, Visiting)
	if captain == nil {
		return
	}
	s.patrols(captain, true, &goal)
	for range others {
		at.X += s.rand.Int32N(2*patrolsSpread+1) - patrolsSpread
		at.Z += s.rand.Int32N(2*patrolsSpread+1) - patrolsSpread
		if _, spot, ok := s.patrolsSpot(r, kind, at); ok {
			if e := s.Spawn(r.Level, kind, spot, Visiting); e != nil {
				s.patrols(e, false, &goal)
			}
		}
	}
}

// patrolsAway is how far from a player a captain appears along one axis.
func (s *Entities) patrolsAway() int32 {
	away := patrolsNear + s.rand.Int32N(patrolsNear)
	if s.rand.IntN(2) == 0 {
		return -away
	}
	return away
}

func (s *Entities) patrolsSpot(r *room, kind registry.ID, near geom.BlockPos) (at geom.BlockPos, spot geom.Vec3, ok bool) {
	at, spot, ok = s.visitorSpot(r, kind, near.X, near.Z, world.MotionBlockingNoLeaves)
	w := worker{s: s, room: r}
	return at, spot, ok && w.lamps(at) <= patrolsLamps
}

// patrolsMay reports whether the biome of a place and the age of the world let patrols come. The files of the game say it.
func (s *Entities) patrolsMay(r *room, at geom.BlockPos) bool {
	const rule = "minecraft:gameplay/can_pillager_patrol_spawn"
	if s.data.Files == nil {
		return true
	}
	var biome struct{ Attributes map[string]json.RawMessage }
	var early struct {
		Tracks map[string]struct {
			Keyframes []struct {
				Ticks int64
				Value bool
			}
		}
	}
	space, path, _ := strings.Cut(string(s.data.Reg[biomes].Key(r.Biome(at))), ":")
	if b, ok := s.data.File("data/" + space + "/worldgen/biome/" + path + ".json"); ok && json.Unmarshal(b, &biome) == nil && string(biome.Attributes[rule]) == "false" {
		return false
	}
	may, now := true, int64(0)
	if s.env.Sky != nil {
		now = s.env.Sky.DayTime(r.Level)
	}
	if b, ok := s.data.File("data/minecraft/timeline/early_game.json"); ok && json.Unmarshal(b, &early) == nil {
		for _, k := range early.Tracks[rule].Keyframes {
			if k.Ticks <= now {
				may = k.Value
			}
		}
	}
	return may
}
