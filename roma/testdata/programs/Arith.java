// Arithmetic on the integral primitive types.
public class Arith {
    // Non-final fields, so that javac cannot fold the limits into constants.
    static int imin = Integer.MIN_VALUE;
    static int imax = Integer.MAX_VALUE;
    static long lmin = Long.MIN_VALUE;
    static long lmax = Long.MAX_VALUE;
    static short smin = Short.MIN_VALUE;
    static short smax = Short.MAX_VALUE;
    static byte bmin = Byte.MIN_VALUE;
    static byte bmax = Byte.MAX_VALUE;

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
        System.out.println(label + ": " + (int) value + " '" + value + "'");
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        intAddSub();
        intMulOverflow();
        intDivision();
        intDivisionByZero();
        longArith();
        longDivision();
        longDivisionByZero();
        mixedOperands();
        charArith();
        byteArith();
        compoundAssign();
        unaryAndOrder();
    }

    static void intAddSub() {
        i("int.add.7.5", 7 + 5);
        i("int.add.minus", -7 + -5);
        i("int.add.mixed", imax + (-1));
        i("int.add.both.max", imax + imax);
        i("int.add.min.plus.one", imin + 1);
        i("int.add.min.plus.min", imin + imin);
        i("int.add.wrapped", imax + 2);
        i("int.sub.0.min", 0 - imin);
        i("int.sub.min.max", imin - imax);
        i("int.sub.max.min", imax - imin);
        i("int.sub.max.max", imax - imax);
        i("int.sub.underflow", imin - 1);
        i("int.sub.5.3", 5 - 3);
        i("int.sub.3.5", 3 - 5);
        i("int.sub.min.one", imin - 1);
    }

    static void intMulOverflow() {
        i("int.mul.6.7", 6 * 7);
        i("int.mul.minus", -6 * 7);
        i("int.mul.minus.minus", -6 * -7);
        i("int.mul.max.two", imax * 2);
        i("int.mul.max.max", imax * imax);
        i("int.mul.min.max", imin * imax);
        i("int.mul.min.min", imin * imin);
        i("int.mul.by.zero", imax * 0);
        i("int.mul.min.by.zero", imin * 0);
        i("int.mul.overflow", imax * 3);
    }

    static void intDivision() {
        i("int.div.7.2", 7 / 2);
        i("int.div.minus7.2", -7 / 2);
        i("int.div.7.minus2", 7 / -2);
        i("int.div.minus.minus", -7 / -2);
        i("int.div.exact", -8 / 2);
        i("int.div.max.two", imax / 2);
        i("int.div.max.one", imax / imax);
        i("int.div.min.max", imin / imax);
        i("int.div.min.one", imin / (-1));
        i("int.div.zero.numerator", 0 / imax);
        i("int.rem.7.2", 7 % 2);
        i("int.rem.minus7.2", -7 % 2);
        i("int.rem.7.minus2", 7 % -2);
        i("int.rem.min.minus", -7 % -2);
        i("int.rem.max.two", imax % 2);
        i("int.rem.min.two", imin % 2);
        i("int.rem.min.one", imin % (-1));
        i("int.rem.neg.max", imin % imax);
    }

    static void intDivisionByZero() {
        try {
            i("int.div.by.zero", 1 / 0);
        } catch (Throwable t) {
            err("int.div.by.zero", t);
        }
        try {
            i("int.rem.by.zero", 1 % 0);
        } catch (Throwable t) {
            err("int.rem.by.zero", t);
        }
        try {
            int zero = 0;
            i("int.div.by.zero.var", imin / zero);
        } catch (Throwable t) {
            err("int.div.by.zero.var", t);
        }
        try {
            long zero = 0L;
            l("int.div.by.zero.long", imax / zero);
        } catch (Throwable t) {
            err("int.div.by.zero.long", t);
        }
        try {
            i("int.rem.by.zero.min", imin % 0);
        } catch (Throwable t) {
            err("int.rem.by.zero.min", t);
        }
    }

    static void longArith() {
        l("long.add.7.5", 7L + 5L);
        l("long.add.mixed", lmax + 1L);
        l("long.add.wrapped", lmax + 2L);
        l("long.add.min.plus.min", lmin + lmin);
        l("long.sub.min.max", lmin - lmax);
        l("long.sub.min.one", lmin - 1L);
        l("long.sub.0.min", 0L - lmin);
        l("long.mul.max.two", lmax * 2L);
        l("long.mul.overflow", lmax * lmax);
        l("long.mul.min.min", lmin * lmin);
        l("long.neg.min", -lmin);
        l("long.neg.max", -lmax);
        l("long.neg.5", -5L);
        l("long.unary.plus", +5L);
        l("long.abs.min", -lmin + 1L);
        l("long.add.int", lmax + imax);
        l("long.sub.int", lmin - imin);
        l("long.bit.and", lmin & 0xFFL);
        l("long.bit.or", 0L | lmax);
        l("long.bit.xor", lmax ^ lmin);
    }

    static void longDivision() {
        l("long.div.7.2", 7L / 2L);
        l("long.div.minus7.2", -7L / 2L);
        l("long.div.7.minus2", 7L / -2L);
        l("long.div.min.minus", -7L / -2L);
        l("long.div.min.two", lmin / 2L);
        l("long.div.min.minus.one", lmin / (-1L));
        l("long.div.max.max", lmax / lmax);
        l("long.div.min.max", lmin / lmax);
        l("long.div.int", lmax / imax);
        l("long.rem.minus.3", -7L % 3L);
        l("long.rem.min.two", lmin % 2L);
        l("long.rem.min.one", lmin % (-1L));
        l("long.rem.max.two", lmax % 2L);
        l("long.div.by.int.min", lmin / imin);
        l("long.rem.by.int", lmax % imax);
        l("long.div.shifted", lmin / 4L);
        l("long.div.zero.numerator", 0L / lmax);
    }

    static void longDivisionByZero() {
        try {
            l("long.div.by.zero", 1L / 0L);
        } catch (Throwable t) {
            err("long.div.by.zero", t);
        }
        try {
            l("long.rem.by.zero", 1L % 0L);
        } catch (Throwable t) {
            err("long.rem.by.zero", t);
        }
        try {
            long zero = 0L;
            l("long.div.by.zero.min", lmin / zero);
        } catch (Throwable t) {
            err("long.div.by.zero.min", t);
        }
        try {
            l("long.div.by.int.zero", lmax / 0);
        } catch (Throwable t) {
            err("long.div.by.int.zero", t);
        }
    }

    static void mixedOperands() {
        long w1 = imin * imin;
        l("mixed.int.product.widened", w1);
        int n1 = (int) lmax;
        i("mixed.long.to.int", n1);
        int n2 = (int) lmin;
        i("mixed.long.min.to.int", n2);
        long w2 = imax * 3L;
        l("mixed.int.times.long", w2);
        i("mixed.long.div.int", (int) (lmax / imax));
        long w3 = (byte) 7 * (char) 'a';
        l("mixed.byte.char.product", w3);
        i("mixed.char.byte.sum", 'a' + (byte) 3);
    }

    static void charArith() {
        char a = 'a';
        char z = 'z';
        ch("char.letter", a);
        ch("char.plus.one", (char) (a + 1));
        ch("char.plus.big", (char) (a + 32));
        i("char.sub.chars", z - a);
        i("char.minus.int", a - 32);
        i("char.code.unicode", '\u00ff' + 1);
        i("char.max.plus.one", Character.MAX_VALUE + 1);
        ch("char.max", (char) Character.MAX_VALUE);
        ch("char.wrap", (char) (Character.MAX_VALUE + 1));
        ch("char.zero", (char) 0);
        ch("char.zero.minus.one", (char) (0 - 1));
        i("char.compare.operand", 'b' - 'a' + 1);
        char h = 'A';
        h += 1;
        ch("char.compound.plus", h);
        h -= 32;
        ch("char.compound.minus", h);
        try {
            char neg = (char) (-1);
            ch("char.negative", neg);
        } catch (Throwable t) {
            err("char.negative", t);
        }
    }

    static void byteArith() {
        b("byte.max", bmax);
        b("byte.min", bmin);
        b("byte.neg.max", (byte) -bmax);
        b("byte.neg.min", (byte) -bmin);
        b("byte.sum", (byte) (bmax + 1));
        b("byte.product", (byte) (bmax * bmax));
        i("byte.widened.sum", bmax + 1);
        i("byte.widened.product", bmax * bmax);
        b("byte.div", (byte) (100 / 7));
        b("byte.rem", (byte) (-100 % 7));
        b("byte.shift.down", (byte) (bmin >> 3));
        i("byte.signed.promote", bmin < 0 ? -1 : 1);
        byte x = 100;
        x *= 3;
        b("byte.compound.overflow", x);
        byte y = -100;
        y /= 7;
        b("byte.compound.div", y);
        y %= 7;
        b("byte.compound.rem", y);
        byte z = 3;
        z <<= 5;
        b("byte.compound.shift", z);
        byte w = 5;
        w = (byte) (w + w);
        b("byte.explicit.cast", w);
        short sh = 1000;
        s("short.max.holder", sh);
        sh *= 100;
        s("short.compound.overflow", sh);
        s("short.min.neg", (short) -smin);
        i("short.min.neg.int", -smin);
        s("short.cast.of.int", (short) 40000);
        s("short.cast.of.min", (short) imin);
        b("byte.cast.of.int", (byte) imax);
        b("byte.cast.of.long", (byte) lmin);
        b("byte.cast.of.max.long", (byte) lmax);
    }

    static void compoundAssign() {
        int n = imax;
        n += 1;
        i("int.compound.plus", n);
        n -= 1;
        i("int.compound.minus", n);
        n *= 2;
        i("int.compound.mul", n);
        n /= 3;
        i("int.compound.div", n);
        n %= 4;
        i("int.compound.rem", n);
        int m = imin;
        m /= -1;
        i("int.compound.div.minus.one", m);
        int p = imin;
        p <<= 31;
        i("int.compound.shl", p);
        int q = 1;
        q <<= 31;
        q >>>= 1;
        i("int.compound.usrl", q);
        int r = imax;
        r >>>= 31;
        i("int.compound.usrl.max", r);
        int s = 8;
        s >>= 70;
        i("int.compound.shr.large", s);
        s <<= 3;
        s |= 1;
        s ^= 7;
        s &= 14;
        i("int.compound.chain", s);
        try {
            int zero = 0;
            int d = 5;
            d /= zero;
            i("int.compound.div.zero", d);
        } catch (Throwable t) {
            err("int.compound.div.zero", t);
        }
        long lg = 5;
        lg *= 1000000L;
        l("long.compound.mul", lg);
        lg *= 1000000L;
        l("long.compound.mul.overflow", lg);
        float f = 1.5f;
        f *= 3.0f;
        System.out.println("float.compound.mul: " + f);
        double d2 = 1.0d;
        d2 += 0.5d;
        System.out.println("double.compound.plus: " + d2);
    }

    static void unaryAndOrder() {
        int a = 1;
        int b = 2;
        int c = 3;
        i("order.plus.plus.assign", a++ + a++);
        i("order.assign.add", b = b + b++);
        i("order.prefix", ++c);
        i("order.postfix", c++);
        i("order.postfix.used", c);
        int v = 5;
        v = v++ * v++;
        i("order.mul.side.effects", v);
        int w = 2;
        i("order.paren.add", (w++) + (w++) * (w++));
        int u = imin;
        i("order.negate.min", -u);
        i("order.double.negate", -(-u));
        i("order.bitwise.not.min", ~u);
        i("order.bitwise.not", ~0);
        int sum = 0;
        for (int k = 0; k < 5; k++) {
            sum = sum + k++ - 0;
        }
        i("order.loop.side.effect", sum);
        int idx = 0;
        int vals[] = {10, 20, 30};
        vals[idx] = 99;
        int read = vals[idx];
        i("array.index.side.effect", read);
        try {
            int bad = 4 / 0;
            i("order.exception.mid", bad);
        } catch (Throwable t) {
            err("order.exception.mid", t);
        }
        i("order.after.exception", 7 + 1);
        try {
            int nullish = nullDiv();
            i("order.returns.null", nullish);
        } catch (Throwable t) {
            err("order.returns.null", t);
        }
    }

    static int nullDiv() {
        String text = null;
        return text.length();
    }
}