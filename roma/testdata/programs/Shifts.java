// Shifts of every width and count, and the bit methods of Integer and Long.
public class Shifts {
    static int imin = Integer.MIN_VALUE;
    static int imax = Integer.MAX_VALUE;
    static long lmin = Long.MIN_VALUE;
    static long lmax = Long.MAX_VALUE;

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void u(String label, long value) {
        System.out.println(label + ": " + Long.toUnsignedString(value));
    }

    static void b(String label, int value) {
        System.out.println(label + ": " + Integer.toBinaryString(value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        intShiftLeft();
        intShiftRight();
        intUnsignedRight();
        intShiftCounts();
        longShiftLeft();
        longShiftRight();
        longUnsignedRight();
        longShiftCounts();
        bitwiseOps();
        integerBitMethods();
        longBitMethods();
        byteShortShifts();
        nestedAndCompound();
    }

    static void intShiftLeft() {
        i("int.shl.1.1", 1 << 1);
        i("int.shl.1.31", 1 << 31);
        i("int.shl.1.30", 1 << 30);
        i("int.shl.max.1", imax << 1);
        i("int.shl.min.1", imin << 1);
        i("int.shl.max.31", imax << 31);
        i("int.shl.neg1.3", -1 << 3);
        i("int.shl.5.0", 5 << 0);
        i("int.shl.0.31", 0 << 31);
        i("int.shl.min.31", imin << 31);
        i("int.shl.min.16", imin << 16);
        i("int.shl.overflow", 3 << 30);
        i("int.shl.2.31", 2 << 31);
        i("int.shl.7.28", 7 << 28);
        i("int.shl.0x123456.8", 0x123456 << 8);
    }

    static void intShiftRight() {
        i("int.shr.16.1", 16 >> 1);
        i("int.shr.neg16.1", -16 >> 1);
        i("int.shr.min.1", imin >> 1);
        i("int.shr.min.31", imin >> 31);
        i("int.shr.max.31", imax >> 31);
        i("int.shr.neg1.31", -1 >> 31);
        i("int.shr.neg3.1", -3 >> 1);
        i("int.shr.neg7.1", -7 >> 1);
        i("int.shr.min.16", imin >> 16);
        i("int.shr.neg.28", -1 >> 28);
        i("int.shr.pos.28", imax >> 28);
        i("int.shr.5.0", 5 >> 0);
        i("int.shr.0.31", 0 >> 31);
    }

    static void intUnsignedRight() {
        i("int.ushr.min.1", imin >>> 1);
        u("int.ushr.min.1.unsigned", imin >>> 1);
        i("int.ushr.neg1.1", -1 >>> 1);
        u("int.ushr.neg1.1.unsigned", -1 >>> 1);
        i("int.ushr.neg1.31", -1 >>> 31);
        i("int.ushr.max.1", imax >>> 1);
        i("int.ushr.min.31", imin >>> 31);
        i("int.ushr.neg3.1", -3 >>> 1);
        u("int.ushr.neg3.1.unsigned", -3 >>> 1);
        u("int.ushr.neg1.0", -1);
        u("int.ushr.neg1.32.view", imax | 1);
        u("int.ushr.0x80000000.4", 0x80000000 >>> 4);
        i("int.ushr.min.0", imin);
    }

    static void intShiftCounts() {
        int masked = 65;
        i("int.shl.by.65", 1 << masked);
        i("int.shr.by.65", -16 >> masked);
        i("int.ushr.by.65", imin >>> masked);
        int masked2 = 33;
        i("int.shl.by.33", 1 << masked2);
        i("int.ushr.by.33", -1 >>> masked2);
        int masked3 = 32;
        i("int.shl.by.32", 1 << masked3);
        i("int.shr.by.32", -16 >> masked3);
        i("int.ushr.by.32", imin >>> masked3);
        int masked4 = -1;
        i("int.shl.by.neg1", 1 << masked4);
        i("int.shr.by.neg1", -16 >> masked4);
        i("int.ushr.by.neg1", imin >>> masked4);
        int masked5 = Integer.MAX_VALUE;
        i("int.shl.by.max", 1 << masked5);
        int masked6 = Integer.MIN_VALUE;
        i("int.shl.by.min", 1 << masked6);
        int masked7 = 31;
        i("int.shl.by.31.of.min", imin << masked7);
        int masked8 = 64;
        i("int.shl.by.64", 5 << masked8);
        int shift = 1;
        for (int count = 0; count <= 4; count++) {
            shift <<= 1;
            i("int.shift.loop", shift);
        }
        i("int.shift.loop.over", shift);
        shift <<= 27;
        i("int.shift.loop.big", shift);
    }

    static void longShiftLeft() {
        l("long.shl.1.1", 1L << 1);
        l("long.shl.1.63", 1L << 63);
        l("long.shl.1.62", 1L << 62);
        l("long.shl.max.1", lmax << 1);
        l("long.shl.min.1", lmin << 1);
        l("long.shl.min.63", lmin << 63);
        l("long.shl.neg1.3", -1L << 3);
        l("long.shl.neg1.63", -1L << 63);
        l("long.shl.3.62", 3L << 62);
        l("long.shl.0.63", 0L << 63);
        l("long.shl.5.0", 5L << 0);
        l("long.shl.int.3", 1L << imin);
        l("long.shl.int.max", 1L << imax);
        l("long.shl.big", 0x123456789ABL << 8);
        l("long.shl.minus", (-7L) << 2);
    }

    static void longShiftRight() {
        l("long.shr.16.1", 16L >> 1);
        l("long.shr.neg16.1", -16L >> 1);
        l("long.shr.min.1", lmin >> 1);
        l("long.shr.min.63", lmin >> 63);
        l("long.shr.max.63", lmax >> 63);
        l("long.shr.neg1.63", -1L >> 63);
        l("long.shr.neg3.1", -3L >> 1);
        l("long.shr.min.32", lmin >> 32);
        l("long.shr.max.32", lmax >> 32);
        l("long.shr.neg1.32", -1L >> 32);
        l("long.shr.0.63", 0L >> 63);
        l("long.shr.int.1", -16L >> imin);
        l("long.shr.int.max", -16L >> imax);
        l("long.shr.big", (-9223372036854775L) >> 2);
    }

    static void longUnsignedRight() {
        l("long.ushr.min.1", lmin >>> 1);
        u("long.ushr.min.1.unsigned", lmin >>> 1);
        l("long.ushr.neg1.1", -1L >>> 1);
        u("long.ushr.neg1.1.unsigned", -1L >>> 1);
        l("long.ushr.neg1.63", -1L >>> 63);
        l("long.ushr.max.1", lmax >>> 1);
        u("long.ushr.max.1.unsigned", lmax >>> 1);
        l("long.ushr.min.63", lmin >>> 63);
        u("long.ushr.min.63.unsigned", lmin >>> 63);
        u("long.ushr.neg3.1.unsigned", -3L >>> 1);
        u("long.ushr.all.0", -1L);
        u("long.ushr.all.64", lmax);
    }

    static void longShiftCounts() {
        long masked = 65;
        l("long.shl.by.65", 1L << masked);
        l("long.shr.by.65", -16L >> masked);
        l("long.ushr.by.65", lmin >>> masked);
        long masked2 = 64;
        l("long.shl.by.64", 1L << masked2);
        l("long.shr.by.64", -16L >> masked2);
        l("long.ushr.by.64", lmin >>> masked2);
        long masked3 = 63;
        l("long.shl.by.63", 1L << masked3);
        l("long.shr.by.63", lmin >> masked3);
        l("long.ushr.by.63", lmin >>> masked3);
        long masked4 = -1;
        l("long.shl.by.neg1", 1L << masked4);
        l("long.shr.by.neg1", -16L >> masked4);
        l("long.ushr.by.neg1", lmin >>> masked4);
        long masked5 = Long.MAX_VALUE;
        l("long.shl.by.max", 1L << masked5);
        long masked6 = Long.MIN_VALUE;
        l("long.shl.by.min", 1L << masked6);
        long step = 1L;
        for (int count = 0; count < 3; count++) {
            step <<= 1;
            l("long.shift.loop", step);
        }
        step <<= 62;
        l("long.shift.loop.big", step);
        u("long.unsigned.round", Long.rotateLeft(lmax, 32));
        u("long.unsigned.round2", Long.rotateRight(lmax, 32));
        u("long.rotate.left.1", Long.rotateLeft(1L, 1));
        u("long.rotate.right.1", Long.rotateRight(1L, 1));
        l("long.rotate.0", Long.rotateLeft(lmin, 0));
    }

    static void bitwiseOps() {
        i("and.max.min", imax & imin);
        i("or.max.min", imax | imin);
        i("xor.max.min", imax ^ imin);
        i("xor.self", imax ^ imax);
        i("not.min", ~imin);
        i("not.max", ~imax);
        i("not.zero", ~0);
        i("and.mask", imax & 0xFF00FF00);
        i("or.mask", imin | 0x00FF00FF);
        i("xor.mask", imax ^ 0x55555555);
        i("and.neg", -1 & imin);
        i("or.neg", -1 | imin);
        i("xor.neg", -1 ^ imin);
        l("and.long", lmax & lmin);
        l("or.long", lmax | lmin);
        l("xor.long", lmax ^ lmin);
        l("not.long", ~lmin);
        l("and.long.mask", lmax & 0x00000000FFFFFFFFL);
        u("and.long.low", lmax & 0xFFFFFFFFL);
        l("xor.long.neg", -1L ^ lmax);
        i("and.chained", (imax & 0xF0F0F0F0) | (imin & 0x0F0F0F0F));
        i("xor.twice", (5 ^ 3) ^ 3);
        i("and.precedence", 6 | 5 & 3);
        i("xor.precedence", 1 ^ 2 | 4);
        i("shift.precedence", 1 | 1 << 2);
        i("cmp.shift.precedence", (1 << 2) > 3 ? 1 : 0);
    }

    static void integerBitMethods() {
        i("bit.bitCount.min", Integer.bitCount(imin));
        i("bit.bitCount.max", Integer.bitCount(imax));
        i("bit.bitCount.neg1", Integer.bitCount(-1));
        i("bit.bitCount.zero", Integer.bitCount(0));
        i("bit.bitCount.minus1", Integer.bitCount(-1 + 0));
        i("bit.highestOneBit.min", Integer.highestOneBit(imin));
        i("bit.highestOneBit.max", Integer.highestOneBit(imax));
        i("bit.highestOneBit.neg", Integer.highestOneBit(-13));
        i("bit.lowestOneBit.min", Integer.lowestOneBit(imin));
        i("bit.lowestOneBit.odd", Integer.lowestOneBit(13));
        i("bit.lowestOneBit.zero", Integer.lowestOneBit(0));
        i("bit.numberOfLeadingZeros.max", Integer.numberOfLeadingZeros(imax));
        i("bit.numberOfLeadingZeros.neg", Integer.numberOfLeadingZeros(-1));
        i("bit.numberOfLeadingZeros.zero", Integer.numberOfLeadingZeros(0));
        i("bit.numberOfTrailingZeros.min", Integer.numberOfTrailingZeros(imin));
        i("bit.numberOfTrailingZeros.odd", Integer.numberOfTrailingZeros(13));
        i("bit.numberOfTrailingZeros.zero", Integer.numberOfTrailingZeros(0));
        i("bit.reverse.min", Integer.reverse(imin));
        i("bit.reverse.max", Integer.reverse(imax));
        i("bit.reverseBytes.max", Integer.reverseBytes(imax));
        i("bit.reverseBytes.min", Integer.reverseBytes(imin));
        i("bit.reverseBytes.zero", Integer.reverseBytes(0));
        i("bit.signum.max", Integer.signum(imax));
        i("bit.signum.min", Integer.signum(imin));
        i("bit.signum.zero", Integer.signum(0));
        i("bit.bit.1", Integer.bitCount(1));
        i("bit.highestOneBit.1", Integer.highestOneBit(1));
        i("bit.rotate.implicit", Integer.reverse(imin) >> 1);
        i("bit.and.reverse", ~Integer.reverseBytes(imax) & 0xFF);
        i("bit.shifted.bitCount", Integer.bitCount(imin >>> 1));
        i("bit.bitCount.of.shl", Integer.bitCount(1 << 31));
        u("bit.unsigned.view", imin);
        u("bit.unsigned.view2", -1);
        i("bit.compareUnsigned", Integer.compareUnsigned(imin, imax));
        i("bit.divideUnsigned", Integer.divideUnsigned(imin, 2));
        i("bit.remainderUnsigned", Integer.remainderUnsigned(imin, 2));
        i("bit.rotateLeft", Integer.rotateLeft(1, 31));
    }

    static void longBitMethods() {
        l("lbit.bitCount.min", Long.bitCount(lmin));
        l("lbit.bitCount.max", Long.bitCount(lmax));
        l("lbit.bitCount.neg1", Long.bitCount(-1L));
        l("lbit.highestOneBit.min", Long.highestOneBit(lmin));
        l("lbit.highestOneBit.neg", Long.highestOneBit(-13L));
        l("lbit.lowestOneBit.min", Long.lowestOneBit(lmin));
        l("lbit.lowestOneBit.zero", Long.lowestOneBit(0L));
        l("lbit.numberOfLeadingZeros.min", Long.numberOfLeadingZeros(lmin));
        l("lbit.numberOfLeadingZeros.max", Long.numberOfLeadingZeros(lmax));
        l("lbit.numberOfTrailingZeros.min", Long.numberOfTrailingZeros(lmin));
        l("lbit.numberOfTrailingZeros.zero", Long.numberOfTrailingZeros(0L));
        l("lbit.reverse.min", Long.reverse(lmin));
        l("lbit.reverseBytes.max", Long.reverseBytes(lmax));
        l("lbit.signum.min", Long.signum(lmin));
        l("lbit.compareUnsigned", Long.compareUnsigned(lmax, 1L));
        l("lbit.divideUnsigned", Long.divideUnsigned(lmax, 2L));
        l("lbit.remainderUnsigned", Long.remainderUnsigned(-1L, 3L));
        l("lbit.rotateLeft.64", Long.rotateLeft(1L, 64));
        l("lbit.rotateLeft.65", Long.rotateLeft(1L, 65));
        l("lbit.rotateRight.64", Long.rotateRight(1L, 64));
        l("lbit.shifted.bitCount", Long.bitCount(lmin >>> 1));
        l("lbit.and.mask", lmax & 0xFFFFFFFF00000000L);
        l("lbit.or.mask", lmin | 0x00000000FFFFFFFFL);
        l("lbit.xor.mask", lmax ^ 0xAAAAAAAAAAAAAAAAL);
        l("lbit.not", ~lmax);
        l("lbit.shl.by.long", 1L << 65L);
        l("lbit.shr.by.long", lmin >> 65L);
        l("lbit.ushr.by.long", lmin >>> 65L);
        u("lbit.unsigned.hex", lmin >>> 0);
        l("lbit.min.usrl.63", lmin >>> 63);
        l("lbit.min.neg", -lmin);
        l("lbit.min.plus", -lmin + 1L);
        try {
            l("lbit.divideUnsigned.zero", Long.divideUnsigned(lmax, 0L));
        } catch (Throwable t) {
            err("lbit.divideUnsigned.zero", t);
        }
    }

    static void byteShortShifts() {
        byte small = 7;
        i("byte.shl", small << 4);
        i("byte.shr", -8 >> 1);
        short mid = -300;
        i("short.shr", mid >> 2);
        i("short.ushr", mid >>> 2);
        i("short.shl", mid << 4);
        i("short.shl.wrapped", (short) (-300 << 4));
        u("short.ushr.unsigned", mid >>> 2);
        i("byte.promote.shl", (byte) -1 << 3);
        i("byte.promote.ushr", (byte) -1 >>> 28);
        i("short.promote.ushr", (short) -1 >>> 12);
        i("char.shl", (char) 5 << 2);
        i("char.shr", (char) -1 >>> 0);
        short negative = Short.MIN_VALUE;
        i("short.min.shr", negative >> 1);
        i("short.min.ushr", negative >>> 1);
        u("short.min.usrl.unsigned", negative >>> 1);
        short big = Short.MAX_VALUE;
        i("short.max.shl", big << 1);
        i("short.max.shr", big >> 1);
        i("byte.max.shl", (byte) 127 << 1);
        i("byte.min.ushr", (byte) -128 >>> 24);
    }

    static void nestedAndCompound() {
        int value = 1;
        value <<= 31;
        i("compound.shl.overflow", value);
        value >>>= 31;
        i("compound.ushr.after", value);
        value >>= 1;
        i("compound.shr.after", value);
        long lv = 1L;
        lv <<= 63;
        l("compound.long.shl", lv);
        lv >>>= 63;
        l("compound.long.ushr", lv);
        int mask = 0xF0F0;
        mask &= 0x0F0F;
        i("compound.and", mask);
        mask |= 0x00FF;
        i("compound.or", mask);
        mask ^= 0x000F;
        i("compound.xor", mask);
        int inner = imax;
        int outer = inner << 1 >>> 1;
        i("nested.shl.ushr", outer);
        int chained = (imin >>> 1) & (int) (lmax >>> 3);
        i("nested.chained", chained);
        int shift = 30;
        int byVar = 1 << shift++;
        i("nested.shift.count", byVar);
        i("nested.shift.count.after", shift);
        int bySide = 1 << (shift = 3);
        i("nested.assign.in.shift", bySide);
        i("nested.assign.in.shift.after", shift);
        int result = 5 << 2 + 1;
        i("nested.precedence.add", result);
        int result2 = (5 << 2) + 1;
        i("nested.paren.add", result2);
        int zero = 0;
        try {
            i("nested.shift.by.zero.count", 1 << zero);
        } catch (Throwable t) {
            err("nested.shift.by.zero.count", t);
        }
        i("nested.after.exception", 2 << 3);
        long longResult = 1L << 2 << 3;
        l("nested.long.chain", longResult);
        int mixed = (int) (lmin >>> 32);
        i("nested.long.to.int", mixed);
        int backToInt = (int) (lmin >>> 32);
        i("nested.long.to.int.compiled", backToInt);
        int minAgain = Integer.MIN_VALUE << 0;
        i("nested.min.identity", minAgain);
        long zeroShift = lmax << 0;
        l("nested.max.identity", zeroShift);
        try {
            int bad = Integer.MIN_VALUE >> 0;
            i("nested.min.identity2", bad);
        } catch (Throwable t) {
            err("nested.min.identity2", t);
        }
    }
}