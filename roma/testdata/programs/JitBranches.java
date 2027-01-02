// Conditions of every shape a compiler can turn into a branch. Each helper
// runs many thousands of times with changing arguments and its results go into
// one checksum, so a flipped or dropped branch shows up as a wrong number
// instead of a crash.
import java.util.Locale;

public class JitBranches {
    // Non-final, so that javac cannot fold the tables into constants.
    static int rounds = 6000;

    static int[] ints = { 0, 1, -1, 2, -2, 7, 1 << 20, Integer.MAX_VALUE, Integer.MIN_VALUE };
    static long[] longs = { 0L, 1L, -1L, 2L, -2L, 1L << 40, Long.MAX_VALUE, Long.MIN_VALUE };
    static float[] floats = { 0.0f, -0.0f, 1.0f, -1.0f, Float.NaN, Float.POSITIVE_INFINITY,
            Float.NEGATIVE_INFINITY, Float.MAX_VALUE, Float.MIN_VALUE, 0.00001f };
    static double[] doubles = { 0.0, -0.0, 1.0, -1.0, Double.NaN, Double.POSITIVE_INFINITY,
            Double.NEGATIVE_INFINITY, Double.MAX_VALUE, Double.MIN_VALUE, 0.00001 };

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        driveInts();
        driveLongs();
        driveFloats();
        driveDoubles();
        boolStorage();
        logic();
        loopConditions();
        switchInts();
        switchLongs();
        switchStrings();
        switchEnums();
        compoundConditions();
        ternaries();
        compareResults();
        System.out.println("jitbranches.done: 1");
    }

    static int intFlags(int a, int b) {
        int f = 0;
        if (a < b) f += 1;
        if (a <= b) f += 2;
        if (a == b) f += 4;
        if (a != b) f += 8;
        if (a > b) f += 16;
        if (a >= b) f += 32;
        if (a < b && b < a) f += 64;
        if (a >= b || a <= b) f += 128;
        if (!(a == b)) f += 256;
        return f;
    }

    static void cmpInt(String label, int a, int b) {
        text(label, String.format(Locale.ROOT, "%d op %d = %d %d %d %d %d %d",
                a, b, (a < b) ? 1 : 0, (a <= b) ? 1 : 0, (a == b) ? 1 : 0,
                (a != b) ? 1 : 0, (a > b) ? 1 : 0, (a >= b) ? 1 : 0));
    }

    static void driveInts() {
        long h = 0;
        int n = ints.length;
        for (int call = 0; call < rounds; call++) {
            int a = ints[call % n];
            int b = ints[(call + 3) % n];
            h = h * 31 + intFlags(a, b);
            if (call == 0) out("branch.int.begin", h);
            if (call == rounds / 2) out("branch.int.middle", h);
        }
        out("branch.int.final", h);
        cmpInt("sample.int.first", ints[0], ints[1]);
        cmpInt("sample.int.middle", ints[4], ints[5]);
        cmpInt("sample.int.last", ints[7], ints[8]);
    }

    static long longFlags(long a, long b) {
        long f = 0;
        if (a < b) f += 1;
        if (a <= b) f += 2;
        if (a == b) f += 4;
        if (a != b) f += 8;
        if (a > b) f += 16;
        if (a >= b) f += 32;
        if (a + 1 < b) f += 64;
        if (a - 1 > b) f += 128;
        if (!(a != b)) f += 256;
        return f;
    }

    static void cmpLong(String label, long a, long b) {
        text(label, String.format(Locale.ROOT, "%d op %d = %d %d %d %d %d %d",
                a, b, (a < b) ? 1 : 0, (a <= b) ? 1 : 0, (a == b) ? 1 : 0,
                (a != b) ? 1 : 0, (a > b) ? 1 : 0, (a >= b) ? 1 : 0));
    }

    static void driveLongs() {
        long h = 0;
        int n = longs.length;
        for (int call = 0; call < rounds; call++) {
            long a = longs[call % n];
            long b = longs[(call + 5) % n];
            h = h * 31 + longFlags(a, b);
            if (call == 0) out("branch.long.begin", h);
            if (call == rounds / 2) out("branch.long.middle", h);
        }
        out("branch.long.final", h);
        cmpLong("sample.long.first", longs[0], longs[1]);
        cmpLong("sample.long.middle", longs[2], longs[3]);
        cmpLong("sample.long.last", longs[6], longs[7]);
    }

    static long floatFlags(float a, float b) {
        long f = 0;
        if (a < b) f += 1;
        if (a <= b) f += 2;
        if (a == b) f += 4;
        if (a != b) f += 8;
        if (a > b) f += 16;
        if (a >= b) f += 32;
        if (a == a) f += 64;
        if (a <= 0.0f && a >= 0.0f) f += 128;
        if (!(a == b)) f += 256;
        return f;
    }

    static void cmpFloat(String label, float a, float b) {
        text(label, String.format(Locale.ROOT, "%s op %s = %d %d %d %d %d %d",
                Float.toString(a), Float.toString(b),
                (a < b) ? 1 : 0, (a <= b) ? 1 : 0, (a == b) ? 1 : 0,
                (a != b) ? 1 : 0, (a > b) ? 1 : 0, (a >= b) ? 1 : 0));
    }

    static void driveFloats() {
        long h = 0;
        int n = floats.length;
        for (int call = 0; call < rounds; call++) {
            float a = floats[call % n];
            float b = floats[(call + 7) % n];
            h = h * 31 + floatFlags(a, b);
            if (call == 0) out("branch.float.begin", h);
            if (call == rounds / 2) out("branch.float.middle", h);
        }
        out("branch.float.final", h);
        cmpFloat("sample.float.first", floats[0], floats[1]);
        cmpFloat("sample.float.middle", floats[4], floats[5]);
        cmpFloat("sample.float.last", floats[7], floats[8]);
    }

    static long doubleFlags(double a, double b) {
        long f = 0;
        if (a < b) f += 1;
        if (a <= b) f += 2;
        if (a == b) f += 4;
        if (a != b) f += 8;
        if (a > b) f += 16;
        if (a >= b) f += 32;
        if (a == a) f += 64;
        if (a <= 0.0 && a >= 0.0) f += 128;
        if (!(a != a)) f += 128;
        if (!(a == b)) f += 256;
        return f;
    }

    static void cmpDouble(String label, double a, double b) {
        text(label, String.format(Locale.ROOT, "%s op %s = %d %d %d %d %d %d",
                Double.toString(a), Double.toString(b),
                (a < b) ? 1 : 0, (a <= b) ? 1 : 0, (a == b) ? 1 : 0,
                (a != b) ? 1 : 0, (a > b) ? 1 : 0, (a >= b) ? 1 : 0));
    }

    static void driveDoubles() {
        long h = 0;
        int n = doubles.length;
        for (int call = 0; call < rounds; call++) {
            double a = doubles[call % n];
            double b = doubles[(call + 7) % n];
            h = h * 31 + doubleFlags(a, b);
            if (call == 0) out("branch.double.begin", h);
            if (call == rounds / 2) out("branch.double.middle", h);
        }
        out("branch.double.final", h);
        cmpDouble("sample.double.first", doubles[0], doubles[1]);
        cmpDouble("sample.double.middle", doubles[4], doubles[5]);
        cmpDouble("sample.double.last", doubles[6], doubles[7]);
    }

    static boolean[] bools = new boolean[16];

    // Conditions that are stored and read back, so that a wrong branch also
    // changes memory instead of only a register.
    static void boolStorage() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int i = call % ints.length;
            int j = (call + 4) % ints.length;
            int a = ints[i];
            int b = ints[j];
            boolean first = a < b;
            boolean second = a >= b;
            bools[call & 7] = first;
            bools[(call & 7) + 8] = second;
            for (int k = 0; k < 8; k++) {
                if (bools[k]) h += k;
                if (bools[k + 8]) h -= k;
            }
            h = h * 31 + (first ? 1 : 0) + (second ? 2 : 0);
            if (call == 0) out("bool.begin", h);
            if (call == rounds / 2) out("bool.middle", h);
        }
        out("bool.final", h);
        text("bool.flags.first", flags(ints[0], ints[1]));
        text("bool.flags.middle", flags(ints[3], ints[5]));
        text("bool.flags.last", flags(ints[7], ints[8]));
    }

    static String flags(int a, int b) {
        return String.format(Locale.ROOT, "%d %d lt=%d ge=%d and=%d or=%d not=%d",
                a, b, (a < b) ? 1 : 0, (a >= b) ? 1 : 0,
                ((a < b) && (b < a)) ? 1 : 0, ((a < b) || (b < a)) ? 1 : 0,
                !(a == b) ? 1 : 0);
    }

    // Comparisons whose parts are method calls, so that the order of
    // evaluation and the short circuit are visible in the checksum.
    static int evenCalls;
    static int bigCalls;

    static boolean even(int v) {
        evenCalls++;
        return (v & 1) == 0;
    }

    static boolean big(long v) {
        bigCalls++;
        return v >= 0L;
    }

    static int logic(int a, long b) {
        evenCalls = 0;
        bigCalls = 0;
        boolean left = even(a) || big(b);
        boolean right = !even(a) && !big(b);
        boolean mixed = even(a) && (big(b) || !even(a));
        int f = 0;
        if (left) f += 1;
        if (right) f += 2;
        if (mixed) f += 4;
        return f * 1000 + evenCalls * 10 + bigCalls;
    }

    static void logic2(String label, int a, long b) {
        int v = logic(a, b);
        out(label + ".value", v);
        text(label + ".parts", "even=" + evenCalls + " big=" + bigCalls);
    }

    static void logic() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = ints[call % ints.length];
            long b = longs[(call + 2) % longs.length];
            h = h * 31 + logic(a, b);
            if (call == 0) out("logic.begin", h);
            if (call == rounds / 2) out("logic.middle", h);
        }
        out("logic.final", h);
        logic2("logic.sample.first", 2, 5L);
        logic2("logic.sample.middle", 3, -7L);
        logic2("logic.sample.last", 0, Long.MIN_VALUE);
    }

    // do, while and for conditions with calls inside the condition.
    static int loopConditions(int n) {
        int i = 0;
        int steps = 0;
        do {
            steps++;
            i++;
        } while (i < n && (i % 3) != 0);
        int j = 0;
        while (even(j) && j * 7 < n) {
            j++;
        }
        int k = 0;
        for (; k < n; k++) {
            if (big(k)) {
                k = n;
            }
        }
        return steps * 100000 + j * 100 + k;
    }

    static void loopConditions() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int n = 1 + (call % 40);
            h = h * 31 + loopConditions(n);
            if (call == 0) out("loops.begin", h);
            if (call == rounds / 2) out("loops.middle", h);
        }
        out("loops.final", h);
        out("loops.sample.first", loopConditions(5));
        out("loops.sample.middle", loopConditions(17));
        out("loops.sample.last", loopConditions(0));
    }

    static int dense(int v) {
        switch (v) {
            case 0: return 100;
            case 1: return 101;
            case 2: return 102;
            case 3: return 103;
            case 4: return 104;
            default: return 199;
        }
    }

    static int sparse(int v) {
        switch (v) {
            case Integer.MIN_VALUE: return 1;
            case -500: return 2;
            case 0: return 3;
            case 977: return 4;
            case Integer.MAX_VALUE: return 5;
            default: return 0;
        }
    }

    static int negative(int v) {
        switch (v) {
            case -1: return 11;
            case -2: return 12;
            case -3: return 13;
            case Integer.MIN_VALUE: return 14;
            default: return 19;
        }
    }

    static void switchInts() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = ints[call % ints.length];
            int b = ints[(call + 5) % ints.length];
            h = h * 31 + dense(a) * 1000 + sparse(b) * 10 + negative(a - 1);
            if (call == 0) out("switchint.begin", h);
            if (call == rounds / 2) out("switchint.middle", h);
        }
        out("switchint.final", h);
        text("switchint.dense", dense(3) + " " + dense(9) + " " + dense(-1));
        text("switchint.sparse", sparse(977) + " " + sparse(1) + " " + sparse(Integer.MAX_VALUE));
        text("switchint.negative", negative(-2) + " " + negative(0) + " " + negative(Integer.MIN_VALUE));
    }

    // The result of a long comparison is -1, 0 or 1 and switches on it.
    static int longCompare(int c) {
        long a = longs[c % longs.length];
        long b = longs[(c + 3) % longs.length];
        int r = Long.compare(a, b);
        switch (r) {
            case -1: return 7;
            case 0: return 8;
            case 1: return 9;
            default: return 10;
        }
    }

    static void switchLongs() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            h = h * 31 + longCompare(call) * 3 + longFlags(longs[call % longs.length], 0L);
            if (call == 0) out("switchlong.begin", h);
            if (call == rounds / 2) out("switchlong.middle", h);
        }
        out("switchlong.final", h);
        text("switchlong.result", longCompare(0) + " " + longCompare(1) + " " + longCompare(5));
    }

    static int stringCase(String s) {
        switch (s) {
            case "": return 1;
            case "zero": return 2;
            case "neg": return 3;
            case "inf": return 4;
            case "nan": return 5;
            default: return 6;
        }
    }

    static void switchStrings() {
        String[] names = { "", "zero", "neg", "inf", "nan", "other", "ZERO" };
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            String s = names[call % names.length];
            h = h * 31 + stringCase(s) + s.length();
            if (call == 0) out("switchstring.begin", h);
            if (call == rounds / 2) out("switchstring.middle", h);
        }
        out("switchstring.final", h);
        text("switchstring.first", "" + stringCase(""));
        text("switchstring.middle", "" + stringCase("nan"));
        text("switchstring.last", "" + stringCase("nope"));
        try {
            out("switchstring.null", stringCase(null));
        } catch (Throwable t) {
            err("switchstring.null", t);
        }
    }

    static enum JitBranchesLevel { LOW, MID, HIGH }

    static int levelCase(JitBranchesLevel e) {
        switch (e) {
            case LOW: return 21;
            case MID: return 22;
            case HIGH: return 23;
            default: return 29;
        }
    }

    static void switchEnums() {
        JitBranchesLevel[] levels = JitBranchesLevel.values();
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            JitBranchesLevel e = levels[call % levels.length];
            h = h * 31 + levelCase(e) * 10 + e.ordinal();
            if (call == 0) out("switchenum.begin", h);
            if (call == rounds / 2) out("switchenum.middle", h);
        }
        out("switchenum.final", h);
        text("switchenum.first", "" + levelCase(JitBranchesLevel.LOW));
        text("switchenum.middle", "" + levelCase(JitBranchesLevel.MID));
        text("switchenum.last", "" + levelCase(JitBranchesLevel.HIGH));
    }

    // Conditions where several parts change the counted state, so that a
    // reordering or a wrong short circuit changes the number.
    static int seq;

    static boolean bump(int v, int mod) {
        seq += v;
        return seq % mod == 0;
    }

    static int compound(int a, int b) {
        seq = a;
        boolean x = bump(a, 2) && bump(b, 3);
        boolean y = bump(a, 5) || bump(b, 7);
        boolean z = !bump(a, 4) && !bump(b, 2);
        int f = 0;
        if (x) f += 1;
        if (y) f += 2;
        if (z) f += 4;
        return f * 100000 + seq;
    }

    static void compoundConditions() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = ints[call % ints.length];
            int b = ints[(call + 6) % ints.length];
            h = h * 31 + compound(a, b);
            if (call == 0) out("compound.begin", h);
            if (call == rounds / 2) out("compound.middle", h);
        }
        out("compound.final", h);
        text("compound.sample.first", "" + compound(2, 3));
        text("compound.sample.middle", "" + compound(-7, 1));
        text("compound.sample.last", "" + compound(Integer.MAX_VALUE, Integer.MIN_VALUE));
    }

    // Conditional operators that choose between calls, so that a wrong branch
    // would call the wrong method.
    static int pick(int v, boolean left) {
        return left ? v + 1 : v - 1;
    }

    static int ternary(int a, int b) {
        int first = a > b ? pick(a, b < a) : pick(b, a <= b);
        int second = a == b ? 0 : (a < b ? -1 : 1);
        int third = (a < b && b > 0) || (a >= b && b != 0) ? a : b;
        return first * 1000 + second * 10 + third;
    }

    static void ternaries() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = ints[call % ints.length];
            int b = ints[(call + 2) % ints.length];
            h = h * 31 + ternary(a, b);
            if (call == 0) out("ternary.begin", h);
            if (call == rounds / 2) out("ternary.middle", h);
        }
        out("ternary.final", h);
        out("ternary.sample.first", ternary(4, 9));
        out("ternary.sample.middle", ternary(-1, -1));
        out("ternary.sample.last", ternary(Integer.MIN_VALUE, Integer.MAX_VALUE));
    }

    // Total ordering as a number, which a comparison has to keep apart from
    // equality for NaN and for the two zeroes.
    static int order(long a, long b) {
        return Long.compare(a, b);
    }

    static int order(double a, double b) {
        return Double.compare(a, b);
    }

    static int order(float a, float b) {
        return Float.compare(a, b);
    }

    static void compareResults() {
        for (int i = 0; i < 3; i++) {
            long a = longs[i];
            long b = longs[(i + 3) % longs.length];
            text("compare.long." + i, order(a, b) + " " + (a == b));
        }
        for (int i = 0; i < 3; i++) {
            double a = doubles[i];
            double b = doubles[(i + 4) % doubles.length];
            text("compare.double." + i, order(a, b) + " " + (a == b) + " " + (a < b));
        }
        for (int i = 0; i < 3; i++) {
            float a = floats[i];
            float b = floats[(i + 4) % floats.length];
            text("compare.float." + i, order(a, b) + " " + (a == b) + " " + (a < b));
        }
        text("compare.zero", order(-0.0, 0.0) + " " + order(0.0, -0.0) + " " + (-0.0 == 0.0));
        text("compare.nan", order(Double.NaN, 1.0) + " " + order(1.0, Double.NaN)
                + " " + order(Double.NaN, Double.NaN));
        text("compare.infinite", order(Float.NEGATIVE_INFINITY, Float.MAX_VALUE) + " "
                + order(Float.POSITIVE_INFINITY, Float.MAX_VALUE));
        out("compare.compare", order(Long.MAX_VALUE, Long.MIN_VALUE) + 10 * order(-1.0, 1.0)
                + 100 * order(Float.NaN, Float.MIN_VALUE));
    }
}