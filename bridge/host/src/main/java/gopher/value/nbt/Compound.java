package gopher.value.nbt;

import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiConsumer;

/** An immutable NBT compound. Its values are boxed numbers, strings, primitive arrays, lists and other compounds. */
public final class Compound {
    public static final Compound EMPTY = new Compound(Map.of());

    private final Map<String, Object> entries;
    private int hash;

    private Compound(Map<String, Object> entries) {
        this.entries = entries;
    }

    /** Takes over the map, which nobody may change afterwards. */
    public static Compound owning(Map<String, Object> entries) {
        return entries.isEmpty() ? EMPTY : new Compound(entries);
    }

    public static Compound of(String key, Object value) {
        return new Compound(Map.of(key, value));
    }

    public static Builder builder() {
        return new Builder();
    }

    public Object get(String key) {
        return entries.get(key);
    }

    public boolean has(String key) {
        return entries.containsKey(key);
    }

    public int size() {
        return entries.size();
    }

    public boolean isEmpty() {
        return entries.isEmpty();
    }

    /** A read-only view. */
    public Map<String, Object> entries() {
        return Collections.unmodifiableMap(entries);
    }

    public void forEach(BiConsumer<String, Object> action) {
        entries.forEach(action);
    }

    public String string(String key) {
        return get(key) instanceof String text ? text : null;
    }

    public Compound compound(String key) {
        return get(key) instanceof Compound compound ? compound : null;
    }

    /** The elements of a list or a numeric array, empty for everything else. */
    public List<Object> list(String key) {
        List<Object> elements = Nbt.elements(get(key));
        return elements == null ? List.of() : elements;
    }

    public int integer(String key, int absent) {
        return get(key) instanceof Number number ? number.intValue() : absent;
    }

    public long longInteger(String key, long absent) {
        return get(key) instanceof Number number ? number.longValue() : absent;
    }

    public double decimal(String key, double absent) {
        return get(key) instanceof Number number ? number.doubleValue() : absent;
    }

    public boolean flag(String key, boolean absent) {
        return get(key) instanceof Number number ? number.byteValue() != 0 : absent;
    }

    public Compound with(String key, Object value) {
        if (value.equals(entries.get(key))) {
            return this;
        }
        Map<String, Object> copy = new LinkedHashMap<>(entries);
        copy.put(key, value);
        return new Compound(copy);
    }

    public Compound without(String key) {
        if (!entries.containsKey(key)) {
            return this;
        }
        Map<String, Object> copy = new LinkedHashMap<>(entries);
        copy.remove(key);
        return owning(copy);
    }

    @Override
    public boolean equals(Object other) {
        if (this == other) {
            return true;
        }
        if (!(other instanceof Compound compound) || compound.size() != size() || compound.hashCode() != hashCode()) {
            return false;
        }
        for (Map.Entry<String, Object> entry : entries.entrySet()) {
            if (!Nbt.equal(entry.getValue(), compound.get(entry.getKey()))) {
                return false;
            }
        }
        return true;
    }

    @Override
    public int hashCode() {
        if (hash == 0) {
            int sum = 1;
            for (Map.Entry<String, Object> entry : entries.entrySet()) {
                sum += entry.getKey().hashCode() ^ 31 * Nbt.hash(entry.getValue());
            }
            hash = sum;
        }
        return hash;
    }

    @Override
    public String toString() {
        return Snbt.print(this);
    }

    /** Collects entries for a compound. Null values are left out. */
    public static final class Builder {
        private Map<String, Object> entries = new LinkedHashMap<>();

        public Builder put(String key, Object value) {
            if (value != null) {
                entries.put(key, value instanceof Boolean flag ? Nbt.flag(flag) : value);
            }
            return this;
        }

        public Builder putAll(Compound other) {
            entries.putAll(other.entries);
            return this;
        }

        public Compound build() {
            Compound result = owning(entries);
            entries = null;
            return result;
        }
    }
}
