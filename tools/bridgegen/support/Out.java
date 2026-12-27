package gopher.gen;

import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;
import java.util.UUID;
import java.util.function.BiConsumer;

/** Builds a message before it goes into the ring. */
public final class Out {
    private static final VarHandle SHORT = MethodHandles.byteArrayViewVarHandle(short[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle INT = MethodHandles.byteArrayViewVarHandle(int[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle LONG = MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.LITTLE_ENDIAN);
    private static final VarHandle BIG = MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.BIG_ENDIAN);

    private static final int INITIAL = 256;
    private static final int KEPT = 1 << 20;

    private byte[] b = new byte[INITIAL];
    private int size;

    public void reset() {
        if (b.length > KEPT) {
            b = new byte[INITIAL];
        }
        size = 0;
    }

    public int size() {
        return size;
    }

    /** Copies n bytes of the message, starting at from, into the ring. */
    public void copyTo(int from, MemorySegment to, long offset, int n) {
        MemorySegment.copy(b, from, to, ValueLayout.JAVA_BYTE, offset, n);
    }

    private int grow(int n) {
        int p = size;
        if (n > b.length - p) {
            b = Arrays.copyOf(b, Math.max(2 * b.length, Math.addExact(p, n)));
        }
        size = p + n;
        return p;
    }

    public void bool(boolean v) {
        u8(v ? 1 : 0);
    }

    public void u8(int v) {
        int p = grow(1);
        b[p] = (byte) v;
    }

    public void i8(byte v) {
        int p = grow(1);
        b[p] = v;
    }

    public void u16(int v) {
        i16((short) v);
    }

    public void i16(short v) {
        int p = grow(2);
        SHORT.set(b, p, v);
    }

    public void i32(int v) {
        int p = grow(4);
        INT.set(b, p, v);
    }

    public void i64(long v) {
        int p = grow(8);
        LONG.set(b, p, v);
    }

    public void f32(float v) {
        i32(Float.floatToRawIntBits(v));
    }

    public void f64(double v) {
        i64(Double.doubleToRawLongBits(v));
    }

    public void bytes(byte[] v) {
        i32(v.length);
        int p = grow(v.length);
        System.arraycopy(v, 0, b, p, v.length);
    }

    public void str(String v) {
        bytes(v.getBytes(StandardCharsets.UTF_8));
    }

    public void uuid(UUID v) {
        int p = grow(16);
        BIG.set(b, p, v.getMostSignificantBits());
        BIG.set(b, p + 8, v.getLeastSignificantBits());
    }

    public void item(Item v) {
        i32(v.id());
        i32(v.count());
        bytes(v.patch());
    }

    public void pos(Pos v) {
        i32(v.x());
        i32(v.y());
        i32(v.z());
    }

    public void vec(Vec v) {
        f64(v.x());
        f64(v.y());
        f64(v.z());
    }

    public void ints(int[] v) {
        i32(v.length);
        for (int x : v) {
            i32(x);
        }
    }

    public void shorts(short[] v) {
        i32(v.length);
        for (short x : v) {
            i16(x);
        }
    }

    public void doubles(double[] v) {
        i32(v.length);
        for (double x : v) {
            f64(x);
        }
    }

    public <T> void list(List<T> v, BiConsumer<Out, T> one) {
        int at = grow(4);
        int n = 0;
        for (T x : v) {
            one.accept(this, x);
            n++;
        }
        INT.set(b, at, n);
    }

    public <T> void opt(T v, BiConsumer<Out, T> one) {
        bool(v != null);
        if (v != null) {
            one.accept(this, v);
        }
    }
}
