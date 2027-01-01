// Comparisons of every primitive type and ternary expressions with boxing.
public class Compare {
    static int imin = Integer.MIN_VALUE;
    static int imax = Integer.MAX_VALUE;
    static long lmin = Long.MIN_VALUE;
    static long lmax = Long.MAX_VALUE;
    static short smin = Short.MIN_VALUE;
    static byte bmin = Byte.MIN_VALUE;
    static byte bmax = Byte.MAX_VALUE;
    static float fnan = Float.NaN;
    static float fzero = 0.0f;
    static float fnegzero = -0.0f;
    static float finf = Float.POSITIVE_INFINITY;
    static float fninf = Float.NEGATIVE_INFINITY;
    static double dnan = Double.NaN;
    static double dzero = 0.0d;
    static double dnegzero = -0.0d;
    static double dinf = Double.POSITIVE_INFINITY;
    static double dninf = Double.NEGATIVE_INFINITY;

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void o(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value.getClass().getName() + " " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        intCompare();
        longCompare();
        mixedCompare();
        floatCompare();
        doubleCompare();
        compareMethods();
        charCompare();
        byteShortCompare();
        boxedCompare();
        ternaryBoxing();
        ternaryNumeric();
        shortCircuit();
    }

    static void intCompare() {
        p("int.7.gt.5", 7 > 5);
        p("int.5.gt.7", 5 > 7);
        p("int.5.gt.5", 5 > 5);
        p("int.5.ge.5", 5 >= 5);
        p("int.7.lt.5", 7 < 5);
        p("int.5.le.5", 5 <= 5);
        p("int.5.eq.5", 5 == 5);
        p("int.5.ne.5", 5 != 5);
        p("int.min.lt.max", imin < imax);
        p("int.max.lt.min", imax < imin);
        p("int.min.lt.min", imin < imin);
        p("int.min.eq.min", imin == imin);
        p("int.max.gt.max", imax > imax);
        p("int.negzero.like.eq", 0 == -0);
        p("int.minus.zero.gt.zero", -1 > 0);
        p("int.zero.gt.min", 0 > imin);
        p("int.overflowed.gt", imax + 1 > 0);
        p("int.overflowed.lt", imax + 1 < 0);
        int a = imax;
        int b = a + 1;
        p("int.wrap.comparison", b < a);
        int c = imin;
        p("int.min.negated.eq", -c == c);
    }

    static void longCompare() {
        p("long.max.gt.int.max", lmax > imax);
        p("long.min.lt.int.min", lmin < imin);
        p("long.min.lt.long.max", lmin < lmax);
        p("long.min.wrapped.to.max", -(lmin + 1L) == lmax);
        p("long.eq.of.int", imax == lmax);
        p("long.neg.compare", lmin < 0L);
        p("long.zero.gt.neg", 0L > lmin);
        p("long.compare.method", Long.compare(lmin, lmax) < 0);
        p("long.compare.method2", Long.compare(lmax, lmin) > 0);
        p("long.compare.equal", Long.compare(lmin, lmin) == 0);
        l("long.compare.values", Long.compare(lmin, lmax));
        l("long.compare.values2", Long.compare(lmax, lmin));
        l("long.compare.values3", Long.compare(5L, 5L));
        p("long.signed.shift.gt", lmax >> 63 < 0);
    }

    static void mixedCompare() {
        p("mixed.int.gt.long", imax > 5L);
        p("mixed.long.gt.int", 5L > imax);
        p("mixed.byte.gt.int", bmax > 1);
        p("mixed.short.gt.int", smin > -32769);
        p("mixed.char.gt.int", 'a' > 96);
        p("mixed.int.eq.char", 'A' == 65);
        p("mixed.byte.lt.long", bmin < 1L);
        p("mixed.overflowed.gt", imax + 1 > 0L);
        p("mixed.widened.eq", imin == (long) imin);
        p("mixed.narrowed.ne", (long) imin == imin);
        double d = (double) imax;
        p("mixed.long.to.double.eq", lmax == d);
        p("mixed.long.to.double.lt", lmax < d);
        float f = (float) imax;
        p("mixed.int.to.float.eq", imax == f);
        p("mixed.int.to.float.lt", imax < f);
        int neg = (int) (-4.9d);
        p("mixed.truncated.compare", neg == -4);
    }

