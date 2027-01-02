package codec

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	attributes       = "minecraft:attribute"
	blocks           = "minecraft:block"
	blockEntityTypes = "minecraft:block_entity_type"
	damageTypes      = "minecraft:damage_type"
	effects          = "minecraft:mob_effect"
	entityTypes      = "minecraft:entity_type"
	sounds           = "minecraft:sound_event"
)

var (
	dyes = Names("white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray",
		"light_gray", "cyan", "purple", "blue", "brown", "green", "red", "black")

	Sound = Holder(sounds, Record(Req("sound_id", Identifier), Opt("range", Float)))

	olderConsumeEffects = consumeEffectsWith(Record(Def("diameter", FloatIn(smallest, largest), float32(16))))
	consumeEffects      = consumeEffectsWith(Record(Def("diameter", FloatIn(smallest, largest), float32(16)), Def("directional_particles", Bool, int8(1))))

	blockPredicates = filled(Compact(Shape{writeBlockPredicate, readBlockPredicate}))

	levels            = Map(ID("minecraft:enchantment"), Shape{writeLevel, VarInt.Read})
	enchantmentLevels = Shape{levels.Write, readLevels}

	weaponCondition = Record(Req("max_duration_ticks", VarIntIn(0, most)), Def("min_speed", Float, float32(0)), Def("min_relative_speed", Float, float32(0)))

	fireworkExplosion = Record(
		Req("shape", Names("small_ball", "large_ball", "star", "creeper", "burst")),
		Def("colors", List(Int, 0), empty),
		Def("fade_colors", List(Int, 0), empty),
		Def("has_trail", Bool, int8(0)),
		Def("has_twinkle", Bool, int8(0)),
	)

	olderTrimMaterial = Holder("minecraft:trim_material", Record(
		Req("asset_name", assetPath),
		Def("override_armor_assets", Map(Identifier, assetPath), nbt.NewCompound()),
		Req("description", Text),
	))
	trimMaterial = Holder("minecraft:trim_material", Record(Req("palette_id", Identifier), Req("description", Text)))
	trimPattern  = Holder("minecraft:trim_pattern", Record(Req("asset_id", Identifier), Req("description", Text), Always("decal", Bool, int8(0))))

	signText = Record(
		Req("messages", Fixed(Text, 4)),
		Opt("filtered_messages", Fixed(Text, 4)),
		Always("color", dyes, "black"),
		Always("has_glowing_text", Bool, int8(0)),
	)

	itemPredicate = Shape{writeItemPredicate, nil}
)

// swing is how a hand moves, for at least so many ticks.
func swing(least int32) Shape {
	return Record(Def("type", Names("none", "whack", "stab"), "whack"), Def("duration", VarIntIn(least, most), int32(6)))
}

func consumeEffectsWith(teleport Shape) Shape {
	return List(Tagged("minecraft:consume_effect_type", map[string]Shape{
		"minecraft:apply_effects":     Record(Req("effects", List(effectInstance, 0)), Def("probability", FloatIn(0, 1), float32(1))),
		"minecraft:remove_effects":    Record(Req("effects", Set(effects))),
		"minecraft:clear_all_effects": Record(),
		"minecraft:teleport_randomly": teleport,
		"minecraft:play_sound":        Record(Req("sound", Sound)),
	}), 0)
}

// writeLevel also sends the level 0, which nobody may ask for.
func writeLevel(e *Encoder, v any) {
	if n, _ := nbt.AsInt32(v); e.limits && n == 0 {
		e.want("a level from 1 to 255", v)
	}
	Between(0, 255).Write(e, v)
}

func readLevels(d *Decoder) any {
	v := levels.Read(d)
	if c, ok := v.(*nbt.Compound); ok && d.limits {
		for name, x := range c.All() {
			if n, _ := nbt.AsInt32(x); n < 1 || n > 255 {
				d.Failf("level %d of %s", n, name)
			}
		}
	}
	return v
}

func consumable(sound Field, effects Shape) Shape {
	return Record(
		Def("consume_seconds", FloatIn(0, largest), float32(1.6)),
		Def("animation", Names("none", "eat", "drink", "block", "bow", "trident", "crossbow", "spyglass", "toot_horn", "brush", "bundle", "spear"), "eat"),
		sound,
		Def("has_consume_particles", Bool, int8(1)),
		Def("on_consume_effects", effects, empty),
	)
}

