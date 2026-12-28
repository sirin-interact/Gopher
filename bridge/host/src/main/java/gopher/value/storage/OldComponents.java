package gopher.value.storage;

import com.google.gson.Gson;
import com.google.gson.JsonElement;
import com.google.gson.JsonParseException;
import com.google.gson.TypeAdapter;
import com.google.gson.stream.JsonReader;
import com.google.gson.stream.JsonToken;
import gopher.value.Values;
import gopher.value.component.ComponentShapes;
import gopher.value.component.Shape;
import gopher.value.data.EnumForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.text.Texts;
import java.io.IOException;
import java.io.StringReader;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.UnaryOperator;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import org.bukkit.DyeColor;
import org.bukkit.entity.Axolotl;

/** Brings components that an older version has stored into the present form. */
public final class OldComponents {
    /** Before this version components did not exist and items had a tag. */
    public static final int FIRST = 3837;
    /** Where the data of a block keeps a single item. */
    static final List<String> HELD_BY_BLOCKS = List.of("RecordItem", "Book", "item");
    private static final int V1_21_2 = 4080;
    private static final int V1_21_4 = 4189;
    private static final int V1_21_5 = 4325;
    private static final int V26_3 = 5023;
    /** The snapshot of 26.4 from which on consumables and equipment have no usual sounds any more. */
    private static final int V26_4 = 5125;
    private static final TypeAdapter<JsonElement> STRICT = new Gson().getAdapter(JsonElement.class);
    private static final String SHOWN = "show_in_tooltip";
    private static final Set<String> WRAPPED_ATTRIBUTES = Set.of("generic.", "player.", "zombie.", "horse.");
    private static final List<String> SMALL_FISH =
            List.of("kob", "sunstreak", "snooper", "dasher", "brinely", "spotty");
    private static final List<String> LARGE_FISH =
            List.of("flopper", "stripey", "glitter", "blockfish", "betty", "clayfish");

    private OldComponents() {}

    static void warn(String message) {
        Values.current().host().logger().warning(message);
    }

    /** The present form of what a stack of that data version had. What cannot be kept is reported and left out. */
    public static Compound upgrade(Compound stored, int version) {
        if (version == Values.current().dataVersion()) {
            try {
                return Values.current().shapes().normalisePatch(stored);
            } catch (NbtException | ClassCastException e) {
                return valid(withItems(qualified(stored), version));
            }
        }
        Compound components = withItems(qualified(stored), version);
        if (version < V1_21_2) {
            components = change(components, "attribute_modifiers", OldComponents::attributes);
            components = split(components, "fire_resistant",
                    value -> Compound.of("minecraft:damage_resistant", Compound.of("types", "#minecraft:is_fire")));
            components = split(components, "food", OldComponents::food);
            components = change(components, "lock", value -> value instanceof String key
                    ? Compound.of("components", Compound.of("minecraft:custom_name", key)) : value);
        }
        if (version < V1_21_4) {
            components = change(components, "custom_model_data", value -> value instanceof Number number
                    ? Compound.of("floats", List.of(number.floatValue())) : value);
            components = change(components, "equippable", value -> rename((Compound) value, "model", "asset_id"));
        }
        if (version < V1_21_5) {
            components = split(components, "bucket_entity_data", OldComponents::animal);
            components = split(components, "entity_data", OldComponents::painting);
            components = texts(withoutTooltipFlags(components));
        }
        if (version < V26_3 && isPresentSince(V26_3)) {
            components = split(components, "swing_animation", value -> Compound.builder()
                    .put("minecraft:attack_animation", value).put("minecraft:interact_animation", value).build());
            components = split(components, "map_color", value -> Compound.EMPTY);
            components = change(components, "pot_decorations", OldComponents::pot);
        }
        if (version < V26_4 && isPresentSince(V26_4)) {
            components = change(components, "consumable", value ->
                    withDefault(value, "sound", "minecraft:entity.generic.eat"));
            components = change(components, "equippable", value -> withDefault(
                    withDefault(value, "equip_sound", "minecraft:item.armor.equip_generic"),
                    "shearing_sound", "minecraft:item.shears.snip"));
        }
        return valid(components);
    }

    private static boolean isPresentSince(int version) {
        return Values.current().dataVersion() >= version;
    }

    /** Components of an unknown version. Those that the game accepts as they are count as present ones. */
    public static Compound upgrade(Compound components) {
        ComponentShapes shapes = Values.current().shapes();
        Compound.Builder result = Compound.builder();
        components.forEach((name, value) -> {
            Compound single = Compound.of(name, value);
            try {
                result.putAll(shapes.normalisePatch(single));
            } catch (NbtException | ClassCastException e) {
                result.putAll(upgrade(single, FIRST));
            }
        });
        return result.build();
    }

