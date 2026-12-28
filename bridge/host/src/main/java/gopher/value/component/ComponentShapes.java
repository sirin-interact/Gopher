package gopher.value.component;

import static gopher.value.component.Shapes.BOOL;
import static gopher.value.component.Shapes.COLOR;
import static gopher.value.component.Shapes.COMPOUND;
import static gopher.value.component.Shapes.DOUBLE;
import static gopher.value.component.Shapes.FLOAT;
import static gopher.value.component.Shapes.IDENTIFIER;
import static gopher.value.component.Shapes.INT;
import static gopher.value.component.Shapes.LONG;
import static gopher.value.component.Shapes.NOT_NEGATIVE;
import static gopher.value.component.Shapes.POSITION;
import static gopher.value.component.Shapes.POSITIVE;
import static gopher.value.component.Shapes.STRING;
import static gopher.value.component.Shapes.UNIT;
import static gopher.value.component.Shapes.UNSIGNED_BYTE;
import static gopher.value.component.Shapes.VAR_INT;
import static gopher.value.component.Shapes.always;
import static gopher.value.component.Shapes.atLeast;
import static gopher.value.component.Shapes.between;
import static gopher.value.component.Shapes.coded;
import static gopher.value.component.Shapes.compact;
import static gopher.value.component.Shapes.decimal;
import static gopher.value.component.Shapes.defaulted;
import static gopher.value.component.Shapes.like;
import static gopher.value.component.Shapes.list;
import static gopher.value.component.Shapes.map;
import static gopher.value.component.Shapes.names;
import static gopher.value.component.Shapes.of;
import static gopher.value.component.Shapes.optional;
import static gopher.value.component.Shapes.record;
import static gopher.value.component.Shapes.required;
import static gopher.value.component.Shapes.shorthand;
import static gopher.value.component.Shapes.tagged;
import static gopher.value.component.Shapes.text;

import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** The form of every item component in the running version. */
public final class ComponentShapes {
    /** The registry of component types. */
    public static final String REGISTRY = "data_component_type";
    /** In the components of a stack, the prefix of one that the item type has and the stack has not. */
    public static final String REMOVED = "!";

    static final int V1_21_11 = 774;
    private static final int V26_2 = 776;
    private static final int V26_3 = 777;
    private static final int V26_4 = 779;
    private static final int MAX_LORE = 256;
    private static final int MAX_BOOK_PAGES = 100;
    private static final int MAX_EXPLOSIONS = 256;
    private static final int MAX_PROJECTILES = 1024;
    private static final List<String> POT_SIDES = List.of("back", "left", "right", "front");
    private static final Set<String> TRANSIENT = Set.of("minecraft:creative_slot_lock",
            "minecraft:map_post_processing", "minecraft:additional_trade_cost");

    private final Map<String, Shape> shapes = new HashMap<>();
    private final RegistryShapes registries;
    private final DialogShapes dialogs;
    private final Vocabulary vocabulary;
    private final int protocol;

    public ComponentShapes(Vocabulary vocabulary, int protocol) {
        this.vocabulary = vocabulary;
        this.protocol = protocol;
        registries = new RegistryShapes(vocabulary, protocol);
        registries.components(shapes);
        addGeneral();
        addUse();
        addCombat();
        addContents();
        addBooksAndDecoration();
        addBlocks();
        addVariants();
        dialogs = new DialogShapes(registries);
    }

    public Vocabulary vocabulary() {
        return vocabulary;
    }

    public Shape shape(String component) {
        return registries.shape(component);
    }

    /** The form of a value that takes the place of a registry entry. */
    public Shape definition(String registry) {
        Shape shape = registry.equals("dialog") ? dialogs.dialog() : registries.definition(registry);
        if (shape == null) {
            throw new IllegalArgumentException("entries of registry " + registry + " cannot be made in place");
        }
        return shape;
    }

    public DialogShapes dialogs() {
        return dialogs;
    }

    public Shape item() {
        return registries.item;
    }

    public Shape effect() {
        return registries.effect;
    }

