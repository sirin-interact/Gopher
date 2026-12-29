package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// look turns a part of the saved form of an entity into what clients see. It returns nil for the default.
type look struct {
	class, field string // of the metadata
	key          string // in the saved form, "" for all of it
	read         func(s *Entities, v any) any
}

func asFlag(_ *Entities, v any) any {
	if n, _ := nbt.AsInt64(v); n != 0 {
		return true
	}
	return nil
}

// unless is asFlag for what is true when nothing is said.
func unless(_ *Entities, v any) any {
	if n, _ := nbt.AsInt64(v); n == 0 {
		return false
	}
	return nil
}

func asInt(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return int32(n)
}

func asByte(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return int8(n)
}

// among numbers the names of a choice.
func among(names ...string) func(*Entities, any) any {
	return func(_ *Entities, v any) any {
		name, _ := v.(string)
		if i := slices.Index(names, name); i >= 0 {
			return int32(i)
		}
		return nil
	}
}

func amongBytes(names ...string) func(*Entities, any) any {
	find := among(names...)
	return func(s *Entities, v any) any {
		if i, ok := find(s, v).(int32); ok {
			return int8(i)
		}
		return nil
	}
}

// entry finds the number of a registry entry.
func entry(name key.Key) func(*Entities, any) any {
	return func(s *Entities, v any) any {
		text, _ := v.(string)
		if id := s.data.ID(name, canonical(text)); id != registry.None {
			return id
		}
		return nil
	}
}

// flags builds a byte from several switches of the saved form.
func flags(bits map[string]uint8, plain uint8) func(*Entities, any) any {
	return func(_ *Entities, v any) any {
		c, _ := v.(*nbt.Compound)
		all := plain
		for name, bit := range bits {
			if on, ok := c.Bool(name); ok && on {
				all |= bit
			} else if ok {
				all &^= bit
			}
		}
		if all == plain {
			return nil
		}
		return int8(all)
	}
}

func face(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return geom.Face(min(max(n, 0), int64(geom.East)))
}

// hung is the side that a painting looks to, saved as a number of quarter turns.
func hung(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return [...]geom.Face{geom.South, geom.West, geom.North, geom.East}[n&3]
}

func place(_ *Entities, v any) any {
	if at, ok := v.([]int32); ok && len(at) == 3 {
		return &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
	}
	return nil
}

func owner(_ *Entities, v any) any {
	if id, ok := uuidOf(v); ok {
		return &id
	}
	return nil
}

func stack(s *Entities, v any) any {
	c, _ := v.(*nbt.Compound)
	if st, err := s.env.Items.Decode(c); c != nil && err == nil && st.Count > 0 {
		return st
	}
	return nil
}

func angles(name string) func(*Entities, any) any {
	return func(_ *Entities, v any) any {
		c, _ := v.(*nbt.Compound)
		l, _ := c.List(name)
		if l.Len() != 3 {
			return nil
		}
		var a [3]float32
		for i := range a {
			n, _ := nbt.AsFloat64(l.Items[i])
			a[i] = float32(n)
		}
		return a
	}
}

// job is the biome, profession and level of a villager.
func job(s *Entities, v any) any {
	c, _ := v.(*nbt.Compound)
	kind, _ := c.String("type")
	work, _ := c.String("profession")
	a := s.data.ID(villagerTypes, canonical(kind))
	b := s.data.ID(professions, canonical(work))
	if a == registry.None || b == registry.None {
		return nil
	}
	return [3]int32{int32(a), int32(b), max(number(c, "level", 1), 1)}
}

const (
	villagerTypes = "minecraft:villager_type"
	professions   = "minecraft:villager_profession"
)

var genes = []string{"normal", "lazy", "worried", "playful", "brown", "weak", "aggressive"}

