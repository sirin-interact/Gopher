package item

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	// Since this protocol the default sounds of consumable and equippable are saved like any other sound.
	soundsAlwaysSaved = 779
	// Since this protocol a decorated pot saves its sides by name.
	potSidesNamed = 777
)

// componentShapes returns the saved form of every component by id. Unknown components have none.
func componentShapes(c *Catalog) []shape {
	protocol := c.Data.Version.Protocol
	list := &nbt.List{}
	yes, no := true, false
	zero, one := float32(0), float32(1)

	text := textShape()
	count := unless("count", intShape, int32(1))
	if protocol < singleCountOmitted {
		count = always("count", intShape, int32(1))
	}
	template := short("id", record(required("id", nameShape), count, unless("components", c.componentsShape, nbt.NewCompound())))

	sound := either(nameShape, record(required("sound_id", nameShape), optional("range", floatShape)))
	sounded := func(name, fallback string) field {
		if protocol < soundsAlwaysSaved {
			return unless(name, sound, fallback)
		}
		return optional(name, sound)
	}

	effectFields := []field{
		unless("amplifier", byteShape, int8(0)), unless("duration", intShape, int32(0)), unless("ambient", boolShape, no),
		unless("show_particles", boolShape, yes), optional("show_icon", boolShape),
	}
	var hidden shape
	nested := func(v any, keep bool) (uint32, any, bool) { return hidden(v, keep) }
	hidden = record(append(effectFields[:len(effectFields):len(effectFields)], optional("hidden_effect", nested))...)
	effect := record(append(effectFields[:len(effectFields):len(effectFields)], required("id", nameShape), optional("hidden_effect", nested))...)
	consumeEffects := listOf(oneOf(map[string][]field{
		"minecraft:apply_effects":     {required("effects", listOf(effect)), unless("probability", floatShape, one)},
		"minecraft:remove_effects":    {required("effects", setShape)},
		"minecraft:clear_all_effects": {},
		"minecraft:teleport_randomly": {unless("diameter", floatShape, float32(16)), unless("directional_particles", boolShape, yes)},
		"minecraft:play_sound":        {required("sound", sound)},
	}))

	states := mapOf(same, either(stringShape, record(optional("min", stringShape), optional("max", stringShape))))
	blockPredicates := oneOrList(record(
		optional("blocks", setShape), optional("state", states), optional("nbt", stringShape),
		unless("components", c.componentsShape, nbt.NewCompound()), unless("predicates", nbtShape, nbt.NewCompound()),
	))
	enchantments := mapOf(Canonical, intShape)
	animation := record(unless("type", stringShape, "whack"), unless("duration", intShape, int32(6)))
	weaponUse := record(required("max_duration_ticks", intShape), unless("min_speed", floatShape, zero), unless("min_relative_speed", floatShape, zero))
	explosion := record(
		required("shape", stringShape), unless("colors", listOf(intShape), list), unless("fade_colors", listOf(intShape), list),
		unless("has_trail", boolShape, no), unless("has_twinkle", boolShape, no),
	)
	signText := record(
		required("messages", listOf(text)), optional("filtered_messages", listOf(text)),
		always("color", stringShape, "black"), always("has_glowing_text", boolShape, no),
	)
	potSide := func(name string) field { return optional(name, template) }
	pot := record(potSide("back"), potSide("left"), potSide("right"), potSide("front"))
	if protocol < potSidesNamed {
		pot = listOf(nameShape)
	}
	trimMaterial := either(nameShape, record(
		optional("palette_id", nameShape), optional("asset_name", stringShape),
		optional("override_armor_assets", mapOf(Canonical, stringShape)), required("description", text),
	))
	trimPattern := either(nameShape, record(required("asset_id", nameShape), required("description", text), always("decal", boolShape, no)))

	byName := map[string]shape{
		"custom_data":           nbtShape,
		"max_stack_size":        intShape,
		"max_damage":            intShape,
		"damage":                intShape,
		"unbreakable":           unitShape,
		"custom_name":           text,
		"minimum_attack_charge": floatShape,
		"damage_type":           nameShape,
		"item_name":             text,
		"item_model":            nameShape,
		"lore":                  listOf(text),
		"rarity":                stringShape,
		"enchantments":          enchantments,
		"stored_enchantments":   enchantments,
		"can_place_on":          blockPredicates,
		"can_break":             blockPredicates,
		"use_effects": record(
			unless("can_sprint", boolShape, no), unless("interact_vibrations", boolShape, yes), unless("speed_multiplier", floatShape, float32(0.2))),
		"attribute_modifiers": listOf(record(
			required("type", nameShape), required("id", nameShape), required("amount", doubleShape), required("operation", stringShape),
			unless("slot", stringShape, "any"),
			unless("display", record(required("type", stringShape), optional("value", text)), nbt.NewCompound().Put("type", "default")),
		)),
		"custom_model_data": record(
			unless("floats", listOf(floatShape), list), unless("flags", listOf(boolShape), list),
			unless("strings", listOf(stringShape), list), unless("colors", listOf(colorShape), list)),
		"tooltip_display": record(
			unless("split_lines", boolShape, yes), unless("hide_tooltip", boolShape, no), unless("hidden_components", listOf(nameShape), list)),
		"repair_cost":                intShape,
		"enchantment_glint_override": boolShape,
		"intangible_projectile":      unitShape,
		"food":                       record(required("nutrition", intShape), required("saturation", floatShape), unless("can_always_eat", boolShape, no)),
		"consumable": record(
			unless("consume_seconds", floatShape, float32(1.6)), unless("animation", stringShape, "eat"),
			sounded("sound", "minecraft:entity.generic.eat"), unless("has_consume_particles", boolShape, yes),
			unless("on_consume_effects", consumeEffects, list)),
		"use_remainder":    template,
		"use_cooldown":     record(required("seconds", floatShape), optional("cooldown_group", nameShape)),
		"damage_resistant": record(required("types", setShape)),
		"tool": record(
			required("rules", listOf(record(required("blocks", setShape), optional("speed", floatShape), optional("correct_for_drops", boolShape)))),
			unless("default_mining_speed", floatShape, one), unless("damage_per_block", intShape, int32(1)),
			unless("can_destroy_blocks_in_creative", boolShape, yes)),
		"weapon": record(unless("item_damage_per_attack", intShape, int32(1)), unless("disable_blocking_for_seconds", floatShape, zero)),
		"attack_range": record(
			unless("min_reach", floatShape, zero), unless("max_reach", floatShape, float32(3)),
			unless("min_creative_reach", floatShape, zero), unless("max_creative_reach", floatShape, float32(5)),
			unless("hitbox_margin", floatShape, float32(0.3)), unless("mob_factor", floatShape, one)),
		"enchantable": record(required("value", intShape)),
		"equippable": record(
			required("slot", stringShape), sounded("equip_sound", "minecraft:item.armor.equip_generic"), optional("asset_id", nameShape),
			optional("camera_overlay", nameShape), optional("allowed_entities", setShape), unless("dispensable", boolShape, yes),
			unless("swappable", boolShape, yes), unless("damage_on_hurt", boolShape, yes), unless("equip_on_interact", boolShape, no),
			unless("can_be_sheared", boolShape, no), sounded("shearing_sound", "minecraft:item.shears.snip")),
		"repairable":       record(required("items", setShape)),
		"glider":           unitShape,
		"tooltip_style":    nameShape,
		"death_protection": record(unless("death_effects", consumeEffects, list)),
		"blocks_attacks": record(
			unless("block_delay_seconds", floatShape, zero), unless("disable_cooldown_scale", floatShape, one),
			unless("damage_reductions", listOf(record(
				unless("horizontal_blocking_angle", floatShape, float32(90)), optional("type", setShape),
				required("base", floatShape), required("factor", floatShape),
			)), nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("base", zero).Put("factor", one))),
			unless("item_damage", record(required("threshold", floatShape), required("base", floatShape), required("factor", floatShape)),
				nbt.NewCompound().Put("threshold", one).Put("base", zero).Put("factor", one)),
			optional("bypassed_by", setShape), optional("block_sound", sound), optional("disabled_sound", sound)),
		"piercing_weapon": record(
			unless("deals_knockback", boolShape, yes), unless("dismounts", boolShape, no), optional("sound", sound), optional("hit_sound", sound)),
		"kinetic_weapon": record(
			unless("contact_cooldown_ticks", intShape, int32(10)), unless("delay_ticks", intShape, int32(0)),
			optional("dismount_conditions", weaponUse), optional("knockback_conditions", weaponUse), optional("damage_conditions", weaponUse),
			unless("forward_movement", floatShape, zero), unless("damage_multiplier", floatShape, one),
			optional("sound", sound), optional("hit_sound", sound)),
		"attack_animation":   animation,
		"interact_animation": animation,
		"swing_animation":    animation,
		"block_transformer":  nameShape,
		"villager_food":      record(required("nutrition", intShape)),
		"dispense_behavior":  nameShape,
		"dye":                stringShape,
		"dyed_color":         colorShape,
		"map_color":          colorShape,
		"map_id":             intShape,
		"map_decorations": mapOf(same, record(
			required("type", nameShape), required("x", doubleShape), required("z", doubleShape), required("rotation", floatShape))),
		"charged_projectiles": listOf(template),
		"bundle_contents":     listOf(template),
		"potion_contents": short("potion", record(
			optional("potion", nameShape), optional("custom_color", intShape),
			unless("custom_effects", listOf(effect), list), optional("custom_name", stringShape))),
		"potion_duration_scale":   floatShape,
		"suspicious_stew_effects": listOf(record(required("id", nameShape), unless("duration", intShape, int32(160)))),
		"writable_book_content":   record(unless("pages", listOf(filterable(stringShape)), list)),
		"written_book_content": record(
			required("title", filterable(stringShape)), required("author", stringShape), unless("generation", intShape, int32(0)),
			unless("pages", listOf(filterable(text)), list), unless("resolved", boolShape, no)),
		"trim":                   record(required("material", trimMaterial), required("pattern", trimPattern)),
		"debug_stick_state":      mapOf(Canonical, stringShape),
		"entity_data":            typedNBT,
		"block_entity_data":      typedNBT,
		"bucket_entity_data":     nbtShape,
		"provides_trim_material": trimMaterial,
		"instrument": either(nameShape, record(
			required("sound_event", sound), required("use_duration", floatShape), required("range", floatShape),
			unless("durability_damage", intShape, int32(0)), required("description", text))),
		"jukebox_playable": either(nameShape, record(
			required("sound_event", sound), required("description", text), required("length_in_seconds", floatShape), required("comparator_output", intShape))),
		"ominous_bottle_amplifier": intShape,
		"provides_banner_patterns": setShape,
		"recipes":                  listOf(nameShape),
		"lodestone_tracker": record(
			optional("target", record(required("dimension", nameShape), required("pos", arrayShape))), unless("tracked", boolShape, yes)),
		"firework_explosion": explosion,
		"fireworks":          record(unless("flight_duration", byteShape, int8(0)), unless("explosions", listOf(explosion), list)),
		"profile": short("name", record(
			optional("id", arrayShape), optional("name", stringShape),
			unless("properties", listOf(record(required("name", stringShape), required("value", stringShape), optional("signature", stringShape))), list),
			optional("texture", nameShape), optional("cape", nameShape), optional("elytra", nameShape), optional("model", stringShape))),
		"note_block_sound": nameShape,
		"banner_patterns": listOf(record(
			required("pattern", either(nameShape, record(required("asset_id", nameShape), required("translation_key", stringShape)))),
			required("color", stringShape))),
		"base_color":      stringShape,
		"pot_decorations": pot,
		"container":       listOf(record(required("slot", intShape), required("item", template))),
		"block_state":     mapOf(same, stringShape),
		"bees": listOf(record(
			required("entity_data", typedNBT), required("ticks_in_hive", intShape), required("min_ticks_in_hive", intShape))),
		"sulfur_cube_content": template,
		"lock":                nbtShape,
		"container_loot":      record(required("loot_table", nameShape), unless("seed", longShape, int64(0))),
		"break_sound":         sound,
		"compostable":         record(required("layers", either(nameShape, intShape))),
		"cooking_fuel":        record(required("burn_time", either(nameShape, intShape)), required("speed_multiplier", either(nameShape, floatShape))),
		"brewing_fuel":        record(required("uses", either(nameShape, intShape)), required("speed_multiplier", either(nameShape, floatShape))),
		"mob_visibility":      record(required("targeting_entity_types", setShape), required("visibility", floatShape)),
		"sign_text_front":     signText,
		"sign_text_back":      signText,
		"waxed":               unitShape,

		"provides_pottery_pattern": nameShape,
	}
	for _, name := range [...]string{
		"villager/variant", "wolf/variant", "wolf/sound_variant", "pig/variant", "pig/sound_variant", "cow/variant", "cow/sound_variant",
		"chicken/variant", "chicken/sound_variant", "zombie_nautilus/variant", "frog/variant", "painting/variant", "cat/variant", "cat/sound_variant",
	} {
		byName[name] = nameShape
	}
	for _, name := range [...]string{
		"wolf/collar", "fox/variant", "salmon/size", "parrot/variant", "tropical_fish/pattern", "tropical_fish/base_color",
		"tropical_fish/pattern_color", "mooshroom/variant", "rabbit/variant", "horse/variant", "llama/variant", "axolotl/variant",
		"cat/collar", "sheep/color", "shulker/color", "cushion/color",
	} {
		byName[name] = stringShape
	}

	keys := c.Data.Reg[componentRegistry].Keys
	shapes := make([]shape, len(keys))
	for i, k := range keys {
		shapes[i] = byName[strings.TrimPrefix(string(k), "minecraft:")]
	}
	return shapes
}

