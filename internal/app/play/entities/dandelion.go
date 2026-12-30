package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	dandelionPause = 40 // ticks until the next one works on the same being
	dandelionDust  = 8  // particles, an estimate
	dandelionLock  = "AgeLocked"
)

// staysYoung keeps a baby from growing up, or lets it grow again, when a player uses a golden dandelion on it.
func (s *Entities) staysYoung(c *click) bool {
	if !s.isItem(c.st, "minecraft:golden_dandelion") {
		return false
	}
	slot, young := s.locks[c.e.Type], c.m.Baby()
	if slot == entity.NoSlot {
		slot = s.Types.Of(c.e.Type, "Tadpole", "AGE_LOCKED")
		young = slot != entity.NoSlot
	}
	if !young || slot == entity.NoSlot || s.data.Tagged(entityTypes, "minecraft:cannot_be_age_locked", c.e.Type) {
		return false
	}
	// Babies never court, so the time of the last one is kept there.
	was, _ := c.e.Meta[slot].(bool)
	if c.e.Age < c.m.mind.courting || !s.env.Listener.Rooting(c.p, c.e, c.st, c.Off, !was) || !s.still(s.roomOf(c.e), c.e, c.m) || !s.takeOne(c) {
		return true
	}
	c.m.mind.courting = c.e.Age + dandelionPause
	c.e.Set(slot, !was)
	c.e.Extra.PutBool(dandelionLock, !was)
	s.dandelionRestarts(c.e, c.m)
	sound, dust := key.Key("minecraft:item.golden_dandelion.use"), key.Key("minecraft:pause_mob_growth")
	if was {
		sound, dust = "minecraft:item.golden_dandelion.unuse", "minecraft:reset_mob_growth"
	} else {
		c.m.Stays = true
	}
	s.sound(s.Level(c.e), plus(middle(blockAt(c.e.Body.Pos)), geom.Vec3{Y: 0.5}), sound, sourcePlayers, 1, 1)
	if kind := s.data.ID("minecraft:particle_type", dust); kind != registry.None {
		size, at := c.e.Body.Size, c.e.Body.Pos
		at.Y += float64(size.Height) / 2
		s.env.Audience.Watchers(c.e, &out.Particles{Type: kind, At: at, Spread: [3]float32{size.Width / 2, size.Height / 2, size.Width / 2}, Count: dandelionDust})
	}
	return true
}

// dandelionRestarts lets a childhood begin again.
func (s *Entities) dandelionRestarts(e *entity.Entity, m *Mob) {
	switch x := m.Nature.(type) {
	case *Sniffer:
		s.SetGrowth(e, -snifferChildhood)
	case interface{ startsOver() }:
		x.startsOver()
	default:
		if m.Baby() {
			s.SetGrowth(e, -childhood)
		}
	}
}