func equippable(equip, shear Field) Shape {
	return Record(
		Req("slot", Names("mainhand", "feet", "legs", "chest", "head", "offhand", "body", "saddle")),
		equip,
		Opt("asset_id", Identifier),
		Opt("camera_overlay", Identifier),
		Opt("allowed_entities", Set(entityTypes)),
		Def("dispensable", Bool, int8(1)),
		Def("swappable", Bool, int8(1)),
		Def("damage_on_hurt", Bool, int8(1)),
		Def("equip_on_interact", Bool, int8(0)),
		Def("can_be_sheared", Bool, int8(0)),
		shear,
	)
}

func blocksAttacks(damageTag Shape) Shape {
	return Record(
		Def("block_delay_seconds", FloatIn(0, largest), float32(0)),
		Def("disable_cooldown_scale", FloatIn(0, largest), float32(1)),
		Def("damage_reductions", List(Record(
			Def("horizontal_blocking_angle", FloatIn(smallest, largest), float32(90)),
			Opt("type", Set(damageTypes)),
			Req("base", Float),
			Req("factor", Float),
		), 0), nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("base", float32(0)).Put("factor", float32(1)))),
		Def("item_damage", Record(Req("threshold", FloatIn(0, largest)), Req("base", Float), Req("factor", Float)),
			nbt.NewCompound().Put("threshold", float32(1)).Put("base", float32(0)).Put("factor", float32(1))),
		Opt("bypassed_by", damageTag),
		Opt("block_sound", Sound),
		Opt("disabled_sound", Sound),
	)
}

