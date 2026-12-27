package gopher.value.storage;

import com.google.common.base.CaseFormat;
import com.google.gson.JsonObject;
import gopher.value.Values;
import gopher.value.data.Forms;
import gopher.value.item.ItemKind;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.inventory.ItemFlag;

/** Items from before 1.20.5, which had one tag for everything. A damaged part costs the item only that part. */
final class OldTags {
    private static final List<ItemFlag> FLAG_BITS = List.of(ItemFlag.HIDE_ENCHANTS, ItemFlag.HIDE_ATTRIBUTES,
            ItemFlag.HIDE_UNBREAKABLE, ItemFlag.HIDE_DESTROYS, ItemFlag.HIDE_PLACED_ON,
            ItemFlag.HIDE_ADDITIONAL_TOOLTIP, ItemFlag.HIDE_DYE, ItemFlag.HIDE_ARMOR_TRIM);
    private static final int LARGEST_LEVEL = 255;
    private static final int LONGEST_PLAYER_NAME = 16;
    private static final List<String> OPERATIONS = List.of("add_value", "add_multiplied_base", "add_multiplied_total");
    private static final List<String> EXPLOSIONS = List.of("small_ball", "large_ball", "star", "creeper", "burst");
    private static final List<String> ANIMAL_KEYS = List.of("NoAI", "Silent", "NoGravity", "Glowing", "Invulnerable",
            "Health", "Age", "Variant", "HuntingCooldown", "BucketVariantTag");

    private final Map<String, Object> rest;
    private final Compound.Builder components = Compound.builder();
    private final String item;

    private OldTags(Compound tag, String item) {
        rest = new LinkedHashMap<>(tag.entries());
        this.item = item;
    }

    /** The components with the same meaning. What nobody knows becomes custom data, as in the game. */
    static Compound toComponents(Compound tag, String item) {
        OldTags old = new OldTags(tag, item);
        old.convert();
        Compound result = old.components.build();
        return old.rest.isEmpty() ? result
                : result.with("minecraft:custom_data", Compound.owning(new LinkedHashMap<>(old.rest)));
    }

    private Object take(String key) {
        return rest.remove(key);
    }

    private boolean takeFlag(String key) {
        return take(key) instanceof Number flag && flag.byteValue() != 0;
    }

    private void put(String component, Object value) {
        components.put("minecraft:" + component, value);
    }

    private void move(String key, String component) {
        put(component, take(key));
    }

    private void attempt(Runnable conversion) {
        try {
            conversion.run();
        } catch (RuntimeException e) {
            OldComponents.warn("A stored item from before 1.20.5 loses something: " + e.getMessage());
        }
    }

    private void convert() {
        attempt(this::convertDisplay);
        move("Damage", "damage");
        move("RepairCost", "repair_cost");
        move("Trim", "trim");
        put("unbreakable", takeFlag("Unbreakable") ? Compound.EMPTY : null);
        put("custom_model_data", take("CustomModelData") instanceof Number number
                ? Compound.of("floats", List.of(number.floatValue())) : null);
        attempt(this::convertEnchantments);
        attempt(() -> put("attribute_modifiers", modifiers(take("AttributeModifiers"))));
        attempt(() -> put("can_break", predicates(take("CanDestroy"))));
        attempt(() -> put("can_place_on", predicates(take("CanPlaceOn"))));
        attempt(() -> hide(take("HideFlags")));
        attempt(this::convertState);
        attempt(this::convertBlock);
        attempt(this::convertEntity);
        attempt(this::convertSpecial);
    }

