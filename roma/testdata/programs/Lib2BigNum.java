// BigInteger and BigDecimal with long operands, rounding, radix conversion,
// bit operations of negative values, Math.fma and StrictMath with exact bits.
import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;

public class Lib2BigNum {
    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + (value == null ? "null" : value));
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getSimpleName() + " " + t.getMessage());
    }

    interface Lib2BigNumJob {
        void run() throws Exception;
    }

    static void run(String label, Lib2BigNumJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) {
        smallValues();
        bigValues();
        powers();
        roots();
        primes();
        rounding();
        radixes();
        bits();
        mathOps();
        System.out.println("lib2bignum.done: 1");
    }

    static void smallValues() {
        s("small.zero", BigInteger.ZERO.toString());
        s("small.one", BigInteger.ONE.toString());
        s("small.ten", BigInteger.TEN.toString());
        l("small.signumZero", BigInteger.ZERO.signum());
        l("small.signumNeg", BigInteger.valueOf(-5).signum());
        l("small.abs", BigInteger.valueOf(-7).abs().longValue());
        l("small.negate", BigInteger.valueOf(7).negate().longValue());
        l("small.add", BigInteger.valueOf(7).add(BigInteger.valueOf(-9)).longValue());
        l("small.subtract", BigInteger.valueOf(3).subtract(BigInteger.valueOf(9)).longValue());
        l("small.multiply", BigInteger.valueOf(1234567).multiply(BigInteger.valueOf(1000003)).longValue());
        l("small.divide", BigInteger.valueOf(-17).divide(BigInteger.valueOf(5)).longValue());
        l("small.divideNegative", BigInteger.valueOf(17).divide(BigInteger.valueOf(-5)).longValue());
        l("small.remainder", BigInteger.valueOf(-17).remainder(BigInteger.valueOf(5)).longValue());
        l("small.remainderPositive", BigInteger.valueOf(17).remainder(BigInteger.valueOf(-5)).longValue());
        l("small.mod", BigInteger.valueOf(-17).mod(BigInteger.valueOf(5)).longValue());
        run("small.modNegativeModulus", () -> {
            l("small.modNegativeModulus.value", BigInteger.valueOf(17).mod(BigInteger.valueOf(-5)).longValue());
        });
        l("small.divideAndRemainder", BigInteger.valueOf(17).divideAndRemainder(BigInteger.valueOf(5))[1].longValue());
        l("small.quotientAndRemainder", BigInteger.valueOf(-17).divideAndRemainder(BigInteger.valueOf(5))[0].longValue());
        l("small.compareTo", BigInteger.valueOf(3).compareTo(BigInteger.valueOf(2)));
        l("small.minMax", BigInteger.valueOf(3).max(BigInteger.valueOf(2)).longValue());
        l("small.longValueOverflow", new BigInteger("99999999999999999999").longValue());
        run("small.intValueExactOverflow", () -> {
            l("small.intValueExactOverflow.value", BigInteger.valueOf(Integer.MAX_VALUE + 1L).intValueExact());
        });
        l("small.hashCode", BigInteger.valueOf(42).hashCode());
        l("small.equalsHashStable", BigInteger.valueOf(42).equals(new BigInteger("42")) ? 1 : 0);
        s("small.decimal", new BigDecimal("1.5").toString());
        s("small.scaleZero", new BigDecimal("1.5").scale());
        l("small.precision", new BigDecimal("0.00123").precision());
        l("small.unscaled", new BigDecimal("1.25").unscaledValue().longValue());
        l("small.stripTrailingZeros", new BigDecimal("1.2500").stripTrailingZeros().scale());
        s("small.stripZero", new BigDecimal("0.000").stripTrailingZeros());
        s("small.movePointLeft", new BigDecimal("12345").movePointLeft(2));
        s("small.scaleByPowerOfTen", new BigDecimal("1.5").scaleByPowerOfTen(3));
        run("small.setScaleDown", () -> {
            s("small.setScaleDown.value", new BigDecimal("1.2345").setScale(2));
        });
        s("small.setScaleExact", new BigDecimal("1.25").setScale(2));
        s("small.setScaleUp", new BigDecimal("1.2345").setScale(2, RoundingMode.UP));
        s("small.setScaleFloor", new BigDecimal("-1.2345").setScale(2, RoundingMode.FLOOR));
        s("small.negZero", new BigDecimal("-0.001").setScale(2, RoundingMode.DOWN));
        s("small.unnecessary", new BigDecimal("2.00").setScale(0, RoundingMode.UNNECESSARY));
        run("small.unnecessaryFails", () -> {
            l("small.unnecessaryFails.value", new BigDecimal("1.5").setScale(0, RoundingMode.UNNECESSARY).longValue());
        });
        s("small.round", new BigDecimal("1.005").round(new MathContext(3)));
        s("small.roundMode", new BigDecimal("2.5").setScale(0, RoundingMode.HALF_EVEN));
        s("small.valueOfDouble", BigDecimal.valueOf(0.1));
        s("small.valueOfLong", BigDecimal.valueOf(Long.MAX_VALUE));
        l("small.doubleValue", Double.doubleToLongBits(new BigDecimal("1e400").doubleValue()));
        l("small.intValue", new BigDecimal("1e400").intValue());
        b("small.equalsScale", new BigDecimal("1.0").equals(new BigDecimal("1.00")));
        l("small.compareToScale", new BigDecimal("1.0").compareTo(new BigDecimal("1.00")));
    }

    static BigInteger big() {
        BigInteger value = BigInteger.valueOf(3);
        for (int k = 0; k < 700; k++) {
            value = value.multiply(BigInteger.valueOf(10)).add(BigInteger.valueOf(k % 10));
        }
        return value;
    }

    static void bigValues() {
        BigInteger left = big();
        BigInteger right = big().add(BigInteger.valueOf(7));
        l("big.leftDigits", left.toString().length());
        l("big.rightDigits", right.toString().length());
        l("big.productDigits", left.multiply(right).toString().length());
        l("big.productSum", left.multiply(right).add(BigInteger.ONE).mod(BigInteger.valueOf(1000)).longValue());
        l("big.quotient", left.divide(right).mod(BigInteger.valueOf(1000)).longValue());
        l("big.remainder", left.remainder(right).mod(BigInteger.valueOf(1000)).longValue());
        l("big.divideAndRemainder", left.divideAndRemainder(right)[1].mod(BigInteger.valueOf(1000)).longValue());
        l("big.differenceSign", left.subtract(right).signum());
        l("big.powSmall", left.pow(3).mod(BigInteger.valueOf(1000003)).longValue());
        l("big.modPowSmall", left.modPow(BigInteger.valueOf(17), BigInteger.valueOf(1000003)).longValue());
        l("big.sqrt", left.sqrt().mod(BigInteger.valueOf(1000)).longValue());
        l("big.sqrtSquared", left.sqrt().multiply(left.sqrt()).compareTo(left));
        l("big.negatePow", left.negate().pow(2).mod(BigInteger.valueOf(1000003)).longValue());
        l("big.gcd", left.gcd(right).mod(BigInteger.valueOf(1000003)).longValue());
        l("big.gcdCoprime", left.gcd(BigInteger.valueOf(1000003)).equals(BigInteger.ONE) ? 1 : 0);
        l("big.modInverse", left.modInverse(BigInteger.valueOf(1000003)).longValue());
        run("big.modInverseNotCoprime", () -> {
            l("big.modInverseNotCoprime.value", BigInteger.valueOf(4).modInverse(BigInteger.valueOf(8)).longValue());
        });
        l("big.modPowBig", left.modPow(right, BigInteger.valueOf(1000003)).longValue());
        l("big.modPowOne", left.modPow(BigInteger.ONE, BigInteger.valueOf(1000003)).longValue());
        l("big.modPowModulusOne", left.modPow(right, BigInteger.ONE).longValue());
        l("big.modNegatives", left.negate().mod(BigInteger.valueOf(7)).longValue());
        l("big.remainderNegatives", left.negate().remainder(BigInteger.valueOf(7)).longValue());
        l("big.divideTruncates", left.negate().divide(BigInteger.valueOf(7)).mod(BigInteger.valueOf(1000003)).longValue());
        l("big.bitCount", left.bitCount());
        l("big.bitLength", left.bitLength());
        l("big.signBitLengthNegative", left.negate().bitLength());
        l("big.lowestSetBit", left.getLowestSetBit());
        l("big.lowestSetBitNegative", left.negate().getLowestSetBit());
        b("big.testBit", left.testBit(0));
        b("big.testBitZero", left.testBit(100000));
        s("big.toStringFirstDigits", left.toString().substring(0, 12));
        s("big.toStringLastDigits", left.toString().substring(left.toString().length() - 12));
        b("big.equalsValueOf", left.equals(new BigInteger(left.toString())));
        l("big.multiplyByZero", left.multiply(BigInteger.ZERO).signum());
        run("big.divideByZero", () -> {
            l("big.divideByZero.value", left.divide(BigInteger.ZERO).longValue());
        });
        run("big.modByZero", () -> {
            l("big.modByZero.value", left.mod(BigInteger.ZERO).longValue());
        });
        run("big.modNegativeModulus", () -> {
            l("big.modNegativeModulus.value", left.mod(BigInteger.valueOf(-3)).longValue());
        });
    }

    static void powers() {
        BigInteger base = BigInteger.valueOf(7);
        for (int exponent = 0; exponent <= 20; exponent += 4) {
            l("powers.7to" + exponent, base.pow(exponent).toString().length());
        }
        s("powers.twoTo64", BigInteger.ONE.shiftLeft(64));
        l("powers.twoTo64BitLength", BigInteger.ONE.shiftLeft(64).bitLength());
        l("powers.twoTo1000Mod", BigInteger.valueOf(2).pow(1000).mod(BigInteger.valueOf(1000000007)).longValue());
        l("powers.fermatCheck", BigInteger.valueOf(2).modPow(BigInteger.valueOf(1000000006), BigInteger.valueOf(1000000007)).longValue());
        l("powers.modPowNegativeExponent", BigInteger.valueOf(3).modPow(BigInteger.valueOf(-1), BigInteger.valueOf(7)).longValue());
        run("powers.modPowNegativeModulus", () -> {
            l("powers.modPowNegativeModulus.value", BigInteger.valueOf(3).modPow(BigInteger.valueOf(2), BigInteger.valueOf(-7)).longValue());
        });
        l("powers.powZeroExponent", base.pow(0).longValue());
        l("powers.powZeroBase", BigInteger.ZERO.pow(0).longValue());
        l("powers.multiplyPowers", BigInteger.valueOf(2).pow(50).multiply(BigInteger.valueOf(2).pow(50)).bitLength());
        s("powers.squaresDecimal", BigInteger.valueOf(11).pow(4).toString());
        l("powers.modPowLargeModulus", BigInteger.valueOf(123456789L).modPow(BigInteger.valueOf(987654321L), BigInteger.valueOf(1000000000000000003L)).longValue());
        l("powers.squareOfNegative", BigInteger.valueOf(-9).pow(2).longValue());
        l("powers.cubeOfNegative", BigInteger.valueOf(-9).pow(3).longValue());
    }

    static void roots() {
        s("roots.sqrtTen", BigInteger.TEN.sqrt());
        s("roots.sqrtOne", BigInteger.ONE.sqrt());
        s("roots.sqrtZero", BigInteger.ZERO.sqrt());
        run("roots.sqrtNegative", () -> {
            s("roots.sqrtNegative.value", BigInteger.valueOf(-4).sqrt());
        });
        l("roots.sqrtOfNegated", BigInteger.valueOf(-4).negate().sqrt().longValue());
        l("roots.sqrtFourMillion", BigInteger.valueOf(4000000).sqrt().longValue());
        l("roots.sqrtSquaredCheck", BigInteger.valueOf(4000000).sqrt().pow(2).longValue());
        l("roots.sqrtBigCheck", BigInteger.valueOf(10).pow(20).sqrt().bitLength());
        s("roots.bigDecimalSqrt", new BigDecimal("2").sqrt(new MathContext(30)));
        s("roots.bigDecimalSqrtPrecision", new BigDecimal("3").sqrt(new MathContext(50)).precision());
        run("roots.bigDecimalSqrtNegative", () -> {
            s("roots.bigDecimalSqrtNegative.value", new BigDecimal("-1").sqrt(new MathContext(10)));
        });
        l("roots.decimalIntegerSqrt", new BigDecimal("9").sqrt(new MathContext(5)).unscaledValue().longValue());
        s("roots.decimalPrecision", new BigDecimal("123456789").round(new MathContext(3)));
        s("roots.decimalPrecisionTwo", new BigDecimal("0.0009876").round(new MathContext(2)));
        s("roots.mathContextDefault", new MathContext(16));
        s("roots.mathContextHundred", new MathContext(100, RoundingMode.HALF_EVEN).getPrecision());
        l("roots.mathContextRounding", new MathContext(10, RoundingMode.HALF_DOWN).hashCode() == new MathContext(10, RoundingMode.HALF_DOWN).hashCode() ? 1 : 0);
        s("roots.divideWithMathContext", new BigDecimal(1).divide(new BigDecimal(3), new MathContext(20)));
        run("roots.divideTerminating", () -> {
            s("roots.divideTerminating.value", new BigDecimal(1).divide(new BigDecimal(3), 10, RoundingMode.HALF_UP));
        });
        run("roots.divideByZero", () -> {
            s("roots.divideByZero.value", new BigDecimal(1).divide(new BigDecimal(0), new MathContext(10)));
        });
        s("roots.multiplyPrecision", new BigDecimal("1.000000001").multiply(new BigDecimal("1.000000001"), new MathContext(5)));
        s("roots.dividePrecision", new BigDecimal("1").divide(new BigDecimal("7"), new MathContext(7)));
        s("roots.remainder", new BigDecimal("10").remainder(new BigDecimal("3")));
        l("roots.unsignedByteSqrt", BigInteger.valueOf(255).sqrt().longValue());
    }

    static void primes() {
        b("primes.isProbableTwo", BigInteger.TWO.isProbablePrime(30));
        b("primes.isProbableOne", BigInteger.ONE.isProbablePrime(30));
        b("primes.isProbableZero", BigInteger.ZERO.isProbablePrime(30));
        b("primes.isProbableNegative", BigInteger.valueOf(-7).isProbablePrime(30));
        b("primes.isProbableNineSeven", BigInteger.valueOf(97).isProbablePrime(30));
        b("primes.isProbableBigComposite", BigInteger.valueOf(1000003).multiply(BigInteger.valueOf(1000033)).isProbablePrime(30));
        b("primes.isProbableBigPrime", BigInteger.valueOf(1000000007L).isProbablePrime(40));
        s("primes.nextProbablePrime", BigInteger.valueOf(1000000000L).nextProbablePrime().toString());
        s("primes.nextProbablePrimeFromZero", BigInteger.ZERO.nextProbablePrime().toString());
        run("primes.nextProbablePrimeNegative", () -> {
            s("primes.nextProbablePrimeNegative.value", BigInteger.valueOf(-5).nextProbablePrime());
        });
        s("primes.nextProbablePrimeFromTwo", BigInteger.valueOf(2).nextProbablePrime().toString());
        l("primes.firstPrimesSum", BigInteger.valueOf(2).add(BigInteger.valueOf(3)).add(BigInteger.valueOf(5)).add(BigInteger.valueOf(7)).longValue());
        StringBuilder found = new StringBuilder();
        BigInteger candidate = BigInteger.valueOf(2);
        for (int k = 0; k < 12; k++) {
            found.append(candidate).append(",");
            candidate = candidate.nextProbablePrime();
        }
        s("primes.firstTwelve", found.toString());
        l("primes.mersenneExponent", BigInteger.valueOf(2).pow(61).subtract(BigInteger.ONE).isProbablePrime(40) ? 1 : 0);
        l("primes.fermatComposite", BigInteger.valueOf(561).isProbablePrime(20) ? 1 : 0);
        l("primes.carmichael", BigInteger.valueOf(1105).isProbablePrime(20) ? 1 : 0);
    }

    static void rounding() {
        BigDecimal value = new BigDecimal("2.345");
        RoundingMode[] modes = RoundingMode.values();
        for (RoundingMode mode : modes) {
            run("rounding." + mode.name(), () -> {
                s("rounding." + mode.name() + ".value", value.setScale(2, mode));
            });
        }
        for (RoundingMode mode : modes) {
            run("rounding.negative." + mode.name(), () -> {
                s("rounding.negative." + mode.name() + ".value", new BigDecimal("-2.345").setScale(2, mode));
            });
        }
        l("rounding.modeCount", modes.length);
        l("rounding.halfUpOrdinal", RoundingMode.HALF_UP.ordinal());
        l("rounding.unnecessaryOrdinal", RoundingMode.UNNECESSARY.ordinal());
        s("rounding.mathContext", value.divide(new BigDecimal("7"), new MathContext(4, RoundingMode.HALF_EVEN)));
        s("rounding.mathContextDown", value.divide(new BigDecimal("7"), new MathContext(4, RoundingMode.DOWN)));
        s("rounding.mathContextCeiling", value.divide(new BigDecimal("7"), new MathContext(4, RoundingMode.CEILING)));
        s("rounding.mathContextNegative", new BigDecimal("-1").divide(new BigDecimal("3"), new MathContext(5, RoundingMode.FLOOR)));
        s("rounding.mathContextZero", new BigDecimal("0.5").setScale(0, RoundingMode.HALF_UP));
        s("rounding.mathContextZeroNegative", new BigDecimal("-0.5").setScale(0, RoundingMode.HALF_UP));
        l("rounding.mathContextZeroEven", new BigDecimal("0.5").setScale(0, RoundingMode.HALF_EVEN).intValue());
        l("rounding.mathContextZeroEvenTwo", new BigDecimal("1.5").setScale(0, RoundingMode.HALF_EVEN).intValue());
        l("rounding.mathContextZeroEvenFour", new BigDecimal("2.5").setScale(0, RoundingMode.HALF_EVEN).intValue());
        s("rounding.negativeZero", new BigDecimal("-0.0").toString());
        s("rounding.negativeZeroScaled", new BigDecimal("-0.0001").setScale(1, RoundingMode.DOWN));
        run("rounding.scaleNegative", () -> {
            s("rounding.scaleNegative.value", new BigDecimal("12345").setScale(-2));
        });
        s("rounding.scaleNegativeUp", new BigDecimal("12345").setScale(-2, RoundingMode.UP));
        l("rounding.precisionOfScaled", new BigDecimal("12300").setScale(-2).precision());
        run("rounding.unnecessaryNegative", () -> {
            l("rounding.unnecessaryNegative.value", new BigDecimal("12345").setScale(-2, RoundingMode.UNNECESSARY).longValue());
        });
        s("rounding.decimalArithmetic", new BigDecimal("0.1").add(new BigDecimal("0.2")));
        l("rounding.decimalArithmeticExact", new BigDecimal("0.1").add(new BigDecimal("0.2")).equals(new BigDecimal("0.3")) ? 1 : 0);
        s("rounding.doubleToDecimal", new BigDecimal(0.1));
        l("rounding.decimalToDouble", Double.doubleToLongBits(new BigDecimal("0.1").doubleValue()));
        l("rounding.bigDecimalFromBigInteger", new BigDecimal(BigInteger.valueOf(12345)).scale());
        s("rounding.decimalOfBigInteger", new BigDecimal(BigInteger.valueOf(-12345)));
        l("rounding.maxScale", new BigDecimal("1").setScale(0).scale());
    }

    static void radixes() {
        BigInteger value = BigInteger.valueOf(123456789L);
        for (int radix = 2; radix <= 36; radix += 4) {
            s("radixes.toString" + radix, value.toString(radix));
        }
        for (int radix = 2; radix <= 36; radix += 4) {
            l("radixes.value" + radix, new BigInteger(value.toString(radix), radix).longValue());
        }
        l("radixes.two", new BigInteger("1010", 2).longValue());
        l("radixes.eight", new BigInteger("777", 8).longValue());
        l("radixes.sixteen", new BigInteger("deadbeef", 16).longValue());
        l("radixes.thirtySix", new BigInteger("zz", 36).longValue());
        l("radixes.negative", new BigInteger("-ff", 16).longValue());
        run("radixes.minRadix", () -> {
            l("radixes.minRadix.value", new BigInteger("0", 0).longValue());
        });
        l("radixes.maxRadix", new BigInteger("10", 36).longValue());
        run("radixes.radixOne", () -> {
            l("radixes.radixOne.value", new BigInteger("10", 1).longValue());
        });
        run("radixes.radix37", () -> {
            l("radixes.radix37.value", new BigInteger("10", 37).longValue());
        });
        run("radixes.badDigit", () -> {
            l("radixes.badDigit.value", new BigInteger("xyz", 3).longValue());
        });
        run("radixes.emptyString", () -> {
            l("radixes.emptyString.value", new BigInteger("", 10).longValue());
        });
        run("radixes.underscore", () -> {
            l("radixes.underscore.value", new BigInteger("1_0", 10).longValue());
        });
        l("radixes.toStringLength62", value.toString(2).length());
        s("radixes.valueOfString", new BigInteger("123456789").toString());
        l("radixes.hexLength", new BigInteger("4294967295").toString(16).length());
        l("radixes.bigDecimalRadix", new BigDecimal("12.5").round(new MathContext(3, RoundingMode.HALF_UP)).unscaledValue().longValue());
        s("radixes.bigDecimalToString", new BigDecimal("12345678901234567890").toString());
        l("radixes.bigDecimalToBigInteger", new BigDecimal("42.75").toBigInteger().longValue());
        l("radixes.bigDecimalToIntValue", new BigDecimal("42.75").intValue());
        l("radixes.bigDecimalToIntValueExact", new BigDecimal("42.00").toBigIntegerExact().longValue());
        run("radixes.bigDecimalToIntExact", () -> {
            l("radixes.bigDecimalToIntExact.value", new BigDecimal("42.75").intValueExact());
        });
        s("radixes.bigDecimalValueOfLongRadix", new BigDecimal(BigInteger.valueOf(255)).movePointLeft(2));
    }

    static void bits() {
        BigInteger negative = BigInteger.valueOf(-255);
        s("bits.negativeHex", negative.toString(16));
        l("bits.shiftLeft", negative.shiftLeft(4).longValue());
        l("bits.shiftLeftBig", negative.shiftLeft(64).bitLength());
        l("bits.shiftRight", negative.shiftRight(4).longValue());
        l("bits.shiftRightFar", negative.shiftRight(64).longValue());
        l("bits.and", negative.and(BigInteger.valueOf(15)).longValue());
        l("bits.or", negative.or(BigInteger.valueOf(15)).longValue());
        l("bits.xor", negative.xor(BigInteger.valueOf(15)).longValue());
        l("bits.not", negative.not().longValue());
        l("bits.notOfZero", BigInteger.ZERO.not().longValue());
        l("bits.andOne", BigInteger.valueOf(-1).and(BigInteger.valueOf(255)).longValue());
        l("bits.orOfNegatives", BigInteger.valueOf(-1).or(BigInteger.valueOf(-2)).longValue());
        l("bits.xorSelf", BigInteger.valueOf(-255).xor(BigInteger.valueOf(-255)).longValue());
        l("bits.bitCountNegative", negative.bitCount());
        l("bits.bitCountNegativeTwo", BigInteger.valueOf(-2).bitCount());
        l("bits.bitLengthNegative", negative.bitLength());
        l("bits.bitLengthNegativeOne", BigInteger.valueOf(-1).bitLength());
        l("bits.lowestSetBitNegative", negative.getLowestSetBit());
        l("bits.lowestSetBitNegativeOne", BigInteger.valueOf(-1).getLowestSetBit());
        b("bits.testBitNegative", negative.testBit(0));
        b("bits.testBitNegativeEight", negative.testBit(8));
        l("bits.setBit", negative.setBit(8).longValue());
        l("bits.clearBit", negative.setBit(8).clearBit(8).longValue());
        l("bits.flipBit", negative.flipBit(0).longValue());
        l("bits.setBitZero", BigInteger.valueOf(255).setBit(0).longValue());
        l("bits.clearBitZero", BigInteger.valueOf(255).clearBit(0).longValue());
        l("bits.flipBitZero", BigInteger.valueOf(255).flipBit(0).longValue());
        b("bits.shiftIdentity", negative.shiftRight(8).shiftLeft(8).equals(negative));
        l("bits.twoComplementCheck", BigInteger.ONE.shiftLeft(8).subtract(BigInteger.ONE).xor(BigInteger.valueOf(255)).signum());
        l("bits.maskOfOnes", BigInteger.ONE.shiftLeft(32).subtract(BigInteger.ONE).longValue());
        l("bits.maskedValue", BigInteger.valueOf(4294967295L).and(BigInteger.ONE.shiftLeft(32).subtract(BigInteger.ONE)).longValue());
        l("bits.overflowShift", BigInteger.valueOf(1).shiftLeft(1000).bitLength());
        l("bits.signumOfMask", BigInteger.valueOf(-1).shiftRight(1).signum());
        l("bits.divideNegativePowers", BigInteger.valueOf(-1).shiftRight(63).longValue());
        s("bits.negativeDecimal", BigInteger.valueOf(-4096).toString());
        l("bits.nibbleCount", BigInteger.valueOf(-4096).bitCount());
    }

    static void mathOps() {
        l("math.fma", Double.doubleToLongBits(Math.fma(3.0, 3.0, -9.0)));
        l("math.fmaRounded", Double.doubleToLongBits(Math.fma(1.0000000000000002, 1.0, 0.0)));
        l("math.fmaNegativeZero", Double.doubleToLongBits(Math.fma(-1.0, -1.0, -2.0)));
        l("math.fmaInfinity", Double.doubleToLongBits(Math.fma(1e200, 1e200, 1.0)));
        l("math.fmaNan", Double.doubleToLongBits(Math.fma(Double.NaN, 1.0, 1.0)));
        s("math.fmaZero", Double.toString(Math.fma(0.0, 1.0, -0.0)));
        s("math.fmaNegativeZero", Double.toString(-0.0 + Math.fma(0.0, 0.0, -0.0)));
        s("math.strictSin", Double.doubleToLongBits(StrictMath.sin(1.0)));
        s("math.strictCos", Double.doubleToLongBits(StrictMath.cos(1.0)));
        s("math.strictTan", Double.doubleToLongBits(StrictMath.tan(0.5)));
        s("math.strictExp", Double.doubleToLongBits(StrictMath.exp(1.0)));
        s("math.strictLog", Double.doubleToLongBits(StrictMath.log(2.0)));
        s("math.strictLog10", Double.doubleToLongBits(StrictMath.log10(100.0)));
        s("math.strictPow", Double.doubleToLongBits(StrictMath.pow(2.0, 10.0)));
        s("math.strictCbrt", Double.doubleToLongBits(StrictMath.cbrt(27.0)));
        s("math.strictSinh", Double.doubleToLongBits(StrictMath.sinh(1.0)));
        s("math.strictCosh", Double.doubleToLongBits(StrictMath.cosh(1.0)));
        s("math.strictTanh", Double.doubleToLongBits(StrictMath.tanh(1.0)));
        s("math.strictLog1p", Double.doubleToLongBits(StrictMath.log1p(1.0)));
        s("math.strictExpm1", Double.doubleToLongBits(StrictMath.expm1(1.0)));
        s("math.strictSinNegative", Double.doubleToLongBits(StrictMath.sin(-1.0)));
        s("math.strictPowZero", Double.doubleToLongBits(StrictMath.pow(0.0, 0.0)));
        s("math.strictPowInfinity", Double.doubleToLongBits(StrictMath.pow(2.0, Double.POSITIVE_INFINITY)));
        s("math.strictSqrt", Double.doubleToLongBits(StrictMath.sqrt(2.0)));
        s("math.strictSqrtNegative", Double.doubleToLongBits(StrictMath.sqrt(-1.0)));
        s("math.strictHypot", Double.doubleToLongBits(StrictMath.hypot(3.0, 4.0)));
        s("math.strictRint", Double.doubleToLongBits(StrictMath.rint(2.5)));
        s("math.strictRintNegative", Double.doubleToLongBits(StrictMath.rint(-2.5)));
        s("math.strictScalb", Double.doubleToLongBits(StrictMath.scalb(1.0, 3)));
        s("math.strictGetExponent", StrictMath.getExponent(2.0));
        s("math.strictNextAfter", Double.doubleToLongBits(StrictMath.nextAfter(1.0, 2.0)));
        s("math.strictCopySign", Double.doubleToLongBits(StrictMath.copySign(1.0, -1.0)));
        s("math.strictMin", Double.doubleToLongBits(StrictMath.min(-0.0, 0.0)));
        s("math.strictMax", Double.doubleToLongBits(StrictMath.max(-0.0, 0.0)));
        l("math.fmaExact", BigInteger.valueOf(3).multiply(BigInteger.valueOf(3)).add(BigInteger.valueOf(-9)).longValue());
        l("math.multiplyExact", Math.multiplyExact(1000, 1000));
        run("math.multiplyExactOverflow", () -> {
            l("math.multiplyExactOverflow.value", Math.multiplyExact(1 << 20, 1 << 20));
        });
        l("math.addExact", Math.addExact(Long.MAX_VALUE - 1, 1));
        run("math.addExactOverflow", () -> {
            l("math.addExactOverflow.value", Math.addExact(Long.MAX_VALUE, 1));
        });
        l("math.subtractExact", Math.subtractExact(Long.MIN_VALUE, -1));
        run("math.subtractExactOverflow", () -> {
            l("math.subtractExactOverflow.value", Math.subtractExact(Long.MIN_VALUE, 1));
        });
        l("math.incrementExact", Math.incrementExact(Long.MAX_VALUE - 1));
        l("math.decrementExact", Math.decrementExact(Long.MIN_VALUE + 1));
        l("math.negateExact", Math.negateExact(Long.MIN_VALUE + 1));
        l("math.toIntExact", Math.toIntExact(Integer.MAX_VALUE));
        run("math.toIntExactOverflow", () -> {
            l("math.toIntExactOverflow.value", Math.toIntExact((long) Integer.MAX_VALUE + 1L));
        });
        l("math.floorDiv", Math.floorDiv(-17, 5));
        l("math.floorMod", Math.floorMod(-17, 5));
        l("math.absFloor", Math.abs(-5));
        l("math.absMin", Math.abs(Integer.MIN_VALUE));
        l("math.absMinLong", Math.abs(Long.MIN_VALUE));
        l("math.clamp", Math.clamp(15, 0, 10));
        l("math.clampLow", Math.clamp(-5, 0, 10));
        l("math.signum", (long) Math.signum(-3.5));
        l("math.hypotRound", (long) Math.sqrt(2.0));
        s("math.sqrtBig", Double.toString(Math.sqrt(1e300)));
        l("math.compareExact", Math.max(1, 2));
        l("math.hashOfDouble", Double.valueOf(1.5).hashCode());
    }
}