    /** Every component that the game would accept. Lists and maps lose only the elements it would refuse. */
    private static Compound valid(Compound components) {
        ComponentShapes shapes = Values.current().shapes();
        Compound.Builder result = Compound.builder();
        components.forEach((name, value) -> {
            try {
                result.putAll(shapes.normalisePatch(Compound.of(name, value)));
            } catch (NbtException | ClassCastException e) {
                Object rest = name.startsWith(ComponentShapes.REMOVED) ? null : validPart(name, value);
                warn("A stored item loses " + (rest == null ? "" : "a part of ") + "its component " + name + ": "
                        + e.getMessage());
                if (rest != null) {
                    result.put(name, rest);
                }
            }
        });
        return result.build();
    }

    private static Object validPart(String name, Object value) {
        ComponentShapes shapes = Values.current().shapes();
        try {
            Shape shape = shapes.shape(name);
            if (shape.element() == null) {
                return null;
            }
            if (shape.isMap()) {
                Compound.Builder rest = Compound.builder();
                ((Compound) value).forEach((key, element) -> {
                    if (isValid(shape, Compound.of(key, element))) {
                        rest.put(key, element);
                    }
                });
                return shape.normalise(rest.build());
            }
            List<Object> elements = Nbt.elements(value);
            return elements == null ? null : shape.normalise(elements.stream()
                    .filter(element -> isValid(shape, List.of(element))).toList());
        } catch (NbtException | ClassCastException e) {
            return null;
        }
    }

    private static boolean isValid(Shape shape, Object value) {
        try {
            shape.normalise(value);
            return true;
        } catch (NbtException | ClassCastException e) {
            return false;
        }
    }

    private static Compound qualified(Compound components) {
        Compound.Builder result = Compound.builder();
        components.forEach((name, value) -> {
            String prefix = name.startsWith(ComponentShapes.REMOVED) ? ComponentShapes.REMOVED : "";
            String key = name.substring(prefix.length());
            result.put(prefix + (key.indexOf(':') < 0 ? "minecraft:" + key : key), value);
        });
        return result.build();
    }

    /** Items inside the item are as old as the item itself. Those that do not exist any more are left out. */
    private static Compound withItems(Compound components, int version) {
        Compound result = components;
        for (String list : List.of("bundle_contents", "charged_projectiles")) {
            result = change(result, list, items -> each(items, item -> present(item, version)));
        }
        result = change(result, "container", slots -> each(slots, slot -> within((Compound) slot, "item", version)));
        result = change(result, "use_remainder", item -> present(item, version));
        result = change(result, "food", food -> {
            Compound changed = within((Compound) food, "using_converts_to", version);
            return changed == null ? ((Compound) food).without("using_converts_to") : changed;
        });
        return change(result, "block_entity_data", data -> {
            Compound block = (Compound) data;
            for (String held : HELD_BY_BLOCKS) {
                if (block.compound(held) instanceof Compound item
                        && present(item, version) instanceof Object upgraded) {
                    block = block.with(held, upgraded);
                }
            }
            return block.get("Items") instanceof List<?> items ? block.with("Items", each(items, element -> {
                Compound slot = (Compound) element;
                return present(slot, version) instanceof Compound item && slot.get("Slot") instanceof Object index
                        ? item.with("Slot", index) : null;
            })) : block;
        });
    }

    private static List<Object> each(Object list, UnaryOperator<Object> change) {
        return Nbt.elements(list).stream().map(change).filter(Objects::nonNull).toList();
    }

    /** The compound with its item in the present form, or null without that item. */
    private static Compound within(Compound holder, String field, int version) {
        Object item = holder.has(field) ? present(holder.get(field), version) : null;
        return item == null ? null : holder.with(field, item);
    }

    private static Object present(Object stored, int version) {
        try {
            Compound item = stored instanceof String id ? Compound.of("id", id) : (Compound) stored;
            Compound.Builder result = Compound.builder().putAll(item)
                    .put("id", OldNames.item(item.string("id"), version));
            if (item.compound("components") instanceof Compound components) {
                result.put("components", upgrade(components, version));
            }
            return Values.current().shapes().item().normalise(result.build());
        } catch (NbtException | ClassCastException e) {
            warn("A stored item loses an item inside it: " + e.getMessage());
            return null;
        }
    }

    /** A value that does not have the expected form stays as it is and is reported later. */
    private static Compound change(Compound components, String name, UnaryOperator<Object> change) {
        return split(components, name, value -> {
            Object changed = change.apply(value);
            return changed == null ? Compound.EMPTY : Compound.of("minecraft:" + name, changed);
        });
    }

    private interface Replacement {
        Compound of(Object value);
    }

    /** Replaces one component by others. */
    private static Compound split(Compound components, String name, Replacement replacement) {
        Object value = components.get("minecraft:" + name);
        if (value == null) {
            return components;
        }
        try {
            Compound parts = replacement.of(value);
            return Compound.builder().putAll(components.without("minecraft:" + name)).putAll(parts).build();
        } catch (RuntimeException e) {
            return components;
        }
    }