    /** Only some items had these keys. On others they belong to a plugin. */
    private void convertSpecial() {
        String name = item.substring(item.indexOf(':') + 1);
        switch (name) {
            case "potion", "splash_potion", "lingering_potion", "tipped_arrow" -> convertPotion();
            case "suspicious_stew" -> convertStew();
            case "written_book" -> convertWrittenBook();
            case "writable_book" -> convertWritableBook();
            case "firework_star" -> put("firework_explosion",
                    take("Explosion") instanceof Compound single ? explosion(single) : null);
            case "firework_rocket" -> convertFireworks();
            case "enchanted_book" -> put("stored_enchantments", enchantments(take("StoredEnchantments")));
            case "crossbow" -> {
                boolean charged = takeFlag("Charged");
                List<Object> projectiles = items(take("ChargedProjectiles"));
                put("charged_projectiles", charged ? projectiles : null);
            }
            case "knowledge_book" -> move("Recipes", "recipes");
            case "goat_horn" -> move("instrument", "instrument");
            case "debug_stick" -> move("DebugProperty", "debug_stick_state");
            case "compass" -> convertCompass();
            default -> {
                if (name.endsWith("bundle")) {
                    put("bundle_contents", items(take("Items")));
                } else if (name.endsWith("_map")) {
                    convertMap();
                } else if (name.endsWith("_bucket")) {
                    convertBucket();
                } else if (name.endsWith("_head") || name.endsWith("_skull")) {
                    convertHead();
                }
            }
        }
    }

    private void convertDisplay() {
        if (take("display") instanceof Compound display) {
            put("custom_name", display.get("Name"));
            put("lore", display.get("Lore"));
            put("dyed_color", display.get("color"));
            put("map_color", display.get("MapColor"));
            if (display.get("LocName") instanceof String key) {
                JsonObject name = new JsonObject();
                name.addProperty("translate", key);
                put("item_name", name.toString());
            }
        }
    }

    /** A list without a valid enchantment was the way to make an item shine. */
    private void convertEnchantments() {
        Compound levels = enchantments(take("Enchantments"));
        if (levels != null && levels.isEmpty()) {
            put("enchantment_glint_override", true);
        } else {
            put("enchantments", levels);
        }
    }

    private static Compound enchantments(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        Compound.Builder levels = Compound.builder();
        for (Object element : elements) {
            Compound enchantment = (Compound) element;
            int level = enchantment.integer("lvl", 0);
            if (level > 0 && enchantment.string("id") instanceof String id) {
                boolean renamed = id.equals("minecraft:sweeping") || id.equals("sweeping");
                levels.put(renamed ? "minecraft:sweeping_edge" : id, Math.min(level, LARGEST_LEVEL));
            }
        }
        return levels.build();
    }

    private static Object modifiers(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        List<Object> modifiers = new ArrayList<>();
        for (Object element : elements) {
            Compound old = (Compound) element;
            String slot = old.string("Slot");
            modifiers.add(Compound.builder()
                    .put("type", OldComponents.attributeName(snake(old.string("AttributeName"))))
                    .put("id", "minecraft:" + idOf(old)).put("amount", old.get("Amount"))
                    .put("operation", OPERATIONS.get(Math.clamp(old.integer("Operation", 0), 0, 2)))
                    .put("slot", slot == null ? "any" : slot).build());
        }
        return modifiers;
    }

    /** Before 1.16 attributes had names like generic.maxHealth. */
    private static String snake(String attribute) {
        return attribute.chars().anyMatch(Character::isUpperCase)
                ? CaseFormat.LOWER_CAMEL.to(CaseFormat.LOWER_UNDERSCORE, attribute) : attribute;
    }

    private static UUID idOf(Compound modifier) {
        if (modifier.get("UUID") instanceof int[] parts && parts.length == 4) {
            return Forms.uuid(parts);
        }
        return modifier.has("UUIDMost")
                ? new UUID(modifier.longInteger("UUIDMost", 0), modifier.longInteger("UUIDLeast", 0))
                : UUID.nameUUIDFromBytes(Snbt.print(modifier).getBytes(StandardCharsets.UTF_8));
    }