    /** The components of a stack as the game would write them. */
    public Compound normalisePatch(Compound patch) {
        return registries.normalisePatch(patch);
    }

    /** Components that the game never writes to disk. */
    public static boolean isTransient(String component) {
        return TRANSIENT.contains(component);
    }

    /** The disk form of a default component of the version pack. */
    public Object read(String component, byte[] network) {
        Wire in = new Wire(network);
        try {
            Object value = shape(component).read(in);
            in.requireEnd();
            return value;
        } catch (RuntimeException e) {
            throw new NbtException("component " + component + " of the version pack cannot be read: " + e);
        }
    }

    private void add(String name, Shape shape) {
        shapes.put("minecraft:" + name, shape);
    }

    private static Shape dye() {
        return names("white", "orange", "magenta", "light_blue", "yellow", "lime", "pink", "gray", "light_gray",
                "cyan", "purple", "blue", "brown", "green", "red", "black");
    }

    private void addGeneral() {
        Shape text = registries.text;
        Shape enchantments = map(registries.entry("enchantment"), between(1, 255));
        add("custom_data", COMPOUND);
        add("max_stack_size", between(1, 99));
        add("max_damage", atLeast(1));
        add("damage", atLeast(0));
        add("unbreakable", UNIT);
        add("custom_name", text);
        add("item_name", text);
        add("item_model", IDENTIFIER);
        add("lore", list(text, MAX_LORE));
        add("rarity", names("common", "uncommon", "rare", "epic"));
        add("enchantments", enchantments);
        add("stored_enchantments", enchantments);
        add("can_place_on", compact(registries.blockPredicate));
        add("can_break", compact(registries.blockPredicate));
        add("attribute_modifiers", list(record(
                required("type", registries.entry("attribute")),
                required("id", IDENTIFIER),
                required("amount", DOUBLE),
                required("operation", names("add_value", "add_multiplied_base", "add_multiplied_total")),
                defaulted("slot", names("any", "mainhand", "offhand", "hand", "feet", "legs", "chest", "head", "armor",
                        "body", "saddle"), "any"),
                defaulted("display", modifierDisplay(), Compound.of("type", "default")))));
        add("custom_model_data", record(
                defaulted("floats", list(FLOAT), List.of()),
                defaulted("flags", list(BOOL), List.of()),
                defaulted("strings", list(STRING), List.of()),
                defaulted("colors", list(COLOR), List.of())));
        add("tooltip_display", tooltipDisplay());
        add("repair_cost", atLeast(0));
        add("creative_slot_lock", UNIT);
        add("enchantment_glint_override", BOOL);
        add("intangible_projectile", of(value -> Compound.EMPTY, in -> {
            in.nbt();
            return Compound.EMPTY;
        }));
        add("enchantable", record(required("value", atLeast(1))));
        add("repairable", record(required("items", registries.set("item"))));
        add("tooltip_style", IDENTIFIER);
        add("damage_resistant", record(required("types", registries.setOrTag("damage_type"))));
        add("dyed_color", COLOR);
        add("dye", dye());
        add("map_color", INT);
        add("additional_trade_cost", VAR_INT);
    }

    private Shape tooltipDisplay() {
        Shapes.Field hide = defaulted("hide_tooltip", BOOL, false);
        Shape types = list(registries.entry(REGISTRY));
        Shapes.Field hidden = defaulted("hidden_components",
                of(value -> inOrder(types.normalise(value)), in -> inOrder(types.read(in))), List.of());
        return protocol < V26_4 ? record(hide, hidden) : record(defaulted("split_lines", BOOL, true), hide, hidden);
    }

    /** The game keeps these as a set, so lists that only differ in their order are equal. */
    private List<Object> inOrder(Object types) {
        return Shapes.elements(types).stream().distinct()
                .sorted(Comparator.comparingInt(type -> vocabulary.id(REGISTRY, (String) type))).toList();
    }

