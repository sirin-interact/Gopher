package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Wild is what beings of the wild need from the rest of the server. Each may be nil. Workers call Clock at the same time.
type Wild struct {
	Clock  func(*tick.Level) int64                                // age of the world in ticks
	Rested func(*Player) int64                                    // ticks since a player slept
	Taming func(e *entity.Entity, by *Player) bool                // asked before a being belongs to a player, false forbids it
	Saddle func(p *Player, mount *entity.Entity, chest Hold) bool // opens the window of a mount, chest is nil without one
	Sea    func(*tick.Level) int32                                // height of the sea, nil: the usual one
	// Village reports whether a village is up to reach sections away from a place. It is asked on the tick goroutine.
	Village func(l *tick.Level, at geom.BlockPos, reach int32) bool
}

// More reasons why a being appears.
const (
	Turned    Reason = "INFECTION"
	Drowned   Reason = "DROWNED"
	Frozen    Reason = "FROZEN"
	Cured     Reason = "CURED"
	Zombified Reason = "PIGLIN_ZOMBIFIED"
	Sheared   Reason = "SHEARED"
	Grown     Reason = "METAMORPHOSIS"
	Jockey    Reason = "JOCKEY"
	Called    Reason = "REINFORCEMENTS"
	Conjured  Reason = "SPELL"
	Emerged   Reason = "SILVERFISH_BLOCK"
	Visiting  Reason = "PATROL"
)

// now returns the age of the world, or that of a being where nobody counts it.
func (s *Entities) now(l *tick.Level, e *entity.Entity) int64 {
	if s.env.Clock == nil {
		return int64(e.Age)
	}
	return s.env.Clock(l)
}
