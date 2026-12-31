package gopher.value.nbt;

import java.util.AbstractList;
import java.util.Arrays;
import java.util.List;
import java.util.function.IntFunction;

/** Kinds of NBT values and what vanilla does with them. */
public final class Nbt {
    public static final int MAX_DEPTH = 512;

    static final int END = 0;
    static final int BYTE = 1;
    static final int SHORT = 2;
    static final int INT = 3;
    static final int LONG = 4;
    static final int FLOAT = 5;
    static final int DOUBLE = 6;
    static final int BYTES = 7;
    static final int STRING = 8;
    static final int LIST = 9;
    static final int COMPOUND = 10;
    static final int INTS = 11;
    static final int LONGS = 12;

    /** The key under which a list of mixed kinds holds an element that is not a compound. */
    private static final String WRAPPED = "";
    private static final Byte TRUE = 1;
    private static final Byte FALSE = 0;

    private Nbt() {}

    public static Byte flag(boolean value) {
        return value ? TRUE : FALSE;
    }

    static int kind(Object value) {
        return switch (value) {
            case String ignored -> STRING;
            case Compound ignored -> COMPOUND;
            case Integer ignored -> INT;
            case Byte ignored -> BYTE;
            case List<?> ignored -> LIST;
            case Float ignored -> FLOAT;
            case Double ignored -> DOUBLE;
            case Long ignored -> LONG;
            case Short ignored -> SHORT;
            case int[] ignored -> INTS;
            case byte[] ignored -> BYTES;
            case long[] ignored -> LONGS;
            case null -> throw new IllegalArgumentException("NBT has no null");
            default -> throw new IllegalArgumentException(value.getClass().getName() + " is no NBT value");
        };
    }

    /** The kind that all elements share, or compound for a mixed list. */
    static int elementKind(List<?> list) {
        int common = END;
        for (int i = 0; i < list.size(); i++) {
            int kind = kind(list.get(i));
            if (common != END && kind != common) {
                return COMPOUND;
            }
            common = kind;
        }
        return common;
    }

    static Compound wrapped(Object element) {
        return element instanceof Compound compound && !isWrapper(compound) ? compound : Compound.of(WRAPPED, element);
    }

    static Object unwrapped(Object element) {
        return element instanceof Compound compound && isWrapper(compound) ? compound.get(WRAPPED) : element;
    }

    private static boolean isWrapper(Compound compound) {
        return compound.size() == 1 && compound.has(WRAPPED);
    }

    /** An array equals a list of the same numbers, because the game reads both alike and the core writes either. */
    public static boolean equal(Object one, Object other) {
        if (one == other) {
            return true;
        }
        if (one instanceof byte[] bytes && other instanceof byte[] others) {
            return Arrays.equals(bytes, others);
        }
        if (one instanceof int[] ints && other instanceof int[] others) {
            return Arrays.equals(ints, others);
        }
        if (one instanceof long[] longs && other instanceof long[] others) {
            return Arrays.equals(longs, others);
        }
        List<Object> elements = elements(one);
        List<Object> others = elements(other);
        return elements == null || others == null ? one != null && one.equals(other) : equal(elements, others);
    }

    private static boolean equal(List<?> list, List<?> others) {
        if (list.size() != others.size()) {
            return false;
        }
        for (int i = 0; i < list.size(); i++) {
            if (!equal(list.get(i), others.get(i))) {
                return false;
            }
        }
        return true;
    }

    public static int hash(Object value) {
        return switch (value) {
            case byte[] bytes -> Arrays.hashCode(bytes);
            case int[] ints -> Arrays.hashCode(ints);
            case long[] longs -> Arrays.hashCode(longs);
            case List<?> list -> {
                int hash = 1;
                for (Object element : list) {
                    hash = 31 * hash + hash(element);
                }
                yield hash;
            }
            default -> value.hashCode();
        };
    }

    /** A list or numeric array as a list, or null for other values. */
    @SuppressWarnings("unchecked")
    public static List<Object> elements(Object value) {
        return switch (value) {
            case List<?> list -> (List<Object>) list;
            case int[] ints -> view(ints.length, i -> ints[i]);
            case byte[] bytes -> view(bytes.length, i -> bytes[i]);
            case long[] longs -> view(longs.length, i -> longs[i]);
            case null, default -> null;
        };
    }

    /** Like elements, but empty for other values. */
    public static List<Object> list(Object value) {
        List<Object> elements = elements(value);
        return elements == null ? List.of() : elements;
    }

    private static List<Object> view(int size, IntFunction<Object> element) {
        return new AbstractList<>() {
            @Override
            public Object get(int index) {
                return element.apply(index);
            }

            @Override
            public int size() {
                return size;
            }
        };
    }
}