    private Shape modifierDisplay() {
        Shape kind = names("default", "hidden", "override");
        return of(value -> {
            Compound display = Shapes.compound(value);
            String type = (String) kind.normalise(display.get("type"));
            return displayOf(type, type.equals("override") ? registries.text.normalise(display.get("value")) : null);
        }, in -> {
            String type = (String) kind.read(in);
            return displayOf(type, type.equals("override") ? registries.text.read(in) : null);
        });
    }

    private static Object displayOf(String type, Object text) {
        return Compound.builder().put("type", type).put("value", text).build();
    }

    /** A sound that up to 26.3 always had a value, which was left out when it was the usual one. */
    private Shapes.Field soundWithDefault(String name, String usual) {
        return protocol < V26_4 ? defaulted(name, registries.sound(), usual) : optional(name, registries.sound());
    }

    private Shape consumeEffects() {
        Shape teleport = protocol < V26_3
                ? record(defaulted("diameter", POSITIVE, 16f))
                : record(defaulted("diameter", POSITIVE, 16f), defaulted("directional_particles", BOOL, true));
        return list(tagged(registries.entry("consume_effect_type"), Map.of(
                "minecraft:apply_effects", record(
                        required("effects", list(registries.effect)), defaulted("probability", decimal(0, 1), 1f)),
                "minecraft:remove_effects", record(required("effects", registries.set("mob_effect"))),
                "minecraft:clear_all_effects", record(),
                "minecraft:teleport_randomly", teleport,
                "minecraft:play_sound", record(required("sound", registries.sound())))));
    }

    private void addUse() {
        Shape effects = consumeEffects();
        Shape swing = record(
                defaulted("type", names("none", "whack", "stab"), "whack"),
                defaulted("duration", atLeast(protocol < V26_3 ? 1 : 0), 6));
        add("use_effects", record(
                defaulted("can_sprint", BOOL, false),
                defaulted("interact_vibrations", BOOL, true),
                defaulted("speed_multiplier", decimal(0, 1), 0.2f)));
        add("food", record(
                required("nutrition", atLeast(0)),
                required("saturation", FLOAT),
                defaulted("can_always_eat", BOOL, false)));
        add("consumable", record(
                defaulted("consume_seconds", NOT_NEGATIVE, 1.6f),
                defaulted("animation", names("none", "eat", "drink", "block", "bow", "trident", "crossbow", "spyglass",
                        "toot_horn", "brush", "bundle", "spear"), "eat"),
                soundWithDefault("sound", "minecraft:entity.generic.eat"),
                defaulted("has_consume_particles", BOOL, true),
                defaulted("on_consume_effects", effects, List.of())));
        add("use_remainder", registries.item);
        add("use_cooldown", record(required("seconds", POSITIVE), optional("cooldown_group", IDENTIFIER)));
        add("death_protection", record(defaulted("death_effects", effects, List.of())));
        add("swing_animation", swing);
        add("attack_animation", swing);
        add("interact_animation", swing);
        add("block_transformer", registries.entry("block_transformer"));
        add("villager_food", record(required("nutrition", atLeast(1))));
        add("dispense_behavior", of(registries.entry("dispense_behavior")::normalise, Wire::nbt));
        add("ominous_bottle_amplifier", between(0, 4));
        add("glider", UNIT);
        add("compostable", record(required("layers", RegistryShapes.resolvable(INT))));
        add("cooking_fuel", record(
                required("burn_time", RegistryShapes.resolvable(INT)),
                required("speed_multiplier", RegistryShapes.resolvable(FLOAT))));
        add("brewing_fuel", record(
                required("uses", RegistryShapes.resolvable(INT)),
                required("speed_multiplier", RegistryShapes.resolvable(FLOAT))));
    }

