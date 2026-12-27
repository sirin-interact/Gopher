package gopher.value.component;

/** What a value looks like on disk, and how its network form in the version pack is read. */
public interface Shape {
    /** The value exactly as the game would write it. Throws an NbtException for what the game would not accept. */
    Object normalise(Object value);

    Object read(Wire in);

    /** What the game assumes for a field that is not there, or null. */
    default Object fallback(String field) {
        return null;
    }

    /** The shape of one field of a record, or null. */
    default Shape field(String name) {
        return null;
    }

    /** The shape of what a list or map contains, or null. */
    default Shape element() {
        return null;
    }

    /** Whether the elements have names instead of an order. */
    default boolean isMap() {
        return false;
    }

    /** The layout of a value whose field "type" decides about it. */
    default Shape layout(String type) {
        return this;
    }
}
