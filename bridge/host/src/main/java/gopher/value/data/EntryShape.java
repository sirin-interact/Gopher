package gopher.value.data;

import gopher.value.Values;
import gopher.value.component.Shape;
import gopher.value.component.Wire;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

/** The definition of an entry of a registry. It has to have what all entries of the game have, or clients would refuse it. */
final class EntryShape implements Shape {
    private static final String NAMESPACE = "minecraft:";
    private static final Map<String, EntryShape> KNOWN = new ConcurrentHashMap<>();

    /** What the builders of the API know nothing of, or what they do not ask for. */
    private static final Map<String, Object> DEFAULTS = Map.of("spawn_conditions", List.of(), "tracks", Compound.EMPTY);
    private static final Set<String> OPTIONAL = Set.of("title");
    private static final Map<String, Object> FALLBACKS =
            Map.of("exclusive_set", List.of(), "death_message_type", "default", "effects", "hurt");

    private final String registry;
    private final Set<String> required;

    private EntryShape(String registry) {
        this.registry = registry;
        required = commonFields(registry);
    }

    static EntryShape of(String registry) {
        return KNOWN.computeIfAbsent(registry, EntryShape::new);
    }

    private static Set<String> commonFields(String registry) {
        Set<String> common = null;
        for (String key : Values.current().host().pack().keys(registry)) {
            if (key.startsWith(NAMESPACE)) {
                Set<String> fields = Values.current().host().pack().element(registry, key).keySet();
                if (common == null) {
                    common = new HashSet<>(fields);
                } else {
                    common.retainAll(fields);
                }
            }
        }
        return common == null ? Set.of() : common;
    }

    @Override
    public Object normalise(Object value) {
        Compound entry = (Compound) value;
        for (String field : required) {
            if (entry.has(field) || OPTIONAL.contains(field)) {
                continue;
            }
            Object usual = DEFAULTS.get(field);
            if (usual == null) {
                throw new NbtException("an entry of the registry " + registry + " needs " + field);
            }
            entry = entry.with(field, usual);
        }
        return entry;
    }

    @Override
    public Object read(Wire in) {
        throw new NbtException("the network form is not known");
    }

    @Override
    public Object fallback(String field) {
        return FALLBACKS.get(field);
    }
}