    private void addCombat() {
        Shape sound = registries.sound();
        Shape condition = record(
                required("max_duration_ticks", atLeast(0)),
                defaulted("min_speed", FLOAT, 0f),
                defaulted("min_relative_speed", FLOAT, 0f));
        add("minimum_attack_charge", decimal(0, 1));
        add("damage_type", registries.entryOrName("damage_type"));
        add("tool", record(
                required("rules", list(record(
                        required("blocks", registries.set("block")),
                        optional("speed", POSITIVE),
                        optional("correct_for_drops", BOOL)))),
                defaulted("default_mining_speed", FLOAT, 1f),
                defaulted("damage_per_block", atLeast(0), 1),
                defaulted("can_destroy_blocks_in_creative", BOOL, true)));
        add("weapon", record(
                defaulted("item_damage_per_attack", atLeast(0), 1),
                defaulted("disable_blocking_for_seconds", NOT_NEGATIVE, 0f)));
        Shape reach = decimal(0, 64);
        add("attack_range", record(
                defaulted("min_reach", reach, 0f),
                defaulted("max_reach", reach, 3f),
                defaulted("min_creative_reach", reach, 0f),
                defaulted("max_creative_reach", reach, 5f),
                defaulted("hitbox_margin", decimal(0, 1), 0.3f),
                defaulted("mob_factor", decimal(0, 2), 1f)));
        add("equippable", record(
                required("slot", names("mainhand", "feet", "legs", "chest", "head", "offhand", "body", "saddle")),
                soundWithDefault("equip_sound", "minecraft:item.armor.equip_generic"),
                optional("asset_id", IDENTIFIER),
                optional("camera_overlay", IDENTIFIER),
                optional("allowed_entities", registries.set("entity_type")),
                defaulted("dispensable", BOOL, true),
                defaulted("swappable", BOOL, true),
                defaulted("damage_on_hurt", BOOL, true),
                defaulted("equip_on_interact", BOOL, false),
                defaulted("can_be_sheared", BOOL, false),
                soundWithDefault("shearing_sound", "minecraft:item.shears.snip")));
        add("blocks_attacks", record(
                defaulted("block_delay_seconds", NOT_NEGATIVE, 0f),
                defaulted("disable_cooldown_scale", NOT_NEGATIVE, 1f),
                defaulted("damage_reductions", list(record(
                        defaulted("horizontal_blocking_angle", POSITIVE, 90f),
                        optional("type", registries.set("damage_type")),
                        required("base", FLOAT),
                        required("factor", FLOAT))),
                        List.of(Compound.builder().put("base", 0f).put("factor", 1f).build())),
                defaulted("item_damage", record(
                        required("threshold", NOT_NEGATIVE), required("base", FLOAT), required("factor", FLOAT)),
                        Compound.builder().put("threshold", 1f).put("base", 0f).put("factor", 1f).build()),
                optional("bypassed_by", registries.setOrTag("damage_type")),
                optional("block_sound", sound),
                optional("disabled_sound", sound)));
        add("piercing_weapon", record(
                defaulted("deals_knockback", BOOL, true),
                defaulted("dismounts", BOOL, false),
                optional("sound", sound),
                optional("hit_sound", sound)));
        add("kinetic_weapon", record(
                defaulted("contact_cooldown_ticks", atLeast(0), 10),
                defaulted("delay_ticks", atLeast(0), 0),
                optional("dismount_conditions", condition),
                optional("knockback_conditions", condition),
                optional("damage_conditions", condition),
                defaulted("forward_movement", FLOAT, 0f),
                defaulted("damage_multiplier", FLOAT, 1f),
                optional("sound", sound),
                optional("hit_sound", sound)));
        add("mob_visibility", record(
                required("targeting_entity_types", registries.set("entity_type")),
                required("visibility", decimal(0, 10))));
    }

