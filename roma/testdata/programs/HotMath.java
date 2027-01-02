// Hot arithmetic, conversions and Math methods, exercised by many small calls.
public class HotMath {
    static final int CALLS = 20000;
    static final int STEP = 4000;
    static final int RARE = 15000;

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    public static void main(String[] args) {
        direct();
        hotInt();
        hotLong();
        hotFloat();
        hotDouble();
        hotStrict();
        hotNaN();
        hotExact();
    }

    static void direct() {
        p("math.int.max", Integer.MAX_VALUE);
        p("math.int.min", Integer.MIN_VALUE);
        p("math.l.max", Long.MAX_VALUE);
        p("math.l.min", Long.MIN_VALUE);
        p("math.min.div", Integer.MIN_VALUE / -1);
        p("math.min.mod", Integer.MIN_VALUE % -1);
        p("math.l.min.div", Long.MIN_VALUE / -1);
        p("math.l.min.mod", Long.MIN_VALUE % -1);
        p("math.abs.min", Math.abs(Integer.MIN_VALUE));
        p("math.cast.nan.int", (int) Double.NaN);
        p("math.cast.nan.long", (long) Double.NaN);
        p("math.cast.nan.float", (int) Float.NaN);
        p("math.cast.big.float", (int) 1e30f);
        p("math.cast.big.float.long", (long) 1e30f);
        p("math.cast.big.double.long", (long) 1e20);
        p("math.negzero.bits", Double.doubleToRawLongBits(-0.0));
        p("math.poszero.bits", Double.doubleToRawLongBits(0.0));
        p("math.fnegzero.bits", Float.floatToRawIntBits(-0.0f));
        p("math.nan.bits", Double.doubleToRawLongBits(Double.NaN));
        p("math.round.half", Math.round(-0.5f) + Math.round(0.5f) * 10L);
        p("math.floordiv.neg", Math.floorDiv(-7, -3) + Math.floorDiv(-7, 3) * 10L);
        p("math.floor mod", Math.floorMod(-7, 3) + Math.floorMod(7, -3) * 10L);
        p("math.signum", (long) Math.signum(-2.5) + (long) Math.signum(0.0) * 10L + (long) Math.signum(-0.0) * 100L);
        p("math.min.nan", Double.compare(Math.min(Double.NaN, 1.0), 1.0));
        p("math.max.nan", Double.compare(Math.max(Double.NaN, 1.0), Double.NaN));
        p("math.round.long.edge", Math.round(9223372036854775807.0d));
        p("math.ceil.f", (int) Math.ceil(-1.5f) + (int) Math.floor(-1.5f) * 10L);
        p("math.clamp.mid", Math.clamp(150, 10, 20));
        p("math.clamp.low", Math.clamp(-5, 10, 20));
        p("math.clamp.high", Math.clamp(5, 10, 20));
        p("math.hypot.zero", (long) Math.hypot(0.0, 0.0));
        p("math.exact.max", Math.addExact(Integer.MAX_VALUE, 0));
        p("math.scaleb", (long) Math.scalb(1.5, 3));
        p("math.getexp", Math.getExponent(0.0) + Math.getExponent(1.0) * 10L);
        p("math.ulp", Math.ulp(1.0) == Math.ulp(-1.0) ? 1 : 0);
        p("math.expm1.zero", (long) Math.expm1(0.0));
        p("math.nextafter", Double.compare(Math.nextAfter(1.0, Double.POSITIVE_INFINITY), 1.0));
        p("math.negate.min", Math.negateExact(0) * 31L + Math.negateExact(-1));
    }

    static int hotIntFormula(int n) {
        int a = n * 37 - 13;
        int d = ((n * 7) & 15) - 3; // takes 0 and -1 among other values
        int q;
        try {
            int r = a % d;
            q = a / d + r;
        } catch (ArithmeticException e) {
            q = a;
        }
        if ((n & 1023) == 0) { // overflow case: MIN / -1 wraps to MIN
            try {
                q += Integer.MIN_VALUE / -1 + Integer.MIN_VALUE % -1;
            } catch (ArithmeticException e) {
                q += 1;
            }
        }
        int s = a & 63;
        q ^= (a << s) + (a >>> s) - (a >> s);
        q += Integer.bitCount(a) * 3 + Integer.numberOfLeadingZeros(a);
        q += Integer.numberOfTrailingZeros(a | 1) + Integer.reverse(a);
        q = Integer.reverseBytes(q) ^ Integer.rotateLeft(q, 7);
        return q + Integer.highestOneBit(a | 1);
    }

    static long hotIntLate(int n) {
        // A path only taken after many calls: exact arithmetic that overflows.
        try {
            return Math.multiplyExact(n, 4099L) + Math.addExact(n, Integer.MAX_VALUE);
        } catch (ArithmeticException e) {
            return -Math.negateExact(n - Integer.MIN_VALUE);
        }
    }

