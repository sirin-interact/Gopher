package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// dipped returns an arrow that gives an effect for some ticks. level is 0 for the weakest.
func (s *Entities) dipped(effect key.Key, ticks int32, level int8) item.Stack {
	about := nbt.NewCompound().Put("id", string(effect)).Put("duration", ticks).Put("amplifier", level)
	return s.with(s.one("minecraft:tipped_arrow"), "minecraft:potion_contents", nbt.NewCompound().Put("custom_effects", nbt.NewList(nbt.CompoundKind, about)))
}

// comesBack sends a projectile back to where it came from. It still belongs to who shot it. It is a dodges hook.
func comesBack(s *Entities, _ *entity.Entity, _ *Mob, shot *entity.Entity, x *Projectile) bool {
	v := shot.Body.Vel
	x.struck = x.struck[:0]
	s.SetVelocity(shot, geom.Vec3{X: -v.X, Y: -v.Y, Z: -v.Z})
	return true
}
