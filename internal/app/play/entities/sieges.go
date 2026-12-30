package entities

import (
	"encoding/json"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	siegeHour  = 18000 // tick of the day at which it is drawn whether one comes, where the files of the game do not say it
	siegeOdds  = 10    // one night in so many
	siegeDawn  = 3     // darkness at which nobody waits for one any longer
	siegeAway  = 32    // blocks from the player to its middle
	siegeSide  = 16    // blocks of the square around that in which they appear
	siegeTries = 10    // places looked at, for the middle and for each zombie
	siegeSize  = 20    // zombies
	siegeEvery = 3     // ticks from one to the next
	siegeReach = 1     // sections from a village
)

// Sieging is why zombies of a siege appear.
const Sieging Reason = "VILLAGE_INVASION"

// siege is an attack of zombies on a village.
type siege struct {
	due        bool // tonight, as soon as a player is in a village
	begun      bool // since the last day, there is no second one
	left, wait int32
	at         geom.BlockPos
}

// readSiegeHour reads at which tick of a day sieges are drawn, -1 for never. Files of versions without world clocks do not say it.
func (s *Entities) readSiegeHour() {
	s.siegeHour = siegeHour
	if s.data.Files == nil {
		return
	}
	var day struct {
		Clock string
		Marks map[string]any `json:"time_markers"`
	}
	if b, ok := s.data.File("data/minecraft/timeline/day.json"); !ok || json.Unmarshal(b, &day) != nil || day.Clock == "" {
		return
	}
	mark := day.Marks["minecraft:roll_village_siege"]
	if long, ok := mark.(map[string]any); ok {
		mark = long["ticks"]
	}
	if hour, ok := mark.(float64); ok {
		s.siegeHour = int64(hour)
	} else {
		s.siegeHour = -1
	}
}

// siegeComes draws at midnight whether a siege comes, and lets it begin and go on. A clock that steps over the hour brings none.
func (s *Entities) siegeComes(r *room, x *siege) {
	if s.env.Village == nil || s.env.Sky == nil || !s.rule(r.Level, "minecraft:spawn_mobs") || !s.rule(r.Level, "minecraft:spawn_monsters") {
		return
	}
	if r.darkness <= siegeDawn || r.difficulty == peaceful {
		*x = siege{}
		return
	}
	if s.env.Sky.DayTime(r.Level)%24000 == s.siegeHour {
		x.due = s.rand.IntN(siegeOdds) == 0
	}
	if !x.due || !x.begun && !s.siegeBegins(r, x) {
		return
	}
	if x.wait--; x.wait > 0 {
		return
	}
	x.wait = siegeEvery
	if x.left--; x.left < 0 {
		x.due = false
		return
	}
	if spot, ok := s.siegeSpot(r, x.at); ok {
		s.Spawn(r.Level, s.Types.ID(siegeKind), spot, Sieging)
	}
}

const siegeKind key.Key = "minecraft:zombie"

// siegeBegins looks for a player in a village with a place around for zombies.
func (s *Entities) siegeBegins(r *room, x *siege) bool {
	for _, p := range r.players {
		at := blockAt(p.Body.Pos)
		if p.Mode == Spectator || !s.env.Village(r.Level, at, siegeReach) || s.data.Tagged(biomes, "minecraft:without_zombie_sieges", r.Biome(at)) {
			continue
		}
		for range siegeTries {
			sin, cos := math.Sincos(s.rand.Float64() * 2 * math.Pi)
			middle := geom.BlockPos{X: at.X + int32(math.Floor(cos*siegeAway)), Y: at.Y, Z: at.Z + int32(math.Floor(sin*siegeAway))}
			if _, ok := s.siegeSpot(r, middle); ok {
				*x = siege{due: true, begun: true, left: siegeSize, at: middle}
				return true
			}
		}
	}
	return false
}

// siegeSpot returns a place on the ground around the middle of a siege where a zombie may appear.
func (s *Entities) siegeSpot(r *room, middle geom.BlockPos) (geom.Vec3, bool) {
	kind, ok := s.visitorKind(siegeKind)
	w, d := worker{s: s, room: r, space: r.space}, dice(s.rand.Uint64())
	for range siegeTries {
		x, z := middle.X+s.rand.Int32N(siegeSide)-siegeSide/2, middle.Z+s.rand.Int32N(siegeSide)-siegeSide/2
		at, spot, free := s.visitorSpot(r, kind, x, z, world.WorldSurface)
		if ok && free && w.suits(&d, kind, at, 0) && s.env.Village(r.Level, at, siegeReach) {
			return spot, true
		}
	}
	return geom.Vec3{}, false
}