func addComponents(t *Table) {
	t.Component(774, "custom_data", Shape{writeCompound, readCustomData})
	t.Component(774, "max_stack_size", VarIntIn(1, largestStack))
	t.Component(774, "max_damage", VarIntIn(1, most))
	t.Component(774, "damage", VarIntIn(0, most))
	t.Component(774, "unbreakable", Unit)
	t.Component(774, "use_effects", Record(
		Def("can_sprint", Bool, int8(0)),
		Def("interact_vibrations", Bool, int8(1)),
		Def("speed_multiplier", FloatIn(0, 1), float32(0.2)),
	))
	t.Component(774, "custom_name", Text)
	t.Component(774, "minimum_attack_charge", FloatIn(0, 1))
	t.Component(774, "damage_type", OrName(damageTypes, ID(damageTypes)))
	t.Component(775, "damage_type", ID(damageTypes))
	t.Component(774, "item_name", Text)
	t.Component(774, "item_model", Identifier)
	t.Component(774, "lore", List(Text, 256))
	t.Component(774, "rarity", Names("common", "uncommon", "rare", "epic"))
	t.Component(774, "enchantments", enchantmentLevels)
	t.Component(774, "can_place_on", blockPredicates)
	t.Component(774, "can_break", blockPredicates)
	t.Component(774, "attribute_modifiers", List(Record(
		Req("type", ID(attributes)),
		Req("id", Identifier),
		Req("amount", Double),
		Req("operation", Names(registry.Operations[:]...)),
		Def("slot", Names(registry.SlotGroups[:]...), "any"),
		Def("display", Shape{writeModifierDisplay, readModifierDisplay}, nbt.NewCompound().Put("type", "default")),
	), 0))
	t.Component(774, "custom_model_data", Record(
		Def("floats", List(Float, 0), empty),
		Def("flags", List(Bool, 0), empty),
		Def("strings", List(String, 0), empty),
		Def("colors", List(Color, 0), empty),
	))
	t.Component(774, "tooltip_display", Record(
		Def("hide_tooltip", Bool, int8(0)),
		Def("hidden_components", List(ID(componentTypes), 0), empty),
	))
	t.Component(779, "tooltip_display", Record(
		Def("split_lines", Bool, int8(1)),
		Def("hide_tooltip", Bool, int8(0)),
		Def("hidden_components", List(ID(componentTypes), 0), empty),
	))
	t.Component(774, "repair_cost", VarIntIn(0, most))
	t.Component(774, "creative_slot_lock", Transient(Unit))
	t.Component(774, "enchantment_glint_override", Bool)
	t.Component(774, "intangible_projectile", emptyNBT)
	t.Component(774, "food", Record(Req("nutrition", VarIntIn(0, most)), Req("saturation", Float), Def("can_always_eat", Bool, int8(0))))
	eating := Def("sound", Sound, "minecraft:entity.generic.eat")
	t.Component(774, "consumable", consumable(eating, olderConsumeEffects))
	t.Component(777, "consumable", consumable(eating, consumeEffects))
	t.Component(779, "consumable", consumable(Opt("sound", Sound), consumeEffects))
	t.Component(774, "use_remainder", CountedTemplate)
	t.Component(775, "use_remainder", Template)
	t.Component(774, "use_cooldown", Record(Req("seconds", FloatIn(smallest, largest)), Opt("cooldown_group", Identifier)))
	t.Component(774, "damage_resistant", Record(Req("types", TagName)))
	t.Component(775, "damage_resistant", Record(Req("types", Set(damageTypes))))
	t.Component(774, "tool", Record(
		Req("rules", List(Record(Req("blocks", Set(blocks)), Opt("speed", FloatIn(smallest, largest)), Opt("correct_for_drops", Bool)), 0)),
		Def("default_mining_speed", Float, float32(1)),
		Def("damage_per_block", VarIntIn(0, most), int32(1)),
		Def("can_destroy_blocks_in_creative", Bool, int8(1)),
	))
	t.Component(774, "weapon", Record(
		Def("item_damage_per_attack", VarIntIn(0, most), int32(1)),
		Def("disable_blocking_for_seconds", FloatIn(0, largest), float32(0)),
	))
	t.Component(774, "attack_range", Record(
		Def("min_reach", FloatIn(0, 64), float32(0)),
		Def("max_reach", FloatIn(0, 64), float32(3)),
		Def("min_creative_reach", FloatIn(0, 64), float32(0)),
		Def("max_creative_reach", FloatIn(0, 64), float32(5)),
		Def("hitbox_margin", FloatIn(0, 1), float32(0.3)),
		Def("mob_factor", FloatIn(0, 2), float32(1)),
	))
	t.Component(774, "enchantable", Record(Req("value", Between(1, 1<<31-1))))
	t.Component(774, "equippable", equippable(
		Def("equip_sound", Sound, "minecraft:item.armor.equip_generic"), Def("shearing_sound", Sound, "minecraft:item.shears.snip")))
	t.Component(779, "equippable", equippable(Opt("equip_sound", Sound), Opt("shearing_sound", Sound)))
	t.Component(774, "repairable", Record(Req("items", Set(items))))
	t.Component(774, "glider", Unit)
	t.Component(774, "tooltip_style", Identifier)
	t.Component(774, "death_protection", Record(Def("death_effects", olderConsumeEffects, empty)))
	t.Component(777, "death_protection", Record(Def("death_effects", consumeEffects, empty)))
	t.Component(774, "blocks_attacks", blocksAttacks(TagName))
	t.Component(775, "blocks_attacks", blocksAttacks(Set(damageTypes)))
	t.Component(774, "piercing_weapon", Record(
		Def("deals_knockback", Bool, int8(1)),
		Def("dismounts", Bool, int8(0)),
		Opt("sound", Sound),
		Opt("hit_sound", Sound),
	))
	t.Component(774, "kinetic_weapon", Record(
		Def("contact_cooldown_ticks", VarIntIn(0, most), int32(10)),
		Def("delay_ticks", VarIntIn(0, most), int32(0)),
		Opt("dismount_conditions", weaponCondition),
		Opt("knockback_conditions", weaponCondition),
		Opt("damage_conditions", weaponCondition),
		Def("forward_movement", Float, float32(0)),
		Def("damage_multiplier", Float, float32(1)),
		Opt("sound", Sound),
		Opt("hit_sound", Sound),
	))
	t.Component(774, "swing_animation", swing(1))
	t.Component(777, "attack_animation", swing(0))
	t.Component(777, "interact_animation", swing(0))
	t.Component(775, "additional_trade_cost", Transient(VarInt))
	t.Component(777, "block_transformer", ID("minecraft:block_transformer"))
	t.Component(777, "villager_food", Record(Req("nutrition", VarIntIn(1, most))))
	t.Component(779, "dispense_behavior", NBT(behaviour))
	t.Component(774, "stored_enchantments", enchantmentLevels)
	t.Component(775, "dye", dyes)
	t.Component(774, "dyed_color", Color)
	t.Component(774, "map_color", Int)
	t.Component(774, "map_id", VarInt)
	t.Component(774, "map_decorations", NBT(Map(String, Record(
		Req("type", ID("minecraft:map_decoration_type")), Req("x", Double), Req("z", Double), Req("rotation", Float)))))
	t.Component(774, "map_post_processing", Transient(Names("lock", "scale")))
	t.Component(774, "charged_projectiles", List(CountedTemplate, 0))
	t.Component(775, "charged_projectiles", List(Template, 0))
	t.Component(776, "charged_projectiles", List(Template, 1024))
	t.Component(774, "bundle_contents", List(CountedTemplate, 0))
	t.Component(775, "bundle_contents", List(Template, 0))
	t.Component(774, "potion_contents", nameOr("potion", Record(
		Opt("potion", ID("minecraft:potion")),
		Opt("custom_color", Int),
		Def("custom_effects", List(effectInstance, 0), empty),
		Opt("custom_name", String),
	)))
	t.Component(774, "potion_duration_scale", FloatIn(0, largest))
	t.Component(774, "suspicious_stew_effects", List(Record(Req("id", ID(effects)), Def("duration", VarInt, int32(160))), 0))
	t.Component(774, "writable_book_content", Record(Def("pages", List(filterable(StringOf(1024)), 100), empty)))
	t.Component(774, "written_book_content", Record(
		Req("title", filterable(StringOf(32))),
		Req("author", String),
		Def("generation", Between(0, 3), int32(0)),
		Def("pages", List(filterable(Text), 0), empty),
		Def("resolved", Bool, int8(0)),
	))
	t.Component(774, "trim", Record(Req("material", olderTrimMaterial), Req("pattern", trimPattern)))
	t.Component(777, "trim", Record(Req("material", trimMaterial), Req("pattern", trimPattern)))
	t.Component(774, "debug_stick_state", NBT(Shape{Write: checkProperties}))
	t.Component(774, "entity_data", typed(anyEntity))
	t.Component(774, "bucket_entity_data", Compound)
	t.Component(774, "block_entity_data", typed(ID(blockEntityTypes)))
	olderInstrument := Holder("minecraft:instrument", Record(
		Req("sound_event", Sound),
		Req("use_duration", FloatIn(smallest, largest)),
		Req("range", FloatIn(smallest, largest)),
		Req("description", Text),
	))
	t.Component(774, "instrument", OrName("minecraft:instrument", olderInstrument))
	t.Component(775, "instrument", olderInstrument)
	t.Component(777, "instrument", Holder("minecraft:instrument", Record(
		Req("sound_event", Sound),
		Req("use_duration", FloatIn(0, largest)),
		Req("range", FloatIn(smallest, largest)),
		Def("durability_damage", VarIntIn(0, most), int32(0)),
		Req("description", Text),
	)))
	t.Component(774, "provides_trim_material", OrName("minecraft:trim_material", olderTrimMaterial))
	t.Component(775, "provides_trim_material", olderTrimMaterial)
	t.Component(777, "provides_trim_material", trimMaterial)
	t.Component(774, "ominous_bottle_amplifier", Between(0, 4))
	song := Known("minecraft:jukebox_song", Record(
		Req("sound_event", Sound), Req("description", Text), Req("length_in_seconds", Float), Req("comparator_output", VarInt)))
	t.Component(774, "jukebox_playable", OrName("minecraft:jukebox_song", song))
	t.Component(775, "jukebox_playable", song)
	t.Component(774, "provides_banner_patterns", TagName)
	t.Component(775, "provides_banner_patterns", Set("minecraft:banner_pattern"))
	t.Component(774, "recipes", NBT(List(Identifier, 0)))
	t.Component(774, "lodestone_tracker", Record(
		Opt("target", globalPosition),
		Def("tracked", Bool, int8(1)),
	))
	t.Component(774, "firework_explosion", fireworkExplosion)
	t.Component(774, "fireworks", Record(Def("flight_duration", UByte, int8(0)), Def("explosions", List(fireworkExplosion, 256), empty)))
	t.Component(774, "profile", profile)
	t.Component(774, "note_block_sound", Identifier)
	t.Component(774, "banner_patterns", List(Record(
		Req("pattern", Holder("minecraft:banner_pattern", Record(Req("asset_id", Identifier), Req("translation_key", String)))),
		Req("color", dyes),
	), 0))
	t.Component(774, "base_color", dyes)
	t.Component(774, "pot_decorations", List(Defaulted(items, air), 4))
	t.Component(777, "pot_decorations", Record(Opt("back", Template), Opt("left", Template), Opt("right", Template), Opt("front", Template)))
	t.Component(774, "container", containerOf(countedSlot))
	t.Component(775, "container", containerOf(flaggedSlot))
	t.Component(774, "block_state", Map(String, String))
	t.Component(774, "bees", List(Record(Req("entity_data", typed(anyEntity)), Req("ticks_in_hive", VarInt), Req("min_ticks_in_hive", VarInt)), 0))
	t.Component(776, "sulfur_cube_content", Template)
	t.Component(774, "lock", NBT(itemPredicate))
	t.Component(774, "container_loot", NBT(Record(Req("loot_table", Identifier), Def("seed", VarInt, int64(0)))))
	t.Component(774, "break_sound", Sound)
	t.Component(777, "compostable", Record(Req("layers", resolvable(Int))))
	t.Component(777, "cooking_fuel", Record(Req("burn_time", resolvable(Int)), Req("speed_multiplier", resolvable(Float))))
	t.Component(777, "brewing_fuel", Record(Req("uses", resolvable(Int)), Req("speed_multiplier", resolvable(Float))))
	t.Component(777, "mob_visibility", Record(Req("targeting_entity_types", Set(entityTypes)), Req("visibility", FloatIn(0, 10))))
	t.Component(774, "villager/variant", ID("minecraft:villager_type"))
	t.Component(774, "wolf/variant", ID("minecraft:wolf_variant"))
	t.Component(774, "wolf/sound_variant", ID("minecraft:wolf_sound_variant"))
	t.Component(774, "wolf/collar", dyes)
	t.Component(774, "fox/variant", Names("red", "snow"))
	t.Component(774, "salmon/size", Names("small", "medium", "large"))
	t.Component(774, "parrot/variant", Names("red_blue", "blue", "green", "yellow_blue", "gray"))
	t.Component(774, "tropical_fish/pattern", Codes("kob", map[string]int32{
		"kob": 0, "sunstreak": 256, "snooper": 512, "dasher": 768, "brinely": 1024, "spotty": 1280,
		"flopper": 1, "stripey": 257, "glitter": 513, "blockfish": 769, "betty": 1025, "clayfish": 1281,
	}))
	t.Component(774, "tropical_fish/base_color", dyes)
	t.Component(774, "tropical_fish/pattern_color", dyes)
	t.Component(774, "mooshroom/variant", Names("red", "brown"))
	t.Component(774, "rabbit/variant", Codes("brown", map[string]int32{
		"brown": 0, "white": 1, "black": 2, "white_splotched": 3, "gold": 4, "salt": 5, "evil": 99,
	}))
	t.Component(774, "pig/variant", ID("minecraft:pig_variant"))
	t.Component(775, "pig/sound_variant", ID("minecraft:pig_sound_variant"))
	t.Component(774, "cow/variant", ID("minecraft:cow_variant"))
	t.Component(775, "cow/sound_variant", ID("minecraft:cow_sound_variant"))
	t.Component(774, "chicken/variant", OrName("minecraft:chicken_variant", ID("minecraft:chicken_variant")))
	t.Component(775, "chicken/variant", ID("minecraft:chicken_variant"))
	t.Component(775, "chicken/sound_variant", ID("minecraft:chicken_sound_variant"))
	t.Component(774, "zombie_nautilus/variant", OrName("minecraft:zombie_nautilus_variant", ID("minecraft:zombie_nautilus_variant")))
	t.Component(775, "zombie_nautilus/variant", ID("minecraft:zombie_nautilus_variant"))
	t.Component(774, "frog/variant", ID("minecraft:frog_variant"))
	t.Component(774, "horse/variant", Names("white", "creamy", "chestnut", "brown", "black", "gray", "dark_brown"))
	t.Component(774, "painting/variant", Known("minecraft:painting_variant", Record(
		Req("width", VarInt), Req("height", VarInt), Req("asset_id", Identifier), Opt("title", Text), Opt("author", Text))))
	t.Component(774, "llama/variant", Names("creamy", "white", "brown", "gray"))
	t.Component(774, "axolotl/variant", Names("lucy", "wild", "gold", "cyan", "blue"))
	t.Component(774, "cat/variant", ID("minecraft:cat_variant"))
	t.Component(775, "cat/sound_variant", ID("minecraft:cat_sound_variant"))
	t.Component(774, "cat/collar", dyes)
	t.Component(774, "sheep/color", dyes)
	t.Component(774, "shulker/color", dyes)
	t.Component(777, "provides_pottery_pattern", ID("minecraft:decorated_pot_pattern"))
	t.Component(777, "sign_text_front", signText)
	t.Component(777, "sign_text_back", signText)
	t.Component(777, "waxed", Unit)
	t.Component(777, "cushion/color", dyes)
}

