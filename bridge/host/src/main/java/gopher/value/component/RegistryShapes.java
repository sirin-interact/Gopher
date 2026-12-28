package gopher.value.component;

import static gopher.value.component.Shapes.BOOL;
import static gopher.value.component.Shapes.COMPOUND;
import static gopher.value.component.Shapes.FLOAT;
import static gopher.value.component.Shapes.IDENTIFIER;
import static gopher.value.component.Shapes.STRING;
import static gopher.value.component.Shapes.always;
import static gopher.value.component.Shapes.compound;
import static gopher.value.component.Shapes.defaulted;
import static gopher.value.component.Shapes.elements;
import static gopher.value.component.Shapes.list;
import static gopher.value.component.Shapes.number;
import static gopher.value.component.Shapes.optional;
import static gopher.value.component.Shapes.record;
import static gopher.value.component.Shapes.required;
import static gopher.value.component.Shapes.single;
import static gopher.value.component.Shapes.storedOnly;
import static gopher.value.component.Shapes.text;
import static gopher.value.component.Shapes.within;
import static gopher.value.component.Vocabulary.identifier;
import static gopher.value.component.Vocabulary.unexpected;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.Snbt;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;

/** Shapes that name entries of registries, and the larger values that are built from them. */
final class RegistryShapes {
    private static final String TAG = "#";
    private static final String AIR = "minecraft:air";
    private static final int MAX_CONTAINER_SLOTS = 256;
    private static final int MAX_INNER_COUNT = 99;
    private static final Set<String> TEXT_KINDS = Set.of("text", "translate", "keybind", "score", "selector", "nbt",
            "sprite", "player", "object");

    private static final List<String> TEXT_FLAGS =
            List.of("bold", "italic", "underlined", "strikethrough", "obfuscated");

    private static final Shape PROPERTIES = list(record(
            required("name", text(64)), required("value", STRING), optional("signature", text(1024))), 16);
    private static final Shape PROFILE = record(
            optional("id", Shapes.UUID),
            optional("name", text(16)),
            defaulted("properties", PROPERTIES, List.of()),
            optional("texture", IDENTIFIER),
            optional("cape", IDENTIFIER),
            optional("elytra", IDENTIFIER),
            optional("model", Shapes.names("slim", "wide")));

    private final Vocabulary names;
    private final int protocol;
    final Shape text = Shapes.of(RegistryShapes::normaliseText, Wire::nbt);
    final Shape effect = Shapes.of(this::normaliseEffect, this::readEffect);
    final Shape item;
    final Shape container = Shapes.of(this::normaliseContainer, this::readContainer);
    final Shape profile = Shapes.like(PROFILE, RegistryShapes::normaliseProfile, in -> {
        throw new NbtException("the network form is not known");
    });
    final Shape blockPredicate = storedOnly(this::normaliseBlockPredicate);
    private final Map<String, Shape> definitions = new HashMap<>();
    private Map<String, Shape> components = Map.of();

    RegistryShapes(Vocabulary names, int protocol) {
        this.names = names;
        this.protocol = protocol;
        item = Shapes.of(this::normaliseItem, this::readItem);
    }

    /** Items hold components, whose shapes hold items. */
    void components(Map<String, Shape> components) {
        this.components = components;
    }

    /** The form of entries that need no name, or null for registries that only know names. */
    Shape definition(String registry) {
        return definitions.get(registry);
    }

    Shape entry(String registry) {
        return Shapes.of(value -> names.require(registry, value), in -> names.name(registry, in.varInt()));
    }

    /** An entry that up to 1.21.11 could also travel as a bare name. */
    Shape entryOrName(String registry) {
        return orName(entry(registry));
    }

    Shape orName(Shape shape) {
        if (protocol > ComponentShapes.V1_21_11) {
            return shape;
        }
        return Shapes.of(shape::normalise, in -> in.flag() ? shape.read(in) : in.string());
    }

