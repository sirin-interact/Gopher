// Floating point arithmetic on float and double.
public class Floats {
    // Non-final fields, so that javac cannot fold the values into constants.
    static double f0 = 0.0d;
    static double fmin1 = -1.0d;
    static float g0 = 0.0f;
    static float gmin1 = -1.0f;
    static double half = 0.5d;
    static double third = 1.0d / 3.0d;
    static float tenth = 0.1f;
    static double pi = 3.141592653589793d;

    static void dd(String label, double value) {
        System.out.println(label + ": " + Double.toString(value));
    }

    static void f(String label, float value) {
        System.out.println(label + ": " + Float.toString(value));
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        zeroSigns();
        limitsAndInf();
        nanBehaviour();
        floatArith();
        doubleArith();
        divByZero();
        doubleRemainder();
        fma();
        ulpAndNext();
        prints();
        conversions();
        comparisons();
        compoundAndOrder();
    }

    static void zeroSigns() {
        dd("zero.positive", f0);
        dd("zero.negative", -f0);
        dd("zero.negated.zero", -(-f0));
        dd("zero.sum.of.signed", f0 + -f0);
        dd("zero.product.of.signed", f0 * -f0);
        dd("zero.one.over.signed", 1.0d / f0);
        dd("zero.signed.over.signed", -f0 / -f0);
        bl("zero.positive.eq", f0 == -f0);
        f("zero.float.positive", g0);
        f("zero.float.negative", -g0);
        dd("zero.in.compare", f0 > -f0 ? 1.0d : 0.0d);
        f("zero.float.in.compare", g0 >= -g0 ? 1.0f : 0.0f);
        dd("zero.times.big", f0 * Double.MAX_VALUE);
        dd("zero.over.big", f0 / Double.MAX_VALUE);
        dd("zero.minus.small", f0 - 1e-300d);
    }

    static void limitsAndInf() {
        double max = Double.MAX_VALUE;
        double tiny = Double.MIN_VALUE;
        float maxf = Float.MAX_VALUE;
        float tinyf = Float.MIN_VALUE;
        dd("double.max", max);
        dd("double.max.plus.max", max + max);
        dd("double.max.times.two", max * 2.0d);
        dd("double.max.times.max", max * max);
        dd("double.max.overflow.neg", -max * 4.0d);
        dd("double.tiny", tiny);
        dd("double.tiny.half", tiny * half);
        dd("double.tiny.underflow", tiny * tiny);
        dd("double.min.normal", Double.MIN_NORMAL);
        dd("double.subnormal.div", tiny * 3.0d / tiny);
        dd("double.max.div.max", max / max);
        dd("double.max.over.two", max / 2.0d);
        dd("double.max.div.zero", max / f0);
        dd("double.zero.div.max", f0 / max);
        dd("double.one.div.zero", 1.0d / f0);
        dd("double.neg.one.div.zero", -1.0d / f0);
        dd("double.max.over.neg.zero", max / -f0);
        f("float.max", maxf);
        f("float.max.times.two", maxf * 2.0f);
        f("float.max.times.max", maxf * maxf);
        f("float.tiny", tinyf);
        f("float.tiny.underflow", (float) tiny);
        f("float.subnormal.div", tinyf * 3.0f / tinyf);
        f("float.one.div.zero", 1.0f / g0);
        f("float.one.div.neg.zero", 1.0f / -g0);
        f("float.max.div.zero", maxf / g0);
        f("float.neg.max.times.two", -maxf * 2.0f);
        dd("double.from.float.overflow", (double) maxf * 2.0d);
        double round = 1e300d * 1e300d;
        dd("double.scaled.overflow", round);
        double back = round / 1e300d;
        dd("double.scaled.back", back);
    }