    static Compound rename(Compound compound, String from, String to) {
        Object value = compound.get(from);
        return value == null ? compound : compound.without(from).with(to, value);
    }

    private static Object withDefault(Object value, String field, Object usual) {
        return ((Compound) value).has(field) ? value : ((Compound) value).with(field, usual);
    }

    /** What an animal in a bucket looks like moved to components of its own. */
    private static Compound animal(Object value) {
        Compound data = (Compound) value;
        Compound.Builder result = Compound.builder();
        if (data.get("BucketVariantTag") instanceof Number fish) {
            result.putAll(fish(fish.intValue()));
            data = data.without("BucketVariantTag");
        } else if (data.get("Variant") instanceof Number axolotl) {
            Axolotl.Variant[] variants = Axolotl.Variant.values();
            result.put("minecraft:axolotl/variant",
                    EnumForms.stored(variants[Math.clamp(axolotl.intValue(), 0, variants.length - 1)]));
            data = data.without("Variant");
        } else if (data.get("type") instanceof String salmon) {
            result.put("minecraft:salmon/size", salmon);
            data = data.without("type");
        }
        return result.put("minecraft:bucket_entity_data", data.isEmpty() ? null : data).build();
    }

    /** Pattern in the two low bytes, then the colours of body and pattern. */
    public static Compound fish(int variant) {
        int index = variant >> 8 & 0xFF;
        List<String> patterns = (variant & 0xFF) == 1 ? LARGE_FISH : SMALL_FISH;
        boolean known = (variant & 0xFF) <= 1 && index < patterns.size();
        return Compound.builder().put("minecraft:tropical_fish/pattern", known ? patterns.get(index) : "kob")
                .put("minecraft:tropical_fish/base_color", dye(variant >> 16))
                .put("minecraft:tropical_fish/pattern_color", dye(variant >> 24)).build();
    }

    private static String dye(int id) {
        return EnumForms.stored(DyeColor.values()[id & 0xF]);
    }

    private static Compound painting(Object value) {
        Compound data = (Compound) value;
        if (!"minecraft:painting".equals(data.string("id")) || !data.has("variant")) {
            return Compound.of("minecraft:entity_data", data);
        }
        Compound rest = data.without("variant");
        return Compound.builder().put("minecraft:painting/variant", data.get("variant"))
                .put("minecraft:entity_data", rest.size() == 1 ? null : rest).build();
    }

    private static Object attributes(Object value) {
        return mapModifiers(value, modifier -> modifier.string("type") instanceof String type
                ? modifier.with("type", attributeName(type)) : modifier);
    }

    private static Object mapModifiers(Object value, UnaryOperator<Compound> change) {
        Object list = value instanceof Compound wrapper ? wrapper.get("modifiers") : value;
        List<Object> modifiers = new ArrayList<>();
        Nbt.elements(list == null ? List.of() : list).forEach(modifier ->
                modifiers.add(change.apply((Compound) modifier)));
        return value instanceof Compound wrapper ? wrapper.with("modifiers", List.copyOf(modifiers)) : modifiers;
    }

    /** Up to 1.21.1 attributes were called generic.armor or player.block_break_speed. */
    static String attributeName(String name) {
        String path = name.startsWith("minecraft:") ? name.substring("minecraft:".length()) : name;
        for (String prefix : WRAPPED_ATTRIBUTES) {
            if (path.startsWith(prefix)) {
                return "minecraft:" + path.substring(prefix.length());
            }
        }
        return name;
    }

    /** The name of an attribute that a file calls by its constant or by its key. */
    public static String attribute(String name) {
        if (name.indexOf(':') >= 0) {
            return attributeName(name);
        }
        String path = name.toLowerCase(Locale.ROOT);
        for (String prefix : WRAPPED_ATTRIBUTES) {
            String former = prefix.replace('.', '_');
            if (path.startsWith(former)) {
                return "minecraft:" + path.substring(former.length());
            }
        }
        return "minecraft:" + path;
    }

    /** How long eating takes and what it does moved to a component of its own. */
    private static Compound food(Object value) {
        Compound food = (Compound) value;
        Compound.Builder consumable = Compound.builder().put("consume_seconds", food.get("eat_seconds"));
        List<Object> effects = new ArrayList<>();
        for (Object element : food.list("effects")) {
            Compound effect = (Compound) element;
            effects.add(Compound.builder().put("type", "minecraft:apply_effects")
                    .put("effects", List.of(effect.get("effect"))).put("probability", effect.get("probability")).build());
        }
        consumable.put("on_consume_effects", effects.isEmpty() ? null : effects);
        return Compound.builder()
                .put("minecraft:food", food.without("eat_seconds").without("effects").without("using_converts_to"))
                .put("minecraft:consumable", consumable.build())
                .put("minecraft:use_remainder", food.get("using_converts_to")).build();
    }

