package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.game;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInput;
import java.io.DataInputStream;
import java.io.DataOutput;
import java.io.DataOutputStream;
import java.util.Optional;

/** Compounds of the game as the bytes of a file, not compressed. */
final class Nbt {
    private Nbt() {
    }

    static Object read(byte[] bytes) {
        return callStatic(game("nbt.NbtIo"), "read", (DataInput) new DataInputStream(new ByteArrayInputStream(bytes)));
    }

    static byte[] write(Object compound) {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream(1 << 14);
        callStatic(game("nbt.NbtIo"), "write", compound, (DataOutput) new DataOutputStream(bytes));
        return bytes.toByteArray();
    }

    static String string(Object compound, String key) {
        return (String) call(compound, "getStringOr", key, "");
    }

    /** Returns null when there is no compound under that key. */
    static Object compound(Object compound, String key) {
        return ((Optional<?>) call(compound, "getCompound", key)).orElse(null);
    }
}