// anyEntity is what an item makes, a pig when the client names a type that is none.
var anyEntity = Defaulted(entityTypes, "minecraft:pig")

// filled is a list that commands and clients must not leave empty.
func filled(s Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if e.limits && item.Length(v) == 0 {
				e.want("a list that is not empty", v)
			}
			s.Write(e, v)
		},
		func(d *Decoder) any {
			v := s.Read(d)
			if d.limits && item.Length(v) == 0 {
				d.Failf("an empty list")
			}
			return v
		},
	}
}

// readCustomData also takes text in the notation of commands.
func readCustomData(d *Decoder) any {
	v := d.NBT()
	if s, ok := v.(string); ok {
		parsed, err := nbt.Parse(s)
		if err != nil {
			d.Fail(err)
		}
		v = parsed
	}
	if _, ok := v.(*nbt.Compound); !ok {
		d.Failf("want a compound")
	}
	return v
}

var globalPosition = Record(Req("dimension", Identifier), Req("pos", Position))

// emptyNBT is a component without content that still sends an empty compound.
var emptyNBT = Shape{
	func(e *Encoder, _ any) { e.NBT(nbt.NewCompound()) },
	func(d *Decoder) any {
		readCompound(d)
		return item.Unit{}
	},
}

// nameOr takes a bare name as a short form of a record with only that field.
func nameOr(field string, record Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			if name, ok := v.(string); ok {
				v = nbt.NewCompound().Put(field, name)
			}
			record.Write(e, v)
		},
		record.Read,
	}
}

