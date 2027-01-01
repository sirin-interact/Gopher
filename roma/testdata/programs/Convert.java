// Narrowing and widening of every primitive conversion.
public class Convert {
    static int imin = Integer.MIN_VALUE;
    static int imax = Integer.MAX_VALUE;
    static long lmin = Long.MIN_VALUE;
    static long lmax = Long.MAX_VALUE;
    static long lhalf = 4294967296L;
    static short smin = Short.MIN_VALUE;
    static short smax = Short.MAX_VALUE;
    static byte bmin = Byte.MIN_VALUE;
    static byte bmax = Byte.MAX_VALUE;
    static float fmin = Float.MIN_VALUE;
    static float fmax = Float.MAX_VALUE;
    static float fnan = Float.NaN;
    static float finf = Float.POSITIVE_INFINITY;
    static float fninf = Float.NEGATIVE_INFINITY;
    static float fnegzero = -0.0f;
    static double dmin = Double.MIN_VALUE;
    static double dmax = Double.MAX_VALUE;
    static double dnan = Double.NaN;
    static double dinf = Double.POSITIVE_INFINITY;
    static double dninf = Double.NEGATIVE_INFINITY;
    static double dnegzero = -0.0d;

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, short value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, byte value) {
        System.out.println(label + ": " + value);
    }

    static void ch(String label, char value) {
        System.out.println(label + ": " + (int) value);
    }

    static void f(String label, float value) {
        System.out.println(label + ": " + Float.toString(value));
    }

    static void d(String label, double value) {
        System.out.println(label + ": " + Double.toString(value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        intToIntLike();
        intToFloat();
        intToDouble();
        longToInteger();
        longToFloat();
        longToDouble();
        floatToInt();
        floatToLong();
        floatToInteger();
        floatToDouble();
        doubleToInt();
        doubleToLong();
        doubleToInteger();
        doubleToFloat();
        charConversions();
        byteShortConversions();
        chainedConversions();
    }

    static void intToIntLike() {
        i("int.to.byte.max", (byte) imax);
        i("int.to.byte.min", (byte) imin);
        i("int.to.byte.256", (byte) 256);
        i("int.to.byte.255", (byte) 255);
        i("int.to.byte.127", (byte) 127);
        i("int.to.byte.128", (byte) 128);
        i("int.to.short.max", (short) imax);
        i("int.to.short.min", (short) imin);
        i("int.to.short.65536", (short) 65536);
        i("int.to.short.32767", (short) 32767);
        i("int.to.short.32768", (short) 32768);
        l("int.to.long.max", (long) imax);
        l("int.to.long.min", (long) imin);
        l("int.to.long.zero", (long) 0);
        i("int.to.char.max", (char) imax);
        i("int.to.char.min", (char) imin);
        i("int.to.char.65535", (char) 65535);
        i("int.to.char.65536", (char) 65536);
        i("int.to.char.zero", (char) 0);
        i("int.char.of.maxlong", (char) lmax);
        s("short.to.byte", (byte) smax);
        s("short.to.byte.min", (byte) smin);
        s("byte.to.short", (short) bmax);
        b("byte.to.byte.of.char", (byte) (char) bmin);
        i("byte.to.int", bmin);
        i("byte.to.int.max", bmax);
    }

    static void intToFloat() {
        f("int.max.to.float", imax);
        f("int.min.to.float", imin);
        f("int.1.to.float", 1);
        f("int.7.to.float", 7);
        f("int.16777216.to.float", 16777216);
        f("int.16777217.to.float", 16777217);
        f("int.16777219.to.float", 16777219);
        f("int.rounded.up", 8388609);
        f("int.zero.to.float", 0);
    }

    static void intToDouble() {
        d("int.max.to.double", imax);
        d("int.min.to.double", imin);
        d("int.0.to.double", 0);
        d("int.3.to.double", 3);
    }

    static void longToInteger() {
        i("long.max.to.int", (int) lmax);
        i("long.min.to.int", (int) lmin);
        i("long.4294967296.to.int", (int) lhalf);
        i("long.4294967297.to.int", (int) (lhalf + 1L));
        i("long.low.bits.to.int", (int) 0x1FFFFFFFFL);
        i("long.zero.to.int", (int) 0L);
        i("long.int.max.to.int", (int) imax);
        i("long.int.min.to.int", (int) imin);
        b("long.to.byte", (byte) lmax);
        b("long.to.byte.min", (byte) lmin);
        s("long.to.short", (short) lmax);
        s("long.to.short.min", (short) lmin);
        ch("long.to.char", (char) lmax);
        ch("long.to.char.zero", (char) 0L);
        l("long.to.long", lmin);
    }

    static void longToFloat() {
        f("long.max.to.float", lmax);
        f("long.min.to.float", lmin);
        f("long.4294967296.to.float", lhalf);
        f("long.zero.to.float", 0L);
        f("long.int.max.to.float", imax);
        f("long.nine.trillion", 9007199254740993L);
    }

    static void longToDouble() {
        d("long.max.to.double", lmax);
        d("long.min.to.double", lmin);
        d("long.4294967296.to.double", lhalf);
        d("long.zero.to.double", 0L);
        d("long.exact.power", 9007199254740992L);
        d("long.nine.plus.one", 9007199254740993L);
    }

    static void floatToInt() {
        i("float.max.to.int", (int) fmax);
        i("float.min.value.to.int", (int) fmin);
        i("float.nan.to.int", (int) fnan);
        i("float.posinf.to.int", (int) finf);
        i("float.neginf.to.int", (int) fninf);
        i("float.negzero.to.int", (int) fnegzero);
        i("float.poszero.to.int", (int) 0.0f);
        i("float.2.9.to.int", (int) 2.9f);
        i("float.minus2.9.to.int", (int) -2.9f);
        i("float.2147483520.to.int", (int) 2.14748352E9f);
        i("float.2147483648.to.int", (int) 2.14748365E9f);
        i("float.negmax.to.int", (int) -Float.MAX_VALUE);
        i("float.minusone.to.int", (int) -1.5f);
        i("float.bignum.to.int", (int) 1.0E30f);
        i("float.negbignum.to.int", (int) -1.0E30f);
        i("float.int.min.to.int", (int) imin);
    }

    static void floatToLong() {
        l("float.max.to.long", (long) fmax);
        l("float.nan.to.long", (long) fnan);
        l("float.posinf.to.long", (long) finf);
        l("float.neginf.to.long", (long) fninf);
        l("float.negzero.to.long", (long) fnegzero);
        l("float.min.to.long", (long) fmin);
        l("float.big.to.long", (long) 9.0E18f);
    }

    static void floatToInteger() {
        b("float.to.byte", (byte) fmax);
        b("float.to.byte.nan", (byte) fnan);
        b("float.to.byte.neg", (byte) -129.7f);
        s("float.to.short", (short) 40000.5f);
        s("float.to.short.inf", (short) finf);
        ch("float.to.char", (char) 70.0f);
        ch("float.to.char.nan", (char) fnan);
        ch("float.to.char.big", (char) 90000.0f);
        f("long.to.float.back", (float) lmax);
    }

    static void floatToDouble() {
        d("float.max.to.double", fmax);
        d("float.min.value.to.double", fmin);
        d("float.nan.to.double", fnan);
        d("float.posinf.to.double", finf);
        d("float.neginf.to.double", fninf);
        d("float.negzero.to.double", fnegzero);
        d("float.0.1.to.double", 0.1f);
        d("float.round.trip", (double) (float) 0.1d);
        d("float.nan.trip", (double) (float) dnan);
    }

    static void doubleToInt() {
        i("double.max.to.int", (int) dmax);
        i("double.min.value.to.int", (int) dmin);
        i("double.nan.to.int", (int) dnan);
        i("double.posinf.to.int", (int) dinf);
        i("double.neginf.to.int", (int) dninf);
        i("double.negzero.to.int", (int) dnegzero);
        i("double.2.9.to.int", (int) 2.9d);
        i("double.minus2.9.to.int", (int) -2.9d);
        i("double.bignum.to.int", (int) 1.0E30d);
        i("double.negbignum.to.int", (int) -1.0E30d);
        i("double.int.max.to.int", (int) imax);
        i("double.int.min.to.int", (int) imin);
        i("double.negative.zero.int", (int) -0.5d);
        i("double.2147483647.9.to.int", (int) 2147483647.9d);
    }

    static void doubleToLong() {
        l("double.max.to.long", (long) dmax);
        l("double.min.value.to.long", (long) dmin);
        l("double.nan.to.long", (long) dnan);
        l("double.posinf.to.long", (long) dinf);
        l("double.neginf.to.long", (long) dninf);
        l("double.negzero.to.long", (long) dnegzero);
        l("double.bignum.to.long", (long) 1.0E30d);
        l("double.4294967296.to.long", (long) 4294967296.0d);
        l("double.nine.to.long", (long) 9007199254740993.0d);
    }

    static void doubleToInteger() {
        b("double.to.byte", (byte) 300.0d);
        b("double.to.byte.nan", (byte) dnan);
        s("double.to.short", (short) -40000.0d);
        ch("double.to.char", (char) 65.0d);
        ch("double.to.char.nan", (char) dnan);
        ch("double.to.char.neg", (char) -1.0d);
        l("double.to.long.field", (long) dmin);
        float back = (float) dinf;
        f("double.posinf.to.float", back);
        float back2 = (float) dnan;
        f("double.nan.to.float", back2);
        float back3 = (float) 1.0E30d;
        f("double.big.to.float", back3);
        float back4 = (float) dnegzero;
        f("double.negzero.to.float", back4);
    }

    static void doubleToFloat() {
        f("double.max.to.float", (float) dmax);
        f("double.min.value.to.float", (float) dmin);
        f("double.nan.to.float2", (float) dnan);
        f("double.posinf.to.float2", (float) dinf);
        f("double.negzero.to.float2", (float) dnegzero);
        f("double.0.1.to.float", (float) 0.1d);
        f("double.round.trip2", (float) 0.1f);
        f("double.half.to.float", (float) 0.5d);
        f("double.small.to.float", (float) 1.0E-30d);
        f("double.negsmall.to.float", (float) -1.0E-30d);
    }

    static void charConversions() {
        i("char.to.int", (int) 'A');
        i("char.to.int.max", (int) Character.MAX_VALUE);
        s("char.to.short", (short) Character.MAX_VALUE);
        l("char.to.long", (long) Character.MAX_VALUE);
        f("char.to.float", 'A');
        f("char.max.to.float", Character.MAX_VALUE);
        d("char.to.double", 'A');
        b("char.to.byte", (byte) 'A');
        ch("int.to.char.roundtrip", (char) (int) 'z');
        ch("long.to.char.roundtrip", (char) (long) 3.7e3d);
        ch("float.to.char.roundtrip", (char) (float) 65.5f);
        i("char.code.of.nul.plus", '\u0000' + 5);
        i("char.widened.mul", Character.MAX_VALUE * 2);
    }

    static void byteShortConversions() {
        l("byte.to.long", (long) bmax);
        f("byte.to.float", (float) bmin);
        d("byte.to.double", (double) bmax);
        l("short.to.long", (long) smax);
        i("short.to.char", (char) (short) 65535);
        f("short.to.float", (float) smin);
        d("short.to.double", (double) smax);
        ch("short.to.char.big", (char) (short) smax);
        b("short.to.byte.overflow", (byte) (short) 1000);
        b("byte.to.byte", (byte) bmin);
        l("byte.to.long.min", (long) bmin);
        i("unsigned.byte.view", (byte) 200 & 0xFF);
    }

    static void chainedConversions() {
        long fromInt = (long) imax;
        float viaLong = (float) fromInt;
        int viaFloat = (int) viaLong;
        i("chain.int.long.float.int", viaFloat);
        byte narrowed = (byte) imax;
        short widened = (short) narrowed;
        long wide = widened;
        l("chain.int.byte.short.long", wide);
        double viaInt = (double) imin;
        long viaDouble = (long) viaInt;
        l("chain.int.double.long", viaDouble);
        float f2 = (float) dnan;
        double d2 = f2;
        d("chain.double.nan.float.double", d2);
        char c2 = (char) lmax;
        int i2 = c2;
        i("chain.long.char.int", i2);
        double scaled = imax * 1.0d / 3.0d;
        float asFloat = (float) scaled;
        int asInt = (int) asFloat;
        i("chain.double.float.int", asInt);
        try {
            int broken = (int) Double.NaN;
            i("chain.nan.to.int", broken);
        } catch (Throwable t) {
            err("chain.nan.to.int", t);
        }
    }
}