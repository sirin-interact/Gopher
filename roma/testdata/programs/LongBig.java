// Big arrays of every primitive type: fills, System.arraycopy and
// Arrays.copyOf over overlapping and disjoint ranges, heap and direct byte
// buffers and a matrix whose rows are replaced. Every printed value is a
// checksum that depends only on the data, so every machine agrees.
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.Arrays;

public class LongBig {
    static final int MB = 1024 * 1024;

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void ss(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        ss(label, t.getClass().getName() + " " + t.getMessage());
    }

    static long sum(byte[] a) {
        long s = 0;
        for (byte v : a) s += v;
        return s;
    }

    static long sum(boolean[] a) {
        long s = 0;
        for (boolean v : a) if (v) s++;
        return s;
    }

    static long sum(short[] a) {
        long s = 0;
        for (short v : a) s += v;
        return s;
    }

    static long sum(char[] a) {
        long s = 0;
        for (char v : a) s += v;
        return s;
    }

    static long sum(int[] a) {
        long s = 0;
        for (int v : a) s += v;
        return s;
    }

    static long sum(long[] a) {
        long s = 0;
        for (long v : a) s += v;
        return s;
    }

    static long sum(float[] a) {
        long s = 0;
        for (float v : a) s += Float.floatToRawIntBits(v);
        return s;
    }

    static long sum(double[] a) {
        long s = 0;
        for (double v : a) s += Double.doubleToRawLongBits(v);
        return s;
    }

