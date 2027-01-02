// Arrays of every element type, bounds, copies, fill and growth under many calls.
public class HotArrays {
    static final int CALLS = 20000;
    static final int STEP = 4000;
    static final int RARE = 15000;

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    interface HotArraysOp {
        long run(int n);
    }

    static void loop(String label, HotArraysOp op) {
        long h = 5L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + op.run(n);
            if (n == RARE) { // a call with an argument shape no earlier call saw
                h = h * 31 + op.run(RARE * 2 + 1);
            }
            if ((n + 1) % STEP == 0) {
                p(label + ".c" + ((n + 1) / STEP), h);
            }
        }
        p(label + ".f", h);
    }

    static long byteOp(int n) {
        byte[] a = new byte[16];
        for (int i = 0; i < a.length; i++) {
            a[i] = (byte) (n * 31 + i * 7); // wraps past -128 and 127
        }
        a[n & 15] ^= 1;
        int lo = 127;
        int hi = -128;
        for (int i = 0; i < a.length; i++) {
            lo = Math.min(lo, a[i]);
            hi = Math.max(hi, a[i]);
        }
        return a[0] * 31L + a[a.length - 1] + a[n & 15] + lo + hi;
    }

    static long boolOp(int n) {
        boolean[] a = new boolean[8];
        for (int i = 0; i < a.length; i++) {
            a[i] = (n * 5 + i) != 0; // any nonzero int normalizes to true
        }
        long v = 0;
        for (int i = 0; i < a.length; i++) {
            v = v * 31 + (a[i] ? 1 : 0);
        }
        a[(n & 7)] = n < 0;
        return v + (a[0] ? 31L : 0L) + (a[7] ? 1L : 0L);
    }

    static long wideOp(int n) {
        char[] c = new char[8];
        short[] s = new short[8];
        for (int i = 0; i < 8; i++) {
            c[i] = (char) (n * 7 + i * 300);
            s[i] = (short) (n * 31 - i);
        }
        return c[0] + c[7] * 31L + s[0] + s[7] * 7L + c[n & 7];
    }

    static long intOp(int n) {
        int[] a = new int[16];
        for (int i = 0; i < a.length; i++) {
            a[i] = n * 37 + i;
        }
        a[(n & 15)] = Integer.MIN_VALUE + (n & 3);
        a[0] ^= Integer.reverseBytes(a[0]);
        return a[0] * 31L + a[15] + a[n & 15] + Integer.bitCount(a[0]);
    }

    static long longOp(int n) {
        long[] a = new long[16];
        for (int i = 0; i < a.length; i++) {
            a[i] = n * 1000003L + i;
        }
        a[(n & 15)] = Long.MIN_VALUE ^ n;
        a[0] = Long.reverseBytes(a[0]);
        return a[0] * 31L + a[15] + a[n & 15] + Long.numberOfTrailingZeros(a[0] | 1L);
    }

    static long floatOp(int n) {
        float[] a = new float[8];
        for (int i = 0; i < a.length; i++) {
            a[i] = n * 0.7f + i - 3.0f;
        }
        a[n & 7] = Float.NaN / (n & 1); // NaN or Inf
        return Float.floatToRawIntBits(a[0]) * 31L + Float.floatToRawIntBits(a[7])
                + Float.floatToRawIntBits(a[n & 7]);
    }

    static long doubleOp(int n) {
        double[] a = new double[8];
        for (int i = 0; i < a.length; i++) {
            a[i] = n * 1.3 - i * 2.5;
        }
        a[n & 7] = Double.longBitsToDouble(Double.doubleToRawLongBits(a[n & 7]) ^ 1L);
        return Double.doubleToRawLongBits(a[0]) * 31L + Double.doubleToRawLongBits(a[7])
                + Double.doubleToRawLongBits(a[n & 7]);
    }

    static long objOp(int n) {
        Object[] a = new Object[6];
        a[0] = "s" + (n & 7);
        a[1] = Integer.valueOf(n * 13);
        a[2] = new int[] { n, n + 1 };
        a[3] = null;
        a[4] = a[0];
        a[5] = new Object();
        long v = ((String) a[0]).length() + a[5].getClass().getName().length();
        v += a[4] == a[0] ? 1 : 0;
        v += a[3] == null ? 2 : 0;
        v += ((int[]) a[2])[n & 1] - ((Integer) a[1]).intValue();
        return v;
    }

    static long boundsOp(int n) {
        int[] a = new int[8];
        a[0] = n;
        a[a.length - 1] = n * 31;
        long v = a[0] * 31L + a[a.length - 1];
        try {
            v += a[(n & 7) + 8]; // one or more past the end
        } catch (ArrayIndexOutOfBoundsException e) {
            v += 1;
        }
        try {
            v += a[-1];
        } catch (ArrayIndexOutOfBoundsException e) {
            v += 2;
        }
        return v;
    }

    static long twoDimOp(int n) {
        int[][] a = new int[4][5];
        for (int r = 0; r < 4; r++) {
            for (int c = 0; c < 5; c++) {
                a[r][c] = r * 5 + c + n;
            }
        }
        long v = a[0][0] * 31L + a[3][4];
        try {
            v += a[4][0];
        } catch (ArrayIndexOutOfBoundsException e) {
            v += 1;
        }
        try {
            v += a[0][5];
        } catch (ArrayIndexOutOfBoundsException e) {
            v += 2;
        }
        a[n & 3][n % 5] += 7;
        return v + a[0][0] + a[3][4] + a.length + a[2].length;
    }

    static long copyOp(int n) {
        int[] src = new int[16];
        int[] dst = new int[16];
        for (int i = 0; i < 16; i++) {
            src[i] = n * 3 + i;
        }
        System.arraycopy(src, 0, dst, n & 7, 8); // partial copy
        System.arraycopy(dst, 2, dst, 0, 10); // overlapping, moves up
        System.arraycopy(dst, 0, dst, 4, 10); // overlapping, moves down
        java.util.Arrays.fill(src, n & 7, 12, n ^ 0x5A5A);
        java.util.Arrays.fill(dst, 14, 16, -1);
        long v = 0;
        for (int i = 0; i < 16; i++) {
            v = v * 31 + src[i] + dst[i];
        }
        return v;
    }

    static long growOp(int n) {
        int[] a = new int[1 << (n & 3)]; // a power of two, so it can only grow evenly
        for (int i = 0; i < a.length; i++) {
            a[i] = n + i;
        }
        for (int round = 0; round < 8; round++) {
            int[] b = java.util.Arrays.copyOf(a, a.length * 2);
            for (int i = a.length; i < b.length; i++) {
                b[i] = a[i & (a.length - 1)] ^ round;
            }
            a = b;
        }
        long v = a.length;
        for (int i = 0; i < a.length; i += 7) {
            v = v * 31 + a[i];
        }
        return v;
    }

    static long refOfRefsOp(int n) {
        Object[][] a = new Object[4][];
        a[0] = new String[] { "x", "yy", "zzz", "wwww" };
        a[1] = new Integer[] { Integer.valueOf(n), Integer.valueOf(-n - 1) };
        a[2] = new String[0];
        a[3] = a[0];
        String[] s0 = (String[]) a[0];
        Integer[] ii = (Integer[]) a[1];
        long v = s0[n & 3].length() + ii[0].intValue() + ii[1].intValue();
        v += a[2].length + (a[3] == a[0] ? 1 : 0);
        try {
            v += s0[4].length();
        } catch (ArrayIndexOutOfBoundsException e) {
            v += 3;
        }
        return v;
    }

    public static void main(String[] args) {
        p("arrays.byte.wrap127", (byte) 127 + 1);
        p("arrays.byte.wrap.min", (byte) (-128) - 1);
        p("arrays.bool.neg", -5 != 0 ? 1 : 0);
        p("arrays.bool.zero", 0 != 0 ? 1 : 0);
        p("arrays.char.max", (int) (char) 65535);
        p("arrays.short.wrap", (short) (32767 + 1));
        loop("arrays.byte", HotArrays::byteOp);
        loop("arrays.bool", HotArrays::boolOp);
        loop("arrays.wide", HotArrays::wideOp);
        loop("arrays.int", HotArrays::intOp);
        loop("arrays.long", HotArrays::longOp);
        loop("arrays.float", HotArrays::floatOp);
        loop("arrays.double", HotArrays::doubleOp);
        loop("arrays.obj", HotArrays::objOp);
        loop("arrays.bounds", HotArrays::boundsOp);
        loop("arrays.two", HotArrays::twoDimOp);
        loop("arrays.copy", HotArrays::copyOp);
        loop("arrays.grow", HotArrays::growOp);
        loop("arrays.refsof", HotArrays::refOfRefsOp);
    }
}