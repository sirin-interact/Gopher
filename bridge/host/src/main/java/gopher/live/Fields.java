package gopher.live;

/** Something whose state the core keeps as named NBT values. An empty compound stands for what it does not have. */
public interface Fields {
    Object field(String name);

    void field(String name, Object value);

    // Numbers stand for flags, too. What is no number counts as absent.

    default int integer(String name, int absent) {
        return field(name) instanceof Number number ? number.intValue() : absent;
    }

    default long longInteger(String name, long absent) {
        return field(name) instanceof Number number ? number.longValue() : absent;
    }

    default double decimal(String name, double absent) {
        return field(name) instanceof Number number ? number.doubleValue() : absent;
    }

    default boolean flag(String name, boolean absent) {
        return field(name) instanceof Number number ? number.intValue() != 0 : absent;
    }
}
