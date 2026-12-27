package gopher.value.registry;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonPrimitive;
import gopher.boot.pack.PackTables;
import gopher.boot.registry.Element;
import gopher.value.Values;
import gopher.value.data.Elements;
import gopher.value.data.Forms;
import gopher.value.nbt.NbtJson;
import gopher.value.text.Texts;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.set.RegistryKeySet;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.text.Component;
import org.bukkit.Keyed;
import org.bukkit.Sound;

/** Reads what datapacks and the version pack say about entries of registries. */
final class Definitions {
    private Definitions() {}

    static JsonObject of(Object element) {
        return Elements.definition(element);
    }

    static int integer(Object element, String field, int absent) {
        JsonElement value = of(element).get(field);
        return value == null ? absent : value.getAsInt();
    }

    static float decimal(Object element, String field) {
        JsonElement value = of(element).get(field);
        return value == null ? 0 : value.getAsFloat();
    }

    static String string(Object element, String field, String absent) {
        JsonElement value = of(element).get(field);
        return value == null || !value.isJsonPrimitive() ? absent : value.getAsString();
    }

    static Component text(Object element, String field) {
        JsonElement value = of(element).get(field);
        return value == null ? null : Texts.fromNbt(NbtJson.fromJson(value));
    }

    /** The key of a text that the client translates. */
    static String translation(Object element, String field) {
        return of(element).get(field) instanceof JsonObject text && text.has("translate")
                ? text.get("translate").getAsString() : "";
    }

    static Sound sound(Object element, String field) {
        JsonElement value = of(element).get(field);
        return value == null ? null : Elements.require(Sound.class, NbtJson.fromJson(value));
    }

    static <T extends Keyed> RegistryKeySet<T> set(Object element, String field, RegistryKey<T> registry) {
        JsonElement value = of(element).get(field);
        return Forms.toKeySet(registry, value == null ? List.of() : NbtJson.fromJson(value));
    }

    /** Whether a set of entries has this one, without making the objects of the API for all of them. */
    static boolean contains(Object element, String field, RegistryKey<?> registry, String name) {
        return switch (of(element).get(field)) {
            case JsonArray names -> names.asList().stream().anyMatch(entry -> full(entry.getAsString()).equals(name));
            case JsonPrimitive text when text.getAsString().startsWith("#") -> Values.current().host().pack()
                    .tags(registry.key().value()).getOrDefault(full(text.getAsString().substring(1)), Set.of())
                    .contains(name);
            case JsonPrimitive text -> full(text.getAsString()).equals(name);
            case null, default -> false;
        };
    }

    /** Datapacks may leave out the usual namespace. */
    private static String full(String name) {
        return name.indexOf(':') < 0 ? "minecraft:" + name : name;
    }

    static boolean isTagged(Object element, String... tags) {
        Element entry = Element.of(element);
        for (String tag : tags) {
            Set<String> members = Values.current().host().pack().tags(entry.registry()).get("minecraft:" + tag);
            if (members != null && members.contains(entry.key().toString())) {
                return true;
            }
        }
        return false;
    }

    static List<String> strings(Object element, String field) {
        return of(element).get(field) instanceof JsonArray array
                ? array.asList().stream().map(JsonElement::getAsString).toList() : List.of();
    }

    /** The row of a table that has one for every entry, or -1. */
    static int row(PackTables.Table table, Object element) {
        int id = Element.of(element).id();
        return id >= 0 && id < table.rows() ? id : -1;
    }

    static PackTables.Table table(String name) {
        return Values.current().host().pack().tables().table(name);
    }
}