    static void nanBehaviour() {
        double nan = Double.NaN;
        double nan2 = 0.0d / 0.0d;
        float fnan = Float.NaN;
        float fnan2 = 0.0f / 0.0f;
        dd("nan.value", nan);
        dd("nan.from.zero.div", nan2);
        dd("nan.plus.one", nan + 1.0d);
        dd("nan.times.zero", nan * 0.0d);
        dd("nan.over.nan", nan / nan);
        dd("nan.minus.nan", nan - nan);
        dd("nan.negated", -nan);
        dd("nan.abs", Math.abs(nan));
        bl("nan.eq.nan", nan == nan);
        bl("nan.ne.nan", nan != nan);
        bl("nan.lt.nan", nan < nan);
        bl("nan.gt.nan", nan > nan);
        bl("nan.le.nan", nan <= nan);
        bl("nan.ge.nan", nan >= nan);
        bl("nan.equals.nan", Double.valueOf(nan).equals(Double.valueOf(nan)));
        bl("nan.equals.nan.bits", Double.valueOf(nan).equals(Double.valueOf(nan2)));
        bl("fnan.equals.fnan", Float.valueOf(fnan).equals(Float.valueOf(fnan2)));
        bl("fnan.eq.fnan", fnan == fnan);
        bl("one.eq.nan", 1.0d == nan);
        bl("zero.ne.nan", 0.0d != nan);
        dd("nan.as.max", Math.max(1.0d, nan));
        dd("nan.max.first", Math.max(nan, 1.0d));
        dd("nan.max.first.swapped", Math.max(nan, 2.0d));
        dd("nan.min.first", Math.min(nan, 1.0d));
        dd("fnan.max", Math.max(fnan, 1.0f));
        dd("nan.sqrt", Math.sqrt(nan));
        dd("nan.pow", Math.pow(nan, 2.0d));
        dd("nan.log", Math.log(nan));
        f("fnan.value", fnan);
        f("fnan.plus.one", fnan + 1.0f);
        f("fnan.mul.zero", fnan * 0.0f);
        dd("nan.in.sum", 1.0d + nan + 2.0d);
        dd("nan.round", Math.round(nan));
        dd("nan.cast.to.long", (long) nan);
        dd("nan.cast.to.int", (int) nan);
        f("fnan.cast.to.int", (int) fnan);
        f("fnan.cast.to.long", (long) fnan);
        double big = 1e308d * 10.0d;
        dd("overflowed.value", big);
        dd("overflowed.negated", -big);
        double fromStr = Double.parseDouble("NaN");
        dd("parse.nan", fromStr);
        try {
            double fromStr2 = Double.parseDouble("Nan");
            dd("parse.nan.mixed.case", fromStr2);
        } catch (Throwable t) {
            err("parse.nan.mixed.case", t);
        }
        f("parse.fnan", Float.parseFloat("NaN"));
        ii("nan.comparable", Double.compare(nan, nan));
        ii("nan.compare.zero", Double.compare(nan, 0.0d));
        ii("zero.compare.nan", Double.compare(0.0d, nan));
    }

    static void floatArith() {
        f("float.add", 1.5f + 2.25f);
        f("float.add.cancel", 1.5f + -1.5f);
        f("float.sub", 3.0f - 1.25f);
        f("float.mul", 1.1f * 1.1f);
        f("float.mul.small", 0.1f * 0.1f);
        f("float.div", 1.0f / 3.0f);
        f("float.div.tenth", 1.0f / 10.0f);
        f("float.neg", -gmin1 * 7.5f);
        f("float.plus.unary", +gmin1);
        f("float.rounded.lots", 16777216.0f + 1.0f);
        f("float.rounded.lots2", 16777217.0f);
        f("float.rounded.lots3", 16777218.0f);
        f("float.big.mul", 16777215.0f * 2.0f);
        f("float.add.uneven", 0.1f + 0.2f);
        f("float.add.neg", -0.1f + 0.2f);
        f("float.mul.neg", -0.1f * 3.0f);
        f("float.sum.series", tenth + tenth + tenth + tenth);
        f("float.square.root", 2.0f * 2.0f * 2.0f);
        f("float.pow.compiled", (float) Math.pow(2.0f, 10.0f));
        f("float.exp", (float) StrictMath.exp(1.0f));
        f("float.scale", 1.0e-40f * 1.0e-40f);
        f("float.scale.up", 1.0e20f * 1.0e20f);
        f("float.sqrt", (float) Math.sqrt(2.0f));
        f("float.hypot", (float) Math.hypot(3.0f, 4.0f));
        f("float.abs.neg", Math.abs(-3.5f));
        f("float.abs.max", Math.abs(Float.MIN_VALUE));
        f("float.toString.max", Float.MAX_VALUE);
        f("float.toString.tiny", Float.MIN_VALUE);
        f("float.toString.inf", Float.POSITIVE_INFINITY);
        f("float.toString.neg.inf", Float.NEGATIVE_INFINITY);
        f("float.toString.nan", Float.NaN);
        f("float.toString.minus.zero", -g0);
        f("float.compare.big", Float.MAX_VALUE + 1.0f);
        f("float.cast.down", (float) (1.0d / 3.0d));
        f("float.cast.from.long", (float) 9007199254740993L);
    }