    static void floatCompare() {
        p("float.nan.eq.nan", fnan == fnan);
        p("float.nan.ne.nan", fnan != fnan);
        p("float.nan.gt.zero", fnan > 0.0f);
        p("float.nan.lt.zero", fnan < 0.0f);
        p("float.nan.ge.zero", fnan >= 0.0f);
        p("float.nan.le.zero", fnan <= 0.0f);
        p("float.nan.ne.zero", fnan != 0.0f);
        p("float.negzero.eq.zero", fnegzero == fzero);
        p("float.negzero.lt.zero", fnegzero < fzero);
        p("float.negzero.ge.zero", fnegzero >= fzero);
        p("float.zero.eq.negzero", fzero == fnegzero);
        p("float.posinf.gt.max", finf > Float.MAX_VALUE);
        p("float.neginf.lt.min", fninf < -Float.MAX_VALUE);
        p("float.posinf.eq.posinf", finf == finf);
        p("float.neginf.ne.posinf", fninf == finf);
        p("float.negzero.eq.negzero", fnegzero == fnegzero);
        p("float.negzero.prod.sign", fnegzero * -1.0f < 0.0f);
        p("float.zero.prod.sign", fzero * -1.0f < 0.0f);
        p("float.nan.eq.result", (fnan == fnan));
        i("float.compare.nan.zero", Float.compare(fnan, 0.0f));
        i("float.compare.negzero.zero", Float.compare(fnegzero, fzero));
        i("float.compare.zero.negzero", Float.compare(fzero, fnegzero));
        i("float.compare.inf", Float.compare(finf, fninf));
        i("float.compare.equal", Float.compare(2.0f, 2.0f));
        i("float.compare.max.min", Float.compare(Float.MAX_VALUE, -Float.MAX_VALUE));
    }

    static void doubleCompare() {
        p("double.nan.eq.nan", dnan == dnan);
        p("double.nan.ne.nan", dnan != dnan);
        p("double.nan.gt.zero", dnan > 0.0d);
        p("double.nan.ge.zero", dnan >= 0.0d);
        p("double.nan.lt.zero", dnan < 0.0d);
        p("double.nan.le.zero", dnan <= 0.0d);
        p("double.nan.ne.zero", dnan != 0.0d);
        p("double.negzero.eq.zero", dnegzero == dzero);
        p("double.negzero.lt.zero", dnegzero < dzero);
        p("double.negzero.ge.zero", dnegzero >= dzero);
        p("double.zero.ge.negzero", dzero >= dnegzero);
        p("double.posinf.gt.max", dinf > Double.MAX_VALUE);
        p("double.neginf.lt.min", dninf < -Double.MAX_VALUE);
        p("double.posinf.ge.posinf", dinf >= dinf);
        p("double.neginf.lt.posinf", dninf < dinf);
        p("double.negzero.eq.negzero", dnegzero == dnegzero);
        p("double.negzero.div.sign", dnegzero / 3.0d < 0.0d);
        p("double.zero.plus.negzero", dzero + dnegzero > 0.0d);
        p("double.tiny.eq.zero", 5.0E-324d == 0.0d);
        p("double.max.gt.int.max", Double.MAX_VALUE > imax);
        p("double.min.gt.zero", Double.MIN_VALUE > 0.0d);
        i("double.compare.nan.zero", Double.compare(dnan, 0.0d));
        i("double.compare.negzero.zero", Double.compare(dnegzero, dzero));
        i("double.compare.zero.negzero", Double.compare(dzero, dnegzero));
        i("double.compare.nan.nan", Double.compare(dnan, dnan));
        i("double.compare.inf", Double.compare(dinf, Double.MAX_VALUE));
        i("double.compare.equal", Double.compare(-0.0d, -0.0d));
        l("double.compare.method", Double.compare(1.0d, 2.0d));
        p("double.long.compare", (double) lmin < (double) lmax);
        p("double.long.equal", (double) lmax == lmax);
    }

    static void compareMethods() {
        i("int.compare.min.max", Integer.compare(imin, imax));
        i("int.compare.max.min", Integer.compare(imax, imin));
        i("int.compare.equal", Integer.compare(imax, imax));
        i("int.compare.neg", Integer.compare(-5, 5));
        i("int.reverse.order", Integer.reverse(imin));
        i("int.reverse.bytes", Integer.reverseBytes(imax));
        i("int.compareUnsigned", Integer.compareUnsigned(-1, 1));
        i("int.compareUnsigned2", Integer.compareUnsigned(imin, 1));
        i("int.numberOfLeadingZeros", Integer.numberOfLeadingZeros(imin));
        i("int.numberOfTrailingZeros", Integer.numberOfTrailingZeros(imin));
        l("long.compareUnsigned", Long.compareUnsigned(lmax, 5L));
        l("long.negated.max", -lmax);
        i("integer.compareTo.boxed", Integer.valueOf(imax).compareTo(Integer.valueOf(imin)));
        i("integer.compareTo.boxed2", Integer.valueOf(5).compareTo(5));
        i("character.compare", Character.compare('a', 'b'));
        i("character.compare2", Character.compare('\u0000', '\uFFFF'));
        i("character.compare3", Character.compare('A', 'A'));
        p("string.compareTo", "abc".compareTo("abd") < 0);
        p("string.compareTo.empty", "".compareTo("a") < 0);
        p("string.compareTo.self", "z".compareTo("z") == 0);
        p("string.compareTo.prefix", "ab".compareTo("abc") < 0);
        p("string.equals", "x".equals(new String(new char[] {'x'})));
        p("string.equals.case", "aB".equals("aB".toUpperCase(java.util.Locale.ROOT)));
        p("string.identical.literal", "lit" == "li" + "t");
    }