    /** Until 1.21.4 components decided on their own whether the tooltip shows them. */
    private static Compound withoutTooltipFlags(Compound components) {
        Set<Object> hidden = new LinkedHashSet<>(
                components.compound("minecraft:tooltip_display") instanceof Compound display
                        ? display.list("hidden_components") : List.of());
        Map<String, String> wrappers = Map.of("trim", "", "unbreakable", "", "dyed_color", "rgb",
                "attribute_modifiers", "modifiers", "enchantments", "levels", "stored_enchantments", "levels",
                "jukebox_playable", "song", "can_break", "predicates", "can_place_on", "predicates");
        Compound result = components;
        for (Map.Entry<String, String> wrapper : wrappers.entrySet()) {
            String name = "minecraft:" + wrapper.getKey();
            if (!(components.get(name) instanceof Compound value)) {
                continue;
            }
            if (!value.flag(SHOWN, true)) {
                hidden.add(name);
            }
            Object content = value.get(wrapper.getValue());
            result = result.with(name, content == null ? value.without(SHOWN) : content);
        }
        boolean all = components.has("minecraft:hide_tooltip");
        if (components.has("minecraft:hide_additional_tooltip")) {
            TooltipParts.ADDITIONAL.stream().filter(part -> components.has((String) part)).forEach(hidden::add);
        }
        result = result.without("minecraft:hide_tooltip").without("minecraft:hide_additional_tooltip");
        return !all && hidden.isEmpty() ? result : result.with("minecraft:tooltip_display",
                Compound.builder().put("hide_tooltip", all)
                        .put("hidden_components", hidden.isEmpty() ? null : List.copyOf(hidden)).build());
    }

    /** Until 1.21.4 texts were stored as JSON inside a string. */
    private static Compound texts(Compound components) {
        Compound result = change(components, "custom_name", OldComponents::text);
        result = change(result, "item_name", OldComponents::text);
        result = change(result, "lore", lore -> each(lore, OldComponents::text));
        result = change(result, "entity_data", OldComponents::dataTexts);
        result = change(result, "block_entity_data", OldComponents::dataTexts);
        result = change(result, "bees", bees -> each(bees, bee -> changed((Compound) bee, "entity_data",
                OldComponents::dataTexts)));
        return change(result, "written_book_content", book -> changed((Compound) book, "pages", pages ->
                each(pages, page -> page instanceof Compound both && both.has("raw")
                        ? changed(changed(both, "raw", OldComponents::text), "filtered", OldComponents::text)
                        : text(page))));
    }

    private static Compound changed(Compound compound, String field, UnaryOperator<Object> change) {
        Object value = compound.get(field);
        return value == null ? compound : compound.with(field, change.apply(value));
    }

    /** Names and signs in the data of entities and blocks. */
    private static Compound dataTexts(Object value) {
        Compound data = changed((Compound) value, "CustomName", OldComponents::text);
        for (String side : List.of("front_text", "back_text")) {
            for (String lines : List.of("messages", "filtered_messages")) {
                data = changed(data, side, text -> changed((Compound) text, lines, all ->
                        each(all, OldComponents::text)));
            }
        }
        return data;
    }

    /** Text in any form a file may have it: JSON, or with section signs from before 1.13. */
    public static Object text(Object value) {
        if (!(value instanceof String text)) {
            return value;
        }
        JsonElement json = json(text);
        try {
            if (json != null) {
                return Texts.toNbt(GsonComponentSerializer.gson().deserializeFromTree(json));
            }
        } catch (JsonParseException | IllegalStateException e) {
            // Not every JSON is a text.
        }
        return Texts.toNbt(Texts.fromLegacy(text));
    }

    /** The parser of Gson itself would read the plain text [Sword] as a list. */
    private static JsonElement json(String text) {
        String trimmed = text.trim();
        if (trimmed.isEmpty() || "{[\"".indexOf(trimmed.charAt(0)) < 0) {
            return null;
        }
        JsonReader reader = new JsonReader(new StringReader(trimmed));
        try {
            JsonElement json = STRICT.read(reader);
            return reader.peek() == JsonToken.END_DOCUMENT ? json : null;
        } catch (IOException | JsonParseException e) {
            return null;
        }
    }

    private static Object pot(Object value) {
        List<Object> sides = Nbt.elements(value);
        if (sides == null) {
            return value;
        }
        List<String> names = List.of("back", "left", "right", "front");
        Compound.Builder result = Compound.builder();
        for (int i = 0; i < sides.size(); i++) {
            result.put(names.get(i), Compound.of("id", sides.get(i)));
        }
        return result.build();
    }
}
