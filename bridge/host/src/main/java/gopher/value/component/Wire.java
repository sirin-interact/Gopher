package gopher.value.component;

import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtReader;
import java.nio.BufferUnderflowException;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;

/** Reads the network form of component values. */
public final class Wire {
    private static final int MAX_VARINT_BITS = 35;

    private final ByteBuffer data;

    public Wire(byte[] data) {
        this.data = ByteBuffer.wrap(data);
    }

    void requireEnd() {
        if (data.hasRemaining()) {
            throw new NbtException(data.remaining() + " bytes follow the value");
        }
    }

    int varInt() {
        int value = 0;
        for (int shift = 0; shift < MAX_VARINT_BITS; shift += 7) {
            byte next = data.get();
            value |= (next & 0x7F) << shift;
            if (next >= 0) {
                return value;
            }
        }
        throw new NbtException("a number is too long");
    }

    int count() {
        int count = varInt();
        if (count < 0 || count > data.remaining()) {
            throw new BufferUnderflowException();
        }
        return count;
    }

    int integer() {
        return data.getInt();
    }

    long longInteger() {
        return data.getLong();
    }

    float decimal() {
        return data.getFloat();
    }

    double longDecimal() {
        return data.getDouble();
    }

    boolean flag() {
        return data.get() != 0;
    }

    Object flagValue() {
        return Nbt.flag(flag());
    }

    String string() {
        byte[] text = new byte[count()];
        data.get(text);
        return new String(text, StandardCharsets.UTF_8);
    }

    Object nbt() {
        return NbtReader.network(data);
    }
}