// allLooks are the parts of saved entities that one can see, except for those that species with a mind of their own model.
var allLooks = []look{
	{"Zombie", "DATA_BABY_ID", "IsBaby", asFlag},
	{"Piglin", "DATA_BABY_ID", "IsBaby", asFlag},
	{"Zoglin", "DATA_BABY_ID", "IsBaby", asFlag},
	{"AgeableMob", "AGE_LOCKED", "AgeLocked", asFlag},
	{"Cow", "DATA_VARIANT_ID", "variant", entry("minecraft:cow_variant")},
	{"Cow", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:cow_sound_variant")},
	{"Pig", "DATA_VARIANT_ID", "variant", entry("minecraft:pig_variant")},
	{"Pig", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:pig_sound_variant")},
	{"Chicken", "DATA_VARIANT_ID", "variant", entry("minecraft:chicken_variant")},
	{"Chicken", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:chicken_sound_variant")},
	{"Cat", "DATA_VARIANT_ID", "variant", entry("minecraft:cat_variant")},
	{"Cat", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:cat_sound_variant")},
	{"Cat", "DATA_COLLAR_COLOR", "CollarColor", asInt},
	{"Wolf", "DATA_VARIANT_ID", "variant", entry("minecraft:wolf_variant")},
	{"Wolf", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:wolf_sound_variant")},
	{"Wolf", "DATA_COLLAR_COLOR", "CollarColor", asInt},
	{"Frog", "DATA_VARIANT_ID", "variant", entry("minecraft:frog_variant")},
	{"ZombieNautilus", "DATA_VARIANT_ID", "variant", entry("minecraft:zombie_nautilus_variant")},
	{"Axolotl", "DATA_VARIANT", "Variant", asInt},
	{"Horse", "DATA_ID_TYPE_VARIANT", "Variant", asInt},
	{"Llama", "DATA_VARIANT_ID", "Variant", asInt},
	{"Llama", "DATA_STRENGTH_ID", "Strength", asInt},
	{"Parrot", "DATA_VARIANT_ID", "Variant", asInt},
	{"TropicalFish", "DATA_ID_TYPE_VARIANT", "Variant", asInt},
	{"Rabbit", "DATA_TYPE_ID", "RabbitType", asInt},
	{"Axolotl", "FROM_BUCKET", savedBucket, asFlag},
	{"AbstractFish", "FROM_BUCKET", savedBucket, asFlag},
	{"SulfurCube", "FROM_BUCKET", savedBucket, asFlag},
	{"Fox", "DATA_TYPE_ID", "Type", among("red", "snow")},
	{"MushroomCow", "DATA_TYPE", "Type", among("red", "brown")},
	{"Salmon", "DATA_TYPE", "type", among("small", "medium", "large")},
	{"Goat", "DATA_IS_SCREAMING_GOAT", "IsScreamingGoat", asFlag},
	{"Goat", "DATA_HAS_LEFT_HORN", "HasLeftHorn", unless},
	{"Goat", "DATA_HAS_RIGHT_HORN", "HasRightHorn", unless},
	{"Panda", "MAIN_GENE_ID", "MainGene", amongBytes(genes...)},
	{"Panda", "HIDDEN_GENE_ID", "HiddenGene", amongBytes(genes...)},
	{"Turtle", "HAS_EGG", "has_egg", asFlag},
	{"Shulker", "DATA_COLOR_ID", "Color", asByte},
	{"Shulker", "DATA_PEEK_ID", "Peek", asByte},
	{"Shulker", "DATA_ATTACH_FACE_ID", "AttachFace", face},
	{"Phantom", "ID_SIZE", "size", asInt},
	{"Bogged", "DATA_SHEARED", "sheared", asFlag},
	{"AbstractChestedHorse", "DATA_ID_CHEST", "ChestedHorse", asFlag},
	{"AbstractHorse", "DATA_ID_FLAGS", "", flags(map[string]uint8{"Tame": 2, "Bred": 8, "EatingHaystack": 16}, 0)},
	{"TamableAnimal", "DATA_FLAGS_ID", "", tamed},
	{"TamableAnimal", "DATA_OWNERUUID_ID", "Owner", owner},
	{"Bee", "DATA_FLAGS_ID", "", flags(map[string]uint8{"HasStung": 4, "HasNectar": 8}, 0)},
	{"SnowGolem", "DATA_PUMPKIN_ID", "", flags(map[string]uint8{"Pumpkin": 16}, 16)},
	{"ZombieVillager", "DATA_VILLAGER_DATA", "VillagerData", job},
	{"ArmorStand", "DATA_CLIENT_FLAGS", "", flags(map[string]uint8{"Small": 1, "ShowArms": 4, "NoBasePlate": 8, "Marker": 16}, 0)},
	{"ArmorStand", "DATA_HEAD_POSE", "Pose", angles("Head")},
	{"ArmorStand", "DATA_BODY_POSE", "Pose", angles("Body")},
	{"ArmorStand", "DATA_LEFT_ARM_POSE", "Pose", angles("LeftArm")},
	{"ArmorStand", "DATA_RIGHT_ARM_POSE", "Pose", angles("RightArm")},
	{"ArmorStand", "DATA_LEFT_LEG_POSE", "Pose", angles("LeftLeg")},
	{"ArmorStand", "DATA_RIGHT_LEG_POSE", "Pose", angles("RightLeg")},
	{"HangingEntity", "DATA_DIRECTION", "Facing", face},
	{"HangingEntity", "DATA_DIRECTION", "facing", hung},
	{"EndCrystal", "DATA_SHOW_BOTTOM", "ShowBottom", unless},
	{"EndCrystal", "DATA_BEAM_TARGET", "beam_target", place},
	{"ItemFrame", "DATA_ITEM", "Item", stack},
	{"ItemFrame", "DATA_ROTATION", "ItemRotation", asInt},
	{"Painting", "DATA_PAINTING_VARIANT_ID", "variant", entry("minecraft:painting_variant")},
}

func tamed(s *Entities, v any) any {
	c, _ := v.(*nbt.Compound)
	all := int8(0)
	if sits, _ := c.Bool("Sitting"); sits {
		all |= 1
	}
	if id, _ := c.Get("Owner"); owner(s, id) != nil {
		all |= 4
	}
	if all == 0 {
		return nil
	}
	return all
}

// seen is a look of one type.
type seen struct {
	look
	slot entity.Slot
}

// readLooks finds the looks that each type has.
func (s *Entities) readLooks() {
	s.looks = make([][]seen, len(s.data.Entities))
	s.babies, s.locks = make([]entity.Slot, len(s.data.Entities)), make([]entity.Slot, len(s.data.Entities))
	for i := range s.data.Entities {
		info, kind := &s.data.Entities[i], registry.ID(i)
		for _, l := range allLooks {
			if slot := s.Types.Of(kind, l.class, l.field); slot != entity.NoSlot {
				s.looks[i] = append(s.looks[i], seen{l, slot})
			}
		}
		s.babies[i], s.locks[i] = entity.NoSlot, s.Types.Of(kind, "AgeableMob", "AGE_LOCKED")
		for _, class := range info.Classes {
			if slot := s.Types.Of(kind, class, "DATA_BABY_ID"); slot != entity.NoSlot {
				s.babies[i] = slot
			}
		}
	}
}

// dressUp gives an entity the look that its saved form describes.
func (s *Entities) dressUp(e *entity.Entity) {
	if e.Extra == nil {
		return
	}
	for _, l := range s.looks[e.Type] {
		var v any = e.Extra
		if l.key != "" {
			var ok bool
			if v, ok = e.Extra.Get(l.key); !ok {
				continue
			}
		}
		if x := l.read(s, v); x != nil {
			e.Replace(l.slot, x)
		}
	}
	if hidden, _ := e.Extra.Bool("Invisible"); hidden {
		e.SetFlag(s.known.flags, flagInvisible, true)
	}
	if frozen, _ := e.Extra.Int32("TicksFrozen"); frozen != 0 {
		e.SetInt(s.known.frozen, frozen)
	}
}

// Data returns the number that goes with the message about a new entity.
func (s *Entities) Data(e *entity.Entity) int32 {
	switch l := e.Logic.(type) {
	case interface{ from() entity.ID }:
		return int32(l.from())
	}
	if slot := s.Types.Of(e.Type, "HangingEntity", "DATA_DIRECTION"); slot != entity.NoSlot {
		if f, ok := e.Meta[slot].(geom.Face); ok {
			return int32(f)
		}
		return int32(geom.South)
	}
	return 0
}

// LeadOf tells a new viewer who holds the lead of e. It is nil without one.
func (s *Entities) LeadOf(e *entity.Entity) *out.Leash {
	r := s.roomOf(e)
	if r == nil || len(r.tied) == 0 {
		return nil
	}
	if id := holderID(r.leadOf(e)); id != 0 {
		return &out.Leash{ID: int32(e.ID), Holder: id}
	}
	return nil
}
