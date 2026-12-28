package gopher.value.storage;

import gopher.value.data.Forms;
import gopher.value.meta.MetaComponents;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.Snbt;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Pattern;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.configuration.serialization.ConfigurationSerializable;
import org.bukkit.inventory.ItemStack;

/** Conversion between NBT and the plain values that configuration files hold. */
public final class ConfigForms {
    private static final Pattern INTEGER = Pattern.compile("[-+]?\\d+i");
    private static final Pattern TYPED_NUMBER = Pattern.compile("[-+]?[0-9.]+(?:[eE][-+]?\\d+)?[bBsSlLfFdD]");
    private static final Pattern ARRAY = Pattern.compile("\\[[BIL];.*]", Pattern.DOTALL);

    private ConfigForms() {}

    public static Object toConfig(Object value) {
        return switch (value) {
            case Compound compound -> {
                Map<String, Object> map = new LinkedHashMap<>();
                compound.forEach((key, element) -> map.put(key, toConfig(element)));
                yield map;
            }
            case Byte number -> number != 0;
            case String text -> text;
            case Number number -> number;
            default -> Nbt.elements(value).stream().map(ConfigForms::toConfig).toList();
        };
    }

    /** Numbers keep the kind they have in the file. */
    public static Object fromConfig(Object value) {
        return switch (value) {
            case Map<?, ?> map -> fromMap(map);
            case ConfigurationSection section -> fromMap(section.getValues(false));
            case List<?> list -> {
                List<Object> elements = new ArrayList<>();
                list.forEach(element -> elements.add(fromConfig(element)));
                yield List.copyOf(elements);
            }
            case ItemStack stack -> Forms.toStored(stack);
            case ConfigurationSerializable component -> MetaComponents.stored(component);
            case Boolean flag -> Nbt.flag(flag);
            case Number number -> number;
            case null -> throw new NbtException("a value is missing");
            default -> value.toString();
        };
    }

    private static Compound fromMap(Map<?, ?> map) {
        Compound.Builder compound = Compound.builder();
        map.forEach((key, element) -> compound.put(key.toString(), fromConfig(element)));
        return compound.build();
    }

    /** The data of plugins. Older files write it as a tree whose numbers are texts such as 5b, 7i or 1.5d. */
    public static Object fromTypedTree(Object value) {
        return switch (value) {
            case Map<?, ?> map -> {
                Compound.Builder compound = Compound.builder();
                map.forEach((key, element) -> compound.put(key.toString(), fromTypedTree(element)));
                yield compound.build();
            }
            case ConfigurationSection section -> fromTypedTree(section.getValues(false));
            case List<?> list -> {
                List<Object> elements = new ArrayList<>();
                list.forEach(element -> elements.add(fromTypedTree(element)));
                yield List.copyOf(elements);
            }
            case String text when INTEGER.matcher(text).matches() ->
                    Integer.valueOf(text.substring(0, text.length() - 1));
            case String text when TYPED_NUMBER.matcher(text).matches() || ARRAY.matcher(text).matches() ->
                    Snbt.parse(text);
            default -> fromConfig(value);
        };
    }

    /** Text or a tree. */
    public static Compound compound(Object value) {
        return value instanceof String text ? Snbt.parseCompound(text) : (Compound) fromTypedTree(value);
    }
}