    private void addContents() {
        add("charged_projectiles", list(registries.item, MAX_PROJECTILES));
        add("bundle_contents", list(registries.item));
        add("container", registries.container);
        add("sulfur_cube_content", registries.item);
        add("potion_contents", shorthand("potion", record(
                optional("potion", registries.entry("potion")),
                optional("custom_color", INT),
                defaulted("custom_effects", list(registries.effect), List.of()),
                optional("custom_name", STRING))));
        add("potion_duration_scale", NOT_NEGATIVE);
        add("suspicious_stew_effects", list(record(
                required("id", registries.entry("mob_effect")), defaulted("duration", VAR_INT, 160))));
        add("entity_data", registries.typed("entity_type"));
        add("bucket_entity_data", COMPOUND);
        add("block_entity_data", registries.typed("block_entity_type"));
        add("bees", list(record(
                required("entity_data", registries.typed("entity_type")),
                required("ticks_in_hive", VAR_INT),
                required("min_ticks_in_hive", VAR_INT))));
        add("container_loot", stored(record(required("loot_table", IDENTIFIER), defaulted("seed", LONG, 0L))));
        add("lock", stored(COMPOUND));
        add("map_id", VAR_INT);
        add("map_decorations", stored(map(STRING, record(
                required("type", registries.entry("map_decoration_type")),
                required("x", DOUBLE),
                required("z", DOUBLE),
                required("rotation", FLOAT)))));
        add("map_post_processing", names("lock", "scale"));
        add("lodestone_tracker", record(
                optional("target", record(required("dimension", IDENTIFIER), required("pos", POSITION))),
                defaulted("tracked", BOOL, true)));
    }

    /** Components whose network form is their disk form. */
    private static Shape stored(Shape shape) {
        return like(shape, shape::normalise, in -> shape.normalise(in.nbt()));
    }

    private void addBooksAndDecoration() {
        Shape explosion = record(
                required("shape", names("small_ball", "large_ball", "star", "creeper", "burst")),
                defaulted("colors", list(INT), List.of()),
                defaulted("fade_colors", list(INT), List.of()),
                defaulted("has_trail", BOOL, false),
                defaulted("has_twinkle", BOOL, false));
        Shape trimMaterial = registries.holder("trim_material", protocol < V26_3
                ? record(required("asset_name", STRING), defaulted("override_armor_assets",
                        map(IDENTIFIER, STRING), Compound.EMPTY), required("description", registries.text))
                : record(required("palette_id", IDENTIFIER), required("description", registries.text)));
        Shape trimPattern = registries.holder("trim_pattern", record(
                required("asset_id", IDENTIFIER),
                required("description", registries.text),
                always("decal", BOOL, false)));
        add("writable_book_content", record(
                defaulted("pages", list(RegistryShapes.filterable(text(1024)), MAX_BOOK_PAGES), List.of())));
        add("written_book_content", record(
                required("title", RegistryShapes.filterable(text(32))),
                required("author", STRING),
                defaulted("generation", between(0, 3), 0),
                defaulted("pages", list(RegistryShapes.filterable(registries.text)), List.of()),
                defaulted("resolved", BOOL, false)));
        add("trim", record(required("material", trimMaterial), required("pattern", trimPattern)));
        add("provides_trim_material", registries.orName(trimMaterial));
        add("instrument", registries.orName(registries.holder("instrument", instrument())));
        add("jukebox_playable", registries.orName(registries.holder("jukebox_song", record(
                required("sound_event", registries.sound()),
                required("description", registries.text),
                required("length_in_seconds", FLOAT),
                required("comparator_output", VAR_INT)))));
        add("provides_banner_patterns", registries.setOrTag("banner_pattern"));
        add("recipes", stored(list(IDENTIFIER)));
        add("firework_explosion", explosion);
        add("fireworks", record(
                defaulted("flight_duration", UNSIGNED_BYTE, (byte) 0),
                defaulted("explosions", list(explosion, MAX_EXPLOSIONS), List.of())));
        add("profile", registries.profile);
        add("note_block_sound", IDENTIFIER);
        add("banner_patterns", list(record(
                required("pattern", registries.holder("banner_pattern", record(
                        required("asset_id", IDENTIFIER), required("translation_key", STRING)))),
                required("color", dye()))));
        add("base_color", dye());
    }

