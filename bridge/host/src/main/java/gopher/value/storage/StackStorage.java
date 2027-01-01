package gopher.value.storage;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import gopher.boot.pack.Pack;
import gopher.value.Values;
import gopher.value.item.HostStack;
import gopher.value.item.ItemKind;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtJson;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.zip.GZIPInputStream;
import java.util.zip.GZIPOutputStream;
import org.bukkit.inventory.ItemStack;

/** Item stacks in configuration files, in the byte arrays of plugins and as JSON. */
public final class StackStorage {
    private static final String VERSION = "DataVersion";
    private static final String SCHEMA = "schema_version";
    private static final String COMPONENTS = "components";
    private static final String CUSTOM_DATA = "minecraft:custom_data";
    private static final int MAX_BYTES = 64 << 20;

    private StackStorage() {}

    /** Every component is text, so files do not lose the kinds of numbers. */
    public static Map<String, Object> toMap(HostStack stack) {
        Map<String, Object> map = new LinkedHashMap<>();
        map.put(VERSION, Values.current().dataVersion());
        map.put("id", stack.kind().name());
        map.put("count", stack.getAmount());
        Compound patch = stack.storedPatch();
        if (!patch.isEmpty()) {
            Map<String, Object> components = new LinkedHashMap<>();
            patch.forEach((name, value) -> components.put(name, Snbt.print(value)));
            map.put(COMPONENTS, components);
        }
        map.put(SCHEMA, 1);
        return map;
    }

    public static HostStack fromMap(Map<String, Object> map) {
        if (!(map.get("id") instanceof String id)) {
            throw new IllegalArgumentException("a stored item has no id");
        }
        int count = map.get("count") instanceof Number number ? number.intValue() : 1;
        int version = map.get(VERSION) instanceof Number number ? number.intValue() : Values.current().dataVersion();
        return read(id, count, componentsOf(map.get(COMPONENTS)), version);
    }

    /** A map whose values are texts, or a single text. */
    public static Compound componentsOf(Object stored) {
        Compound.Builder components = Compound.builder();
        switch (stored) {
            case String text -> components.putAll(Snbt.parseCompound(text));
            case Map<?, ?> named -> named.forEach((name, value) -> {
                try {
                    components.put(name.toString(),
                            value instanceof String text ? Snbt.parse(text) : ConfigForms.fromConfig(value));
                } catch (NbtException e) {
                    OldComponents.warn("A stored item loses its component " + name + ": " + e.getMessage());
                }
            });
            case null, default -> { }
        }
        return components.build();
    }

    private static HostStack read(String id, int count, Compound components, int version) {
        requireKnown(version);
        ItemKind kind = Values.current().items().byName(OldNames.item(id, version));
        if (kind == null) {
            throw new IllegalArgumentException("there is no item " + id);
        }
        if (kind.isAir() || count <= 0) {
            return Stacks.empty();
        }
        HostStack stack = Stacks.of(kind, count);
        stack.patch(OldComponents.upgrade(components, version));
        return stack;
    }

    private static void requireKnown(int version) {
        if (version > Values.current().dataVersion()) {
            throw new IllegalArgumentException("the item was stored by a newer version of Minecraft (data version "
                    + version + ", this server has " + Values.current().dataVersion() + ")");
        }
    }

    public static byte[] toBytes(ItemStack stack) {
        if (stack == null || stack.isEmpty()) {
            throw new IllegalArgumentException("an empty stack cannot be stored");
        }
        return compress(NbtWriter.file(Stacks.toTemplate(stack).with(VERSION, Values.current().dataVersion())));
    }

    public static HostStack fromBytes(byte[] bytes) {
        return fromTag(NbtReader.file(decompress(bytes)));
    }

    /** The same before it is written. */
    public static HostStack fromTag(Compound stored) {
        int version = stored.integer(VERSION, 0);
        requireKnown(version);
        Compound item = version < OldComponents.FIRST || stored.has("tag") ? fromOldItem(stored) : stored;
        int since = Math.max(version, OldComponents.FIRST);
        return read(item.string("id"), item.integer("count", 1),
                item.compound(COMPONENTS) instanceof Compound components ? components : Compound.EMPTY, since);
    }

    /** An item with a tag as one with components of the first version that had them. */
    static Compound fromOldItem(Compound old) {
        String id = OldNames.item(old.string("id"), 0);
        Compound tag = old.compound("tag");
        return Compound.builder().put("id", id).put("count", old.integer("Count", old.integer("count", 1)))
                .put(COMPONENTS, tag == null ? null : OldTags.toComponents(tag, id)).build();
    }

    /** The components that the tag of an item from before 1.20.5 stands for. */
    public static Compound fromOldTag(Compound tag, String item) {
        return OldTags.toComponents(tag, item);
    }

    public static byte[] compress(byte[] plain) {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (GZIPOutputStream out = new GZIPOutputStream(bytes)) {
            out.write(plain);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        return bytes.toByteArray();
    }

    /** Limits the size, because a few bytes can unpack to gigabytes. */
    public static byte[] decompress(byte[] packed) {
        try (GZIPInputStream in = new GZIPInputStream(new ByteArrayInputStream(packed))) {
            byte[] plain = in.readNBytes(MAX_BYTES);
            if (in.read() >= 0) {
                throw new NbtException("a stored item is larger than " + MAX_BYTES + " bytes");
            }
            return plain;
        } catch (IOException e) {
            throw new NbtException("a stored item cannot be unpacked: " + e.getMessage());
        }
    }

    public static JsonObject toJson(ItemStack stack) {
        if (stack == null || stack.isEmpty()) {
            throw new IllegalArgumentException("an empty stack cannot be stored");
        }
        Compound template = Stacks.toTemplate(stack);
        JsonObject json = NbtJson.toJson(template).getAsJsonObject();
        if (template.compound(COMPONENTS) instanceof Compound components && components.has(CUSTOM_DATA)) {
            json.getAsJsonObject(COMPONENTS).addProperty(CUSTOM_DATA, Snbt.print(components.get(CUSTOM_DATA)));
        }
        json.addProperty(VERSION, Values.current().dataVersion());
        return json;
    }

    public static HostStack fromJson(JsonObject json) {
        JsonElement id = json.get("id");
        if (id == null) {
            throw new IllegalArgumentException("a stored item has no id");
        }
        Compound stored = (Compound) NbtJson.fromJson(json);
        Compound components = stored.compound(COMPONENTS);
        return read(id.getAsString(), stored.integer("count", 1), components == null ? Compound.EMPTY : components,
                stored.integer(VERSION, Values.current().dataVersion()));
    }

    /** Reads what the give command takes: minecraft:stone[custom_name="x",!lore]. */
    public static HostStack parse(String text) {
        int bracket = text.indexOf('[');
        String id = (bracket < 0 ? text : text.substring(0, bracket)).trim();
        ItemKind kind = Values.current().items().byName(Pack.qualified(id));
        if (kind == null) {
            throw new IllegalArgumentException("there is no item " + id);
        }
        HostStack stack = Stacks.of(kind, 1);
        if (bracket >= 0) {
            stack.patch(ComponentText.parse(text, bracket));
        }
        return stack;
    }
}
