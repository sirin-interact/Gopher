package entities

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	protocol26_1 = 775
	protocol26_3 = 777
)

// neverYoung are those whose data have no age since 26.2.
var neverYoung = [...]string{"CamelHusk", "Frog", "MagmaCube", "Parrot", "Slime", "ZombieNautilus"}

// usualData is what the official server says of beings of whom nothing else is known, class by class. Save leaves it out.
var usualData = []struct {
	class       string
	since, past int32 // protocols, 0 for any
	data        string
}{
	{"LivingEntity", 0, 0, `{Brain:{memories:{}},FallFlying:0b}`},
	{"LivingEntity", 0, protocol26_2, `{HurtByTimestamp:0}`},
	{"LivingEntity", protocol26_1, 0, `{current_impulse_context_reset_grace_time:0}`},
	{"Player", 0, 0, `{PortalCooldown:0,seenCredits:0b,current_impulse_context_reset_grace_time:0,spawn_extra_particles_on_fall:0b}`},
	{"Player", 0, protocol26_1, `{ignore_fall_damage_from_current_explosion:0b}`},
	{"Animal", 0, 0, `{InLove:0}`},
	{"Tadpole", 0, 0, `{FromBucket:1b,Age:0}`},
	{"Tadpole", protocol26_1, 0, `{AgeLocked:0b}`},
	{"AbstractFish", 0, 0, `{FromBucket:0b}`},
	{"Axolotl", 0, 0, `{FromBucket:0b}`},
	{"Pufferfish", 0, 0, `{PuffState:0}`},
	{"Allay", 0, 0, `{Inventory:[]}`},
	{"Piglin", 0, 0, `{Inventory:[],CannotHunt:0b}`},
	{"Pillager", 0, 0, `{Inventory:[]}`},
	{"AbstractVillager", 0, 0, `{Inventory:[]}`},
	{"Villager", protocol26_1, 0, `{VillagerDataFinalized:0b}`},
	{"ZombieVillager", 0, 0, `{ConversionTime:-1}`},
	{"AbstractPiglin", 0, 0, `{TimeInOverworld:0,IsImmuneToZombification:0b}`},
	{"Hoglin", 0, 0, `{TimeInOverworld:0,IsImmuneToZombification:0b,CannotBeHunted:0b}`},
	{"Bee", 0, 0, `{anger_end_time:-1L}`},
	{"Enderman", 0, 0, `{anger_end_time:-1L}`},
	{"PolarBear", 0, 0, `{anger_end_time:-1L}`},
	{"ZombifiedPiglin", 0, 0, `{anger_end_time:-1L}`},
	{"Cow", 0, 0, `{variant:"minecraft:temperate"}`},
	{"Pig", 0, 0, `{variant:"minecraft:temperate"}`},
	{"Chicken", 0, 0, `{variant:"minecraft:temperate"}`},
	{"Frog", 0, 0, `{variant:"minecraft:temperate"}`},
	{"ZombieNautilus", 0, 0, `{variant:"minecraft:temperate"}`},
	{"Cow", protocol26_1, 0, `{sound_variant:"minecraft:classic"}`},
	{"Pig", protocol26_1, 0, `{sound_variant:"minecraft:classic"}`},
	{"Chicken", protocol26_1, 0, `{sound_variant:"minecraft:classic"}`},
	{"Horse", 0, 0, `{Variant:0}`},
	{"Llama", 0, 0, `{Variant:0,Strength:1}`},
	{"Parrot", 0, 0, `{Variant:0}`},
	{"MushroomCow", 0, 0, `{Type:"red"}`},
	{"Panda", 0, 0, `{MainGene:"normal",HiddenGene:"normal"}`},
	{"Rabbit", 0, 0, `{RabbitType:0,MoreCarrotTicks:0}`},
	{"Goat", 0, 0, `{IsScreamingGoat:0b,HasLeftHorn:1b,HasRightHorn:1b}`},
	{"Dolphin", 0, 0, `{GotFish:0b,Moistness:2400}`},
	{"GlowSquid", 0, 0, `{DarkTicksRemaining:0}`},
	{"Turtle", 0, 0, `{has_egg:0b}`},
	{"Bogged", 0, 0, `{sheared:0b}`},
	{"Creeper", 0, 0, `{powered:0b}`},
	{"Ghast", 0, 0, `{ExplosionPower:1b}`},
	{"Phantom", 0, 0, `{size:0}`},
	{"Shulker", 0, 0, `{Color:16b}`},
	{"ArmorStand", 0, 0, `{ShowArms:0b,DisabledSlots:0,Pose:{},Invisible:0b,Small:0b,NoBasePlate:0b}`},
	{"AbstractMinecart", 0, 0, `{FlippedRotation:0b,HasTicked:0b}`},
	{"AreaEffectCloud", 0, 0, `{DurationOnUse:0}`},
	{"WitherSkull", 0, 0, `{dangerous:0b}`},
	{"DragonFireball", 0, 0, `{acceleration_power:.1}`},
	{"Arrow", 0, 0, `{SoundEvent:"minecraft:entity.arrow.hit"}`},
	{"SpectralArrow", 0, 0, `{SoundEvent:"minecraft:entity.arrow.hit",Duration:200}`},
	{"ThrownTrident", 0, 0, `{SoundEvent:"minecraft:item.trident.hit_ground"}`},
	{"Interaction", 0, 0, `{width:1f,height:1f,response:0b}`},
	{"Display", 0, 0, `{width:0f,height:0f,glow_color_override:-1,shadow_radius:0f,shadow_strength:1f,billboard:"fixed",interpolation_duration:0,teleport_duration:0,
		view_range:1f,transformation:{left_rotation:[0f,0f,0f,1f],right_rotation:[0f,0f,0f,1f],translation:[0f,0f,0f],scale:[1f,1f,1f]}}`},
	{"Display$BlockDisplay", 0, protocol26_3, `{block_state:{Name:"minecraft:air"}}`},
	{"Display$BlockDisplay", protocol26_3, 0, `{block_state:"minecraft:air"}`},
	{"Display$ItemDisplay", 0, 0, `{item_display:"none"}`},
	{"Display$TextDisplay", 0, 0, `{text:"",alignment:"center",line_width:200,text_opacity:-1b,background:1073741824,shadow:0b,see_through:0b,default_background:0b}`},
}