    /** Blocks were written as in commands: minecraft:oak_stairs[facing=north]. */
    private static Object predicates(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        List<Object> predicates = new ArrayList<>();
        for (Object element : elements) {
            String text = (String) element;
            int nbt = text.indexOf('{');
            String block = nbt < 0 ? text : text.substring(0, nbt);
            int bracket = block.indexOf('[');
            Compound.Builder state = Compound.builder();
            if (bracket >= 0) {
                for (String pair : block.substring(bracket + 1, block.lastIndexOf(']')).split(",")) {
                    int equals = pair.indexOf('=');
                    if (equals > 0) {
                        state.put(pair.substring(0, equals).trim(), pair.substring(equals + 1).trim());
                    }
                }
            }
            Compound wanted = state.build();
            predicates.add(Compound.builder().put("blocks", bracket < 0 ? block : block.substring(0, bracket))
                    .put("state", wanted.isEmpty() ? null : wanted)
                    .put("nbt", nbt < 0 ? null : text.substring(nbt)).build());
        }
        return predicates.isEmpty() ? null : predicates;
    }

    private void hide(Object flags) {
        List<Object> hidden = new ArrayList<>();
        for (int i = 0; flags instanceof Number bits && i < FLAG_BITS.size(); i++) {
            if ((bits.intValue() >> i & 1) == 0) {
                continue;
            }
            if (FLAG_BITS.get(i) == ItemFlag.HIDE_ADDITIONAL_TOOLTIP) {
                put("hide_additional_tooltip", Compound.EMPTY);
            } else {
                hidden.addAll(TooltipParts.of(FLAG_BITS.get(i)));
            }
        }
        put("tooltip_display", hidden.isEmpty() ? null : Compound.of("hidden_components", hidden));
    }

    /** SkullProfile is where configuration files of Bukkit kept the skin. */
    private void convertHead() {
        Object owner = take("SkullOwner");
        Object stored = take("SkullProfile");
        put("profile", profile(stored == null ? owner : stored));
    }

    private static Object profile(Object owner) {
        if (!(owner instanceof Compound profile)) {
            return owner instanceof String name && !name.isBlank() ? Compound.of("name", name) : null;
        }
        List<Object> properties = new ArrayList<>();
        if (profile.compound("Properties") instanceof Compound byName) {
            byName.forEach((name, values) -> {
                for (Object value : (List<?>) values) {
                    Compound property = (Compound) value;
                    properties.add(Compound.builder().put("name", name).put("value", property.get("Value"))
                            .put("signature", property.get("Signature")).build());
                }
            });
        }
        Object id = profile.get("Id") instanceof String text ? Forms.stored(UUID.fromString(text)) : profile.get("Id");
        String name = profile.string("Name");
        boolean named = name != null && !name.isEmpty() && name.length() <= LONGEST_PLAYER_NAME;
        return Compound.builder().put("id", id).put("name", named ? name : null).put("properties", properties).build();
    }

    private static Object effect(Object stored) {
        Compound old = (Compound) stored;
        return old.has("id") ? old : Compound.builder().put("id", effectName(old.integer("Id", 0)))
                .put("amplifier", old.get("Amplifier")).put("duration", old.get("Duration"))
                .put("ambient", old.get("Ambient")).put("show_particles", old.get("ShowParticles"))
                .put("show_icon", old.get("ShowIcon")).build();
    }

    /** Effects had numbers until 1.20.1. New ones have only ever been added at the end. */
    private static String effectName(int number) {
        return Values.current().shapes().vocabulary().names("mob_effect").get(number - 1);
    }

    private void convertPotion() {
        Object potion = take("Potion");
        Object color = take("CustomPotionColor");
        Object effects = rest.containsKey("custom_potion_effects")
                ? take("custom_potion_effects") : take("CustomPotionEffects");
        if (potion == null && color == null && effects == null) {
            return;
        }
        boolean none = potion instanceof String name && name.endsWith("empty");
        put("potion_contents", Compound.builder().put("potion", none ? null : potion).put("custom_color", color)
                .put("custom_effects", effects instanceof List<?> list
                        ? list.stream().map(OldTags::effect).toList() : null).build());
    }