// checkProperties accepts the name of one property for every block.
func checkProperties(e *Encoder, v any) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("a compound", v)
		return
	}
	for name, x := range c.All() {
		id, ok := e.codec.lookup(blocks, name)
		if !ok || !slices.ContainsFunc(e.codec.data.Blocks[id].Props, func(p registry.Property) bool { return x == p.Name }) {
			e.want(fmt.Sprintf("a property of %.80q", name), x)
			return
		}
	}
}

// typed merges a type name into the compound that belongs to it.
func typed(id Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			c, ok := v.(*nbt.Compound)
			if !ok {
				e.want("a compound", v)
				return
			}
			name, _ := c.Get("id")
			id.Write(e, name)
			rest := nbt.NewCompound()
			for k, x := range c.All() {
				if k != "id" {
					rest.Put(k, x)
				}
			}
			e.NBT(rest)
		},
		func(d *Decoder) any {
			name := id.Read(d)
			c, _ := readCompound(d).(*nbt.Compound)
			if d.Err() != nil {
				return nil
			}
			return c.Put("id", name)
		},
	}
}

// filterable is text with an optional censored version. The persistent form may be the bare text.
func filterable(s Shape) Shape {
	full := Record(Req("raw", s), Opt("filtered", s))
	return Shape{
		func(e *Encoder, v any) {
			if c, ok := v.(*nbt.Compound); !ok || !c.Has("raw") {
				v = nbt.NewCompound().Put("raw", v)
			}
			full.Write(e, v)
		},
		full.Read,
	}
}

