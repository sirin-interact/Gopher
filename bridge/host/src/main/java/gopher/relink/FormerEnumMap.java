package gopher.relink;

import java.util.Collection;
import java.util.EnumMap;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.TreeMap;

/** An EnumMap to the verifier, a map ordered by ordinal inside. */
@SuppressWarnings({"rawtypes", "unchecked"})
public final class FormerEnumMap extends EnumMap {
    private enum Nothing {}

    private final transient TreeMap<Object, Object> entries = new TreeMap<>(FormerEnums.BY_ORDINAL);
    private final transient Class<?> type;

    public FormerEnumMap(Class type) {
        super(Nothing.class);
        this.type = type;
    }

    public FormerEnumMap(EnumMap other) {
        super(Nothing.class);
        type = other instanceof FormerEnumMap former ? former.type : null;
        putAll(other);
    }

    public FormerEnumMap(Map other) {
        super(Nothing.class);
        type = other instanceof FormerEnumMap former ? former.type : null;
        putAll(other);
    }

    Object putConstant(Object key, Object value) {
        return entries.put(Objects.requireNonNull(key), value);
    }

    private boolean fits(Object key) {
        return key != null && (type == null || type.isInstance(key));
    }

    @Override
    public Object put(Enum key, Object value) {
        return putConstant(key, value);
    }

    @Override
    public void putAll(Map other) {
        other.forEach(this::putConstant);
    }

    @Override
    public Object get(Object key) {
        return fits(key) ? entries.get(key) : null;
    }

    @Override
    public boolean containsKey(Object key) {
        return fits(key) && entries.containsKey(key);
    }

    @Override
    public boolean containsValue(Object value) {
        return entries.containsValue(value);
    }

    @Override
    public Object remove(Object key) {
        return fits(key) ? entries.remove(key) : null;
    }

    @Override
    public int size() {
        return entries.size();
    }

    @Override
    public void clear() {
        entries.clear();
    }

    @Override
    public Set keySet() {
        return entries.keySet();
    }

    @Override
    public Collection values() {
        return entries.values();
    }

    @Override
    public Set entrySet() {
        return entries.entrySet();
    }

    @Override
    public FormerEnumMap clone() {
        return new FormerEnumMap((EnumMap) this);
    }

    @Override
    public boolean equals(Object other) {
        return entries.equals(other);
    }

    @Override
    public int hashCode() {
        return entries.hashCode();
    }

    @Override
    public String toString() {
        return entries.toString();
    }
}
