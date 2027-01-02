package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	savedHurtBy     = "last_hurt_by_mob"
	savedHurtFor    = "ticks_since_last_hurt_by_mob"
	savedSlayer     = "last_hurt_by_player"
	savedSlayerLeft = "last_hurt_by_player_memory_time"
	savedHurtAt     = "HurtByTimestamp"
)

// saveWronged writes who has hurt a being within the last five seconds.
func (s *Entities) saveWronged(e *entity.Entity, l *Living, c *nbt.Compound) {
	for _, name := range [...]string{savedHurtBy, savedHurtFor, savedSlayer, savedSlayerLeft} {
		c.Delete(name)
	}
	since := e.Age - l.hurtAt
	if l.hurtAt > 0 && s.data.Version.Protocol < protocol26_2 {
		c.Put(savedHurtAt, l.hurtAt)
		if since > blameTicks {
			c.Put(savedHurtAt, l.hurtAt+blameTicks+1) // when it forgot
		}
	}
	if s.AttackerOf(e) != nil || l.hearsay && since <= blameTicks && s.anyone(l.hurtBy) == nil {
		c.Put(savedHurtBy, uuidInts(l.hurtBy)).Put(savedHurtFor, since)
	}
	if left := blameTicks - (e.Age - l.slainAt); l.slayer != (entity.UUID{}) && left >= 0 {
		c.Put(savedSlayer, uuidInts(l.slayer)).Put(savedSlayerLeft, left)
	}
}

func loadWronged(e *entity.Entity, l *Living, c *nbt.Compound) {
	ticks := func(name string) int32 { return min(max(number(c, name, 0), 0), blameTicks+1) }
	by, _ := c.Get(savedHurtBy)
	if who, ok := entity.ReadUUID(by); ok {
		l.hurtBy, l.hurtAt, l.hearsay = who, e.Age-ticks(savedHurtFor), true
	}
	by, _ = c.Get(savedSlayer)
	if who, ok := entity.ReadUUID(by); ok {
		l.slayer, l.slainAt = who, e.Age-blameTicks+ticks(savedSlayerLeft)
	}
}
