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
	savedOnline       = "Paper"
	savedFirst        = "firstPlayed"
	savedLast         = "lastPlayed"
	savedName         = "lastKnownName"
	savedLogin        = "LastLogin"
	savedSeen         = "LastSeen"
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

func keptIn(p *entities.Player, name string) *nbt.Compound {
	c, ok := p.Kept().Compound(name)
	if !ok {
		c = nbt.NewCompound()
		p.Kept().Put(name, c)
	}
	return c
}

// visits returns when a player came the first time and when it left the last time, in milliseconds. Both are 0 for somebody new.
func visits(p *entities.Player) (first, last int64) {
	c, _ := p.Kept().Compound(savedVisits)
	first, _ = c.Int64(savedFirst)
	last, _ = c.Int64(savedLast)
	return first, last
}

// noteVisit records that a player was here from login until now.
func noteVisit(p *entities.Player, login, now time.Time) {
	keptIn(p, savedOnline).Put(savedLogin, login.UnixMilli()).Put(savedSeen, now.UnixMilli())
	c := keptIn(p, savedVisits)
	if first, _ := c.Int64(savedFirst); first == 0 {
		c.Put(savedFirst, login.UnixMilli())
	}
	c.Put(savedLast, now.UnixMilli()).Put(savedName, p.Name)
}