    static void doubleArith() {
        dd("double.add", 1.5d + 2.25d);
        dd("double.add.cancel", 1.5d + -1.5d);
        dd("double.sub", 3.0d - 1.25d);
        dd("double.mul", 1.1d * 1.1d);
        dd("double.div", 1.0d / 3.0d);
        dd("double.add.uneven", 0.1d + 0.2d);
        dd("double.add.neg", -0.1d + 0.2d);
        dd("double.mul.neg", -0.1d * 3.0d);
        dd("double.mul.neg.zero", -0.1d * -3.0d);
        dd("double.sum.series", third + third + third + third);
        dd("double.sum.series2", third * 3.0d);
        dd("double.big.add", 1e16d + 1.0d);
        dd("double.big.add2", 1e17d + 1.0d);
        dd("double.big.add3", 1e18d + 1.0d);
        dd("double.big.add4", 1e19d + 1.0d);
        dd("double.big.add5", 9007199254740992.0d + 1.0d);
        dd("double.big.add6", 9007199254740993.0d + 1.0d);
        dd("double.halves", 0.5d + 0.25d + 0.125d);
        dd("double.pow", Math.pow(2.0d, 64.0d));
        dd("double.pow.neg", Math.pow(-2.0d, 3.0d));
        dd("double.pow.fraction", Math.pow(-8.0d, 1.0d / 3.0d));
        dd("double.sqrt.neg", Math.sqrt(-1.0d));
        dd("double.sqrt.big", Math.sqrt(1e20d));
        dd("double.log.one", Math.log(1.0d));
        dd("double.log.zero", Math.log(f0));
        dd("double.exp.big", StrictMath.exp(1000.0d));
        dd("double.exp.neg.big", Math.exp(-1000.0d));
        dd("double.abs.neg", Math.abs(-3.5d));
        dd("double.abs.zero", Math.abs(-f0));
        dd("double.hypot", Math.hypot(3.0d, 4.0d));
        dd("double.hypot.inf", Math.hypot(Double.MAX_VALUE, 1.0d));
        dd("double.pi", pi);
        dd("double.pi.mul", pi * 2.0d);
    }

    static void divByZero() {
        dd("div.zero.over.zero", fmin1 / f0);
        dd("div.zero.over.pos", 1.0d / f0);
        dd("div.zero.over.neg", -1.0d / f0);
        dd("div.big.over.zero", Double.MAX_VALUE / f0);
        dd("div.neg.max.over.zero", -Double.MAX_VALUE / f0);
        dd("div.zero.over.big", f0 / Double.MAX_VALUE);
        dd("div.signed.over.zero", -f0 / f0);
        dd("div.tiny.over.zero", Double.MIN_VALUE / f0);
        f("div.float.zero.over.zero", gmin1 / g0);
        f("div.float.over.zero", 1.0f / g0);
        f("div.float.big.over.zero", Float.MAX_VALUE / g0);
        f("div.float.tiny.over.zero", Float.MIN_VALUE / g0);
        dd("div.zero.over.var", fmin1 / f0);
        double zero = 0.0d;
        dd("div.by.zero.var", 1.0d / zero);
        double negzero = -zero;
        dd("div.by.neg.zero", 1.0d / negzero);
        dd("mod.by.zero", 1.0d % 0.0d);
        dd("div.zero.pow.zero", Math.pow(0.0d, 0.0d));
        dd("pow.zero.neg", Math.pow(0.0d, -1.0d));
        dd("pow.neg.zero.exp", Math.pow(-0.0d, -1.0d));
    }

    static void doubleRemainder() {
        dd("rem.5.2", 5.0d % 2.0d);
        dd("rem.minus.5.2", -5.0d % 2.0d);
        dd("rem.5.minus.2", 5.0d % -2.0d);
        dd("rem.minus.minus", -5.0d % -2.0d);
        dd("rem.neg.zero.mod", -5.0d % 0.0d);
        dd("rem.exact", 4.0d % 2.0d);
        dd("rem.exact.signed", 4.0d % -2.0d);
        dd("rem.small.mod.big", 1.0d % 3.0d);
        dd("rem.by.zero.nan", 1.0d % 0.0d);
        dd("rem.zero.by.big", 0.0d % 3.0d);
        dd("rem.signed.zero", -0.0d % 3.0d);
        dd("rem.big.mod.big", Double.MAX_VALUE % Double.MAX_VALUE);
        dd("rem.max.mod.two", Double.MAX_VALUE % 2.0d);
        dd("rem.tiny.mod.two", Double.MIN_VALUE % 2.0d);
        dd("rem.zero.mod.zero", 0.0d % 0.0d);
        dd("rem.neg.zero.mod.zero", -0.0d % -0.0d);
        dd("rem.pi", pi % 1.0d);
        dd("rem.pi.two", pi % 2.0d);
        dd("rem.half", 2.5d % 2.0d);
        dd("rem.neg.half", -2.5d % 2.0d);
        dd("rem.ieee.neg", Math.IEEEremainder(-1.5d, 1.0d));
        dd("ieee.half", Math.IEEEremainder(2.5d, 2.0d));
        dd("ieee.neg.half", Math.IEEEremainder(3.5d, 2.0d));
        dd("ieee.exact", Math.IEEEremainder(4.0d, 2.0d));
        dd("ieee.zero.mod", Math.IEEEremainder(1.0d, 0.0d));
        dd("ieee.nan", Math.IEEEremainder(Double.NaN, 1.0d));
        dd("ieee.big", Math.IEEEremainder(Double.MAX_VALUE, 1.0d));
        dd("ieee.rint.half", Math.IEEEremainder(-0.5d, 1.0d));
        f("frem.5.2", 5.0f % 2.0f);
        f("frem.neg", -5.0f % 2.0f);
        f("frem.by.zero", 1.0f % 0.0f);
        f("frem.neg.zero", -5.0f % 0.0f);
        f("frem.exact", 4.0f % 2.0f);
        f("frem.small", 1.0f % 3.0f);
        f("frem.max", Float.MAX_VALUE % 2.0f);
        f("frem.pi", 3.1415927f % 1.0f);
        double rem = 7.0d;
        rem %= 3.0d;
        dd("compound.rem", rem);
        rem = -7.0d;
        rem %= 3.0d;
        dd("compound.rem.neg", rem);
        rem %= 0.0d;
        dd("compound.rem.zero", rem);
    }

