package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// HangItem lets an item hang in the air. What makes it fall is the business of the blocks, which read after, in ticks, from its saved form.
func (s *Entities) HangItem(l *tick.Level, at geom.Vec3, st item.Stack, after int64) *entity.Entity {
	c := nbt.NewCompound().Put("id", "minecraft:ominous_item_spawner").Put("Pos", doubles(at)).Put("spawn_item_after_ticks", after)
	if v := piece.write(s, st); v != nil {
		c.Put("item", v)
	}
	e, err := s.Load(c)
	if err != nil {
		return nil
	}
	if e.Stored = false; s.Enter(e, l) != nil {
		return nil
	}
	return e
}

// LetGo shoots what hangs in the air to the ground when a dispenser would shoot it, and lets everything else fall. It returns false when nothing hangs there.
func (s *Entities) LetGo(e *entity.Entity, dispense func(item.Stack) *registry.Dispense) bool {
	slot := s.Types.Of(e.Type, "OminousItemSpawner", "DATA_ITEM")
	if slot == entity.NoSlot {
		return false
	}
	st, _ := e.Meta[slot].(item.Stack)
	if st.Count <= 0 {
		return false
	}
	l := s.Level(e)
	x := Shot{By: e, Item: st.WithCount(1), At: e.Body.Pos, Way: facing(geom.Down)}
	how := dispense(st)
	if how != nil {
		how = how.Of("shoot_projectile")
	}
	if how != nil {
		x.Kind, x.Force, x.Spread = s.shotOf(st), how.Power, how.Uncertainty
	} else if s.isItem(st, trident) {
		x.Kind, x.Weapon, x.Damage, x.Force, x.Spread = s.Types.ID(trident), x.Item, tridentDamage, 1.1, 6
	} else {
		x.Kind = registry.None
	}
	if x.Kind == registry.None {
		aside := func() float64 { return s.rand.Float64()*0.2 - 0.1 }
		s.DropItem(l, e.Body.Pos, geom.Vec3{X: aside(), Y: 0.2, Z: aside()}, st, 0)
		return true
	}
	switch s.data.Items[st.Item].Key {
	case "minecraft:fire_charge":
		s.sound(l, e.Body.Pos, "minecraft:entity.blaze.shoot", sourceNeutral, 2, 1+(s.rand.Float32()-s.rand.Float32())*0.2)
	case "minecraft:wind_charge":
		s.sound(l, e.Body.Pos, "minecraft:entity.wind_charge.throw", sourceNeutral, 0.5, 0.4/(s.rand.Float32()*0.4+0.8))
	case rocketItem:
		s.sound(l, e.Body.Pos, "minecraft:entity.firework_rocket.shoot", sourceNeutral, 1, 1.2)
	}
	s.Shoot(l, x)
	return true
}

// shotOf returns what an item becomes that something shoots, or None.
func (s *Entities) shotOf(st item.Stack) registry.ID {
	name := s.data.Items[st.Item].Key
	if s.data.Tagged(itemTypes, "minecraft:arrows", st.Item) {
		return s.arrowKind(st)
	} else if how, ok := throws[name]; ok {
		return s.Types.ID(how.kind)
	} else if kind, ok := dispensed[name]; ok {
		return s.Types.ID(kind)
	}
	return registry.None
}