    static void roundBytes() {
        int n = 40 * MB;
        byte[] a = new byte[n];
        for (int i = 0; i < n; i++) a[i] = (byte) (i * 31 + 7);
        ii("big.byte.size", n);
        ii("big.byte.fill", sum(a));
        System.arraycopy(a, 1000, a, 0, n - 2000);
        ii("big.byte.shiftLeft", sum(a));
        System.arraycopy(a, 0, a, 1500, n - 3000);
        ii("big.byte.shiftRight", sum(a));
        byte[] b = Arrays.copyOf(a, n - 4096);
        ii("big.byte.copyOfShorter", sum(b));
        byte[] tail = Arrays.copyOfRange(a, n - 64, n);
        ii("big.byte.tailRange", sum(tail));
        byte[] c = new byte[MB];
        System.arraycopy(a, 512, c, 256, c.length - 768);
        ii("big.byte.intoSmaller", sum(c));
        try {
            System.arraycopy(a, -1, a, 0, 4);
            ii("big.byte.badIndex", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.byte.badIndex", e);
        }
        try {
            Arrays.copyOf(a, -1);
            ii("big.byte.negativeSize", -1);
        } catch (NegativeArraySizeException e) {
            err("big.byte.negativeSize", e);
        }
    }

    static void roundBools() {
        int n = 40 * MB;
        boolean[] a = new boolean[n];
        for (int i = 0; i < n; i++) a[i] = (i * 7 + (i >>> 5)) % 3 == 0;
        ii("big.bool.size", n);
        ii("big.bool.fill", sum(a));
        System.arraycopy(a, 999, a, 1, n - 2000);
        ii("big.bool.shiftLeft", sum(a));
        System.arraycopy(a, 0, a, 1501, n - 3000);
        ii("big.bool.shiftRight", sum(a));
        boolean[] b = Arrays.copyOf(a, n - 3);
        ii("big.bool.copyOfShorter", sum(b));
        boolean[] c = new boolean[n];
        Arrays.fill(c, true);
        System.arraycopy(a, 0, c, n / 2, n / 2);
        ii("big.bool.overTrueRegion", sum(c));
        try {
            System.arraycopy(a, n - 2, a, 1, 4);
            ii("big.bool.badLength", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.bool.badLength", e);
        }
    }

    static void roundShorts() {
        int n = 10 * MB / 2;
        short[] a = new short[n];
        for (int i = 0; i < n; i++) a[i] = (short) (i * 131 + 17);
        ii("big.short.size", n);
        ii("big.short.fill", sum(a));
        System.arraycopy(a, 777, a, 3, n - 1500);
        ii("big.short.shiftLeft", sum(a));
        System.arraycopy(a, 0, a, 1200, n - 2500);
        ii("big.short.shiftRight", sum(a));
        short[] b = Arrays.copyOf(a, 999);
        ii("big.short.copyOfShorter", sum(b));
        short[] c = Arrays.copyOf(a, n + 999);
        ii("big.short.copyOfLongerPad", sum(c));
        try {
            Arrays.copyOfRange(a, n - 10, n + 10);
            ii("big.short.badRange", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.short.badRange", e);
        }
    }

    static void roundChars() {
        int n = 10 * MB / 2;
        char[] a = new char[n];
        for (int i = 0; i < n; i++) a[i] = (char) (i * 6151 + 127);
        ii("big.char.size", n);
        ii("big.char.fill", sum(a));
        System.arraycopy(a, 2048, a, 0, n - 4096);
        ii("big.char.shiftLeft", sum(a));
        System.arraycopy(a, 0, a, 3000, n - 6000);
        ii("big.char.shiftRight", sum(a));
        char[] b = Arrays.copyOf(a, n - 1);
        ii("big.char.copyOfShorter", sum(b));
        char[] tail = Arrays.copyOfRange(a, n - 32, n);
        ii("big.char.tailRange", sum(tail));
        try {
            System.arraycopy(a, 5, null, 0, 2);
            ii("big.char.nullDst", -1);
        } catch (NullPointerException e) {
            err("big.char.nullDst", e);
        }
    }

    static void roundInts() {
        int n = 10 * MB / 4;
        int[] a = new int[n];
        for (int i = 0; i < n; i++) a[i] = (int) (i * 2654435761L + (i << 3));
        ii("big.int.size", n);
        ii("big.int.fill", sum(a));
        System.arraycopy(a, 1024, a, 0, n - 2048);
        ii("big.int.shiftLeft", sum(a));
        System.arraycopy(a, 0, a, 2049, n - 4098);
        ii("big.int.shiftRight", sum(a));
        int[] b = Arrays.copyOf(a, n / 2 + 1);
        ii("big.int.copyOfHalf", sum(b));
        int[] tail = Arrays.copyOfRange(a, n - 17, n);
        ii("big.int.tailRange", sum(tail));
        int[] c = new int[n];
        System.arraycopy(b, 0, c, 10, b.length - 20);
        System.arraycopy(tail, 0, c, n - 17, 17);
        ii("big.int.merged", sum(c));
        try {
            System.arraycopy(a, n - 5, a, n, 10);
            ii("big.int.badCopy", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.int.badCopy", e);
        }
    }

    static void roundLongs() {
        int n = 10 * MB / 8;
        long[] a = new long[n];
        for (int i = 0; i < n; i++) a[i] = i * 6364136223846793005L + 1442695040888963407L;
        ii("big.long.size", n);
        ii("big.long.fill", sum(a));
        System.arraycopy(a, 333, a, 7, n - 700);
        ii("big.long.shiftLeft", sum(a));
        System.arraycopy(a, 7, a, 333, n - 700);
        ii("big.long.shiftBack", sum(a));
        long[] b = Arrays.copyOf(a, 4096);
        ii("big.long.copyOfPrefix", sum(b));
        long[] c = Arrays.copyOf(a, n + 1);
        ii("big.long.copyOfLonger", sum(c));
        try {
            System.arraycopy(a, 0, a, 0, n + 1);
            ii("big.long.badLen", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.long.badLen", e);
        }
    }

    static float specialFloat(int k) {
        switch (k) {
            case 0: return Float.NaN;
            case 1: return -0.0f;
            case 2: return Float.MAX_VALUE;
            case 3: return Float.MIN_VALUE;
            case 5: return Float.POSITIVE_INFINITY;
            case 7: return Float.NEGATIVE_INFINITY;
            default: return ((k * 37) % 2000 - 1000) / 8.0f;
        }
    }

    static void roundFloats() {
        int n = 10 * MB / 4;
        float[] a = new float[n];
        for (int i = 0; i < n; i++) a[i] = specialFloat(i % 1024);
        ii("big.float.size", n);
        ii("big.float.fill", sum(a));
        System.arraycopy(a, 1024, a, 512, n - 2048);
        ii("big.float.shiftLeft", sum(a));
        float[] b = Arrays.copyOf(a, n - 1024);
        ii("big.float.copyOfShorter", sum(b));
        float[] c = new float[17];
        System.arraycopy(a, 0, c, 10, 7);
        ii("big.float.headIntoTail", sum(c));
        // The element that was at 1024 is a NaN and now sits at 512.
        bl("big.float.nanKept", Float.floatToRawIntBits(a[512]) == 0x7FC00000);
    }

    static double specialDouble(int k) {
        switch (k) {
            case 0: return Double.NaN;
            case 1: return -0.0;
            case 2: return Double.MAX_VALUE;
            case 3: return Double.MIN_VALUE;
            case 5: return Double.POSITIVE_INFINITY;
            case 7: return Double.NEGATIVE_INFINITY;
            default: return ((k * 41) % 3000 - 1500) / 16.0;
        }
    }

    static void roundDoubles() {
        int n = 1 * MB / 8;
        double[] a = new double[n];
        for (int i = 0; i < n; i++) a[i] = specialDouble(i % 1024);
        ii("big.double.size", n);
        ii("big.double.fill", sum(a));
        System.arraycopy(a, 2048, a, 0, n - 4096);
        ii("big.double.shiftLeft", sum(a));
        double[] b = Arrays.copyOf(a, 64);
        ii("big.double.copyOfPrefix", sum(b));
        double[] c = new double[n];
        System.arraycopy(a, 13, c, 29, n - 100);
        ii("big.double.intoLargerStart", sum(c));
        try {
            Arrays.copyOfRange(a, n, n + 4);
            ii("big.double.badRange", -1);
        } catch (IndexOutOfBoundsException e) {
            err("big.double.badRange", e);
        }
    }

    static void buffers() {
        ByteBuffer heap = ByteBuffer.allocate(1 * MB);
        ByteBuffer direct = ByteBuffer.allocateDirect(1 * MB);
        heap.order(ByteOrder.BIG_ENDIAN);
        direct.order(ByteOrder.BIG_ENDIAN);
        long sh = 0;
        long sd = 0;
        for (int i = 0; i < heap.capacity(); i++) {
            byte v = (byte) (i * 131 + (i >>> 8));
            heap.put(i, v);
            direct.put(i, v);
        }
        for (int i = 0; i < heap.capacity(); i++) {
            sh = sh * 31 + heap.get(i);
            sd = sd * 31 + direct.get(i);
        }
        ii("big.buffer.heapChecksum", sh);
        ii("big.buffer.directChecksum", sd);
        bl("big.buffer.sameBytes", sh == sd);
        bl("big.buffer.heapHasArray", heap.hasArray());
        bl("big.buffer.directHasArray", direct.hasArray());
        ByteBuffer w = ByteBuffer.allocate(64);
        for (int i = 0; i < 16; i++) w.put((byte) i);
        w.flip();
        ii("big.buffer.positionAfterFlip", w.position());
        ii("big.buffer.remaining", w.remaining());
        long rel = 0;
        for (int i = 0; i < 16; i++) rel += w.get();
        ii("big.buffer.readBack", rel);
        w.clear();
        w.put(w.capacity() - 1, (byte) 0x5A);
        ii("big.buffer.lastByte", w.get(w.capacity() - 1) & 0xFF);
        ByteBuffer dup = w.duplicate();
        dup.position(5);
        ii("big.buffer.dupPosition", dup.position());
        ii("big.buffer.origPosition", w.position());
        direct.order(ByteOrder.LITTLE_ENDIAN);
        direct.putLong(0, 0x0102030405060708L);
        direct.order(ByteOrder.BIG_ENDIAN);
        ii("big.buffer.bigEndianRead", direct.getLong(0) & 0xFFFFFFFFFFFFFFFFL);
        direct.order(ByteOrder.BIG_ENDIAN);
        try {
            direct.put(direct.capacity(), (byte) 1);
            ii("big.buffer.putOverflow", -1);
        } catch (Throwable t) {
            err("big.buffer.putOverflow", t);
        }
        ByteBuffer e = ByteBuffer.allocate(4);
        e.flip();
        try {
            e.getInt();
            ii("big.buffer.getIntUnderflow", -1);
        } catch (Throwable t) {
            err("big.buffer.getIntUnderflow", t);
        }
        byte[] back = new byte[8];
        ByteBuffer view = ByteBuffer.wrap(back);
        view.putLong(0, 0x0102030405060708L);
        ii("big.buffer.wrapSharedFirst", back[0] & 0xFF);
        ii("big.buffer.wrapSharedLast", back[7] & 0xFF);
    }

    static long matrixHash(int[][] m) {
        long h = 0;
        for (int r = 0; r < m.length; r++) {
            int[] row = m[r];
            h = h * 31 + (row == null ? -1 : row.length);
            if (row != null) {
                for (int c = 0; c < row.length; c++) h = h * 31 + row[c];
            }
        }
        return h;
    }

    static void matrix() {
        int rows = 400;
        int cols = 250;
        int[][] m = new int[rows][];
        for (int r = 0; r < rows; r++) {
            int[] row = new int[cols];
            for (int c = 0; c < cols; c++) row[c] = r * 1000 + c * 7;
            m[r] = row;
        }
        ii("big.matrix.rows", rows);
        ii("big.matrix.initial", matrixHash(m));
        for (int round = 1; round <= 5; round++) {
            for (int r = round - 1; r < rows; r += 5) {
                int[] row = new int[cols];
                for (int c = 0; c < cols; c++) row[c] = (r ^ round) * 31 - c;
                m[r] = row;
            }
            int shortLen = cols / (round + 1) + 1;
            m[round * 37 % rows] = new int[shortLen];
            for (int c = 0; c < shortLen; c++) m[round * 37 % rows][c] = -c * c;
            ii("big.matrix.round" + round, matrixHash(m));
        }
        int[] aliased = new int[4];
        m[3] = aliased;
        aliased[2] = 99;
        ii("big.matrix.aliasSeesWrite", m[3][2]);
        m[3] = null;
        ii("big.matrix.nullRow", matrixHash(m));
    }

    static void edges() {
        byte[] empty = new byte[0];
        byte[] z = new byte[3];
        System.arraycopy(empty, 0, z, 0, 0);
        ii("big.edge.zeroCopy", sum(z));
        byte[] grown = Arrays.copyOf(empty, 10);
        ii("big.edge.grownZeros", sum(grown));
        byte[] a = new byte[100];
        for (int i = 0; i < a.length; i++) a[i] = (byte) i;
        byte[] same = Arrays.copyOfRange(a, 50, 50);
        ii("big.edge.emptyRange", sum(same));
        System.arraycopy(a, 10, a, 10, 80);
        ii("big.edge.identityCopy", sum(a));
        int overflow = Integer.MAX_VALUE * 2 + 1;
        ii("big.edge.intWrap", overflow);
        double negZero = -0.0;
        ii("big.edge.negZeroBits", Double.doubleToRawLongBits(negZero));
        ii("big.edge.negZeroEquals", (negZero == 0.0) ? 1 : 0);
        ii("big.edge.nanNotEqual", (Double.NaN == Double.NaN) ? 1 : 0);
        ii("big.edge.maxLongWrap", Long.MAX_VALUE + Long.MIN_VALUE);
        char[] chars = {'a', 'b'};
        String s = new String(chars, 1, 1);
        ii("big.edge.partialString", (long) s.charAt(0));
        ii("big.edge.hashStable", ("Aa".hashCode() * 31 + "Ab".hashCode()) % 1000003);
        String up = s.toUpperCase(java.util.Locale.ROOT);
        ii("big.edge.upperCase", (long) up.charAt(0));
    }

    public static void main(String[] args) {
        roundBytes();
        roundBools();
        roundShorts();
        roundChars();
        roundInts();
        roundLongs();
        roundFloats();
        roundDoubles();
        buffers();
        matrix();
        edges();
    }
}