    static void fma() {
        double fma = Math.fma(3.0d, 4.0d, 5.0d);
        dd("fma.exact", fma);
        double fma2 = Math.fma(1.0d + 1e-16d, 1.0d, -1.0d);
        dd("fma.tight", fma2);
        dd("fma.plus.one", 1.0d + 1e-16d + 1.0d - 1.0d);
        double fma3 = Math.fma(Double.MAX_VALUE, 2.0d, 1.0d);
        dd("fma.overflow", fma3);
        double fma4 = Math.fma(Double.MAX_VALUE, half, 1.0d);
        dd("fma.rounded.back", fma4);
        double fma5 = Math.fma(-3.0d, 4.0d, 5.0d);
        dd("fma.negative", fma5);
        double fma6 = Math.fma(0.0d, Double.MAX_VALUE, 1.0d);
        dd("fma.zero.first", fma6);
        double fma7 = Math.fma(1.0d, 0.0d, Double.MAX_VALUE);
        dd("fma.zero.second", fma7);
        double fma8 = Math.fma(1.0d, 0.0d, -Double.MAX_VALUE);
        dd("fma.zero.neg.second", fma8);
        double fma9 = Math.fma(1.0d / third, third, -1.0d);
        dd("fma.third", fma9);
        double fma10 = (1.0d / third) * third - 1.0d;
        dd("fma.third.separate", fma10);
        double fma11 = Math.fma(Double.NaN, 1.0d, 1.0d);
        dd("fma.nan", fma11);
        double fma12 = Math.fma(Double.POSITIVE_INFINITY, 0.0d, 1.0d);
        dd("fma.inf.zero", fma12);
        double fma13 = Math.fma(1.0d, 1.0d, Double.POSITIVE_INFINITY);
        dd("fma.plus.inf", fma13);
        double fma14 = Math.fma(-1.0d, -1.0d, Double.MAX_VALUE * 2.0d);
        dd("fma.inf.addend", fma14);
        float ffma = Math.fma(3.0f, 4.0f, 5.0f);
        f("fma.float", ffma);
        float ffma2 = Math.fma(1.0f + 1e-7f, 1.0f, -1.0f);
        f("fma.float.tight", ffma2);
        float ffma3 = Math.fma(1e20f, 1e20f, 1.0f);
        f("fma.float.overflow", ffma3);
        float ffma4 = Math.fma(0.0f, 1e30f, 1.0f);
        f("fma.float.zero", ffma4);
        float ffma5 = Math.fma(-3.0f, 0.0f, -1.0f);
        f("fma.float.neg.zero", ffma5);
        dd("fma.strict", Math.fma(1.0d / third, third, -1.0d));
    }

