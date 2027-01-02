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
	player, item, orb, arrow registry.ID

	firm, vessels entity.Kinds // those that stop everybody, and those that everybody stops
	things, orbs  entity.Kinds // item and orb alone

	flags, air, pose                  entity.Slot
	customName, nameShown             entity.Slot
	silent, noGravity                 entity.Slot
	health                            entity.Slot
	mainHand, skin, absorption, score entity.Slot
	stack, value                      entity.Slot
	living, mobFlags, frozen          entity.Slot
	wool, size                        entity.Slot
	charged, lit, swelling            entity.Slot
	climbing                          entity.Slot
	carried, creepy, staredAt         entity.Slot
	villager, unhappy                 entity.Slot
	arrowFlags, inGround              entity.Slot
	arrows, stingers                  entity.Slot
	bubbles, ambience, sleepsAt       entity.Slot
	rocking, leaning, cracks, storm   entity.Slot
	paddleLeft, paddleRight           entity.Slot

	standing, gliding, sleeping, swimming, crouching, dying, spinning uint8

	maxHealth, maxAbsorption, armor, toughness, steadiness registry.ID
	waypoints                                              registry.ID // how far locator bars show a being
	safeFall, fallDamage, oxygen, speed                    registry.ID
	blockReach, entityReach                                registry.ID
	gravity, stepHeight, jumpStrength, scale               registry.ID
	easy, wading, bounces, slides, drags                   registry.ID // None in versions without them
	followRange, temptRange                                registry.ID
	airspeed                                               registry.ID // of those that fly, no potion changes it
	attackDamage, attackPush, attackSpeed                  registry.ID
	sweeping, burning                                      registry.ID // None in versions without it

	// Status effects, None for those the version does not have.
	absorbing, resistance, fireproof     registry.ID
	gills, conduit, lift, softFall       registry.ID
	hop, regeneration, poison, weaving   registry.ID
	healthBoost, haste, fatigue, wilting registry.ID
	blindness, freezing, nautilus        registry.ID

	death, poof, drowning                registry.EntityEvent
	hearts, happy, angry, eatGrass, jump registry.EntityEvent
	eaten, revived, fireworks, speared   registry.EntityEvent

	dirt registry.State // 0 when there is none
}

const (
	attributes  = "minecraft:attribute"
	blocks      = "minecraft:block"
	sounds      = "minecraft:sound_event"
	components  = "minecraft:data_component_type"
	entityTypes = "minecraft:entity_type"
	itemTypes   = "minecraft:item"
	fluids      = "minecraft:fluid"
)