    /** An entry of a registry or a definition of its own. */
    Shape holder(String registry, Shape inline) {
        definitions.put(registry, inline);
        return Shapes.of(
                value -> value instanceof String ? names.require(registry, value) : inline.normalise(value),
                in -> {
                    int id = in.varInt();
                    return id == 0 ? inline.read(in) : names.name(registry, id - 1);
                });
    }

    /** A tag, one entry or a list of entries. */
    Shape set(String registry) {
        return Shapes.of(value -> {
            if (value instanceof String name) {
                return name.startsWith(TAG) ? tag(registry, name.substring(1)) : names.require(registry, name);
            }
            List<Object> entries = new ArrayList<>();
            elements(value).forEach(entry -> entries.add(names.require(registry, entry)));
            return single(entries);
        }, in -> {
            int count = in.varInt() - 1;
            if (count < 0) {
                return TAG + in.string();
            }
            List<Object> entries = new ArrayList<>();
            for (int i = 0; i < count; i++) {
                entries.add(names.name(registry, in.varInt()));
            }
            return single(entries);
        });
    }

    private Object tag(String registry, String name) {
        String tag = identifier(name);
        if (!names.hasTag(registry, tag)) {
            throw new NbtException("registry " + registry + " has no tag " + tag);
        }
        return TAG + tag;
    }

    /** A set that up to 1.21.11 could only be a tag. */
    Shape setOrTag(String registry) {
        Shape set = set(registry);
        return protocol > ComponentShapes.V1_21_11 ? set : Shapes.of(set::normalise, in -> TAG + in.string());
    }

    /** A compound that names its type under the key "id". */
    Shape typed(String registry) {
        return Shapes.of(
                value -> {
                    Compound data = compound(COMPOUND.normalise(value));
                    return data.with("id", within("id", () -> names.require(registry, data.get("id"))));
                },
                in -> {
                    String name = names.name(registry, in.varInt());
                    return compound(in.nbt()).with("id", name);
                });
    }

    /** A string, or a compound with content. Lists become the first text with the others appended. */
    private static Object normaliseText(Object value) {
        List<Object> parts = Nbt.elements(value);
        if (parts != null) {
            return normaliseTexts(parts);
        }
        if (value instanceof String) {
            return value;
        }
        Compound text = compound(value);
        if (text.entries().keySet().stream().noneMatch(TEXT_KINDS::contains)) {
            throw unexpected("text", value);
        }
        if (text.size() == 1 && text.get("text") instanceof String plain) {
            return plain;
        }
        for (String flag : TEXT_FLAGS) {
            if (text.has(flag)) {
                text = text.with(flag, BOOL.normalise(text.get(flag)));
            }
        }
        if (text.has("extra")) {
            List<Object> extra = new ArrayList<>();
            text.list("extra").forEach(part -> extra.add(normaliseText(part)));
            return text.with("extra", List.copyOf(extra));
        }
        return text;
    }

    private static Object normaliseTexts(List<Object> parts) {
        if (parts.isEmpty()) {
            throw new NbtException("a list of texts is empty");
        }
        Object first = normaliseText(parts.getFirst());
        if (parts.size() == 1) {
            return first;
        }
        Compound head = first instanceof String plain ? Compound.of("text", plain) : (Compound) first;
        List<Object> extra = new ArrayList<>(head.list("extra"));
        parts.subList(1, parts.size()).forEach(part -> extra.add(normaliseText(part)));
        return head.with("extra", List.copyOf(extra));
    }

    private Object normaliseEffect(Object value) {
        Compound effect = compound(value);
        String id = (String) within("id", () -> names.require("mob_effect", effect.get("id")));
        return effectDetails(effect).put("id", id).build();
    }