    private Shape instrument() {
        Shapes.Field sound = required("sound_event", registries.sound());
        Shapes.Field duration = required("use_duration", protocol < V26_3 ? POSITIVE : NOT_NEGATIVE);
        Shapes.Field range = required("range", POSITIVE);
        Shapes.Field description = required("description", registries.text);
        return protocol < V26_3
                ? record(sound, duration, range, description)
                : record(sound, duration, range, defaulted("durability_damage", atLeast(0), 0), description);
    }

    private void addBlocks() {
        add("block_state", map(STRING, STRING));
        add("debug_stick_state", stored(map(registries.entry("block"), STRING)));
        add("break_sound", registries.sound());
        add("sign_text_front", registries.signText(dye()));
        add("sign_text_back", registries.signText(dye()));
        add("waxed", UNIT);
        add("provides_pottery_pattern", registries.entry("decorated_pot_pattern"));
        add("pot_decorations", protocol < V26_3 ? potSides() : record(
                optional("back", registries.item),
                optional("left", registries.item),
                optional("right", registries.item),
                optional("front", registries.item)));
    }

    /** Up to 26.2 a list of items in this order. The newer form, which names the sides, is accepted too. */
    private Shape potSides() {
        Shape sides = list(registries.entry("item"), POT_SIDES.size());
        return of(value -> sides.normalise(value instanceof Compound named ? listOf(named) : value), sides::read);
    }

    private static List<Object> listOf(Compound sides) {
        List<Object> items = new ArrayList<>();
        for (String side : POT_SIDES) {
            Object item = sides.get(side) instanceof Compound template ? template.get("id") : sides.get(side);
            items.add(item == null ? "minecraft:brick" : item);
        }
        return items;
    }

    private void addVariants() {
        Shape dye = dye();
        add("villager/variant", registries.entry("villager_type"));
        add("wolf/variant", registries.entry("wolf_variant"));
        add("wolf/sound_variant", registries.entry("wolf_sound_variant"));
        add("wolf/collar", dye);
        add("fox/variant", names("red", "snow"));
        add("salmon/size", names("small", "medium", "large"));
        add("parrot/variant", names("red_blue", "blue", "green", "yellow_blue", "gray"));
        add("tropical_fish/pattern", coded(Map.ofEntries(
                Map.entry("kob", 0), Map.entry("sunstreak", 256), Map.entry("snooper", 512), Map.entry("dasher", 768),
                Map.entry("brinely", 1024), Map.entry("spotty", 1280), Map.entry("flopper", 1),
                Map.entry("stripey", 257), Map.entry("glitter", 513), Map.entry("blockfish", 769),
                Map.entry("betty", 1025), Map.entry("clayfish", 1281))));
        add("tropical_fish/base_color", dye);
        add("tropical_fish/pattern_color", dye);
        add("mooshroom/variant", names("red", "brown"));
        add("rabbit/variant", coded(Map.of("brown", 0, "white", 1, "black", 2, "white_splotched", 3, "gold", 4,
                "salt", 5, "evil", 99)));
        for (String animal : List.of("pig", "cow", "cat")) {
            add(animal + "/variant", registries.entry(animal + "_variant"));
            add(animal + "/sound_variant", registries.entry(animal + "_sound_variant"));
        }
        add("chicken/variant", registries.entryOrName("chicken_variant"));
        add("chicken/sound_variant", registries.entry("chicken_sound_variant"));
        add("zombie_nautilus/variant", registries.entryOrName("zombie_nautilus_variant"));
        add("frog/variant", registries.entry("frog_variant"));
        add("horse/variant", names("white", "creamy", "chestnut", "brown", "black", "gray", "dark_brown"));
        add("painting/variant", registries.holder("painting_variant", record(
                required("width", VAR_INT),
                required("height", VAR_INT),
                required("asset_id", IDENTIFIER),
                optional("title", registries.text),
                optional("author", registries.text))));
        add("llama/variant", names("creamy", "white", "brown", "gray"));
        add("axolotl/variant", names("lucy", "wild", "gold", "cyan", "blue"));
        add("cat/collar", dye);
        add("sheep/color", dye);
        add("shulker/color", dye);
        add("cushion/color", dye);
    }
}
