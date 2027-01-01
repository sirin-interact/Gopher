package gopher.nms;

import static gopher.nms.Official.create;
import static gopher.nms.Official.handle;
import static gopher.nms.Official.type;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtWriter;
import java.lang.invoke.MethodHandle;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiConsumer;

/** Turns stored values into the tags of the official server and back, without writing them down in between. */
final class Tags {
    private static final Class<?> TAG = type("nbt.Tag");
    private static final Class<?> COMPOUND = type("nbt.CompoundTag");
    private static final Class<?> LIST = type("nbt.ListTag");
    private static final Class<?> TEXT = type("nbt.StringTag");
    private static final Class<?> NUMBER = type("nbt.NumericTag");
    private static final Class<?> BYTES = type("nbt.ByteArrayTag");
    private static final Class<?> INTS = type("nbt.IntArrayTag");
    private static final Class<?> LONGS = type("nbt.LongArrayTag");
    private static final MethodHandle PUT = handle(COMPOUND, "put", String.class, TAG);
    private static final MethodHandle EACH = handle(COMPOUND, "forEach", BiConsumer.class);
    private static final MethodHandle OF_TEXT = handle(TEXT, "valueOf", String.class);
    private static final MethodHandle OF_BYTE = handle(type("nbt.ByteTag"), "valueOf", byte.class);
    private static final MethodHandle OF_SHORT = handle(type("nbt.ShortTag"), "valueOf", short.class);
    private static final MethodHandle OF_INT = handle(type("nbt.IntTag"), "valueOf", int.class);
    private static final MethodHandle OF_LONG = handle(type("nbt.LongTag"), "valueOf", long.class);
    private static final MethodHandle OF_FLOAT = handle(type("nbt.FloatTag"), "valueOf", float.class);
    private static final MethodHandle OF_DOUBLE = handle(type("nbt.DoubleTag"), "valueOf", double.class);
    private static final MethodHandle TEXT_IN = handle(TEXT, "value");
    private static final MethodHandle NUMBER_IN = handle(NUMBER, "box");
    private static final MethodHandle BYTES_IN = handle(BYTES, "getAsByteArray");
    private static final MethodHandle INTS_IN = handle(INTS, "getAsIntArray");
    private static final MethodHandle LONGS_IN = handle(LONGS, "getAsLongArray");

    private Tags() {}

    static Object toTag(Object value) {
        try {
            return toTag(value, 0);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static Object toTag(Object value, int depth) throws Throwable {
        check(depth);
        return switch (value) {
            case String text -> (Object) OF_TEXT.invokeExact(stored(text));
            case Compound compound -> {
                Object tag = create(COMPOUND);
                for (Map.Entry<String, Object> entry : compound.entries().entrySet()) {
                    Object ignored = (Object) PUT.invokeExact(tag, stored(entry.getKey()), toTag(entry.getValue(), depth + 1));
                }
                yield tag;
            }
            case Integer number -> (Object) OF_INT.invokeExact((int) number);
            case Byte number -> (Object) OF_BYTE.invokeExact((byte) number);
            case List<?> list -> {
                @SuppressWarnings("unchecked")
                List<Object> tag = (List<Object>) create(LIST);
                for (Object element : list) {
                    tag.add(toTag(element, depth + 1));
                }
                yield tag;
            }
            case Float number -> (Object) OF_FLOAT.invokeExact((float) number);
            case Double number -> (Object) OF_DOUBLE.invokeExact((double) number);
            case Long number -> (Object) OF_LONG.invokeExact((long) number);
            case Short number -> (Object) OF_SHORT.invokeExact((short) number);
            case int[] ints -> create(INTS, (Object) ints.clone());
            case byte[] bytes -> create(BYTES, (Object) bytes.clone());
            case long[] longs -> create(LONGS, (Object) longs.clone());
            case null -> throw new IllegalArgumentException("NBT has no null");
            default -> throw new IllegalArgumentException(value.getClass().getName() + " is no NBT value");
        };
    }

    static Object fromTag(Object tag) {
        try {
            return fromTag(tag, 0);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static Object fromTag(Object tag, int depth) throws Throwable {
        check(depth);
        if (TEXT.isInstance(tag)) {
            return loaded((String) TEXT_IN.invokeExact(tag));
        }
        if (COMPOUND.isInstance(tag)) {
            Map<String, Object> entries = new LinkedHashMap<>();
            BiConsumer<String, Object> each = (key, value) -> entries.put(loaded(key), value);
            EACH.invokeExact(tag, each);
            for (Map.Entry<String, Object> entry : entries.entrySet()) {
                entry.setValue(fromTag(entry.getValue(), depth + 1));
            }
            return Compound.owning(entries);
        }
        if (NUMBER.isInstance(tag)) {
            return (Number) NUMBER_IN.invokeExact(tag);
        }
        if (LIST.isInstance(tag)) {
            List<?> elements = (List<?>) tag;
            if (elements.isEmpty()) {
                return List.of();
            }
            List<Object> list = new ArrayList<>(elements.size());
            for (Object element : elements) {
                list.add(fromTag(element, depth + 1));
            }
            return Collections.unmodifiableList(list);
        }
        if (INTS.isInstance(tag)) {
            return ((int[]) INTS_IN.invokeExact(tag)).clone();
        }
        if (BYTES.isInstance(tag)) {
            return ((byte[]) BYTES_IN.invokeExact(tag)).clone();
        }
        if (LONGS.isInstance(tag)) {
            return ((long[]) LONGS_IN.invokeExact(tag)).clone();
        }
        throw new NbtException(tag.getClass().getName() + " has no value");
    }

    private static String stored(String text) {
        if (!NbtWriter.fits(text)) {
            throw new NbtException("a string of " + text.length() + " characters does not fit into NBT");
        }
        return text;
    }

    /** The official server stores nothing in the place of a text that is too long. */
    private static String loaded(String text) {
        return NbtWriter.fits(text) ? text : "";
    }

    private static void check(int depth) {
        if (depth > Nbt.MAX_DEPTH) {
            throw new NbtException("NBT is nested deeper than " + Nbt.MAX_DEPTH);
        }
    }
}