func (s *Entities) findKnown() (known, error) {
	var k known
	var problems []error
	for _, w := range []struct {
		to   *registry.ID
		name key.Key
	}{{&k.player, "minecraft:player"}, {&k.item, "minecraft:item"}, {&k.orb, "minecraft:experience_orb"}, {&k.arrow, "minecraft:arrow"}} {
		if *w.to = s.Types.ID(w.name); *w.to == registry.None {
			problems = append(problems, fmt.Errorf("no entity type %s", w.name))
		}
	}
	k.things, k.orbs = entity.KindsOf([]registry.ID{k.item}), entity.KindsOf([]registry.ID{k.orb})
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
		{&k.living, "LivingEntity", "DATA_LIVING_ENTITY_FLAGS"},
		{&k.mobFlags, "Mob", "DATA_MOB_FLAGS_ID"},
		{&k.frozen, "Entity", "DATA_TICKS_FROZEN"},
		{&k.wool, "Sheep", "DATA_WOOL_ID"},
		{&k.size, "AbstractCubeMob", "ID_SIZE"},
		{&k.charged, "Creeper", "DATA_IS_POWERED"},
		{&k.lit, "Creeper", "DATA_IS_IGNITED"},
		{&k.swelling, "Creeper", "DATA_SWELL_DIR"},
		{&k.climbing, "Spider", "DATA_FLAGS_ID"},
		{&k.carried, "Enderman", "DATA_CARRY_STATE"},
		{&k.creepy, "Enderman", "DATA_CREEPY"},
		{&k.staredAt, "Enderman", "DATA_STARED_AT"},
		{&k.villager, "Villager", "DATA_VILLAGER_DATA"},
		{&k.unhappy, "AbstractVillager", "DATA_UNHAPPY_COUNTER"},
		{&k.arrowFlags, "AbstractArrow", "ID_FLAGS"},
		{&k.inGround, "AbstractArrow", "IN_GROUND"},
		{&k.arrows, "LivingEntity", "DATA_ARROW_COUNT_ID"},
		{&k.stingers, "LivingEntity", beeStuck},
		{&k.bubbles, "LivingEntity", "DATA_EFFECT_PARTICLES"},
		{&k.ambience, "LivingEntity", "DATA_EFFECT_AMBIENCE_ID"},
		{&k.sleepsAt, "LivingEntity", "SLEEPING_POS_ID"},
		{&k.rocking, "VehicleEntity", "DATA_ID_HURT"},
		{&k.leaning, "VehicleEntity", "DATA_ID_HURTDIR"},
		{&k.cracks, "VehicleEntity", "DATA_ID_DAMAGE"},
		{&k.storm, "AbstractBoat", "DATA_ID_BUBBLE_TIME"},
		{&k.paddleLeft, "AbstractBoat", "DATA_ID_PADDLE_LEFT"},
		{&k.paddleRight, "AbstractBoat", "DATA_ID_PADDLE_RIGHT"},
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
		{&k.crouching, "crouching"}, {&k.dying, "dying"}, {&k.spinning, "spin_attack"},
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
		{&k.gravity, "minecraft:gravity"}, {&k.stepHeight, "minecraft:step_height"}, {&k.jumpStrength, "minecraft:jump_strength"},
		{&k.followRange, "minecraft:follow_range"}, {&k.temptRange, "minecraft:tempt_range"}, {&k.attackDamage, "minecraft:attack_damage"},
		{&k.attackPush, "minecraft:attack_knockback"}, {&k.attackSpeed, "minecraft:attack_speed"},
	} {
		if *w.to = s.data.ID(attributes, w.name); *w.to == registry.None || int(*w.to) >= len(s.data.Attributes) {
			problems = append(problems, fmt.Errorf("no attribute %s", w.name))
		}
	}
	for _, w := range []struct {
		to   *registry.EntityEvent
		name string
	}{
		{&k.death, "DEATH"}, {&k.poof, "POOF"}, {&k.drowning, "DROWN_PARTICLES"}, {&k.hearts, "IN_LOVE_HEARTS"}, {&k.happy, "VILLAGER_HAPPY"}, {&k.angry, "VILLAGER_ANGRY"},
		{&k.eatGrass, "EAT_GRASS"}, {&k.jump, "TELEPORT"}, {&k.eaten, "USE_ITEM_COMPLETE"}, {&k.revived, "PROTECTED_FROM_DEATH"},
		{&k.fireworks, "FIREWORKS_EXPLODE"}, {&k.speared, "KINETIC_HIT"},
	} {
		var err error
		if *w.to, err = s.data.EntityEvent(w.name); err != nil {
			problems = append(problems, err)
		}
	}
	k.sweeping, k.burning = s.data.ID(attributes, "minecraft:sweeping_damage_ratio"), s.data.ID(attributes, "minecraft:burning_time")
	k.scale = s.data.ID(attributes, "minecraft:scale")
	k.waypoints, k.airspeed = s.data.ID(attributes, "minecraft:waypoint_transmit_range"), s.data.ID(attributes, "minecraft:flying_speed")
	k.easy, k.wading = s.data.ID(attributes, "minecraft:movement_efficiency"), s.data.ID(attributes, "minecraft:water_movement_efficiency")
	k.bounces, k.slides, k.drags = s.data.ID(attributes, "minecraft:bounciness"), s.data.ID(attributes, "minecraft:friction_modifier"), s.data.ID(attributes, "minecraft:air_drag_modifier")
	k.dirt = s.plainState("minecraft:dirt")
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

	movingFlags = flagBurning | flagSneaking | flagSprinting | flagSwimming | flagGliding
)
