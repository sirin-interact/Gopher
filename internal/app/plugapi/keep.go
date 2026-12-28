package plugapi

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Keys under which Paper saves what only the plugin API knows.
const (
	savedValues       = "BukkitValues"
	savedInvulnerable = "Invulnerable"
	savedVisits       = "bukkit"
	savedFirst        = "firstPlayed"
	savedLast         = "lastPlayed"
	savedName         = "lastKnownName"
)

// saved returns the keys on disk of an entity that the game does not model, for reading. It may be nil.
func saved(e *entity.Entity) *nbt.Compound {
	if p, ok := e.Logic.(*entities.Player); ok {
		return p.Kept()
	}
	return e.Extra
}

// kept is saved for writing.
func kept(e *entity.Entity) *nbt.Compound {
	if p, ok := e.Logic.(*entities.Player); ok {
		return p.Kept()
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	return e.Extra
}

// visits returns when a player came the first time and when it left the last time, in milliseconds. Both are 0 for somebody new.
func visits(p *entities.Player) (first, last int64) {
	c, _ := p.Kept().Compound(savedVisits)
	first, _ = c.Int64(savedFirst)
	last, _ = c.Int64(savedLast)
	return first, last
}

// noteVisit records that a player was here until now.
func noteVisit(p *entities.Player, now time.Time) {
	c, ok := p.Kept().Compound(savedVisits)
	if !ok {
		c = nbt.NewCompound()
		p.Kept().Put(savedVisits, c)
	}
	if first, _ := c.Int64(savedFirst); first == 0 {
		c.Put(savedFirst, now.UnixMilli())
	}
	c.Put(savedLast, now.UnixMilli()).Put(savedName, p.Name)
}
