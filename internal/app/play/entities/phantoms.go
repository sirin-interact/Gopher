package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	phantomsAwake = 72000 // ticks without sleep before they come
	usualSea      = 63    // height of the sea, below which nobody is looked for
	phantomsHard  = 3     // difficulty of a place that is enough in any case
	phantomsLow   = 20    // blocks above the player
	phantomsHigh  = 34
	phantomsSide  = 10

	phantomHaunts = "Paper.SpawningEntity" // who has not slept
)

func (s *Entities) phantomsPause(set *Settings) int32 {
	x := &set.Phantoms
	return 20 * (x.Least + s.rand.Int32N(max(x.Most-x.Least, 0)+1))
}

// noteSleepers tells workers which players have not slept for long.
func (s *Entities) noteSleepers(r *room) {
	for _, p := range r.players {
		p.weary = s.env.Rested != nil && s.env.Rested(p) >= int64(r.set.Phantoms.Awake)
	}
}

// phantomsCome looks for players under the open sky who have not slept for long.
func (s *Entities) phantomsCome(r *room) {
	kind, ok := s.visitorKind("minecraft:phantom")
	// A thunderstorm is darker than sunset, too.
	awake := int64(r.set.Phantoms.Awake)
	if !ok || s.env.Rested == nil || awake < 0 || r.darkness < sunset || !s.visitorFoes(r, "minecraft:spawn_phantoms") {
		return
	}
	sea := s.sea(r.Level)
	for _, p := range slices.Clone(r.players) {
		at := blockAt(p.Body.Pos)
		if !s.in(r, p.Entity) || p.Mode == Spectator || p.Mode == Creative && r.set.CreativeRest || p.Unnoticed || p.Dead() || at.Y < sea || !r.Open(at) ||
			float64(s.adversity(r.Level, at)) <= s.rand.Float64()*phantomsHard || s.rand.Int64N(max(s.env.Rested(p), 1)) < awake {
			continue
		}
		at.X += s.rand.Int32N(2*phantomsSide+1) - phantomsSide
		at.Y += phantomsLow + s.rand.Int32N(phantomsHigh-phantomsLow+1)
		at.Z += s.rand.Int32N(2*phantomsSide+1) - phantomsSide
		spot := middle(at)
		if !r.ends.Holds(at) || !s.active(r, at.Chunk()) || s.wetAt(r.Blocks, spot) || !r.space.Free(s.sizeOf(kind).At(spot), entity.Stance{}) {
			continue
		}
		for range 1 + s.rand.Int32N(int32(r.difficulty)+1) {
			if ok, stop := s.env.Listener.Haunting(r.Level, spot, p); ok {
				if e := s.Spawn(r.Level, kind, spot, Naturally); alive(e) {
					if e.Extra == nil {
						e.Extra = nbt.NewCompound()
					}
					e.Extra.Put(phantomHaunts, uuidInts(p.UUID))
				}
			} else if stop {
				break
			}
		}
	}
}

// sea is the height of the sea in a level.
func (s *Entities) sea(l *tick.Level) int32 {
	if s.env.Sea == nil {
		return usualSea
	}
	return s.env.Sea(l)
}