    private static Compound.Builder effectDetails(Compound effect) {
        int amplifier = effect.integer("amplifier", 0) & 0xFF;
        int duration = effect.integer("duration", 0);
        boolean particles = effect.flag("show_particles", true);
        Compound.Builder result = Compound.builder()
                .put("amplifier", amplifier == 0 ? null : (Object) (byte) amplifier)
                .put("duration", duration == 0 ? null : duration)
                .put("ambient", effect.flag("ambient", false) ? true : null)
                .put("show_particles", particles ? null : false)
                .put("show_icon", effect.flag("show_icon", particles));
        Compound hidden = effect.compound("hidden_effect");
        return hidden == null ? result : result.put("hidden_effect", effectDetails(hidden).build());
    }

    private Object readEffect(Wire in) {
        String id = names.name("mob_effect", in.varInt());
        return readEffectDetails(in).with("id", id);
    }

    private static Compound readEffectDetails(Wire in) {
        Compound.Builder effect = Compound.builder()
                .put("amplifier", in.varInt())
                .put("duration", in.varInt())
                .put("ambient", in.flag())
                .put("show_particles", in.flag())
                .put("show_icon", in.flag());
        if (in.flag()) {
            effect.put("hidden_effect", readEffectDetails(in));
        }
        return effectDetails(effect.build()).build();
    }

    private Object normaliseItem(Object value) {
        Compound given = value instanceof String id ? Compound.of("id", id) : compound(value);
        int count = given.has("count") ? number(given.get("count")).intValue() : 1;
        Compound components = given.has("components") ? compound(given.get("components")) : Compound.EMPTY;
        return itemOf(names.require("item", given.get("id")), count, normalisePatch(components));
    }

    /** From 26.1 on a single item is written without its count. */
    private Object itemOf(String id, int count, Compound patch) {
        if (id.equals(AIR) || count < 1) {
            throw new NbtException("an empty stack cannot be part of another value");
        }
        if (count > MAX_INNER_COUNT && protocol > ComponentShapes.V1_21_11) {
            throw new NbtException("a stack inside another value holds at most " + MAX_INNER_COUNT + ", not " + count);
        }
        boolean counted = count != 1 || protocol <= ComponentShapes.V1_21_11;
        return Compound.builder().put("id", id).put("count", counted ? count : null)
                .put("components", patch.isEmpty() ? null : patch).build();
    }

    /** The components of a stack that differ from those of its type. A removed one has the prefix "!". */
    Compound normalisePatch(Compound patch) {
        Compound.Builder result = Compound.builder();
        patch.forEach((key, value) -> {
            if (key.startsWith(ComponentShapes.REMOVED)) {
                String name = names.require(ComponentShapes.REGISTRY, key.substring(1));
                result.put(ComponentShapes.REMOVED + name, Compound.EMPTY);
            } else {
                String name = names.require(ComponentShapes.REGISTRY, key);
                result.put(name, within(name, () -> shape(name).normalise(value)));
            }
        });
        return result.build();
    }

    Shape shape(String component) {
        Shape shape = components.get(component);
        if (shape == null) {
            throw new NbtException("the form of component " + component + " is not known");
        }
        return shape;
    }

    /** Up to 1.21.11 the count comes first, and in a container it is 0 for an empty slot. */
    private boolean countComesFirst() {
        return protocol <= ComponentShapes.V1_21_11;
    }

    private Object readItem(Wire in) {
        int first = in.varInt();
        int second = in.varInt();
        return countComesFirst() ? readPatch(in, second, first) : readPatch(in, first, second);
    }

    private Object readPatch(Wire in, int id, int count) {
        int added = in.count();
        int removed = in.count();
        Compound.Builder patch = Compound.builder();
        for (int i = 0; i < added; i++) {
            String name = names.name(ComponentShapes.REGISTRY, in.varInt());
            patch.put(name, shape(name).read(in));
        }
        for (int i = 0; i < removed; i++) {
            patch.put(ComponentShapes.REMOVED + names.name(ComponentShapes.REGISTRY, in.varInt()), Compound.EMPTY);
        }
        return itemOf(names.name("item", id), count, patch.build());
    }

