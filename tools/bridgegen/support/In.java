package gopher.gen;

import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.UUID;
import java.util.function.Function;

/** Reads a message that was copied out of the ring. */
public final class In {
    private static final VarHandle SHORT = MethodHandles.byteArrayViewVarHandle(short[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle INT = MethodHandles.byteArrayViewVarHandle(int[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle LONG = MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle BIG = MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.BIG_ENDIAN);

    private static final int INITIAL = 256;
    private static final int KEPT = 1 << 20;

    private byte[] b = new byte[INITIAL];
    private int at;
    private int end;

    /** Forgets the old message, and its memory when it was large. */
    public void reset() {
        if (b.length > KEPT) {
            b = new byte[INITIAL];
        }
        at = 0;
        end = 0;
    }

    /** Appends a fragment. */
    public void add(MemorySegment from, long offset, int n) {
        if (n > b.length - end) {
            b = Arrays.copyOf(b, Math.max(2 * b.length, end + n));
        }
        MemorySegment.copy(from, ValueLayout.JAVA_BYTE, offset, b, end, n);
        end += n;
    }

    /** Fails when the message is longer than what was read. */
    public void end() {
        if (at != end) {
            throw new IllegalStateException("message has " + (end - at) + " unread bytes");
        }
    }

    public int remaining() {
        return end - at;
    }

    private int take(int n) {
        if (n < 0 || n > end - at) {
            throw new IllegalStateException("message is too short");
        }
        int p = at;
        at += n;
        return p;
    }

    public boolean bool() {
        return u8() != 0;
    }

    public int u8() {
        return b[take(1)] & 0xff;
    }

    public byte i8() {
        return b[take(1)];
    }

    public int u16() {
        return i16() & 0xffff;
    }

    public short i16() {
        return (short) SHORT.get(b, take(2));
    }

    public int i32() {
        return (int) INT.get(b, take(4));
    }

    public long i64() {
        return (long) LONG.get(b, take(8));
    }

    public float f32() {
        return Float.intBitsToFloat(i32());
    }

    public double f64() {
        return Double.longBitsToDouble(i64());
    }

    public byte[] bytes() {
        int n = i32();
        int p = take(n);
        return Arrays.copyOfRange(b, p, p + n);
    }

    public String str() {
        int n = i32();
        return new String(b, take(n), n, StandardCharsets.UTF_8);
    }

    public UUID uuid() {
        return new UUID((long) BIG.get(b, take(8)), (long) BIG.get(b, take(8)));
    }

    public Item item() {
        return new Item(i32(), i32(), bytes());
    }

    public Pos pos() {
        return new Pos(i32(), i32(), i32());
    }

    public Vec vec() {
        return new Vec(f64(), f64(), f64());
    }

    public int[] ints() {
        int[] out = new int[count(4)];
        for (int i = 0; i < out.length; i++) {
            out[i] = i32();
        }
        return out;
    }

    public short[] shorts() {
        short[] out = new short[count(2)];
        for (int i = 0; i < out.length; i++) {
            out[i] = i16();
        }
        return out;
    }

    public double[] doubles() {
        double[] out = new double[count(8)];
        for (int i = 0; i < out.length; i++) {
            out[i] = f64();
        }
        return out;
    }

    private int count(int size) {
        int n = i32();
        if (n < 0 || n > (end - at) / size) {
            throw new IllegalStateException("message is too short");
        }
        return n;
    }

    public <T> List<T> list(Function<In, T> one) {
        int n = count(1);
        List<T> out = new ArrayList<>(n);
        for (int i = 0; i < n; i++) {
            out.add(one.apply(this));
        }
        return out;
    }

    public <T> T opt(Function<In, T> one) {
        return bool() ? one.apply(this) : null;
    }
}
