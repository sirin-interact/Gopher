package gopher.relink;

import java.util.AbstractSet;
import java.util.Collection;
import java.util.Iterator;
import java.util.List;
import java.util.Objects;
import java.util.TreeSet;

/** Replaces EnumSet, which cannot be extended, in plugins that keep former enums in one. The factories mirror its own. */
@SuppressWarnings("rawtypes")
public class FormerEnumSet extends AbstractSet<Object> implements Cloneable {
    private final TreeSet<Object> constants = new TreeSet<>(FormerEnums.BY_ORDINAL);
    private final Class<?> type;

    private FormerEnumSet(Class<?> type, Collection<?> constants) {
        this.type = type;
        this.constants.addAll(constants);
    }

    public static FormerEnumSet noneOf(Class type) {
        return new FormerEnumSet(type, List.of());
    }

    public static FormerEnumSet allOf(Class type) {
        return new FormerEnumSet(type, FormerEnums.constants(type));
    }

    public static FormerEnumSet copyOf(FormerEnumSet other) {
        return other.clone();
    }

    public static FormerEnumSet copyOf(Collection other) {
        if (other instanceof FormerEnumSet set) {
            return set.clone();
        }
        if (other.isEmpty()) {
            throw new IllegalArgumentException("Collection is empty");
        }
        return new FormerEnumSet(FormerEnums.getDeclaringClass(other.iterator().next()), other);
    }

    public static FormerEnumSet complementOf(FormerEnumSet other) {
        FormerEnumSet result = allOf(other.type);
        result.constants.removeAll(other.constants);
        return result;
    }

    public static FormerEnumSet range(Object from, Object to) {
        FormerEnumSet result = allOf(FormerEnums.getDeclaringClass(from));
        result.constants.removeIf(constant ->
                FormerEnums.compareTo(constant, from) < 0 || FormerEnums.compareTo(constant, to) > 0);
        return result;
    }

    private static FormerEnumSet containing(List<Object> constants) {
        return new FormerEnumSet(FormerEnums.getDeclaringClass(constants.getFirst()), constants);
    }

    public static FormerEnumSet of(Object a) {
        return containing(List.of(a));
    }

    public static FormerEnumSet of(Object a, Object b) {
        return containing(List.of(a, b));
    }

    public static FormerEnumSet of(Object a, Object b, Object c) {
        return containing(List.of(a, b, c));
    }

    public static FormerEnumSet of(Object a, Object b, Object c, Object d) {
        return containing(List.of(a, b, c, d));
    }

    public static FormerEnumSet of(Object a, Object b, Object c, Object d, Object e) {
        return containing(List.of(a, b, c, d, e));
    }

    public static FormerEnumSet of(Object first, Object[] rest) {
        FormerEnumSet result = of(first);
        result.constants.addAll(List.of(rest));
        return result;
    }

    @Override
    public Iterator<Object> iterator() {
        return constants.iterator();
    }

    @Override
    public int size() {
        return constants.size();
    }

    @Override
    public boolean add(Object constant) {
        return constants.add(Objects.requireNonNull(constant));
    }

    @Override
    public boolean contains(Object constant) {
        return type.isInstance(constant) && constants.contains(constant);
    }

    @Override
    public boolean remove(Object constant) {
        return type.isInstance(constant) && constants.remove(constant);
    }

    @Override
    public void clear() {
        constants.clear();
    }

    @Override
    public FormerEnumSet clone() {
        return new FormerEnumSet(type, constants);
    }
}