    static void hotInt() {
        long h = 7L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotIntFormula(n);
            if (n == RARE) {
                h = h * 31 + hotIntLate(n);
            }
            if ((n + 1) % STEP == 0) {
                p("math.int.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.int.f", h);
    }

    static long hotLongFormula(int n) {
        long a = n * 100003L - 7L;
        long d = ((n * 13) & 31) - 5L; // hits 0 and -1
        long q;
        try {
            q = a / d - a % d;
        } catch (ArithmeticException e) {
            q = a ^ 0x5555L;
        }
        if ((n & 2047) == 0) { // long MIN by -1 wraps, no exception
            q += Long.MIN_VALUE / -1 + Long.MIN_VALUE % -1;
        }
        int s = (int) (a & 63);
        q ^= (a << s) + (a >>> s) - (a >> s);
        q += Long.bitCount(a) * 5L + Long.numberOfLeadingZeros(a);
        q += Long.numberOfTrailingZeros(a | 1L) + Long.reverse(a);
        q = Long.reverseBytes(q) * 31L + Long.rotateRight(q, 5);
        q += Long.highestOneBit(a | 1L);
        return q * 31L + Integer.toUnsignedLong((int) (a >>> 32)) + Long.bitCount(a >> 31);
    }

    static void hotLong() {
        long h = 11L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotLongFormula(n);
            if ((n + 1) % STEP == 0) {
                p("math.long.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.long.f", h);
    }

    static long hotFloatFormula(int n) {
        float f = n * 0.7f - 3.5f;
        float d = ((n * 7) & 15) - 3; // hits 0 and -1
        float q = f / d; // Inf, -Inf and NaN at d == 0
        float r = f % d;
        if ((n & 511) == 0) {
            q += -0.0f / -1.0f - (-0.0f * 2.0f); // negative zero paths
        }
        q += (float) Math.sqrt(Math.abs(f) + 1.0f);
        q += (int) q; // NaN and large values saturate here
        q += (int) (f * 1e30f);
        q += Float.intBitsToFloat(Float.floatToRawIntBits(q) ^ 0x00400000);
        return Float.floatToRawIntBits(q) * 31L + Float.floatToRawIntBits(r) + (int) (f + d);
    }

    static void hotFloat() {
        long h = 13L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotFloatFormula(n);
            if ((n + 1) % STEP == 0) {
                p("math.float.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.float.f", h);
    }

    static long hotDoubleFormula(int n) {
        double f = n * 1.3 - 7.9;
        double d = ((n * 11) & 15) - 3;
        double q = f / d;
        double r = f % d;
        q += Math.sqrt(Math.abs(f) + 1.0);
        q += (long) q;
        q += (long) (f * 1e300);
        if ((n & 511) == 0) {
            q += 1.0 / 0.0 * 0.0 - Double.NaN; // NaN in the checksum
        }
        q = Double.longBitsToDouble(Double.doubleToRawLongBits(q) ^ 0x0020000000000000L);
        return Double.doubleToRawLongBits(q) * 31L + Double.doubleToRawLongBits(r) + (long) (f + d);
    }

    static void hotDouble() {
        long h = 17L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotDoubleFormula(n);
            if ((n + 1) % STEP == 0) {
                p("math.double.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.double.f", h);
    }

    static long hotStrictFormula(int n) {
        double x = n * 0.37 - 5.5;
        double q = StrictMath.sqrt(Math.abs(x) + 2.0);
        q += StrictMath.cbrt(x);
        q += StrictMath.pow(2.0, (n & 7)); // small exact powers
        q += StrictMath.floor(x) + StrictMath.ceil(x) + StrictMath.rint(x / 2.0);
        q += StrictMath.floorMod(n, ((n * 5) & 7) + 1);
        q += StrictMath.signum(x - 5.0);
        q += StrictMath.min(x, 1.0) + StrictMath.max(x, -1.0);
        q += StrictMath.abs(x);
        q += StrictMath.IEEEremainder(x, 3.25);
        return (long) (q * 1000.0) * 31L + Double.doubleToRawLongBits(q);
    }

    static void hotStrict() {
        long h = 19L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotStrictFormula(n);
            if ((n + 1) % STEP == 0) {
                p("math.strict.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.strict.f", h);
    }

    static long hotExact(int n) {
        long v = n * 97L - 11L;
        try {
            v = Math.addExact(v, Integer.MAX_VALUE) * 31L;
            v = Math.multiplyExact(v, 4001L);
            v = Math.subtractExact(v, Integer.MIN_VALUE);
        } catch (ArithmeticException e) {
            v = -v; // overflow inside the exact methods
        }
        try {
            v += Math.floorDiv(v, (n & 3) - 1); // the divisor becomes 0 and -1
            v += Math.floorMod(v, (n & 7) + 1);
        } catch (ArithmeticException e) {
            v += 1;
        }
        v = Math.abs(Math.min(v, 0L - v)) + Math.max(v, 7L) * 31L;
        v += Math.abs(Integer.MIN_VALUE + (n & 3)) + Integer.numberOfLeadingZeros((int) v);
        return v;
    }

    static void hotExact() {
        long h = 103L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotExact(n);
            if ((n + 1) % STEP == 0) {
                p("math.exact.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.exact.f", h);
    }

    static long nanMask(double x) {
        long acc = 0;
        if (x == x) {
            acc += 1;
        }
        if (x != x) {
            acc += 2;
        }
        if (x < 1.0) {
            acc += 4;
        }
        if (x <= 1.0) {
            acc += 8;
        }
        if (x > 1.0) {
            acc += 16;
        }
        if (x >= 1.0) {
            acc += 32;
        }
        if (x < Double.POSITIVE_INFINITY) {
            acc += 64;
        }
        if (Double.compare(x, 1.0) > 0) {
            acc += 128;
        }
        return acc;
    }

    static void hotNaN() {
        long h = 23L;
        long late = 0;
        for (int n = 0; n < CALLS; n++) {
            double x = (n & 3) == 0 ? Double.NaN : n * 1.5 - 3.0;
            h = h * 31 + nanMask(x);
            if (n == RARE) { // rare path: NaN compared with itself after the fact
                late = nanMask(Double.NaN) * 31L + Double.doubleToRawLongBits(x);
            }
            if ((n + 1) % STEP == 0) {
                p("math.nan.c" + ((n + 1) / STEP), h);
            }
        }
        p("math.nan.late", late);
        p("math.nan.f", h);
    }
}