package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	dandelionPause = 40 // ticks until the next one works on the same being
	dandelionGap   = 2  // ticks between two of the particles that it leaves meanwhile
	dandelionLock  = "AgeLocked"
)

// staysYoung keeps a baby from growing up, or lets it grow again, when a player uses a golden dandelion on it.
func (s *Entities) staysYoung(c *click) bool {
	if !s.isItem(c.st, "minecraft:golden_dandelion") {
		return false
	}
	slot, young := s.locks[c.e.Type], c.m.Growth < 0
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
	sound := key.Key("minecraft:item.golden_dandelion.use")
	if was {
		sound = "minecraft:item.golden_dandelion.unuse"
	} else {
		c.m.Stays = true
	}
	s.sound(s.Level(c.e), plus(middle(blockAt(c.e.Body.Pos)), geom.Vec3{Y: 0.5}), sound, sourcePlayers, 1, 1)
	if s.data.Version.Protocol >= thrivesOn {
		c.m.dusted = dandelionPause
	}
	return true
}

func dandelionDusts(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	slot := s.locks[e.Type]
	if slot == entity.NoSlot {
		slot = s.Types.Of(e.Type, "Tadpole", "AGE_LOCKED")
	}
	if on, _ := e.Meta[slot].(bool); on {
		s.sparkles(e, "minecraft:pause_mob_growth")
	} else {
		s.sparkles(e, "minecraft:reset_mob_growth")
	}
}

// dandelionRestarts lets a childhood begin again.
func (s *Entities) dandelionRestarts(e *entity.Entity, m *Mob) {
	switch x := m.Nature.(type) {
	case *Sniffer:
		s.SetGrowth(e, -snifferChildhood)
	case interface{ startsOver() }:
		x.startsOver()
	default:
		if m.Growth < 0 {
			s.SetGrowth(e, -childhood)
		}
	}
}