// behaviour checks what a dispenser does with an item: a name, or a list that is written out, whose compounds nobody checks here.
var behaviour = Shape{
	func(e *Encoder, v any) {
		l, written := v.(*nbt.List)
		switch {
		case !written:
			ID("minecraft:dispense_behavior").Write(e, v)
		case l.Len() > 0 && l.Kind != nbt.CompoundKind:
			e.want("a list of compounds", v)
		case l.Len() > 0 && e.strict:
			e.Fail(errUnchecked)
		}
	},
	ID("minecraft:dispense_behavior").Read,
}

// resolvable is a constant or the name of a number provider.
func resolvable(constant Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			name, ok := v.(string)
			if e.Bool(!ok); ok {
				e.Key(key.Named(name))
				return
			}
			constant.Write(e, v)
		},
		func(d *Decoder) any {
			if d.Bool() {
				return constant.Read(d)
			}
			return d.Identifier()
		},
	}
}

var (
	modifierDisplays = Names("default", "hidden", "override")
	effectID         = ID(effects)
	effectInstance   = Shape{writeEffect, readEffect}
)

func writeModifierDisplay(e *Encoder, v any) {
	c, _ := v.(*nbt.Compound)
	kind, _ := c.String("type")
	if modifierDisplays.Write(e, kind); kind == "override" {
		value, _ := c.Get("value")
		Text.Write(e, value)
	}
}