// addUsual completes the data of a being with what is as usual.
func (s *Entities) addUsual(e *entity.Entity, c *nbt.Compound) {
	for name, v := range s.usual[e.Type].All() {
		if !c.Has(name) {
			c.Put(name, nbt.Clone(v))
		}
	}
}

// aged reports whether the data of a type say how old it is.
func (s *Entities) aged(kind registry.ID) bool {
	info := s.Types.Info(kind)
	return info.Is("AgeableMob") && (s.data.Version.Protocol < protocol26_2 || !slices.ContainsFunc(neverYoung[:], info.Is))
}

// readUsual collects the usual values of each type, for which the first class in the list counts. Nobody changes them later.
func (s *Entities) readUsual() error {
	now := s.data.Version.Protocol
	s.usual = make([]*nbt.Compound, len(s.data.Entities))
	for i := range s.usual {
		s.usual[i] = nbt.NewCompound()
	}
	for _, x := range usualData {
		if now < x.since || x.past > 0 && now >= x.past {
			continue
		}
		v, err := nbt.Parse(x.data)
		if err != nil {
			return fmt.Errorf("usual data of %s: %w", x.class, err)
		}
		for i, all := range s.usual {
			if !s.Types.Info(registry.ID(i)).Is(x.class) {
				continue
			}
			for name, v := range v.(*nbt.Compound).All() {
				if !all.Has(name) {
					all.Put(name, v)
				}
			}
		}
	}
	return nil
}