// filterable is a page of text that may have a censored version. A bare text can be a compound too.
func filterable(text shape) shape {
	full := record(required("raw", text), optional("filtered", text))
	return func(v any, keep bool) (uint32, any, bool) {
		if c, ok := v.(*nbt.Compound); !ok || !c.Has("raw") {
			if _, ok := nbt.KindOf(v); !ok {
				return 0, nil, false
			}
			v = nbt.NewCompound().Put("raw", v)
		}
		return full(v, keep)
	}
}

// textShape covers the fields of chat text. Text with anything else in it cannot be hashed.
func textShape() shape {
	var styled shape
	known := map[string]bool{}
	text := func(v any, keep bool) (uint32, any, bool) {
		if s, ok := v.(string); ok {
			return hashString(s), v, true
		}
		c, ok := v.(*nbt.Compound)
		if !ok {
			return 0, nil, false
		}
		if s, ok := c.String("text"); ok && c.Len() == 1 {
			return hashString(s), s, true
		}
		for k := range c.All() {
			if !known[k] {
				return 0, nil, false
			}
		}
		return styled(v, keep)
	}
	flags := func(names ...string) []field {
		out := make([]field, len(names))
		for i, name := range names {
			out[i] = optional(name, boolShape)
		}
		return out
	}
	click := record(
		required("action", stringShape), optional("url", stringShape), optional("command", stringShape), optional("page", intShape),
		optional("value", stringShape), optional("path", stringShape),
	)
	argument := either(text, nbtShape)
	fields := append(flags("bold", "italic", "underlined", "strikethrough", "obfuscated"),
		optional("text", stringShape), optional("translate", stringShape), optional("fallback", stringShape), optional("with", listOf(argument)),
		optional("keybind", stringShape), optional("extra", listOf(text)), optional("color", stringShape), optional("shadow_color", colorShape),
		optional("insertion", stringShape), optional("font", nameShape), optional("click_event", click),
		optional("hover_event", oneAction("show_text", record(required("action", stringShape), required("value", text)))),
	)
	for i := range fields {
		known[fields[i].name] = true
	}
	styled = record(fields...)
	return text
}

// oneAction accepts only events with the given action.
func oneAction(action string, s shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		if c, _ := v.(*nbt.Compound); c == nil {
			return 0, nil, false
		} else if name, _ := c.String("action"); name != action {
			return 0, nil, false
		}
		return s(v, keep)
	}
}
