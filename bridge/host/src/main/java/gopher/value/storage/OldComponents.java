package gopher.value.storage;

import com.google.gson.JsonParseException;
import com.google.gson.JsonParser;
import gopher.value.Values;
import gopher.value.component.ComponentShapes;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.function.UnaryOperator;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;

/** Brings components that an older version has stored into the present form. */
public final class OldComponents {
    /** Before this version components did not exist and items had a tag. */
    public static final int FIRST = 3837;
    private static final int V1_21_2 = 4080;
    private static final int V1_21_4 = 4189;
    private static final int V1_21_5 = 4325;
    private static final int V26_3 = 5023;
    private static final String SHOWN = "show_in_tooltip";
    private static final Set<String> WRAPPED_ATTRIBUTES = Set.of("generic.", "player.", "zombie.", "horse.");

    private OldComponents() {}

    /** The present form of what a stack of that data version had. What cannot be kept is reported and left out. */
    public static Compound upgrade(Compound stored, int version) {
        Compound components = qualified(stored);
        if (version < V1_21_2) {
            components = change(components, "attribute_modifiers", OldComponents::attributes);
            components = split(components, "fire_resistant",
                    value -> Compound.of("minecraft:damage_resistant", Compound.of("types", "#minecraft:is_fire")));
            components = split(components, "food", OldComponents::food);
        }
        if (version < V1_21_4) {
            components = change(components, "custom_model_data", value -> value instanceof Number number
                    ? Compound.of("floats", List.of(number.floatValue())) : value);
            components = change(components, "equippable", value -> rename((Compound) value, "model", "asset_id"));
        }
        if (version < V1_21_5) {
            components = texts(withoutTooltipFlags(components));
        }
        if (version < V26_3 && isPresentSince(V26_3)) {
            components = split(components, "swing_animation", value -> Compound.builder()
                    .put("minecraft:attack_animation", value).put("minecraft:interact_animation", value).build());
            components = split(components, "map_color", value -> Compound.EMPTY);
            components = change(components, "pot_decorations", OldComponents::pot);
        }
        return lenient(components);
    }

    private static boolean isPresentSince(int version) {
        return Values.current().dataVersion() >= version;
    }

    /** Every component that the game would accept. */
    public static Compound lenient(Compound components) {
        ComponentShapes shapes = Values.current().shapes();
        Compound.Builder result = Compound.builder();
        components.forEach((name, value) -> {
            try {
                result.putAll(shapes.normalisePatch(Compound.of(name, value)));
            } catch (NbtException | ClassCastException e) {
                Values.current().host().logger().warning("A stored item loses its component " + name + ": "
                        + e.getMessage());
            }
        });
        return result.build();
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

    private static Compound change(Compound components, String name, UnaryOperator<Object> change) {
        Object value = components.get("minecraft:" + name);
        return value == null ? components : components.with("minecraft:" + name, change.apply(value));
    }

    private interface Replacement {
        Compound of(Object value);
    }

    /** Replaces one component by others. */
    private static Compound split(Compound components, String name, Replacement replacement) {
        Object value = components.get("minecraft:" + name);
        return value == null ? components : Compound.builder().putAll(components.without("minecraft:" + name))
                .putAll(replacement.of(value)).build();
    }

    static Compound rename(Compound compound, String from, String to) {
        Object value = compound.get(from);
        return value == null ? compound : compound.without(from).with(to, value);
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
        result = change(result, "lore", lore -> Nbt.elements(lore).stream().map(OldComponents::text).toList());
        return change(result, "written_book_content", book -> {
            List<Object> pages = new ArrayList<>();
            ((Compound) book).list("pages").forEach(page -> pages.add(page instanceof Compound both && both.has("raw")
                    ? both.with("raw", text(both.get("raw"))) : text(page)));
            return ((Compound) book).with("pages", List.copyOf(pages));
        });
    }

    /** Text in any form a file may have it: JSON, or with section signs from before 1.13. */
    public static Object text(Object value) {
        if (!(value instanceof String text)) {
            return value;
        }
        String trimmed = text.trim();
        if (!trimmed.isEmpty() && "{[\"".indexOf(trimmed.charAt(0)) >= 0) {
            try {
                return Texts.toNbt(GsonComponentSerializer.gson().deserializeFromTree(JsonParser.parseString(trimmed)));
            } catch (JsonParseException | IllegalStateException e) {
                return Texts.toNbt(Texts.fromLegacy(text));
            }
        }
        return Texts.toNbt(Texts.fromLegacy(text));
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
