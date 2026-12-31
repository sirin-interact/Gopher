package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// look ties what clients see of an entity to its saved form.
type look struct {
	class, field string // of the metadata
	key          string // in the saved form, "" for all of it
	form
}

// form reads what clients see from a part of the saved form, nil for the default, and writes it again. A compound that write
// returns joins what is there, and nil takes the part away.
type form struct {
	read, write func(s *Entities, v any) any
}

var (
	flag = form{asFlag, unflag}
	// unless is flag for what is true when nothing is said.
	unless = form{func(_ *Entities, v any) any {
		if n, _ := nbt.AsInt64(v); n == 0 {
			return false
		}
		return nil
	}, unflag}
	integer = form{asInt, same}
	octet   = form{asByte, same}
	moment  = form{func(_ *Entities, v any) any { n, _ := nbt.AsInt64(v); return n }, same}
	words   = form{func(_ *Entities, v any) any { return text.Text{Value: v} }, func(_ *Entities, v any) any { t, _ := v.(text.Text); return t.Value }}
)

func asFlag(_ *Entities, v any) any {
	if n, _ := nbt.AsInt64(v); n != 0 {
		return true
	}
	return nil
}

func unflag(_ *Entities, v any) any {
	if on, ok := v.(bool); ok {
		return switched(on)
	}
	return nil
}

func asInt(_ *Entities, v any) any {
	n, _ := nbt.AsInt32(v)
	return n
}

const protocol26_4 = 779

// asByte keeps the low bits of a number. Since 26.4 a fraction becomes the closest byte.
func asByte(s *Entities, v any) any {
	n, _ := nbt.AsInt32(v)
	switch v.(type) {
	case float32, float64:
		if s.data.Version.Protocol >= protocol26_4 {
			n = min(max(n, math.MinInt8), math.MaxInt8)
		}
	}
	return int8(n)
}

// among numbers the names of a choice.
func among(names ...string) form {
	return form{func(_ *Entities, v any) any {
		name, _ := v.(string)
		if i := slices.Index(names, name); i >= 0 {
			return int32(i)
		}
		return nil
	}, func(_ *Entities, v any) any {
		if n, ok := nbt.AsInt64(v); ok && n >= 0 && n < int64(len(names)) {
			return names[n]
		}
		return nil
	}}
}

func amongBytes(names ...string) form {
	find := among(names...)
	return form{func(s *Entities, v any) any {
		if i, ok := find.read(s, v).(int32); ok {
			return int8(i)
		}
		return nil
	}, find.write}
}

// amongPlaces is among for a serializer of constants.
func amongPlaces(names ...string) form {
	find := among(names...)
	return form{func(s *Entities, v any) any {
		if i, ok := find.read(s, v).(int32); ok {
			return uint8(i)
		}
		return nil
	}, func(s *Entities, v any) any {
		i, ok := v.(uint8)
		if !ok {
			return nil
		}
		return find.write(s, int32(i))
	}}
}

// entry finds the number of a registry entry.
func entry(name key.Key) form {
	return form{func(s *Entities, v any) any {
		text, _ := v.(string)
		if id := s.data.ID(name, key.Full(text)); id != registry.None {
			return id
		}
		return nil
	}, func(s *Entities, v any) any {
		if id, ok := v.(registry.ID); ok {
			return string(s.data.Reg[name].Key(id))
		}
		return nil
	}}
}

// flags builds a byte from several switches of the saved form.
func flags(bits map[string]uint8, plain uint8) form {
	return form{func(_ *Entities, v any) any {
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
	}, func(_ *Entities, v any) any {
		all, ok := v.(int8)
		if !ok {
			all = int8(plain)
		}
		c := nbt.NewCompound()
		for name, bit := range bits {
			c.PutBool(name, uint8(all)&bit != 0)
		}
		return c
	}}
}

var side = form{func(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return geom.Face(min(max(n, 0), int64(geom.East)))
}, func(_ *Entities, v any) any {
	if f, ok := v.(geom.Face); ok {
		return int8(f)
	}
	return nil
}}

// hung is the side that a painting looks to, saved as a number of quarter turns.
var hung = form{func(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return [...]geom.Face{geom.South, geom.West, geom.North, geom.East}[n&3]
}, func(_ *Entities, v any) any {
	if f, ok := v.(geom.Face); ok && f > geom.Up {
		return int8(turnsTo(f))
	}
	return nil
}}