    /** Ordered by slot. Of several items in one slot the last one stays, as in the game. */
    private Object normaliseContainer(Object value) {
        Map<Integer, Object> slots = new TreeMap<>();
        for (Object element : elements(value)) {
            Compound slot = compound(element);
            int index = slot.integer("slot", -1);
            if (index < 0 || index >= MAX_CONTAINER_SLOTS) {
                throw new NbtException("there is no slot " + slot.get("slot"));
            }
            slots.put(index, Compound.builder().put("slot", index).put("item", item.normalise(slot.get("item"))).build());
        }
        return List.copyOf(slots.values());
    }

    private Object readContainer(Wire in) {
        List<Object> slots = new ArrayList<>();
        int size = in.count();
        for (int index = 0; index < size; index++) {
            Object content = countComesFirst() ? readCounted(in) : in.flag() ? item.read(in) : null;
            if (content != null) {
                slots.add(Compound.builder().put("slot", index).put("item", content).build());
            }
        }
        return List.copyOf(slots);
    }

    private Object readCounted(Wire in) {
        int count = in.varInt();
        return count == 0 ? null : readPatch(in, in.varInt(), count);
    }

    private static Object normaliseProfile(Object value) {
        if (value instanceof String name) {
            return PROFILE.normalise(Compound.of("name", name));
        }
        Compound profile = compound(value);
        Compound byName = profile.compound("properties");
        if (byName == null) {
            return PROFILE.normalise(profile);
        }
        List<Object> properties = new ArrayList<>();
        byName.forEach((name, values) -> elements(values).forEach(text ->
                properties.add(Compound.builder().put("name", name).put("value", text).build())));
        return PROFILE.normalise(profile.with("properties", List.copyOf(properties)));
    }

    private static final Shape STATE_RANGE = record(optional("min", STRING), optional("max", STRING));

    private Object normaliseBlockPredicate(Object value) {
        Compound given = compound(value);
        Compound.Builder result = Compound.builder();
        if (given.has("blocks")) {
            result.put("blocks", within("blocks", () -> set("block").normalise(given.get("blocks"))));
        }
        if (given.has("state")) {
            Compound.Builder state = Compound.builder();
            compound(given.get("state")).forEach((name, wanted) ->
                    state.put(name, wanted instanceof String ? wanted : STATE_RANGE.normalise(wanted)));
            result.put("state", state.build());
        }
        if (given.has("nbt")) {
            result.put("nbt", Snbt.print(COMPOUND.normalise(given.get("nbt"))));
        }
        if (given.compound("components") instanceof Compound components && !components.isEmpty()) {
            result.put("components", normalisePatch(components));
        }
        if (given.compound("predicates") instanceof Compound predicates && !predicates.isEmpty()) {
            result.put("predicates", predicates);
        }
        return result.build();
    }

    /** A name without an entry is a sound of a resource pack. */
    Shape sound() {
        Shape holder = holder("sound_event", record(required("sound_id", IDENTIFIER), optional("range", FLOAT)));
        return Shapes.of(value -> value instanceof String && names.id("sound_event", identifier(value)) < 0
                ? Compound.of("sound_id", identifier(value)) : holder.normalise(value), holder::read);
    }

    /** Text with a second version for players who want bad words filtered. */
    static Shape filterable(Shape content) {
        Shape both = record(required("raw", content), optional("filtered", content));
        return Shapes.of(
                value -> both.normalise(
                        value instanceof Compound compound && compound.has("raw") ? value : Compound.of("raw", value)),
                both::read);
    }

    /** A constant, or the name of a number provider. */
    static Shape resolvable(Shape constant) {
        return Shapes.of(
                value -> value instanceof String ? identifier(value) : constant.normalise(value),
                in -> in.flag() ? constant.read(in) : in.string());
    }

    Shape signText(Shape dye) {
        return record(
                required("messages", Shapes.fixed(text, 4)),
                optional("filtered_messages", Shapes.fixed(text, 4)),
                always("color", dye, "black"),
                always("has_glowing_text", BOOL, false));
    }
}
