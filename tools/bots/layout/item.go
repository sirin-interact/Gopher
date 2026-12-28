package layout

import (
	"errors"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

var (
	errItem      = errors.New("invalid item")
	errComponent = errors.New("the same component twice")
)

const maxComponents = 256

// Stack is an item as far as a bot looks at it.
type Stack struct {
	Item, Count int32
	Patched     bool // has components that differ from the item's defaults
}

func item(r *Reader) { r.Stack() }

func (r *Reader) Stack() Stack {
	defer r.join(r.words())
	n := r.VarInt()
	if n < 0 {
		r.Fail(errItem)
	}
	if n <= 0 {
		return Stack{}
	}
	return Stack{r.entry(), n, r.patch()}
}

// template is the form of items inside of other things. It cannot be empty.
func template(r *Reader) {
	if r.version.protocol < mc26_1 {
		someItem(r)
		return
	}
	r.entry()
	if r.VarInt() <= 0 {
		r.Fail(errItem)
	}
	r.patch()
}

func someItem(r *Reader) {
	if r.Stack().Count == 0 {
		r.Fail(errItem)
	}
}

func (r *Reader) entry() int32 {
	i := r.id(itemSlot)
	if i == 0 {
		r.Fail(errItem)
	}
	return i
}

func (r *Reader) patch() bool {
	components := r.version.components
	set, removed := r.Len(len(components)), r.Len(len(components))
	var seen [maxComponents / 64]uint64
	for i := range set + removed {
		id := r.id(componentSlot)
		if seen[id/64]&(1<<(id%64)) != 0 {
			r.Fail(errComponent)
		}
		seen[id/64] |= 1 << (id % 64)
		if i < set {
			components[id](r)
		}
		if r.Err() != nil {
			return false
		}
	}
	return set+removed > 0
}

var (
	itemSlot      = slot("item")
	componentSlot = slot("data_component_type")
)

func anyNBT(r *Reader) {
	if r.NBT() == nil {
		r.Fail(errNBT)
	}
}

func compound(r *Reader) {
	if _, ok := r.NBT().(*nbt.Compound); !ok {
		r.Fail(errNBT)
	}
}

func compoundOrNone(r *Reader) {
	switch r.NBT().(type) {
	case nil, *nbt.Compound:
	default:
		r.Fail(errNBT)
	}
}

func consumeEffect(r *Reader) { r.version.consumeEffects[r.id(consumeEffectSlot)](r) }

var consumeEffectSlot = slot("consume_effect_type")

func consumeEffects() *bySlot {
	return &bySlot{registry: "consume_effect_type", cases: map[string]field{
		"apply_effects":     seq(list(effectInstance), float),
		"remove_effects":    set("mob_effect"),
		"clear_all_effects": none,
		"teleport_randomly": seq(float, since(mc26_3, boolean, none)),
		"play_sound":        sound,
	}}
}

var (
	effect         = id("mob_effect")
	effectInstance = seq(effect, effectDetails)
)

func effectDetails(r *Reader) {
	for more := true; more && r.Err() == nil; more = r.Bool() {
		varint(r)
		varint(r)
		boolean(r)
		boolean(r)
		boolean(r)
	}
}

var (
	sound       = holder("sound_event", identifier, opt(float))
	dye         = below(16)
	constantInt = either(int32s, identifier)
	constantNum = either(float, identifier)
	enchantment = list(id("enchantment"), varint)
	jukeboxSong = holder("jukebox_song", sound, text, float, varint)
	trimPattern = holder("trim_pattern", identifier, text, boolean)
	trimMetal   = holder("trim_material", since(mc26_3, identifier, seq(text8, list(identifier, text8))), text)
	horn        = holder("instrument", sound, float, float, since(mc26_3, varint, none), text)
	bannerStyle = holder("banner_pattern", identifier, text8)
	painting    = holder("painting_variant", varint, varint, identifier, opt(text), opt(text))
	property    = seq(str(64), text8, opt(str(1024)))
	animation   = seq(below(3), varint)
	condition   = opt(varint, float, float)
	explosion   = seq(below(5), list(int32s), list(int32s), boolean, boolean)
	signText    = seq(times(4, text), opt(times(4, text)), dye, boolean)
)

var profile = seq(
	either(seq(uuid, str(16), listUpTo(16, property)), seq(opt(str(16)), opt(uuid), listUpTo(16, property))),
	opt(identifier), opt(identifier), opt(identifier), opt(boolean))

// orName is a value that 1.21.11 may replace by its name.
func orName(f field) field { return since(mc26_1, f, either(f, identifier)) }

// orTag is a set that was always a tag in 1.21.11.
func orTag(registry string) field { return since(mc26_1, set(registry), identifier) }

// optSince is a field that became optional.
func optSince(protocol int32, f field) field { return since(protocol, opt(f), f) }

func componentValue(r *Reader) { r.version.components[r.id(componentSlot)](r) }

var blockPredicate = seq(
	opt(set("block")),
	opt(list(text8, either(text8, seq(opt(text8), opt(text8))))),
	opt(anyNBT),
	list(componentValue),
	listUpTo(64, either(id("data_component_predicate_type"), id("data_component_type")), anyNBT))

func components() *bySlot {
	variant := func(name string) field { return id(name) }
	return &bySlot{registry: "data_component_type", cases: map[string]field{
		"custom_data":                compound,
		"max_stack_size":             varint,
		"max_damage":                 varint,
		"damage":                     varint,
		"unbreakable":                none,
		"use_effects":                seq(boolean, boolean, float),
		"custom_name":                text,
		"minimum_attack_charge":      float,
		"damage_type":                orName(id("damage_type")),
		"item_name":                  text,
		"item_model":                 identifier,
		"lore":                       listUpTo(256, text),
		"rarity":                     below(4),
		"enchantments":               enchantment,
		"can_place_on":               list(blockPredicate),
		"can_break":                  list(blockPredicate),
		"attribute_modifiers":        list(id("attribute"), identifier, double, below(3), below(11), choice(none, none, text)),
		"custom_model_data":          seq(list(float), list(boolean), list(text8), list(int32s)),
		"tooltip_display":            seq(since(mc26_4, boolean, none), boolean, list(id("data_component_type"))),
		"repair_cost":                varint,
		"creative_slot_lock":         none,
		"enchantment_glint_override": boolean,
		"intangible_projectile":      compound,
		"food":                       seq(varint, float, boolean),
		"consumable":                 seq(float, below(12), optSince(mc26_4, sound), boolean, list(consumeEffect)),
		"use_remainder":              template,
		"use_cooldown":               seq(float, opt(identifier)),
		"damage_resistant":           orTag("damage_type"),
		"tool":                       seq(list(set("block"), opt(float), opt(boolean)), float, varint, boolean),
		"weapon":                     seq(varint, float),
		"attack_range":               times(6, float),
		"enchantable":                varint,
		"equippable": seq(below(8), optSince(mc26_4, sound), opt(identifier), opt(identifier), opt(set("entity_type")),
			times(5, boolean), optSince(mc26_4, sound)),
		"repairable":       set("item"),
		"glider":           none,
		"tooltip_style":    identifier,
		"death_protection": list(consumeEffect),
		"blocks_attacks": seq(float, float, list(float, opt(set("damage_type")), float, float), times(3, float),
			opt(orTag("damage_type")), opt(sound), opt(sound)),
		"piercing_weapon":             seq(boolean, boolean, opt(sound), opt(sound)),
		"kinetic_weapon":              seq(varint, varint, times(3, condition), float, float, opt(sound), opt(sound)),
		"swing_animation":             animation,
		"attack_animation":            animation,
		"interact_animation":          animation,
		"additional_trade_cost":       varint,
		"block_transformer":           id("block_transformer"),
		"villager_food":               varint,
		"dispense_behavior":           anyNBT,
		"stored_enchantments":         enchantment,
		"dye":                         dye,
		"dyed_color":                  int32s,
		"map_color":                   int32s,
		"map_id":                      varint,
		"map_decorations":             compound,
		"map_post_processing":         below(2),
		"charged_projectiles":         listUpTo(1024, template),
		"bundle_contents":             list(template),
		"potion_contents":             seq(opt(id("potion")), opt(int32s), list(effectInstance), opt(text8)),
		"potion_duration_scale":       float,
		"suspicious_stew_effects":     list(effect, varint),
		"writable_book_content":       listUpTo(100, str(1024), opt(str(1024))),
		"written_book_content":        seq(str(32), opt(str(32)), text8, varint, list(text, opt(text)), boolean),
		"trim":                        seq(trimMetal, trimPattern),
		"debug_stick_state":           compound,
		"entity_data":                 seq(id("entity_type"), compound),
		"bucket_entity_data":          compound,
		"block_entity_data":           seq(id("block_entity_type"), compound),
		"instrument":                  orName(horn),
		"provides_trim_material":      orName(trimMetal),
		"ominous_bottle_amplifier":    below(5),
		"jukebox_playable":            orName(jukeboxSong),
		"provides_banner_patterns":    orTag("banner_pattern"),
		"recipes":                     anyNBT,
		"lodestone_tracker":           seq(opt(identifier, pos), boolean),
		"firework_explosion":          explosion,
		"fireworks":                   seq(varint, listUpTo(256, explosion)),
		"profile":                     profile,
		"note_block_sound":            identifier,
		"banner_patterns":             list(bannerStyle, dye),
		"base_color":                  dye,
		"pot_decorations":             since(mc26_3, times(4, opt(template)), listUpTo(4, id("item"))),
		"container":                   listUpTo(256, since(mc26_1, opt(template), item)),
		"block_state":                 list(text8, text8),
		"bees":                        list(id("entity_type"), compound, varint, varint),
		"sulfur_cube_content":         template,
		"lock":                        compound,
		"container_loot":              compound,
		"break_sound":                 sound,
		"compostable":                 constantInt,
		"cooking_fuel":                seq(constantInt, constantNum),
		"brewing_fuel":                seq(constantInt, constantNum),
		"mob_visibility":              seq(set("entity_type"), float),
		"villager/variant":            variant("villager_type"),
		"wolf/variant":                variant("wolf_variant"),
		"wolf/sound_variant":          variant("wolf_sound_variant"),
		"wolf/collar":                 dye,
		"fox/variant":                 below(2),
		"salmon/size":                 below(3),
		"parrot/variant":              below(5),
		"tropical_fish/pattern":       fishPattern,
		"tropical_fish/base_color":    dye,
		"tropical_fish/pattern_color": dye,
		"mooshroom/variant":           below(2),
		"rabbit/variant":              rabbitVariant,
		"pig/variant":                 variant("pig_variant"),
		"pig/sound_variant":           variant("pig_sound_variant"),
		"cow/variant":                 variant("cow_variant"),
		"cow/sound_variant":           variant("cow_sound_variant"),
		"chicken/variant":             orName(variant("chicken_variant")),
		"chicken/sound_variant":       variant("chicken_sound_variant"),
		"zombie_nautilus/variant":     orName(variant("zombie_nautilus_variant")),
		"frog/variant":                variant("frog_variant"),
		"horse/variant":               below(7),
		"painting/variant":            painting,
		"llama/variant":               below(4),
		"axolotl/variant":             below(5),
		"cat/variant":                 variant("cat_variant"),
		"cat/sound_variant":           variant("cat_sound_variant"),
		"cat/collar":                  dye,
		"sheep/color":                 dye,
		"shulker/color":               dye,
		"provides_pottery_pattern":    id("decorated_pot_pattern"),
		"sign_text_front":             signText,
		"sign_text_back":              signText,
		"waxed":                       none,
		"cushion/color":               dye,
	}}
}

func fishPattern(r *Reader) {
	if v := r.VarInt(); v&0xFF > 1 || v>>8 < 0 || v>>8 > 5 {
		r.Fail(errRange)
	}
}

func rabbitVariant(r *Reader) {
	if v := r.VarInt(); (v < 0 || v > 5) && v != 99 {
		r.Fail(errRange)
	}
}
