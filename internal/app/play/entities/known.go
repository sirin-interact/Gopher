package entities

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// known holds the numbers that this version gives to the things the package talks about.
type known struct {
	player, item, orb registry.ID

	flags, air, pose                  entity.Slot
	customName, nameShown             entity.Slot
	silent, noGravity                 entity.Slot
	health                            entity.Slot
	mainHand, skin, absorption, score entity.Slot
	stack, value                      entity.Slot

	standing, gliding, sleeping, swimming, crouching, dying uint8

	maxHealth, maxAbsorption, armor, toughness, steadiness registry.ID
	safeFall, fallDamage, oxygen, speed                    registry.ID
	blockReach, entityReach                                registry.ID

	death, poof, drowning registry.EntityEvent
}

const (
	attributes = "minecraft:attribute"
	blocks     = "minecraft:block"
	sounds     = "minecraft:sound_event"
	components = "minecraft:data_component_type"
)

func (s *Entities) findKnown() (known, error) {
	var k known
	var problems []error
	for _, w := range []struct {
		to   *registry.ID
		name key.Key
	}{{&k.player, "minecraft:player"}, {&k.item, "minecraft:item"}, {&k.orb, "minecraft:experience_orb"}} {
		if *w.to = s.Types.ID(w.name); *w.to == registry.None {
			problems = append(problems, fmt.Errorf("no entity type %s", w.name))
		}
	}
	for _, w := range []struct {
		to           *entity.Slot
		class, field string
	}{
		{&k.flags, "Entity", "DATA_SHARED_FLAGS_ID"},
		{&k.air, "Entity", "DATA_AIR_SUPPLY_ID"},
		{&k.customName, "Entity", "DATA_CUSTOM_NAME"},
		{&k.nameShown, "Entity", "DATA_CUSTOM_NAME_VISIBLE"},
		{&k.silent, "Entity", "DATA_SILENT"},
		{&k.noGravity, "Entity", "DATA_NO_GRAVITY"},
		{&k.pose, "Entity", "DATA_POSE"},
		{&k.health, "LivingEntity", "DATA_HEALTH_ID"},
		{&k.mainHand, "Avatar", "DATA_PLAYER_MAIN_HAND"},
		{&k.skin, "Avatar", "DATA_PLAYER_MODE_CUSTOMISATION"},
		{&k.absorption, "Player", "DATA_PLAYER_ABSORPTION_ID"},
		{&k.score, "Player", "DATA_SCORE_ID"},
		{&k.stack, "ItemEntity", "DATA_ITEM"},
		{&k.value, "ExperienceOrb", "DATA_VALUE"},
	} {
		if *w.to = s.Types.Slot(w.class, w.field); *w.to == entity.NoSlot {
			problems = append(problems, fmt.Errorf("no entity data %s.%s", w.class, w.field))
		}
	}
	for _, w := range []struct {
		to   *uint8
		name string
	}{
		{&k.standing, "standing"}, {&k.gliding, "fall_flying"}, {&k.sleeping, "sleeping"}, {&k.swimming, "swimming"},
		{&k.crouching, "crouching"}, {&k.dying, "dying"},
	} {
		*w.to = s.Types.Pose(w.name)
	}
	for _, w := range []struct {
		to   *registry.ID
		name key.Key
	}{
		{&k.maxHealth, "minecraft:max_health"}, {&k.maxAbsorption, "minecraft:max_absorption"}, {&k.armor, "minecraft:armor"},
		{&k.toughness, "minecraft:armor_toughness"}, {&k.steadiness, "minecraft:knockback_resistance"},
		{&k.safeFall, "minecraft:safe_fall_distance"}, {&k.fallDamage, "minecraft:fall_damage_multiplier"},
		{&k.oxygen, "minecraft:oxygen_bonus"}, {&k.speed, "minecraft:movement_speed"},
		{&k.blockReach, "minecraft:block_interaction_range"}, {&k.entityReach, "minecraft:entity_interaction_range"},
	} {
		if *w.to = s.data.ID(attributes, w.name); *w.to == registry.None || int(*w.to) >= len(s.data.Attributes) {
			problems = append(problems, fmt.Errorf("no attribute %s", w.name))
		}
	}
	for _, w := range []struct {
		to   *registry.EntityEvent
		name string
	}{{&k.death, "DEATH"}, {&k.poof, "POOF"}, {&k.drowning, "DROWN_PARTICLES"}} {
		var err error
		if *w.to, err = s.data.EntityEvent(w.name); err != nil {
			problems = append(problems, err)
		}
	}
	return k, errors.Join(problems...)
}

// Bits of the flags every entity has.
const (
	flagBurning   = 1
	flagSneaking  = 2
	flagSprinting = 8
	flagSwimming  = 16
	flagInvisible = 32
	flagGlowing   = 64
	flagGliding   = 128
)
