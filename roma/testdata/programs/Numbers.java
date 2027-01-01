// BigInteger and BigDecimal arithmetic, radix parsing, unsigned math and boxing caches.
import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.util.Locale;

public class Numbers {
    // Non-final statics so that javac cannot fold the arithmetic into constants.
    static int maxI = Integer.MAX_VALUE;
    static long maxL = Long.MAX_VALUE;

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        bigIntegerArith();
        bigIntegerErrors();
        bigDecimal();
        bigDecimalErrors();
        parsing();
        unsigned();
        boxing();
    }

    static void bigIntegerArith() {
        BigInteger big = new BigInteger("123456789012345678901234567890");
        BigInteger neg = big.negate();
        BigInteger seven = BigInteger.valueOf(7);
        BigInteger three = BigInteger.valueOf(3);
        s("bi.big", big);
        s("bi.neg", neg);
        s("bi.add", big.add(neg));
        s("bi.add.seven", big.add(seven));
        s("bi.sub", neg.subtract(big));
        s("bi.mul", big.multiply(seven));
        s("bi.abs.neg", neg.abs());
        s("bi.abs.pos", big.abs());
        s("bi.signum.neg", neg.signum());
        s("bi.signum.zero", BigInteger.ZERO.signum());
        s("bi.pow.0", big.pow(0));
        s("bi.pow.3", BigInteger.valueOf(2).pow(63));
        s("bi.gcd", BigInteger.valueOf(462).gcd(BigInteger.valueOf(1071)));
        s("bi.gcd.coprime", BigInteger.valueOf(8).gcd(BigInteger.valueOf(15)));
        s("bi.modPow", BigInteger.valueOf(3).modPow(BigInteger.valueOf(13), BigInteger.valueOf(50)));
        s("bi.modPow.exp0", BigInteger.valueOf(3).modPow(BigInteger.ZERO, BigInteger.valueOf(50)));
        s("bi.modInverse", BigInteger.valueOf(7).modInverse(BigInteger.valueOf(11)));
        s("bi.multiplyAdd", BigInteger.valueOf(5).multiply(BigInteger.valueOf(7)).add(BigInteger.valueOf(3)));
        s("bi.and", BigInteger.valueOf(0b1100).and(BigInteger.valueOf(0b1010)));
        s("bi.or", BigInteger.valueOf(0b1100).or(BigInteger.valueOf(0b1010)));
        s("bi.xor", BigInteger.valueOf(0b1100).xor(BigInteger.valueOf(0b1010)));
        s("bi.andNot", BigInteger.valueOf(0b1100).andNot(BigInteger.valueOf(0b1010)));
        s("bi.not", BigInteger.valueOf(5).not());
        s("bi.setBit", BigInteger.valueOf(5).setBit(1));
        s("bi.clearBit", BigInteger.valueOf(5).clearBit(0));
        s("bi.flipBit", BigInteger.valueOf(5).flipBit(2));
        s("bi.testBit.0", BigInteger.valueOf(5).testBit(0));
        s("bi.testBit.1", BigInteger.valueOf(5).testBit(1));
        s("bi.bitLength", BigInteger.valueOf(-5).bitLength());
        s("bi.bitCount", BigInteger.valueOf(-5).bitCount());
        s("bi.shiftLeft", BigInteger.valueOf(1).shiftLeft(100));
        s("bi.shiftRight", BigInteger.valueOf(-1).shiftRight(64));
        s("bi.sqrt", BigInteger.valueOf(26).sqrt());
        s("bi.sqrt.square", BigInteger.valueOf(25).sqrt());
        s("bi.divide.trunc", BigInteger.valueOf(-7).divide(BigInteger.valueOf(2)));
        s("bi.remainder.trunc", BigInteger.valueOf(-7).remainder(BigInteger.valueOf(2)));
        s("bi.mod", BigInteger.valueOf(-7).mod(BigInteger.valueOf(2)));
        s("bi.mod.pos", BigInteger.valueOf(7).mod(BigInteger.valueOf(-2).abs()));
        s("bi.divide.big", new BigInteger("1000000000000000000000").divide(BigInteger.valueOf(7)));
        BigInteger[] dr = BigInteger.valueOf(-7).divideAndRemainder(BigInteger.valueOf(2));
        s("bi.divRem.0", dr[0]);
        s("bi.divRem.1", dr[1]);
        s("bi.compare", BigInteger.valueOf(-5).compareTo(BigInteger.valueOf(5)));
        s("bi.compare.eq", BigInteger.valueOf(5).compareTo(BigInteger.valueOf(5)));
        s("bi.min", BigInteger.valueOf(-5).min(BigInteger.valueOf(5)));
        s("bi.max", BigInteger.valueOf(-5).max(BigInteger.valueOf(5)));
        s("bi.equals", BigInteger.valueOf(5).equals(BigInteger.valueOf(5L)));
        s("bi.equals.other", BigInteger.valueOf(5).equals(Double.valueOf(5.0)));
        s("bi.equalsType.diff", BigInteger.valueOf(5).equals(BigDecimal.valueOf(5)));
        s("bi.hashcode", BigInteger.valueOf(12345).hashCode());
        s("bi.longValueExact", BigInteger.valueOf(123456).longValueExact());
        s("bi.toInt", BigInteger.valueOf(0b1010).intValue());
        s("bi.byteValue", BigInteger.valueOf(300).byteValue());
        s("bi.of", BigInteger.valueOf(Long.MIN_VALUE));
        s("bi.toString", new BigInteger("-42"));
        s("bi.fromString", new BigInteger("ff", 16));
    }

    static void bigIntegerErrors() {
        try {
            BigInteger.ONE.divide(BigInteger.ZERO);
        } catch (Throwable t) {
            err("bierr.divide0", t);
        }
        try {
            BigInteger.ONE.mod(BigInteger.ZERO);
        } catch (Throwable t) {
            err("bierr.mod0", t);
        }
        try {
            BigInteger.valueOf(2).pow(-1);
        } catch (Throwable t) {
            err("bierr.powNeg", t);
        }
        try {
            BigInteger.valueOf(4).modInverse(BigInteger.valueOf(8));
        } catch (Throwable t) {
            err("bierr.modInv", t);
        }
        try {
            BigInteger.valueOf(1).modInverse(BigInteger.ZERO);
        } catch (Throwable t) {
            err("bierr.modInv0", t);
        }
        try {
            BigInteger.valueOf(7).mod(BigInteger.valueOf(-2));
        } catch (Throwable t) {
            err("bierr.modNeg", t);
        }
        try {
            BigInteger.valueOf(3).modPow(BigInteger.valueOf(2), BigInteger.ZERO);
        } catch (Throwable t) {
            err("bierr.modPow0", t);
        }
        try {
            BigInteger.valueOf(1000000).longValueExact();
        } catch (Throwable t) {
            err("bierr.longExact", t);
        }
        try {
            BigInteger.valueOf(1000000).byteValueExact();
        } catch (Throwable t) {
            err("bierr.byteExact", t);
        }
    }

    static void bigDecimal() {
        BigDecimal one = new BigDecimal("1.005");
        for (RoundingMode m : RoundingMode.values()) {
            String name = m.name().toLowerCase(Locale.ROOT);
            try {
                s("bd.round." + name, one.setScale(2, m));
            } catch (Throwable t) {
                err("bd.round." + name, t);
            }
        }
        s("bd.half.even.down", new BigDecimal("2.345").setScale(2, RoundingMode.HALF_EVEN));
        s("bd.half.even.up", new BigDecimal("2.355").setScale(2, RoundingMode.HALF_EVEN));
        s("bd.scale", new BigDecimal("123.4500").scale());
        s("bd.precision", new BigDecimal("000.00123").precision());
        s("bd.unscaled", new BigDecimal("123.45").unscaledValue());
        s("bd.strip", new BigDecimal("123.4500").stripTrailingZeros());
        s("bd.strip.zero", new BigDecimal("0.00").stripTrailingZeros());
        s("bd.strip.zero.scale", new BigDecimal("0.00").stripTrailingZeros().scale());
        s("bd.double.valueOf", BigDecimal.valueOf(0.1));
        s("bd.double.new", new BigDecimal(0.1));
        s("bd.negZero", new BigDecimal("-0.0"));
        s("bd.negZero.scale", new BigDecimal("-0.0").scale());
        s("bd.negZero.sgn", new BigDecimal("-0.0").signum());
        s("bd.moveTo.0", new BigDecimal("123.456").movePointLeft(2));
        s("bd.moveTo.1", new BigDecimal("123.456").movePointRight(2));
        s("bd.scalePow", new BigDecimal("1.23").scaleByPowerOfTen(3));
        s("bd.round", new BigDecimal("123.45").round(MathContext.DECIMAL32));
        s("bd.negRound", new BigDecimal("-123.45").round(new MathContext(2)));
        s("bd.scale.neg", new BigDecimal("1200").setScale(-2));
        s("bd.scale.neg.round", new BigDecimal("1234").setScale(-2, RoundingMode.HALF_UP));
        s("bd.add", new BigDecimal("0.1").add(new BigDecimal("0.2")));
        s("bd.sub", new BigDecimal("0.3").subtract(new BigDecimal("0.1")));
        s("bd.mul", new BigDecimal("1.001").multiply(new BigDecimal("1.01")));
        s("bd.div.mc", new BigDecimal("1").divide(new BigDecimal("3"), MathContext.DECIMAL64));
        s("bd.div.7", new BigDecimal("10").divide(new BigDecimal("7"), 5, RoundingMode.HALF_UP));
        s("bd.div.7.halfEven", new BigDecimal("10").divide(new BigDecimal("7"), 5, RoundingMode.HALF_EVEN));
        s("bd.div.7.ceiling", new BigDecimal("-10").divide(new BigDecimal("7"), 5, RoundingMode.CEILING));
        s("bd.div.7.floor", new BigDecimal("-10").divide(new BigDecimal("7"), 5, RoundingMode.FLOOR));
        s("bd.div.7.unnec", new BigDecimal("10").divide(new BigDecimal("8"), 5, RoundingMode.UNNECESSARY));
        s("bd.div.scale0", new BigDecimal("10").divide(new BigDecimal("4"), 0, RoundingMode.DOWN));
        s("bd.compareTo", new BigDecimal("1.0").compareTo(new BigDecimal("1.00")));
        s("bd.equals", new BigDecimal("1.0").equals(new BigDecimal("1.00")));
        s("bd.equals.scale", new BigDecimal("1.0").equals(new BigDecimal("1.0")));
        s("bd.toPlain", new BigDecimal("1e10"));
        s("bd.toPlain.small", new BigDecimal("1e-10").toPlainString());
        s("bd.toString.small", new BigDecimal("0.0000000001"));
        s("bd.neg", new BigDecimal("2.5").negate());
        s("bd.abs", new BigDecimal("-2.5").abs());
        s("bd.abs.negZero", new BigDecimal("-0.0").abs());
        s("bd.longValue", new BigDecimal("123456789012345678901234567890.9").longValue());
        s("bd.intValue", new BigDecimal("123456789012345678901234567890.9").intValue());
        s("bd.valueOfZero", BigDecimal.valueOf(0L));
        s("bd.ZERO", BigDecimal.ZERO.add(new BigDecimal("2.0")));
    }

    static void bigDecimalErrors() {
        try {
            new BigDecimal("1").divide(new BigDecimal("3"));
        } catch (Throwable t) {
            err("bderr.divNonTerminating", t);
        }
        try {
            new BigDecimal("1").divide(BigDecimal.ZERO);
        } catch (Throwable t) {
            err("bderr.divByZero", t);
        }
        try {
            new BigDecimal("1.005").setScale(2, RoundingMode.UNNECESSARY);
        } catch (Throwable t) {
            err("bderr.unnecessary", t);
        }
        try {
            new BigDecimal("1.0").setScale(0);
        } catch (Throwable t) {
            err("bderr.setScaleLoss", t);
        }
        try {
            new BigDecimal("1.5").toBigIntegerExact();
        } catch (Throwable t) {
            err("bderr.toBigExact", t);
        }
        try {
            new BigDecimal("12345678901234567890").longValueExact();
        } catch (Throwable t) {
            err("bderr.longExact", t);
        }
    }

    static void parsing() {
        s("parse.int.ff16", Integer.parseInt("ff", 16));
        s("parse.int.negff16", Integer.parseInt("-ff", 16));
        s("parse.int.bin2", Integer.parseInt("1011", 2));
        s("parse.int.rad36", Integer.parseInt("zz", 36));
        s("parse.int.plus", Integer.parseInt("+42"));
        s("parse.int.max", Integer.parseInt("2147483647"));
        s("parse.int.min", Integer.parseInt("-2147483648"));
        s("parse.int.valueOf", Integer.valueOf("42"));
        s("parse.long.max", Long.parseLong("9223372036854775807"));
        s("parse.long.min", Long.parseLong("-9223372036854775808"));
        s("parse.long.radix", Long.parseLong("7fffffff", 16));
        s("parse.int.toStringRadix", Integer.toString(255, 2));
        s("parse.int.hexString", Integer.toHexString(-1));
        s("parse.int.binString", Integer.toBinaryString(-5));
        s("parse.int.decode", Integer.decode("0x1f"));
        s("parse.long.decode", Long.decode("-0X1F"));
        s("parse.digit", Character.digit('f', 16));
        s("parse.overflow", maxI + 1);
        s("parse.overflowL", maxL * 2);
        try {
            Integer.parseInt("2147483648");
        } catch (Throwable t) {
            err("perr.intOverflow", t);
        }
        try {
            Integer.parseInt("");
        } catch (Throwable t) {
            err("perr.empty", t);
        }
        try {
            Integer.parseInt(null);
        } catch (Throwable t) {
            err("perr.null", t);
        }
        try {
            Integer.parseInt(" 42");
        } catch (Throwable t) {
            err("perr.space", t);
        }
        try {
            Integer.parseInt("1 ");
        } catch (Throwable t) {
            err("perr.trailSpace", t);
        }
        try {
            Integer.parseInt("ff", 10);
        } catch (Throwable t) {
            err("perr.wrongRadix", t);
        }
        try {
            Integer.parseInt("ff", 1);
        } catch (Throwable t) {
            err("perr.radixLow", t);
        }
        try {
            Integer.parseInt("ff", 37);
        } catch (Throwable t) {
            err("perr.radixHigh", t);
        }
        try {
            Long.parseLong("9223372036854775808");
        } catch (Throwable t) {
            err("perr.longOverflow", t);
        }
        try {
            Integer.decode("0b101");
        } catch (Throwable t) {
            err("perr.decodePrefix", t);
        }
    }

    static void unsigned() {
        s("u.intStr", Integer.toUnsignedString(-1));
        s("u.intStr16", Integer.toUnsignedString(-1, 16));
        s("u.intLong", Integer.toUnsignedLong(-1));
        s("u.intRadixStr", Integer.toUnsignedString(-2, 16));
        s("u.longStr", Long.toUnsignedString(-1L));
        s("u.longStrRadix", Long.toUnsignedString(-1L, 16));
        s("u.longStr2", Long.toUnsignedString(42L, 2));
        s("u.longMaxStr", Long.toUnsignedString(maxL));
        s("u.parseMax", Long.parseUnsignedLong("18446744073709551615"));
        s("u.parse2_32", Long.parseUnsignedLong("4294967296"));
        s("u.parseRadix", Long.parseUnsignedLong("ffffffffffffffff", 16));
        s("u.divU", Long.divideUnsigned(-1L, 5L));
        s("u.remU", Long.remainderUnsigned(-1L, 5L));
        s("u.divU.self", Long.divideUnsigned(-1L, -1L));
        s("u.cmpU", Long.compareUnsigned(-1L, 1L));
        s("u.cmpU.eq", Long.compareUnsigned(5L, 5L));
        s("u.intDivU", Integer.divideUnsigned(-1, 3));
        s("u.intRemU", Integer.remainderUnsigned(-1, 3));
        try {
            Long.parseUnsignedLong("-1");
        } catch (Throwable t) {
            err("uerr.negSign", t);
        }
        try {
            Long.parseUnsignedLong("18446744073709551616");
        } catch (Throwable t) {
            err("uerr.over", t);
        }
    }

    static void boxing() {
        int lo = -129;
        int mid = 127;
        int hi = 128;
        b("box.lo", Integer.valueOf(lo) == Integer.valueOf(lo));
        b("box.mid", Integer.valueOf(mid) == Integer.valueOf(mid));
        b("box.hi", Integer.valueOf(hi) == Integer.valueOf(hi));
        b("box.midVsLo", Integer.valueOf(mid) == Integer.valueOf(lo));
        b("box.cacheBoundary", Integer.valueOf(127) == Integer.valueOf(127));
        b("box.outsideCache", Integer.valueOf(128) == Integer.valueOf(128));
        b("box.valueOfObj", Integer.valueOf(Integer.valueOf(5)) == Integer.valueOf(5));
        b("box.byte", Byte.valueOf((byte) 100) == Byte.valueOf((byte) 100));
        b("box.short", Short.valueOf((short) 300) == Short.valueOf((short) 300));
        b("box.char.low", Character.valueOf('a') == Character.valueOf('a'));
        b("box.char.high", Character.valueOf((char) 200) == Character.valueOf((char) 200));
        b("box.bool", Boolean.TRUE == Boolean.valueOf(true));
        b("box.long", Long.valueOf(127L) == Long.valueOf(127L));
        b("box.double", Double.valueOf(1.0) == Double.valueOf(1.0));
        b("box.float", Float.valueOf(1.0f) == Float.valueOf(1.0f));
        Integer boxed = Integer.valueOf(127);
        b("box.unbox", boxed == 127);
        b("box.valueEquals", Integer.valueOf(300).equals(Integer.valueOf(300)));
        b("box.equalsType", Integer.valueOf(5).equals(Long.valueOf(5L)));
        s("box.hash", Integer.valueOf(5).hashCode());
        s("box.signum", Integer.signum(-7));
        s("box.compare", Integer.compare(1, 2));
        s("box.max", Integer.max(-1, -2));
        s("box.leadingZeros", Integer.numberOfLeadingZeros(-1));
        s("box.trailingZeros", Integer.numberOfTrailingZeros(-1));
        s("box.oneBit", Integer.highestOneBit(-5));
        s("box.bitCount", Integer.bitCount(0xff00ff00));
        try {
            Integer nullBoxed = null;
            int v = nullBoxed;
            s("box.unboxNull", v);
        } catch (Throwable t) {
            err("boxerr.unboxNull", t);
        }
    }
}