var owned = form{owner, func(_ *Entities, v any) any {
	if id, _ := v.(*entity.UUID); id != nil {
		return uuidInts(*id)
	}
	return nil
}}

func owner(_ *Entities, v any) any {
	if id, ok := entity.ReadUUID(v); ok {
		return &id
	}
	return nil
}

var piece = form{stack, func(s *Entities, v any) any {
	if st, _ := v.(item.Stack); st.Count > 0 {
		return s.env.Items.Encode(st)
	}
	return nil
}}

func stack(s *Entities, v any) any {
	c, _ := v.(*nbt.Compound)
	if st, err := s.env.Items.Decode(c); c != nil && err == nil && st.Count > 0 {
		return st
	}
	return nil
}

func angles(name string) form {
	return form{func(_ *Entities, v any) any {
		c, _ := v.(*nbt.Compound)
		l, _ := c.List(name)
		if l.Len() != 3 {
			return nil
		}
		var a [3]float32
		for i := range a {
			n, _ := nbt.AsFloat64(nbt.Unwrap(l.Items[i]))
			a[i] = float32(n)
		}
		return a
	}, func(_ *Entities, v any) any {
		if a, ok := v.([3]float32); ok {
			return nbt.NewCompound().Put(name, nbt.NewList(nbt.Float, a[0], a[1], a[2]))
		}
		return nil
	}}
}

// job is the biome, profession and level of a villager.
var job = form{func(s *Entities, v any) any {
	c, _ := v.(*nbt.Compound)
	kind, _ := c.String("type")
	work, _ := c.String("profession")
	a := s.data.ID(villagerTypes, key.Full(kind))
	b := s.data.ID(professions, key.Full(work))
	if a == registry.None || b == registry.None {
		return nil
	}
	return [3]int32{int32(a), int32(b), max(number(c, "level", 1), 1)}
}, func(s *Entities, v any) any {
	if x, ok := v.([3]int32); ok {
		return nbt.NewCompound().Put("type", string(s.data.Reg[villagerTypes].Key(registry.ID(x[0])))).
			Put("profession", string(s.data.Reg[professions].Key(registry.ID(x[1])))).Put("level", x[2])
	}
	return nil
}}

const (
	villagerTypes = "minecraft:villager_type"
	professions   = "minecraft:villager_profession"
)

var genes = []string{"normal", "lazy", "worried", "playful", "brown", "weak", "aggressive"}

// wool is the color of a sheep, with a bit for one without wool.
var wool = form{func(_ *Entities, v any) any {
	var x Sheep
	c, _ := v.(*nbt.Compound)
	x.load(nil, nil, c)
	return x.look()
}, func(_ *Entities, v any) any {
	n, _ := v.(int8)
	return nbt.NewCompound().Put("Color", n&woolBits).PutBool("Sheared", n&shornBit != 0)
}}

// bulk is the size of a slime, one less in files.
var bulk = form{func(_ *Entities, v any) any {
	n, _ := nbt.AsInt64(v)
	return min(max(int32(n), 0)+1, mostSlime)
}, func(_ *Entities, v any) any {
	if n, ok := v.(int32); ok {
		return n - 1
	}
	return nil
}}

var carriage = form{func(s *Entities, v any) any {
	if state := s.readState(v); state != 0 {
		return state
	}
	return nil
}, func(s *Entities, v any) any {
	if state, _ := v.(registry.State); state != 0 {
		return s.writeState(state)
	}
	return nil
}}

var spot = form{func(_ *Entities, v any) any {
	if at, ok := v.([]int32); ok && len(at) == 3 {
		return &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
	}
	return nil
}, func(_ *Entities, v any) any {
	if at, _ := v.(*geom.BlockPos); at != nil {
		return []int32{at.X, at.Y, at.Z}
	}
	return nil
}}

