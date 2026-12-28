package gopher.value.nbt;

import java.nio.BufferUnderflowException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Reads binary NBT. Lengths are checked against the data, so a broken length cannot exhaust the heap. */
public final class NbtReader {
    private final ByteBuffer data;

    private NbtReader(ByteBuffer data) {
        this.data = data;
    }

    /** The form used in packets and on the bridge, where the root has no name. */
    public static Object network(byte[] bytes) {
        ByteBuffer data = ByteBuffer.wrap(bytes);
        Object value = network(data);
        requireEnd(data);
        return value;
    }

    /** Leaves the position of the buffer behind the value. */
    public static Object network(ByteBuffer data) {
        return guarded(() -> new NbtReader(data).payload(data.get(), 0));
    }

    /** The form used in files, where the root is a compound with a name. */
    public static Compound file(byte[] bytes) {
        ByteBuffer data = ByteBuffer.wrap(bytes);
        Compound root = guarded(() -> {
            NbtReader reader = new NbtReader(data);
            if (data.get() != Nbt.COMPOUND) {
                throw new NbtException("the root is no compound");
            }
            reader.readString();
            return reader.readCompound(0);
        });
        requireEnd(data);
        return root;
    }

    private interface Reading<T> {
        T read();
    }

    private static <T> T guarded(Reading<T> reading) {
        try {
            return reading.read();
        } catch (BufferUnderflowException e) {
            throw new NbtException("NBT ends too early");
        }
    }

    private static void requireEnd(ByteBuffer data) {
        if (data.hasRemaining()) {
            throw new NbtException(data.remaining() + " bytes follow the NBT value");
        }
    }

    private Object payload(int kind, int depth) {
        if (depth > Nbt.MAX_DEPTH) {
            throw new NbtException("NBT is nested deeper than " + Nbt.MAX_DEPTH);
        }
        return switch (kind) {
            case Nbt.BYTE -> data.get();
            case Nbt.SHORT -> data.getShort();
            case Nbt.INT -> data.getInt();
            case Nbt.LONG -> data.getLong();
            case Nbt.FLOAT -> data.getFloat();
            case Nbt.DOUBLE -> data.getDouble();
            case Nbt.STRING -> readString();
            case Nbt.BYTES -> {
                byte[] bytes = new byte[count(1)];
                data.get(bytes);
                yield bytes;
            }
            case Nbt.INTS -> {
                int[] ints = new int[count(Integer.BYTES)];
                for (int i = 0; i < ints.length; i++) {
                    ints[i] = data.getInt();
                }
                yield ints;
            }
            case Nbt.LONGS -> {
                long[] longs = new long[count(Long.BYTES)];
                for (int i = 0; i < longs.length; i++) {
                    longs[i] = data.getLong();
                }
                yield longs;
            }
            case Nbt.LIST -> readList(depth);
            case Nbt.COMPOUND -> readCompound(depth);
            default -> throw new NbtException("unknown NBT kind " + kind);
        };
    }

    private int count(int bytesPerElement) {
        int count = data.getInt();
        if (count < 0 || count > data.remaining() / bytesPerElement) {
            throw new NbtException("an array of " + count + " elements does not fit into the data");
        }
        return count;
    }

    private List<Object> readList(int depth) {
        int kind = data.get();
        int count = data.getInt();
        if (count <= 0) {
            return List.of();
        }
        if (kind == Nbt.END || count > data.remaining()) {
            throw new NbtException("a list of " + count + " elements does not fit into the data");
        }
        List<Object> list = new ArrayList<>(count);
        for (int i = 0; i < count; i++) {
            Object element = payload(kind, depth + 1);
            list.add(kind == Nbt.COMPOUND ? Nbt.unwrapped(element) : element);
        }
        return Collections.unmodifiableList(list);
    }

    private Compound readCompound(int depth) {
        Map<String, Object> entries = new LinkedHashMap<>();
        for (int kind = data.get(); kind != Nbt.END; kind = data.get()) {
            String key = readString();
            entries.put(key, payload(kind, depth + 1));
        }
        return Compound.owning(entries);
    }

    private String readString() {
        int length = data.getShort() & 0xFFFF;
        if (length > data.remaining()) {
            throw new BufferUnderflowException();
        }
        int end = data.position() + length;
        int plain = data.position();
        while (plain < end && data.get(plain) > 0) {
            plain++;
        }
        if (plain == end && data.hasArray()) {
            String text = new String(data.array(), data.arrayOffset() + data.position(), length,
                    StandardCharsets.ISO_8859_1);
            data.position(end);
            return text;
        }
        char[] text = new char[length];
        int size = 0;
        while (data.position() < end) {
            int first = data.get() & 0xFF;
            if (first < 0x80) {
                text[size++] = (char) first;
            } else if (first >> 5 == 0b110) {
                text[size++] = (char) ((first & 0x1F) << 6 | continuation(end));
            } else if (first >> 4 == 0b1110) {
                text[size++] = (char) ((first & 0x0F) << 12 | continuation(end) << 6 | continuation(end));
            } else {
                throw new NbtException("a string is not valid UTF-8");
            }
        }
        return new String(text, 0, size);
    }

    private int continuation(int end) {
        int next = data.position() < end ? data.get() : 0;
        if ((next & 0xC0) != 0x80) {
            throw new NbtException("a string is not valid UTF-8");
        }
        return next & 0x3F;
    }
}