    static void ulpAndNext() {
        double one = 1.0d;
        dd("ulp.one", Math.ulp(one));
        dd("ulp.zero", Math.ulp(f0));
        dd("ulp.signed.zero", Math.ulp(-f0));
        dd("ulp.max", Math.ulp(Double.MAX_VALUE));
        dd("ulp.tiny", Math.ulp(Double.MIN_VALUE));
        dd("ulp.nan", Math.ulp(Double.NaN));
        dd("ulp.neg", Math.ulp(-2.5d));
        f("ulp.float.one", Math.ulp(1.0f));
        f("ulp.float.max", Math.ulp(Float.MAX_VALUE));
        f("ulp.float.zero", Math.ulp(g0));
        f("ulp.float.neg", Math.ulp(-3.0f));
        dd("nextUp.one", Math.nextUp(one));
        dd("nextUp.zero", Math.nextUp(f0));
        dd("nextUp.signed.zero", Math.nextUp(-f0));
        dd("nextUp.neg.one", Math.nextUp(-1.0d));
        dd("nextUp.max", Math.nextUp(Double.MAX_VALUE));
        dd("nextUp.tiny", Math.nextUp(Double.MIN_VALUE));
        dd("nextUp.nan", Math.nextUp(Double.NaN));
        dd("nextUp.inf", Math.nextUp(Double.POSITIVE_INFINITY));
        f("nextUp.float.one", Math.nextUp(1.0f));
        f("nextUp.float.zero", Math.nextUp(g0));
        f("nextUp.float.neg.zero", Math.nextUp(-g0));
        f("nextUp.float.max", Math.nextUp(Float.MAX_VALUE));
        f("nextUp.float.inf", Math.nextUp(Float.POSITIVE_INFINITY));
        dd("nextDown.one", Math.nextDown(one));
        dd("nextDown.zero", Math.nextDown(f0));
        dd("nextDown.signed.zero", Math.nextDown(-f0));
        dd("nextDown.pos.zero", Math.nextDown(f0) + 0.0d);
        dd("nextDown.max", Math.nextDown(Double.MAX_VALUE));
        dd("nextDown.nan", Math.nextDown(Double.NaN));
        f("nextDown.float.one", Math.nextDown(1.0f));
        f("nextDown.float.zero", Math.nextDown(g0));
        double up = Math.nextUp(Math.nextUp(1.0d));
        dd("nextUp.twice", up);
        double down = Math.nextDown(Math.nextDown(1.0d));
        dd("nextDown.twice", down);
        ii("bits.double.one", Double.doubleToLongBits(1.0d));
        ii("bits.double.signed.zero", Double.doubleToLongBits(-0.0d));
        ii("bits.double.nan", Double.doubleToLongBits(Double.NaN));
        f("bits.float.signed.zero", Float.floatToIntBits(-0.0f));
        f("bits.float.one", Float.floatToIntBits(1.0f));
        bl("rawBits.signed.zero", Double.doubleToRawLongBits(-0.0d) == Double.doubleToLongBits(-0.0d));
        bl("rawBits.nan", Double.doubleToRawLongBits(Double.NaN) == Double.doubleToLongBits(Double.NaN));
        dd("roundtrip.signed.zero", Double.longBitsToDouble(Double.doubleToLongBits(-0.0d)));
        dd("roundtrip.nan", Double.longBitsToDouble(Double.doubleToLongBits(Double.NaN)));
        f("roundtrip.float", Float.intBitsToFloat(Float.floatToIntBits(-1.5f)));
    }