// allLooks are the parts of saved entities that one can see.
var allLooks = []look{
	{"Zombie", "DATA_BABY_ID", "IsBaby", flag},
	{"Piglin", "DATA_BABY_ID", "IsBaby", flag},
	{"Zoglin", "DATA_BABY_ID", "IsBaby", flag},
	{"AgeableMob", "AGE_LOCKED", "AgeLocked", flag},
	{"Tadpole", "AGE_LOCKED", "AgeLocked", flag},
	{"Cow", "DATA_VARIANT_ID", "variant", entry("minecraft:cow_variant")},
	{"Cow", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:cow_sound_variant")},
	{"Pig", "DATA_VARIANT_ID", "variant", entry("minecraft:pig_variant")},
	{"Pig", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:pig_sound_variant")},
	{"Chicken", "DATA_VARIANT_ID", "variant", entry("minecraft:chicken_variant")},
	{"Chicken", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:chicken_sound_variant")},
	{"Cat", "DATA_VARIANT_ID", "variant", entry("minecraft:cat_variant")},
	{"Cat", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:cat_sound_variant")},
	{"Cat", "DATA_COLLAR_COLOR", "CollarColor", integer},
	{"Wolf", "DATA_VARIANT_ID", "variant", entry("minecraft:wolf_variant")},
	{"Wolf", "DATA_SOUND_VARIANT_ID", "sound_variant", entry("minecraft:wolf_sound_variant")},
	{"Wolf", "DATA_COLLAR_COLOR", "CollarColor", integer},
	{"Wolf", "DATA_ANGER_END_TIME", "anger_end_time", moment},
	{"Bee", "DATA_ANGER_END_TIME", "anger_end_time", moment},
	{"Frog", "DATA_VARIANT_ID", "variant", entry("minecraft:frog_variant")},
	{"ZombieNautilus", "DATA_VARIANT_ID", "variant", entry("minecraft:zombie_nautilus_variant")},
	{"Axolotl", "DATA_VARIANT", "Variant", integer},
	{"Axolotl", "FROM_BUCKET", "FromBucket", flag},
	{"AbstractFish", "FROM_BUCKET", "FromBucket", flag},
	{"Horse", "DATA_ID_TYPE_VARIANT", "Variant", integer},
	{"Llama", "DATA_VARIANT_ID", "Variant", integer},
	{"Llama", "DATA_STRENGTH_ID", "Strength", integer},
	{"Parrot", "DATA_VARIANT_ID", "Variant", integer},
	{"TropicalFish", "DATA_ID_TYPE_VARIANT", "Variant", integer},
	{"Pufferfish", "PUFF_STATE", "PuffState", integer},
	{"Rabbit", "DATA_TYPE_ID", "RabbitType", integer},
	{"Sheep", "DATA_WOOL_ID", "", wool},
	{"SulfurCube", "FROM_BUCKET", "FromBucket", flag},
	{"Fox", "DATA_TYPE_ID", "Type", among("red", "snow")},
	{"Fox", "DATA_FLAGS_ID", "", flags(map[string]uint8{"Sitting": 1, "Crouching": 4, "Sleeping": 32}, 0)},
	{"MushroomCow", "DATA_TYPE", "Type", among("red", "brown")},
	{"Salmon", "DATA_TYPE", "type", among("small", "medium", "large")},
	{"Goat", "DATA_IS_SCREAMING_GOAT", "IsScreamingGoat", flag},
	{"Goat", "DATA_HAS_LEFT_HORN", "HasLeftHorn", unless},
	{"Goat", "DATA_HAS_RIGHT_HORN", "HasRightHorn", unless},
	{"Panda", "MAIN_GENE_ID", "MainGene", amongBytes(genes...)},
	{"Panda", "HIDDEN_GENE_ID", "HiddenGene", amongBytes(genes...)},
	{"Turtle", "HAS_EGG", "has_egg", flag},
	{"Dolphin", "GOT_FISH", "GotFish", flag},
	{"Dolphin", "MOISTNESS_LEVEL", "Moistness", integer},
	{"GlowSquid", "DATA_DARK_TICKS_REMAINING", "DarkTicksRemaining", integer},
	{"Ocelot", "DATA_TRUSTING", "Trusting", flag},
	{"Armadillo", "ARMADILLO_STATE", "state", amongPlaces("idle", "rolling", "scared", "unrolling")},
	{"CopperGolem", "DATA_WEATHER_STATE", "weather_state", amongPlaces("unaffected", "exposed", "weathered", "oxidized")},
	{"IronGolem", "DATA_FLAGS_ID", "", flags(map[string]uint8{"PlayerCreated": 1}, 0)},
	{"Shulker", "DATA_COLOR_ID", "Color", octet},
	{"Shulker", "DATA_PEEK_ID", "Peek", octet},
	{"Shulker", "DATA_ATTACH_FACE_ID", "AttachFace", side},
	{"Phantom", "ID_SIZE", "size", integer},
	{"AbstractCubeMob", "ID_SIZE", "Size", bulk},
	{"Bat", "DATA_ID_FLAGS", "BatFlags", octet},
	{"Bogged", "DATA_SHEARED", "sheared", flag},
	{"Creeper", "DATA_IS_POWERED", "powered", flag},
	{"Creeper", "DATA_IS_IGNITED", "ignited", flag},
	{"Enderman", "DATA_CARRY_STATE", "carriedBlockState", carriage},
	{"EnderDragon", "DATA_PHASE", "DragonPhase", integer},
	{"WitherBoss", "DATA_ID_INV", "Invul", integer},
	{"Hoglin", "DATA_IMMUNE_TO_ZOMBIFICATION", "IsImmuneToZombification", flag},
	{"AbstractPiglin", "DATA_IMMUNE_TO_ZOMBIFICATION", "IsImmuneToZombification", flag},
	{"AbstractChestedHorse", "DATA_ID_CHEST", "ChestedHorse", flag},
	{"AbstractHorse", "DATA_ID_FLAGS", "", flags(map[string]uint8{"Tame": 2, "Bred": 8, "EatingHaystack": 16}, 0)},
	{"TamableAnimal", "DATA_FLAGS_ID", "", form{tamed, func(_ *Entities, v any) any { n, _ := v.(int8); return nbt.NewCompound().PutBool("Sitting", n&1 != 0) }}},
	{"TamableAnimal", "DATA_OWNERUUID_ID", "Owner", owned},
	{"Bee", "DATA_FLAGS_ID", "", flags(map[string]uint8{"HasStung": 4, "HasNectar": 8}, 0)},
	{"SnowGolem", "DATA_PUMPKIN_ID", "", flags(map[string]uint8{"Pumpkin": 16}, 16)},
	{"Villager", "DATA_VILLAGER_DATA", "VillagerData", job},
	{"ZombieVillager", "DATA_VILLAGER_DATA", "VillagerData", job},
	{"ArmorStand", "DATA_CLIENT_FLAGS", "", flags(map[string]uint8{"Small": 1, "ShowArms": 4, "NoBasePlate": 8, "Marker": 16}, 0)},
	{"ArmorStand", "DATA_HEAD_POSE", "Pose", angles("Head")},
	{"ArmorStand", "DATA_BODY_POSE", "Pose", angles("Body")},
	{"ArmorStand", "DATA_LEFT_ARM_POSE", "Pose", angles("LeftArm")},
	{"ArmorStand", "DATA_RIGHT_ARM_POSE", "Pose", angles("RightArm")},
	{"ArmorStand", "DATA_LEFT_LEG_POSE", "Pose", angles("LeftLeg")},
	{"ArmorStand", "DATA_RIGHT_LEG_POSE", "Pose", angles("RightLeg")},
	{"HangingEntity", "DATA_DIRECTION", "Facing", side},
	{"HangingEntity", "DATA_DIRECTION", "facing", hung},
	{"ItemFrame", "DATA_ITEM", "Item", piece},
	{"ItemFrame", "DATA_ROTATION", "ItemRotation", integer},
	{"Cushion", "DATA_COLOR", "color", form{colored, uncolored}},
	{"Painting", "DATA_PAINTING_VARIANT_ID", "variant", entry("minecraft:painting_variant")},
	{"EndCrystal", "DATA_BEAM_TARGET", "beam_target", spot},
	{"EndCrystal", "DATA_SHOW_BOTTOM", "ShowBottom", unless},
	{"Mannequin", "DATA_IMMOVABLE", "immovable", flag},
	{"Mannequin", "DATA_PROFILE", "profile", form{profiled, same}},
	{"Mannequin", "DATA_DESCRIPTION", "description", form{func(_ *Entities, v any) any { return &text.Text{Value: v} }, func(_ *Entities, v any) any {
		if t, _ := v.(*text.Text); t != nil {
			return t.Value
		}
		return nil
	}}},
	{"OminousItemSpawner", "DATA_ITEM", "item", piece},
	{"WitherSkull", "DATA_DANGEROUS", "dangerous", flag},
	{"AreaEffectCloud", "DATA_PARTICLE", "custom_particle", form{same, same}},
	{"AbstractMinecart", "DATA_ID_CUSTOM_DISPLAY_BLOCK", "DisplayState", carriage},
	{"AbstractMinecart", "DATA_ID_DISPLAY_OFFSET", "DisplayOffset", integer},
	{"MinecartCommandBlock", "DATA_ID_COMMAND_NAME", "Command", form{same, same}},
	{"MinecartCommandBlock", "DATA_ID_LAST_OUTPUT", "LastOutput", words},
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
	s.looks, s.unsaid = make([][]seen, len(s.data.Entities)), make([][]bool, len(s.data.Entities))
	s.babies, s.locks = make([]entity.Slot, len(s.data.Entities)), make([]entity.Slot, len(s.data.Entities))
	s.tames, s.dances, s.feigns = s.slotsOf("TamableAnimal", "DATA_FLAGS_ID"), s.slotsOf("Allay", "DATA_DANCING"), s.slotsOf("Axolotl", "DATA_PLAYING_DEAD")
	for i := range s.data.Entities {
		info, kind := &s.data.Entities[i], registry.ID(i)
		for _, l := range allLooks {
			if slot := s.Types.Of(kind, l.class, l.field); slot != entity.NoSlot {
				s.looks[i] = append(s.looks[i], seen{l, slot})
			}
		}
		s.unsaid[i] = make([]bool, len(info.Fields))
		for _, f := range info.Fields {
			said := slices.ContainsFunc(s.looks[i], func(l seen) bool { return l.slot == entity.Slot(f.Index) })
			switch f.Class {
			case "Entity":
				said = f.Name != "DATA_POSE"
			case "LivingEntity":
				said = f.Name != "DATA_LIVING_ENTITY_FLAGS" && f.Name != "DATA_ARROW_COUNT_ID" && f.Name != "DATA_STINGER_COUNT_ID"
			case "Mob", "AgeableMob":
				said = true
			}
			if int(f.Index) < len(s.unsaid[i]) {
				s.unsaid[i][f.Index] = !said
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

// slotsOf returns where each type keeps a field of a class.
func (s *Entities) slotsOf(class, field string) []entity.Slot {
	list := make([]entity.Slot, len(s.data.Entities))
	for i := range list {
		list[i] = s.Types.Of(registry.ID(i), class, field)
	}
	return list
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
}

// Paint changes what clients see of an entity, and with it what the game goes by and what is saved. x is nil for the default.
func (s *Entities) Paint(e *entity.Entity, slot entity.Slot, x any) {
	e.Replace(slot, x)
	if !slices.ContainsFunc(s.looks[e.Type], func(l seen) bool { return l.slot == slot }) {
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	m, _ := e.Logic.(*Mob)
	cart, _ := e.Logic.(*Cart)
	c, chested := e.Extra, s.chested(e)
	switch {
	case m != nil && m.Nature != nil:
		c = c.Clone()
		m.Nature.save(s, c)
	case cart != nil && cart.order != nil:
		c = c.Clone()
		cart.order.Save(c)
	}
	for _, l := range s.looks[e.Type] {
		if l.slot != slot {
			continue
		}
		if l.tell(s, e.Extra, x); c != e.Extra {
			l.tell(s, c, x)
		}
	}
	if chested && m != nil && !s.chested(e) {
		m.losesBag(e)
		c.Delete(savedItems)
	}
	switch {
	case m != nil && m.Nature != nil:
		x, trades := m.Nature.(*Villager)
		if trades {
			about, _ := c.Compound("VillagerData")
			if work, _ := about.String("profession"); key.Full(work) != s.data.Reg[professions].Key(x.Job) {
				c.Delete("Offers")
				x.Trader.Offers, x.unread = nil, nil
			}
		}
		m.Nature.load(s, e, c)
		m.Nature.show(s, e)
	case cart != nil && cart.order != nil:
		order := machine.Read(c)
		cart.order = &order
	}
	if m != nil && s.isCube(e.Type) && slot == s.known.size && !m.Dead() {
		s.SetHealth(e, float32(m.Value(s.known.maxHealth)))
	}
}

// tell writes what clients see into the saved form.
func (l *look) tell(s *Entities, c *nbt.Compound, x any) {
	v := l.write(s, x)
	parts, some := v.(*nbt.Compound)
	switch {
	case v == nil:
		c.Delete(l.key)
		return
	case !some:
		c.Put(l.key, v)
		return
	}
	if l.key != "" {
		into := nbt.NewCompound()
		if old, ok := c.Compound(l.key); ok {
			into = old.Clone()
		}
		c.Put(l.key, into)
		c = into
	}
	for name, part := range parts.All() {
		c.Put(name, part)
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
