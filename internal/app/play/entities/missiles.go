package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// dipped lets an arrow also give an effect for some ticks. Those that glow take none.
func (s *Entities) dipped(arrow item.Stack, effect key.Key, ticks int32) item.Stack {
	if s.arrowKind(arrow) != s.known.arrow {
		return arrow
	}
	saved := nbt.NewCompound()
	switch had := s.part(arrow, potionPart).(type) {
	case *nbt.Compound:
		saved = had.Clone()
	case string:
		saved.Put("potion", had)
	}
	list := nbt.NewList(nbt.CompoundKind)
	if had, ok := saved.List("custom_effects"); ok {
		list.Items = append(list.Items, had.Items...)
	}
	list.Append(nbt.NewCompound().Put("id", string(effect)).Put("duration", ticks).Put("amplifier", int8(0)))
	return s.with(arrow, "minecraft:potion_contents", saved.Put("custom_effects", list))
}

// comesBack sends a projectile back to where it came from, half as fast. It still belongs to who shot it, and flies through e when it
// meets it again. It is a dodges hook.
func comesBack(s *Entities, e *entity.Entity, _ *Mob, shot *entity.Entity, x *Projectile) bool {
	x.struck, x.sent = x.struck[:0], e.ID
	v := overlay(shot.Body.Vel, -0.5, -0.5, -0.5)
	if weightless, _ := shot.Meta[s.known.noGravity].(bool); x.flight.arrow && !weightless {
		v.Y -= 1.5 * x.flight.gravity // that has already pulled it down in this tick
	}
	s.SetVelocity(shot, v)
	return true
}
