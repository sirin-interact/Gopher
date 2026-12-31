package entities

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	pearlClass = "ThrownEnderpearl"
	pearlLevel = "ender_pearl_dimension" // in the saved form, for the file of a player
)

// follow notes an ender pearl of a player, who keeps it from then on instead of its chunk, unless a listener has just sent the player away.
func (s *Entities) follow(e, by *entity.Entity, x *Projectile) {
	p, ok := by.Logic.(*Player)
	if ok && alive(by) && s.Types.Info(e.Type).Class == pearlClass && !s.roomOf(e).set.LoosePearls {
		x.carried = true
		p.thrown = append(p.thrown, e)
	}
}

// throwerOf also finds a player who is in another level than its pearl.
func (s *Entities) throwerOf(e *entity.Entity, x *Projectile) *entity.Entity {
	if by := s.shooterOf(e, x); by != nil {
		return by
	}
	if p := s.byBody[x.shooter]; x.carried && p != nil && alive(p.Entity) {
		return p.Entity
	}
	return nil
}

// TakeThrown returns the ender pearls that a player has thrown since the last call.
func (s *Entities) TakeThrown(p *Player) []*entity.Entity {
	list := p.thrown
	p.thrown = nil
	return list
}

// Carried reports whether the file of a player has an entity, and not that of its chunk.
func (s *Entities) Carried(e *entity.Entity) bool { return carried(e) }

func carried(e *entity.Entity) bool {
	x, ok := e.Logic.(*Projectile)
	return ok && x.carried
}

// SavePearl returns an ender pearl as it is in the file of the player who threw it.
func (s *Entities) SavePearl(e *entity.Entity) *nbt.Compound {
	return s.Save(e).Put(pearlLevel, string(e.Dim))
}

// PearlLevel returns the level of a saved pearl and where it is, nil when that level is not open.
func (s *Entities) PearlLevel(c *nbt.Compound) (at Place) {
	dim, _ := c.String(pearlLevel)
	if r := s.byName[key.Full(dim)]; r != nil {
		at.Level = r.Level
	}
	pos, ok := vector(c, "Pos")
	if at.Pos = bounded(pos); !ok {
		at.Level = nil
	}
	return at
}

// RestorePearl puts a saved pearl into its level, whose chunk has to be loaded.
func (s *Entities) RestorePearl(p *Player, c *nbt.Compound, l *tick.Level) (*entity.Entity, error) {
	c = c.Clone()
	c.Delete(pearlLevel)
	e, err := s.Load(c)
	if err != nil {
		return nil, err
	}
	x, ok := e.Logic.(*Projectile)
	if !ok || s.Types.Info(e.Type).Class != pearlClass {
		return nil, errors.New("it is no ender pearl")
	}
	if other := l.Ents.ByUUID(e.UUID); other != nil { // it was saved with its chunk, too
		if x, ok = other.Logic.(*Projectile); !ok {
			return nil, ErrDuplicate
		}
		e = other
	} else if err := s.Enter(e, l); err != nil {
		return nil, err
	}
	x.carried, x.shooter, x.Owner = !s.roomOf(e).set.LoosePearls, p.ID, p.UUID
	return e, nil
}

// Drop takes an entity out of its level without anything else.
func (s *Entities) Drop(e *entity.Entity, why entity.Removal) {
	if alive(e) {
		s.exit(e, why)
	}
}

// PearlsVanish reports whether the ender pearls of a player go when it dies.
func (s *Entities) PearlsVanish(l *tick.Level) bool {
	return s.rule(l, "minecraft:ender_pearls_vanish_on_death")
}
