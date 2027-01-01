package entities

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/loot"
)

// Wild is what beings of the wild need from the rest of the server. Each may be nil. Workers call Clock and Sea at the same time.
type Wild struct {
	Clock  func(*tick.Level) int64                                // age of the world in ticks
	Rested func(*Player) int64                                    // ticks since a player slept
	Played func(*Player) int64                                    // ticks that a player was there
	Taming func(e *entity.Entity, by *Player) bool                // asked before a being belongs to a player, false forbids it
	Saddle func(p *Player, mount *entity.Entity, chest Hold) bool // opens the window of a mount, chest is nil without one
	Sea    func(*tick.Level) int32                                // height of the sea, nil: the usual one
	Today  func() time.Time                                       // nil: what the clock of the computer says
	// Start returns where players begin in a level, around which nobody appears. It is false for a level where nobody does. It is asked on the tick goroutine.
	Start func(*tick.Level) (geom.BlockPos, bool)
	// Visited reports whether phantoms, patrols and the like come to a level of the kind of the overworld. It is asked on the tick goroutine.
	Visited func(*tick.Level) bool
	// Village reports whether a village is up to reach sections away from a place. It is asked on the tick goroutine.
	Village func(l *tick.Level, at geom.BlockPos, reach int32) bool
	// Chart makes a map that a villager sells lead somewhere, and Vain tells which maps turned out to lead nowhere. Both are asked on the tick goroutine.
	Chart func(l *tick.Level, at geom.BlockPos, st item.Stack, want loot.Treasure) item.Stack
	Vain  func(item.Stack) bool
	// Visit loads a chunk for a moment unless it was never made. It is asked and answers on the tick goroutine, with why the chunk cannot be read
	// now.
	Visit func(l *tick.Level, at geom.ChunkPos, done func(error))
	// Team names the team of an entity, "" for none. It is asked while beings think, on several goroutines at once.
	Team func(*entity.Entity) string
	// Shove reports whether the teams of two entities let them push each other. Nil lets everybody. It is asked like Team.
	Shove func(a, b *entity.Entity) bool
	// Peace reports whether two beings are in one team that forbids to hurt its own. It is asked on the tick goroutine.
	Peace func(a, b *entity.Entity) bool
	// Join puts a new being into the team of another one, if that has any. It is asked on the tick goroutine.
	Join func(e, of *entity.Entity)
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
	Mounted   Reason = "MOUNT"
	Called    Reason = "REINFORCEMENTS"
	Conjured  Reason = "SPELL"
	Emerged   Reason = "SILVERFISH_BLOCK"
	Visiting  Reason = "PATROL"
)

// Mates reports whether the touch and the blast of by do nothing to e, because their team wants it so. Up to 26.2 they hurt everybody.
func (s *Entities) Mates(e, by *entity.Entity) bool {
	return e != nil && s.env.Peace != nil && s.data.Version.Data >= version263 && s.env.Peace(e, by)
}

// team names the team of an entity, "" for none.
func (s *Entities) team(e *entity.Entity) string {
	if s.env.Team == nil {
		return ""
	}
	return s.env.Team(e)
}

// shoves reports whether two entities may push each other.
func (s *Entities) shoves(a, b *entity.Entity) bool {
	return !parted(a, b) && (s.env.Shove == nil || s.env.Shove(a, b))
}

// parted reports whether plugins let two entities go through each other.
func parted(a, b *entity.Entity) bool {
	x, y := LivingOf(a), LivingOf(b)
	return x != nil && x.Aloof != x.excepted[b.UUID] || y != nil && y.Aloof != y.excepted[a.UUID]
}

// Exempts returns those for whom the opposite is true of what Aloof says about a being.
func Exempts(e *entity.Entity) (all []entity.UUID) {
	if l := LivingOf(e); l != nil {
		for id := range l.excepted {
			all = append(all, id)
		}
	}
	return all
}

// Exempt adds somebody to them, or takes them away. It reports whether that changes anything. Files know nothing of it.
func Exempt(e *entity.Entity, who entity.UUID, on bool) bool {
	l := LivingOf(e)
	if l == nil || l.excepted[who] == on {
		return false
	}
	if !on {
		delete(l.excepted, who)
		return true
	}
	if l.excepted == nil {
		l.excepted = map[entity.UUID]bool{}
	}
	l.excepted[who] = true
	return true
}

// now returns the age of the world, or that of a being where nobody counts it.
func (s *Entities) now(l *tick.Level, e *entity.Entity) int64 {
	if s.env.Clock == nil {
		return int64(e.Age)
	}
	return s.env.Clock(l)
}
