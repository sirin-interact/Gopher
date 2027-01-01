package gopher.value.nbt;

import java.util.Arrays;
import java.util.List;

/** Writes binary NBT. */
public final class NbtWriter {
    private static final int MAX_STRING = 65535;
    private static final ThreadLocal<NbtWriter> NETWORK = ThreadLocal.withInitial(NbtWriter::new);

    private byte[] buffer = new byte[256];
    private int size;

    private NbtWriter() {}

    /** The form used in packets and on the bridge, where the root has no name. */
    public static byte[] network(Object value) {
        NbtWriter writer = NETWORK.get();
        if (writer.size != 0) {
            // Iterating a caller's list may start another write on the same thread.
            writer = new NbtWriter();
        }
        byte[] small = writer.buffer;
        try {
            int kind = Nbt.kind(value);
            writer.writeByte(kind);
            writer.payload(kind, value, 0);
            return Arrays.copyOf(writer.buffer, writer.size);
        } finally {
            writer.size = 0;
            writer.buffer = small;
        }
    }

    /** The form used in files, where the root has an empty name. */
    public static byte[] file(Compound value) {
        NbtWriter writer = new NbtWriter();
        writer.writeByte(Nbt.COMPOUND);
        writer.writeShort(0);
        writer.payload(Nbt.COMPOUND, value, 0);
        return Arrays.copyOf(writer.buffer, writer.size);
    }

    private void payload(int kind, Object value, int depth) {
        if (depth > Nbt.MAX_DEPTH) {
            throw new NbtException("NBT is nested deeper than " + Nbt.MAX_DEPTH);
        }
        switch (kind) {
            case Nbt.BYTE -> writeByte((Byte) value);
            case Nbt.SHORT -> writeShort((Short) value);
            case Nbt.INT -> writeInt((Integer) value);
            case Nbt.LONG -> writeLong((Long) value);
            case Nbt.FLOAT -> writeInt(Float.floatToRawIntBits((Float) value));
            case Nbt.DOUBLE -> writeLong(Double.doubleToRawLongBits((Double) value));
            case Nbt.STRING -> writeString((String) value);
            case Nbt.BYTES -> writeBytes((byte[]) value);
            case Nbt.INTS -> writeInts((int[]) value);
            case Nbt.LONGS -> writeLongs((long[]) value);
            case Nbt.LIST -> writeList((List<?>) value, depth);
            default -> writeCompound((Compound) value, depth);
        }
    }

    private void writeCompound(Compound compound, int depth) {
        compound.forEach((key, value) -> {
            int kind = Nbt.kind(value);
            writeByte(kind);
            writeString(key);
            payload(kind, value, depth + 1);
        });
        writeByte(Nbt.END);
    }

    private void writeList(List<?> list, int depth) {
        int kind = Nbt.elementKind(list);
        writeByte(kind);
        writeInt(list.size());
        for (Object element : list) {
            payload(kind, kind == Nbt.COMPOUND ? Nbt.wrapped(element) : element, depth + 1);
        }
    }

    private void writeBytes(byte[] bytes) {
        writeInt(bytes.length);
        reserve(bytes.length);
        System.arraycopy(bytes, 0, buffer, size, bytes.length);
        size += bytes.length;
    }

    private void writeInts(int[] ints) {
        writeInt(ints.length);
        for (int value : ints) {
            writeInt(value);
        }
    }

    private void writeLongs(long[] longs) {
        writeInt(longs.length);
        for (long value : longs) {
            writeLong(value);
        }
    }

    private void reserve(int bytes) {
        if (buffer.length - size < bytes) {
            buffer = Arrays.copyOf(buffer, Math.max(Math.addExact(size, bytes), size * 2));
        }
    }

    private void writeByte(int value) {
        reserve(1);
        buffer[size++] = (byte) value;
    }

    private void writeShort(int value) {
        writeByte(value >> 8);
        writeByte(value);
    }

    private void writeInt(int value) {
        reserve(4);
        for (int shift = 24; shift >= 0; shift -= 8) {
            buffer[size++] = (byte) (value >> shift);
        }
    }

    private void writeLong(long value) {
        writeInt((int) (value >> 32));
        writeInt((int) value);
    }

    /** Java's modified UTF-8, as the format demands. */
    private void writeString(String text) {
        int length = requireFit(text);
        writeShort(length);
        reserve(length);
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            switch (encodedLength(c)) {
                case 1 -> buffer[size++] = (byte) c;
                case 2 -> {
                    buffer[size++] = (byte) (0xC0 | c >> 6);
                    buffer[size++] = (byte) (0x80 | c & 0x3F);
                }
                default -> {
                    buffer[size++] = (byte) (0xE0 | c >> 12);
                    buffer[size++] = (byte) (0x80 | c >> 6 & 0x3F);
                    buffer[size++] = (byte) (0x80 | c & 0x3F);
                }
            }
        }
    }

    /** Returns the length in bytes. */
    private static int requireFit(String text) {
        int length = encodedLength(text);
        if (length > MAX_STRING) {
            throw new NbtException("a string of " + length + " bytes does not fit into NBT");
        }
        return length;
    }

    /** Whether the format has room for a text. */
    public static boolean fits(String text) {
        return text.length() <= MAX_STRING / 3 || encodedLength(text) <= MAX_STRING;
    }

    private static int encodedLength(String text) {
        int length = 0;
        for (int i = 0; i < text.length(); i++) {
            length += encodedLength(text.charAt(i));
        }
        return length;
    }

    private static int encodedLength(char c) {
        if (c != 0 && c < 0x80) {
            return 1;
        }
        return c < 0x800 ? 2 : 3;
    }
}