func readModifierDisplay(d *Decoder) any {
	kind := modifierDisplays.Read(d)
	c := nbt.NewCompound().Put("type", kind)
	if kind == "override" {
		put(c, "value", Text.Read(d))
	}
	return c
}

func writeEffect(e *Encoder, v any) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		e.want("an effect", v)
		return
	}
	id, _ := c.Get("id")
	effectID.Write(e, id)
	for {
		amplifier, _ := c.Int32("amplifier")
		duration, _ := c.Int32("duration")
		ambient, _ := c.Bool("ambient")
		particles, ok := c.Bool("show_particles")
		particles = particles || !ok
		icon, ok := c.Bool("show_icon")
		if !ok {
			icon = particles
		}
		e.VarInt(amplifier & 0xFF)
		e.VarInt(duration)
		e.Bool(ambient)
		e.Bool(particles)
		e.Bool(icon)
		if c, ok = c.Compound("hidden_effect"); !ok {
			break
		}
		e.Bool(true)
	}
	e.Bool(false)
}

func readEffect(d *Decoder) any {
	c := nbt.NewCompound()
	put(c, "id", effectID.Read(d))
	readEffectDetails(d, c)
	return c
}

func readEffectDetails(d *Decoder, c *nbt.Compound) {
	if !d.enter() {
		return
	}
	defer d.leave()
	d.spend(compoundMemory)
	if amplifier := d.VarInt(); amplifier != 0 {
		c.Put("amplifier", int8(min(max(amplifier, 0), 255)))
	}
	if duration := d.VarInt(); duration != 0 {
		c.Put("duration", duration)
	}
	if d.Bool() {
		c.PutBool("ambient", true)
	}
	if !d.Bool() {
		c.PutBool("show_particles", false)
	}
	c.PutBool("show_icon", d.Bool())
	if d.Bool() && d.Err() == nil {
		hidden := nbt.NewCompound()
		readEffectDetails(d, hidden)
		c.Put("hidden_effect", hidden)
	}
}

// Slots of a container, nil when they are empty.
var (
	countedSlot = Shape{
		func(e *Encoder, v any) {
			if v == nil {
				e.VarInt(0)
				return
			}
			CountedTemplate.Write(e, v)
		},
		func(d *Decoder) any {
			start := d.Reader
			if d.VarInt() <= 0 {
				return nil
			}
			if d.VarInt() == 0 { // air
				d.persistentPatch()
				return nil
			}
			d.Reader = start
			return CountedTemplate.Read(d)
		},
	}
	flaggedSlot = Shape{
		func(e *Encoder, v any) {
			if e.Bool(v != nil); v != nil {
				Template.Write(e, v)
			}
		},
		func(d *Decoder) any {
			if !d.Bool() {
				return nil
			}
			return Template.Read(d)
		},
	}
)

// containerOf is a list of numbered stacks. On the wire it is every slot up to the last one in use.
func containerOf(slot Shape) Shape {
	return Shape{
		func(e *Encoder, v any) {
			n := item.Length(v)
			var slots [256]any
			size := 0
			for i := range n {
				c, _ := item.Element(v, i).(*nbt.Compound)
				number, _ := c.Int64("slot")
				stack, ok := c.Get("item")
				if !ok || number < 0 || number >= int64(len(slots)) {
					e.want("a container slot", item.Element(v, i))
					return
				}
				slots[number] = stack
				size = max(size, int(number)+1)
			}
			if n < 0 {
				e.want("a list", v)
				return
			}
			e.VarInt(int32(size))
			for _, stack := range slots[:size] {
				slot.Write(e, stack)
			}
		},
		func(d *Decoder) any {
			n := d.Count(256, 1)
			slots := make([]any, 0, min(n, 32))
			for i := 0; i < n && d.Err() == nil; i++ {
				if stack := slot.Read(d); stack != nil {
					d.spend(elementMemory + compoundMemory)
					c := nbt.NewCompound().Put("slot", int32(i))
					put(c, "item", stack)
					slots = append(slots, c)
				}
			}
			return item.Pack(slots)
		},
	}
}