    private void convertStew() {
        if (take("effects") instanceof List<?> effects) {
            put("suspicious_stew_effects", effects);
        }
        if (take("Effects") instanceof List<?> numbered) {
            put("suspicious_stew_effects", numbered.stream().map(element -> {
                Compound effect = (Compound) element;
                return (Object) Compound.builder().put("id", effectName(effect.integer("EffectId", 0)))
                        .put("duration", effect.get("EffectDuration")).build();
            }).toList());
        }
    }

    private List<Object> pages() {
        List<Object> pages = new ArrayList<>();
        Compound filtered = take("filtered_pages") instanceof Compound known ? known : Compound.EMPTY;
        for (Object page : take("pages") instanceof List<?> list ? list : List.of()) {
            pages.add(Compound.builder().put("raw", page)
                    .put("filtered", filtered.get(Integer.toString(pages.size()))).build());
        }
        return pages;
    }

    private void convertWrittenBook() {
        List<Object> pages = pages();
        Object title = take("title");
        Object author = take("author");
        Object generation = take("generation");
        Object filtered = take("filtered_title");
        boolean resolved = takeFlag("resolved");
        if (title != null || !pages.isEmpty()) {
            put("written_book_content", Compound.builder()
                    .put("title", Compound.builder().put("raw", title == null ? "" : title)
                            .put("filtered", filtered).build())
                    .put("author", author == null ? "" : author).put("generation", generation)
                    .put("pages", pages).put("resolved", resolved).build());
        }
    }

    private void convertWritableBook() {
        List<Object> pages = pages();
        put("writable_book_content", pages.isEmpty() ? null : Compound.of("pages", pages));
    }

    private static Object explosion(Object stored) {
        Compound old = (Compound) stored;
        return Compound.builder().put("shape", EXPLOSIONS.get(Math.clamp(old.integer("Type", 0), 0, 4)))
                .put("colors", old.get("Colors")).put("fade_colors", old.get("FadeColors"))
                .put("has_trail", old.get("Trail")).put("has_twinkle", old.get("Flicker")).build();
    }

    private void convertFireworks() {
        if (take("Fireworks") instanceof Compound fireworks) {
            put("fireworks", Compound.builder().put("flight_duration", fireworks.get("Flight"))
                    .put("explosions", fireworks.list("Explosions").stream().map(OldTags::explosion).toList()).build());
        }
    }

    private static List<Object> items(Object list) {
        if (!(list instanceof List<?> elements)) {
            return null;
        }
        List<Object> items = new ArrayList<>();
        for (Object element : elements) {
            if (element instanceof Compound stack && holdsItem(stack)) {
                items.add(StackStorage.fromOldItem(stack));
            }
        }
        return items;
    }

    private static boolean holdsItem(Compound stack) {
        return stack.string("id") instanceof String id && !id.endsWith(":air") && !id.equals("air");
    }

    private void convertMap() {
        move("map", "map_id");
        if (take("Decorations") instanceof List<?> list) {
            List<String> types = Values.current().shapes().vocabulary().names("map_decoration_type");
            Compound.Builder decorations = Compound.builder();
            for (Object element : list) {
                Compound old = (Compound) element;
                decorations.put(old.string("id"), Compound.builder().put("type", types.get(old.integer("type", 0)))
                        .put("x", old.get("x")).put("z", old.get("z")).put("rotation", old.get("rot")).build());
            }
            put("map_decorations", decorations.build());
        }
    }

    private void convertBucket() {
        Compound.Builder animal = Compound.builder();
        ANIMAL_KEYS.forEach(key -> animal.put(key, take(key)));
        Compound data = animal.build();
        put("bucket_entity_data", data.isEmpty() ? null : data);
    }