    static void mathMethods() {
        dd("abs.minus", Math.abs(-2.5d));
        dd("abs.max", Math.abs(Double.MIN_VALUE));
        dd("abs.signed.zero", Math.abs(-f0));
        dd("abs.maxvalue", Math.abs(Double.MAX_VALUE));
        dd("floor.2.7", Math.floor(2.7d));
        dd("floor.minus.2.7", Math.floor(-2.7d));
        dd("floor.signed.zero", Math.floor(-f0));
        dd("floor.neg.zero", Math.floor(-0.5d));
        dd("ceil.2.1", Math.ceil(2.1d));
        dd("ceil.minus.2.1", Math.ceil(-2.1d));
        dd("ceil.neg.zero", Math.ceil(-0.5d));
        dd("rint.half.even", Math.rint(0.5d));
        dd("rint.half.even2", Math.rint(1.5d));
        dd("rint.half.even3", Math.rint(2.5d));
        dd("rint.neg.half", Math.rint(-0.5d));
        dd("rint.signed.zero", Math.rint(-f0));
        dd("round.half.up", Math.round(0.5d));
        dd("round.neg.half", Math.round(-0.5d));
        dd("round.nan", Math.round(Double.NaN));
        dd("round.big", Math.round(1e30d));
        dd("round.neg.big", Math.round(-1e30d));
        ii("round.min.int", Math.round(-2147483900.0d));
        ii("round.max.int", Math.round(2147483600.0d));
        dd("signum.pos", Math.signum(1.5d));
        dd("signum.neg", Math.signum(-1.5d));
        dd("signum.signed.zero", Math.signum(-f0));
        dd("signum.nan", Math.signum(Double.NaN));
        dd("exp0", Math.exp(f0));
        dd("expm1", Math.expm1(1e-5d));
        dd("expm1.small", Math.expm1(0.0d));
        dd("log1p", Math.log1p(1e-5d));
        dd("log10", Math.log10(1000.0d));
        dd("log10.zero", Math.log10(f0));
        dd("cbrt", Math.cbrt(27.0d));
        dd("cbrt.neg", Math.cbrt(-27.0d));
        dd("cbrt.zero", Math.cbrt(-f0));
        dd("hypot.over", Math.hypot(3.0d, 4.0d));
        dd("scalb", Math.scalb(1.0d, 3));
        dd("scalb.neg", Math.scalb(1.0d, -3));
        dd("scalb.big", Math.scalb(1.0d, 1024));
        dd("getExponent", Math.getExponent(1.0d));
        dd("getExponent.zero", Math.getExponent(f0));
        dd("getExponent.max", Math.getExponent(Double.MAX_VALUE));
        dd("min.even", Math.min(-0.0d, 0.0d));
        dd("min.swapped", Math.min(0.0d, -0.0d));
        dd("max.even", Math.max(-0.0d, 0.0d));
        dd("max.swapped", Math.max(0.0d, -0.0d));
        dd("clamp.low", Math.clamp(-5.0d, 0.0d, 1.0d));
        dd("clamp.high", Math.clamp(5.0d, 0.0d, 1.0d));
        dd("clamp.inside", Math.clamp(0.5d, 0.0d, 1.0d));
        // fmin and fmax are missing here, only min and max exist on Math.
        dd("fmin.replaced", Math.min(Double.NaN, 1.0d));
        dd("fmax.replaced", Math.max(Double.NaN, 1.0d));
        dd("min.normal", Math.min(1.0d, 2.0d));
        dd("trig.zero", Math.sin(f0));
        dd("trig.one", Math.cos(pi));
        dd("trig.tan", Math.tan(pi));
        dd("tanh", Math.tanh(1.0d));
        dd("tanh.big", Math.tanh(1000.0d));
        dd("sinh", Math.sinh(1.0d));
        dd("sinh.neg", Math.sinh(-1.0d));
        dd("cosh", Math.cosh(0.0d));
        dd("atan2", Math.atan2(1.0d, 1.0d));
        dd("atan2.neg", Math.atan2(-1.0d, -1.0d));
        dd("cbrt.strict", StrictMath.cbrt(27.0d));
        dd("strict.exp", StrictMath.exp(1.0d));
        dd("strict.log", StrictMath.log(pi));
        dd("strict.pow", StrictMath.pow(2.0d, 10.0d));
        dd("strict.sqrt", StrictMath.sqrt(2.0d));
        dd("strict.sin", StrictMath.sin(pi));
        dd("strict.cos", StrictMath.cos(pi));
        dd("strict.tan", StrictMath.tan(pi));
        dd("strict.asin", StrictMath.asin(0.5d));
        dd("strict.acos", StrictMath.acos(0.5d));
        dd("strict.atan", StrictMath.atan(1.0d));
        dd("strict.ceil", StrictMath.ceil(-2.1d));
        dd("strict.floor", StrictMath.floor(-2.7d));
        dd("strict.rint", StrictMath.rint(2.5d));
        dd("strict.round", StrictMath.round(-0.5d));
        dd("strict.minus", StrictMath.min(-0.0d, 0.0d));
        dd("strict.maxplus", StrictMath.max(-0.0d, 0.0d));
        dd("strict.abs", StrictMath.abs(-2.5d));
        dd("strict.hypot", StrictMath.hypot(3.0d, 4.0d));
        dd("strict.scalb", StrictMath.scalb(1.0d, -3));
        dd("strict.expm1", StrictMath.expm1(1e-5d));
        dd("strict.log10", StrictMath.log10(100.0d));
        dd("strict.log1p", StrictMath.log1p(1e-5d));
        dd("strict.exponent", StrictMath.getExponent(4.0d));
        dd("strict.expm1.zero", StrictMath.expm1(-0.0d));
        dd("strict.pow.zero", StrictMath.pow(0.0d, 0.0d));
        dd("strict.pow.two", StrictMath.pow(2.0d, 8.0d));
        dd("strict.sqrt.neg", StrictMath.sqrt(-4.0d));
        dd("strict.sin.one", StrictMath.sin(1.0d));
        dd("strict.log.two", StrictMath.log(2.0d));
        bl("strict.strict.eq", StrictMath.exp(1.0d) == Math.exp(1.0d));
        bl("strict.strict.pow.eq", StrictMath.pow(3.0d, 2.0d) == Math.pow(3.0d, 2.0d));
        dd("pow.eq.strict", Math.pow(3.0d, 2.0d));
    }