    static void charCompare() {
        p("char.lt", 'a' < 'b');
        p("char.gt", 'b' > 'a');
        p("char.eq", 'a' == 'a');
        p("char.nul.gt.one", (char) 0 > (char) 1);
        p("char.max.gt.zero", Character.MAX_VALUE > 0);
        p("char.max.lt.neg", Character.MAX_VALUE < -1);
        p("char.compare.neg", (char) 5 < (char) -5);
        i("char.sub.truncated", (char) 5 - (char) 3);
        i("char.overflowed.sub", (char) 3 - (char) 5);
        p("char.overflowed.sub.gt", (char) 3 - (char) 5 > (char) 0);
        p("char.widened.compare", Character.MAX_VALUE > 65535L);
        p("char.boxed.compare", Character.valueOf('b').compareTo(Character.valueOf('a')) > 0);
    }

    static void byteShortCompare() {
        p("byte.lt", bmin < bmax);
        p("byte.neg.lt.zero", bmin < 0);
        p("byte.signed.compare", bmax > (byte) -1);
        p("byte.promoted", bmin > -129);
        p("byte.unsigned.view", (bmax & 0xFF) > (byte) 1);
        p("short.lt", smin < 32767);
        p("short.neg.lt", smin < (short) -1);
        p("short.max.gt", 32767 > smin);
        i("byte.unboxed", bmin);
        i("short.unboxed", smin);
        p("byte.eq.int", (byte) 5 == 5);
        p("short.eq.byte", (short) 5 == (byte) 5);
    }

    static void boxedCompare() {
        Integer boxedA = Integer.valueOf(127);
        Integer boxedB = Integer.valueOf(127);
        Integer boxedC = Integer.valueOf(128);
        Integer boxedD = Integer.valueOf(128);
        p("boxed.cache.eq", boxedA == boxedB);
        p("boxed.no.cache.eq", boxedC == boxedD);
        p("boxed.equals", boxedC.equals(boxedD));
        p("boxed.compareTo", boxedC.compareTo(boxedD) < 0);
        Long longA = Long.valueOf(lmax);
        Long longB = Long.valueOf(lmax);
        p("boxed.long.equals", longA.equals(longB));
        Double dblA = Double.valueOf(dnegzero);
        Double dblB = Double.valueOf(dzero);
        p("boxed.negzero.equals", dblA.equals(dblB));
        p("boxed.negzero.compare", dblA.compareTo(dblB) < 0);
        Double nanA = Double.valueOf(dnan);
        p("boxed.nan.equals", nanA.equals(Double.valueOf(dnan)));
        p("boxed.nan.compare", nanA.compareTo(Double.valueOf(dnan)) == 0);
        p("boxed.unbox.gt", boxedC.intValue() > 127);
        Character chA = Character.valueOf((char) 5);
        p("boxed.char.compare", chA.compareTo(Character.valueOf((char) 6)) < 0);
        o("boxed.null.equals", Integer.valueOf(1).equals(null));
        Boolean bt = Boolean.valueOf(true);
        p("boxed.boolean", bt.booleanValue());
        p("boxed.boolean.eq", Boolean.valueOf(true).equals(Boolean.TRUE));
    }