    private void convertState() {
        if (take("BlockStateTag") instanceof Compound state) {
            Compound.Builder texts = Compound.builder();
            state.forEach((name, value) -> texts.put(name, switch (value) {
                case String text -> text;
                case Byte flag -> Boolean.toString(flag != 0);
                default -> value.toString();
            }));
            put("block_state", texts.build());
        }
    }

    private ItemKind kind() {
        return Values.current().items().byName(item);
    }

    /** Data without the name of its type is of the type that the item makes. */
    private void convertEntity() {
        if (take("EntityTag") instanceof Compound entity) {
            String type = kind() == null ? null : kind().entity();
            boolean sameName = Values.current().shapes().vocabulary().id("entity_type", item) >= 0;
            putTyped("EntityTag", "entity_data", entity, type == null && sameName ? item : type);
        }
    }

    private void putTyped(String key, String component, Compound data, String usualType) {
        if (data.has("id") || usualType != null) {
            put(component, data.has("id") ? data : data.with("id", usualType));
        } else {
            rest.put(key, data);
        }
    }

    private void convertBlock() {
        if (!(take("BlockEntityTag") instanceof Compound block)) {
            return;
        }
        Map<String, Object> left = new LinkedHashMap<>(block.entries());
        if (left.remove("Items") instanceof List<?> stacks) {
            put("container", slots(stacks));
        }
        if (left.remove("Base") instanceof Number base) {
            put("base_color", OldColors.byId(base.intValue()));
        }
        if (left.remove("Patterns") instanceof List<?> patterns) {
            put("banner_patterns", OldColors.patterns(patterns));
        }
        if (left.remove("Bees") instanceof List<?> bees) {
            put("bees", bees.stream().map(OldTags::bee).toList());
        }
        if (left.remove("LootTable") instanceof String table) {
            put("container_loot", Compound.builder().put("loot_table", table)
                    .put("seed", left.remove("LootTableSeed")).build());
        }
        Object key = left.remove("Lock");
        put("lock", "".equals(key) ? null : key);
        put("pot_decorations", left.remove("sherds"));
        put("note_block_sound", left.remove("note_block_sound"));
        for (String held : OldComponents.HELD_BY_BLOCKS) {
            if (left.get(held) instanceof Compound stack && holdsItem(stack)) {
                left.put(held, StackStorage.fromOldItem(stack));
            }
        }
        if (left.size() > (left.containsKey("id") ? 1 : 0)) {
            putTyped("BlockEntityTag", "block_entity_data", Compound.owning(left),
                    kind() == null ? null : kind().blockEntity());
        }
    }

    private static List<Object> slots(List<?> stacks) {
        List<Object> slots = new ArrayList<>();
        for (Object element : stacks) {
            if (element instanceof Compound stack && holdsItem(stack)) {
                slots.add(Compound.builder().put("slot", stack.integer("Slot", 0) & 0xFF)
                        .put("item", StackStorage.fromOldItem(stack)).build());
            }
        }
        return slots;
    }

    private static Object bee(Object stored) {
        Compound old = (Compound) stored;
        return Compound.builder().put("entity_data", old.get("EntityData"))
                .put("ticks_in_hive", old.integer("TicksInHive", 0))
                .put("min_ticks_in_hive", old.integer("MinOccupationTicks", 0)).build();
    }

    private void convertCompass() {
        if (!rest.containsKey("LodestonePos") && !rest.containsKey("LodestoneDimension")) {
            return;
        }
        Object position = take("LodestonePos");
        Object dimension = take("LodestoneDimension");
        Object tracked = take("LodestoneTracked");
        Compound target = position instanceof Compound at && dimension != null
                ? Compound.builder().put("dimension", dimension).put("pos", new int[] {at.integer("X", 0),
                        at.integer("Y", 0), at.integer("Z", 0)}).build() : null;
        put("lodestone_tracker", Compound.builder().put("target", target).put("tracked", tracked).build());
    }
}