    static void prints() {
        dd("print.zero", 0.0d);
        dd("print.signed.zero", -0.0d);
        dd("print.tiny", Double.MIN_VALUE);
        dd("print.max", Double.MAX_VALUE);
        dd("print.one.third", 1.0d / 3.0d);
        dd("print.two.thirds", 2.0d / 3.0d);
        dd("print.point.one", 0.1d);
        dd("print.point.one.01", 0.1d + 0.01d);
        dd("print.big", 1.0d / 3.0d * 1e20d);
        dd("print.nan", Double.NaN);
        dd("print.inf", Double.POSITIVE_INFINITY);
        dd("print.neg.inf", Double.NEGATIVE_INFINITY);
        dd("print.neg.tiny", -Double.MIN_VALUE);
        dd("print.six.teens", 1e16d);
        dd("print.min.normal", Double.MIN_NORMAL);
        dd("print.exp", StrictMath.exp(1.0d));
        dd("print.pi", pi);
        f("fprint.zero", 0.0f);
        f("fprint.signed.zero", -0.0f);
        f("fprint.tiny", Float.MIN_VALUE);
        f("fprint.max", Float.MAX_VALUE);
        f("fprint.one.third", 1.0f / 3.0f);
        f("fprint.nan", Float.NaN);
        f("fprint.inf", Float.POSITIVE_INFINITY);
        f("fprint.neg.inf", Float.NEGATIVE_INFINITY);
        str("concat.zero", "zero: " + 0.0d);
        str("concat.signed", "signed: " + (-0.0d));
        str("concat.nan", "nan: " + Double.NaN);
        str("concat.obj", "obj: " + (Object) Double.valueOf(1.5d));
        str("concat.f", "f: " + (-1.25f));
        String zeroText = Double.toString(-0.0d);
        str("toString.signed", zeroText);
        bl("toString.signed.eq", zeroText.equals("-0.0"));
        dd("valueOf.signed", Double.valueOf(-0.0d).doubleValue());
        str("format.root", String.format(java.util.Locale.ROOT, "%.3f", 2.5d));
        str("format.root2", String.format(java.util.Locale.ROOT, "%e", 1234.5d));
        str("fformat.root", String.format(java.util.Locale.ROOT, "%g", 0.1234567f));
        bl("hash.nan", Double.valueOf(Double.NaN).hashCode() == Double.valueOf(0.0d / 0.0d).hashCode());
        bl("hash.signed", Double.valueOf(-0.0d).hashCode() == Double.valueOf(0.0d).hashCode());
    }

    static void conversions() {
        dd("to.long.1.9", (long) 1.9d);
        dd("to.long.minus.1.9", (long) -1.9d);
        dd("to.long.nan", (long) Double.NaN);
        dd("to.long.big", (long) 1e30d);
        dd("to.long.neg.big", (long) -1e30d);
        ii("to.long.max", (long) Double.MAX_VALUE);
        ii("to.long.min", (long) -Double.MAX_VALUE);
        ii("to.long.tiny", (long) Double.MIN_VALUE);
        ii("to.long.signed.tiny", (long) -Double.MIN_VALUE);
        ii("to.int.max", (int) Double.MAX_VALUE);
        ii("to.int.min", (int) -Double.MAX_VALUE);
        ii("to.int.nan", (int) Double.NaN);
        ii("to.int.big", (int) 1e30d);
        ii("to.byte.nan", (byte) Double.NaN);
        ii("to.char.nan", (char) Double.NaN);
        ii("to.int.from.long.nan", (int) (long) Double.NaN);
        f("to.int.float.nan", (int) Float.NaN);
        f("to.long.float.nan", (long) Float.NaN);
        f("to.int.float.big", (int) 1e30f);
        f("to.byte.float", (byte) 130.9f);
        dd("from.long.one", 1L);
        double wid = 3L;
        dd("from.long.double", wid);
        double wid2 = (long) Double.MAX_VALUE;
        dd("roundtrip.big", wid2);
        f("to.float.int", 16777217);
        f("to.float.big.long", 9007199254740993L);
        f("to.float.max.float", Float.MAX_VALUE);
        f("to.float.neg.tiny", -Float.MIN_VALUE);
        f("cast.float.down", (float) 1.7976931348623157d);
        dd("cast.float.up", (double) 16777217.5f);
        dd("cast.down.twice", (double) (float) (double) 1.1d);
        char c = 'A';
        ii("char.to.int", c);
        double fromChar = c;
        dd("char.to.double", fromChar);
        dd("int.to.double", 7);
        dd("double.to.int.div", (int) (7.0d / 2.0d));
        dd("negative.zero.cast", (int) -0.5d);
        ii("byte.cast.of.float", (byte) (float) 300.0d);
        ii("short.cast.of.float", (short) 40000.0f);
        dd("long.cast.of.neg", (double) (long) -3.7d);
        f("float.neg.zero.cast", -(float) 0.0d);
    }