    static void ternaryBoxing() {
        Object asInt = true ? Integer.valueOf(3) : 4;
        o("ternary.boxed.and.literal", asInt);
        Object asLong = false ? Integer.valueOf(3) : 4L;
        o("ternary.boxed.and.long", asLong);
        Object both = true ? Integer.valueOf(1) : Integer.valueOf(2);
        o("ternary.both.boxed", both);
        Number mixed = false ? 1 : 2L;
        o("ternary.mixed.numeric", mixed);
        Number promoted = true ? 1 : 2L;
        o("ternary.promoted.numeric", promoted);
        int unboxed = true ? Integer.valueOf(7) : 8;
        i("ternary.unboxes.true", unboxed);
        int unboxedFalse = false ? Integer.valueOf(7) : 8;
        i("ternary.unboxes.false", unboxedFalse);
        long widened = true ? 5 : 5L;
        l("ternary.widens.long", widened);
        double toDouble = true ? 1 : 2L;
        System.out.println("ternary.toDouble: " + toDouble);
        char charResult = true ? 'a' : 66;
        i("ternary.charResult", charResult);
        Object nested = false ? (true ? Integer.valueOf(1) : null) : Integer.valueOf(9);
        o("ternary.nested.false", nested);
        Object nestedTrue = true ? (true ? Integer.valueOf(1) : null) : Integer.valueOf(9);
        o("ternary.nested.true", nestedTrue);
        Object nullBranch = false ? null : (Object) null;
        o("ternary.both.null", nullBranch);
        try {
            Integer missing = null;
            int value = true ? missing : 0;
            i("ternary.null.unbox", value);
        } catch (Throwable t) {
            err("ternary.null.unbox", t);
        }
        try {
            Object boxed = false ? Integer.valueOf(1) : null;
            long back = (Long) (boxed);
            l("ternary.null.cast", back);
        } catch (Throwable t) {
            err("ternary.null.cast", t);
        }
        try {
            Boolean flag = null;
            p("ternary.null.boolean", flag ? true : false);
        } catch (Throwable t) {
            err("ternary.null.boolean", t);
        }
        try {
            Object notAnInt = true ? Integer.valueOf(1) : "text";
            int wrong = (Integer) notAnInt;
            i("ternary.reference.mix", wrong);
        } catch (Throwable t) {
            err("ternary.reference.mix", t);
        }
    }

    static void ternaryNumeric() {
        float f = true ? 1.5f : 2.0f;
        System.out.println("ternary.float.true: " + f);
        float g = false ? 1.5f : 2.0f;
        System.out.println("ternary.float.false: " + g);
        double h = true ? 1 : 2.0d;
        System.out.println("ternary.mixedDouble: " + h);
        double k = false ? 1L : 2.0d;
        System.out.println("ternary.mixedDouble2: " + k);
        p("ternary.condition.gt", 5 > 3 ? true : false);
        p("ternary.condition.nan", (fnan == fnan) ? true : false);
        p("ternary.condition.negzero", (dnegzero == 0.0d) ? true : false);
        int chain = (imax > 0 ? 1 : 0) + (imin < 0 ? 10 : 0);
        i("ternary.chained", chain);
        int nested = imax > 0 ? (imin < 0 ? 2 : 3) : 4;
        i("ternary.nested.value", nested);
        int zero = 0;
        int pick = zero == 0 ? 1 : 1 / zero;
        i("ternary.lazy.right", pick);
        int pick2 = zero != 0 ? 1 / zero : 5;
        i("ternary.lazy.left", pick2);
        int limitPick = imin == imin ? Integer.MIN_VALUE : Integer.MAX_VALUE;
        i("ternary.limit.pick", limitPick);
    }

    static void shortCircuit() {
        int divisor = 0;
        try {
            boolean guarded = divisor != 0 && 10 / divisor > 1;
            p("and.short.circuit", guarded);
        } catch (Throwable t) {
            err("and.short.circuit", t);
        }
        boolean orResult = divisor == 0 || 10 / divisor > 1;
        p("or.short.circuit", orResult);
        hits = 0;
        boolean left = alwaysFalse() || alwaysFalse();
        p("or.evaluates.right", left);
        i("or.evaluations", hits);
        hits = 0;
        boolean left2 = alwaysFalse() && alwaysTrue();
        p("and.stops.on.false", left2);
        i("and.evaluations", hits);
        hits = 0;
        boolean right2 = alwaysTrue() && alwaysFalse();
        p("and.stops.on.false2", right2);
        i("and.evaluations2", hits);
        hits = 0;
        boolean both = alwaysFalse() & alwaysTrue();
        p("and.non.short", both);
        i("and.non.short.evaluations", hits);
        hits = 0;
        boolean either = alwaysTrue() | alwaysFalse();
        p("or.non.short", either);
        i("or.non.short.evaluations", hits);
        hits = 0;
        boolean xor = alwaysFalse() ^ true;
        p("xor.boolean", xor);
        i("xor.evaluations", hits);
        try {
            boolean broken = divisor == 1 && 10 / divisor > 1;
            p("and.exception", broken);
        } catch (Throwable t) {
            err("and.exception", t);
        }
        p("xor.mixed.truth", (5 > 3) ^ (2 > 4));
        p("not.truth", !(fnan == fnan));
    }

    // Counts how often an operand was really evaluated.
    static int hits = 0;

    static boolean alwaysFalse() {
        hits++;
        return false;
    }

    static boolean alwaysTrue() {
        hits++;
        return true;
    }
}