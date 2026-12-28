package plugapi

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// known are the numbers that this version gives to what the ops talk about. Fields that a version lacks are entity.NoSlot.
type known struct {
	flags, name, nameShown, silent, noGravity, frozen, orb, mainHand entity.Slot
	sleeping                                                         uint8
	maxHealth, speed                                                 registry.ID
	kinds                                                            []kind // by entity type
}

// kind holds the metadata that only some types have.
type kind struct {
	living                                  bool
	hand, arrows, stingers, mob, tame, baby entity.Slot
	item                                    entity.Slot // the stack it is or shows
}

func (a *API) findKnown() known {
	t := a.game.Entities.Types
	k := known{
		flags: t.Slot("Entity", "DATA_SHARED_FLAGS_ID"), name: t.Slot("Entity", "DATA_CUSTOM_NAME"),
		nameShown: t.Slot("Entity", "DATA_CUSTOM_NAME_VISIBLE"), silent: t.Slot("Entity", "DATA_SILENT"),
		noGravity: t.Slot("Entity", "DATA_NO_GRAVITY"), frozen: t.Slot("Entity", "DATA_TICKS_FROZEN"),
		orb: t.Slot("ExperienceOrb", "DATA_VALUE"), sleeping: t.Pose("sleeping"),
		maxHealth: a.data.ID("minecraft:attribute", "minecraft:max_health"), speed: a.data.ID("minecraft:attribute", "minecraft:movement_speed"),
		kinds: make([]kind, len(a.data.Entities)), mainHand: t.Slot("Avatar", "DATA_PLAYER_MAIN_HAND"),
	}
	for i := range k.kinds {
		about := &a.data.Entities[i]
		slot := func(name string, classes ...string) entity.Slot {
			for j := range about.Fields {
				f := &about.Fields[j]
				for _, class := range classes {
					if f.Class == class && f.Name == name {
						return entity.Slot(f.Index)
					}
				}
			}
			return entity.NoSlot
		}
		k.kinds[i] = kind{
			living: len(about.Attributes) > 0,
			hand:   slot("DATA_LIVING_ENTITY_FLAGS", "LivingEntity"), arrows: slot("DATA_ARROW_COUNT_ID", "LivingEntity"),
			stingers: slot("DATA_STINGER_COUNT_ID", "LivingEntity"), mob: slot("DATA_MOB_FLAGS_ID", "Mob"),
			tame: slot("DATA_FLAGS_ID", "TamableAnimal"), baby: slot("DATA_BABY_ID", "AgeableMob", "Zombie", "Piglin", "Zoglin"),
			item: itemSlot(a.data, about),
		}
	}
	return k
}

func itemSlot(d *registry.Data, about *registry.EntityType) entity.Slot {
	names := d.Enums["EntityDataSerializer"]
	for _, f := range about.Fields {
		if f.Serializer >= 0 && int(f.Serializer) < len(names) && names[f.Serializer] == "item_stack" {
			return entity.Slot(f.Index)
		}
	}
	return entity.NoSlot
}

// Bits of the flags every entity has.
const (
	bitBurning   = 1
	bitSneaking  = 2
	bitSprinting = 8
	bitSwimming  = 16
	bitInvisible = 32
	bitGlowing   = 64
	bitGliding   = 128
)

// Bits of the flags of living things, mobs and tamed animals.
const (
	bitUsesItem   = 1
	bitNoAI       = 1
	bitLeftHanded = 2
	bitAggressive = 4
	bitSitting    = 1
	bitTamed      = 4
)

const leftHand uint8 = 0 // the right one is 1

func meta[T any](e *entity.Entity, s entity.Slot) (v T) {
	if int(s) < len(e.Meta) {
		v, _ = e.Meta[s].(T)
	}
	return v
}