    static void comparisons() {
        double max = Double.MAX_VALUE;
        bl("eq.signed.zero", 0.0d == -0.0d);
        bl("ne.signed.zero", 0.0d != -0.0d);
        bl("lt.signed.zero", -0.0d < 0.0d);
        bl("le.signed.zero", -0.0d <= 0.0d);
        bl("eq.nan", Double.NaN == Double.NaN);
        bl("ne.nan", Double.NaN != Double.NaN);
        bl("eq.inf", Double.POSITIVE_INFINITY == Double.POSITIVE_INFINITY);
        bl("ne.inf", Double.POSITIVE_INFINITY != Double.NEGATIVE_INFINITY);
        bl("gt.inf", Double.POSITIVE_INFINITY > max);
        bl("lt.max", max < Double.POSITIVE_INFINITY);
        bl("gt.nan.any", max > Double.NaN);
        bl("lt.nan.any", max < Double.NaN);
        ii("compare.eq", Double.compare(1.0d, 1.0d));
        ii("compare.nan.nan", Double.compare(Double.NaN, Double.NaN));
        ii("compare.zero.signed", Double.compare(-0.0d, 0.0d));
        ii("compare.signed.zero", Double.compare(0.0d, -0.0d));
        ii("compare.nan.zero", Double.compare(Double.NaN, 0.0d));
        ii("compare.zero.nan", Double.compare(0.0d, Double.NaN));
        ii("compare.inf", Double.compare(Double.POSITIVE_INFINITY, max));
        ii("compare.neg.inf", Double.compare(Double.NEGATIVE_INFINITY, max));
        ii("fcompare.signed", Float.compare(-0.0f, 0.0f));
        ii("fcompare.nan", Float.compare(Float.NaN, Float.NaN));
        ii("fcompare.nan.zero", Float.compare(Float.NaN, 0.0f));
        ii("fcompare.zero.nan", Float.compare(0.0f, Float.NaN));
        bl("min.zero.signed", Double.compare(Math.min(-0.0d, 0.0d), Math.min(0.0d, -0.0d)) == 0);
        bl("float.eq.int", 1.0f == 1);
        bl("float.ne.double", 1.0f == 1.0d);
        bl("double.eq.float", 1.0d == 1.0f);
        bl("float.gt.long", 1.0f > 0L);
        bl("int.eq.float.max", 1 == (int) Float.MAX_VALUE);
        double[] values = {1.0d, Double.NaN, 0.0d, -0.0d};
        for (int k = 0; k < values.length; k++) {
            double v = values[k];
            bl("array.eq.zero." + k, v == 0.0d);
            ii("array.compare.self." + k, Double.compare(v, v));
        }
        dd("sum.of.compared", Double.compare(1.0d, 2.0d) + Double.compare(2.0d, 1.0d));
    }

    static int counter = 0;

    static void compoundAndOrder() {
        double a = 1.5d;
        a += 2.25d;
        dd("compound.plus", a);
        a -= 0.75d;
        dd("compound.minus", a);
        a *= 3.0d;
        dd("compound.mul", a);
        a /= 4.0d;
        dd("compound.div", a);
        a %= 2.0d;
        dd("compound.rem", a);
        a += 0.1d;
        a += 0.2d;
        dd("compound.chain", a);
        float b = 1.5f;
        b *= 3.0f;
        f("compound.float", b);
        b /= 7.0f;
        f("compound.float.div", b);
        b %= 2.0f;
        f("compound.float.rem", b);
        double c = Double.MAX_VALUE;
        c *= 2.0d;
        dd("compound.overflow", c);
        double e = 1.0d;
        e /= 0.0d;
        dd("compound.by.zero", e);
        double g = 1.0d;
        g += Double.NaN;
        dd("compound.nan", g);
        double h = 2.0d;
        double i = 3.0d;
        dd("order.operand", h + i * h - h);
        double[] box = {1.0d};
        int[] idx = {0};
        double written = box[idx[0]] = box[idx[0]] + 0.5d;
        dd("array.side.effect", written);
        counter = 0;
        double step = nextStep(counter);
        dd("call.side.effect", step);
        ii("call.side.effect.count", counter);
        double thrown = safe();
        dd("after.exception", thrown);
        System.out.println("program.finished: 1");
    }

    static double nextStep(int value) {
        counter = value + 1;
        return counter * 0.25d;
    }

    static double safe() {
        try {
            double bad = 1.0d / 0.0d;
            return bad * 0.0d;
        } catch (Throwable t) {
            return 42.0d;
        } finally {
            counter = counter + 1;
        }
    }
}