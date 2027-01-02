import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/** Deep recursion, exceptions across frames, finally blocks and methods with many locals. */
public class MoreNested {
    static int calls;

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static long sumDown(int n) {
        calls++;
        return n <= 0 ? 0L : n + sumDown(n - 1);
    }

    static int depth(int n) {
        return n <= 0 ? 0 : 1 + depth(n - 1);
    }

    static long fib(int n) {
        return n < 2 ? n : fib(n - 1) + fib(n - 2);
    }

    static long factorial(int n) {
        return n <= 1 ? 1L : n * factorial(n - 1);
    }

    static boolean isEven(int n) {
        return n == 0 ? true : isOdd(n - 1);
    }

    static boolean isOdd(int n) {
        return n == 0 ? false : isEven(n - 1);
    }

    static int ackermann(int m, int n) {
        if (m == 0) {
            return n + 1;
        }
        if (n == 0) {
            return ackermann(m - 1, 1);
        }
        return ackermann(m - 1, ackermann(m, n - 1));
    }

    static int throwThrough(int n) {
        calls++;
        if (n == 0) {
            throw new IllegalStateException("bottom at " + n);
        }
        return 1 + throwThrough(n - 1);
    }

    static Throwable chained(int depth) {
        if (depth == 0) {
            return new IllegalArgumentException("root cause");
        }
        IllegalStateException middle = new IllegalStateException("middle " + depth);
        middle.initCause(chained(depth - 1));
        return new RuntimeException("outer " + depth, middle);
    }

    static int unbounded() {
        calls++;
        return 1 + unbounded();
    }

    static int finallyReturns(int n) {
        int result = n;
        try {
            result = result * 2;
            return result;
        } finally {
            result = result + 5;
        }
    }

    static int finallyThrows(int n) {
        try {
            return n;
        } finally {
            throw new IllegalArgumentException("late " + n);
        }
    }

    static int finallyLoop(int limit) {
        int total = 0;
        for (int i = 0; i < limit; i++) {
            try {
                total += i;
                if (i == 3) {
                    return total;
                }
            } finally {
                total += 100;
            }
        }
        return total;
    }

    static int finallyBreaks(int limit) {
        int total = 0;
        for (int i = 0; i < limit; i++) {
            try {
                if (i == 2) {
                    continue;
                }
                total += i;
            } finally {
                total *= 1;
            }
        }
        return total;
    }

    static String tryWithResources() {
        StringBuilder out = new StringBuilder();
        try (MoreNestedBuffer buffer = new MoreNestedBuffer()) {
            buffer.append("a");
            buffer.append("b");
            out.append(buffer.text());
            if (true) {
                throw new IllegalStateException("inside");
            }
        } catch (MoreNestedBuffer.Nested closed) {
            out.append(closed.getMessage());
        } catch (RuntimeException e) {
            out.append(e.getMessage());
        } finally {
            out.append("!");
        }
        return out.toString();
    }

    static class MoreNestedBuffer implements AutoCloseable {
        static class Nested extends RuntimeException {
            Nested(String message) {
                super(message);
            }
        }

        private final List<String> parts = new ArrayList<>();
        private boolean open = true;

        void append(String part) {
            parts.add(part);
        }

        String text() {
            return String.join("-", parts);
        }

        @Override
        public void close() {
            if (!open) {
                throw new Nested("closed twice");
            }
            open = false;
            parts.add("c");
        }
    }

    static void recursion() {
        calls = 0;
        l("rec.sum3000", sumDown(3000));
        i("rec.calls3000", calls);
        i("rec.depth3000", depth(3000));
        i("rec.depth0", depth(0));
        i("rec.depth1", depth(1));
        calls = 0;
        l("rec.sum0", sumDown(0));
        i("rec.calls0", calls);
        l("rec.fib24", fib(24));
        l("rec.fib1", fib(1));
        l("rec.fib0", fib(0));
        l("rec.fact20", factorial(20));
        l("rec.fact21", factorial(21));
        l("rec.fact25", factorial(25));
        l("rec.fact30", factorial(30));
        p("rec.even500", isEven(500));
        p("rec.odd501", isOdd(501));
        p("rec.even0", isEven(0));
        p("rec.odd0", isOdd(0));
        i("rec.ack23", ackermann(2, 3));
        i("rec.ack33", ackermann(3, 3));
        i("rec.ack00", ackermann(0, 0));
        i("rec.ack14", ackermann(1, 4));
        calls = 0;
        l("rec.sum1000", sumDown(1000));
        i("rec.calls1000", calls);
        i("rec.depth2000", depth(2000));
        p("rec.even1000", isEven(1000));
        p("rec.odd1001", isOdd(1001));
        l("rec.fib2", fib(2));
        i("rec.ack24", ackermann(2, 4));
        int negative = 0;
        try {
            negative = depth(-5);
        } catch (StackOverflowError e) {
            negative = -1;
        }
        i("rec.depthNegative", negative);
    }

    static void exceptions() {
        calls = 0;
        try {
            throwThrough(1000);
            s("exc.thrown", "none");
        } catch (IllegalStateException e) {
            err("exc.thrown", e);
            i("exc.frames", e.getStackTrace().length);
            i("exc.calls", calls);
            p("exc.disabled", e.getStackTrace().length == 0);
        }
        try {
            throwThrough(3);
        } catch (IllegalStateException e) {
            err("exc.shallow", e);
            i("exc.shallowFrames", e.getStackTrace().length);
        }
        Throwable chain = chained(3);
        err("exc.chain", chain);
        Throwable cause = chain.getCause();
        err("exc.cause", cause);
        err("exc.causeCause", cause.getCause());
        p("exc.causeOfCauseNull", cause.getCause().getCause() == null);
        RuntimeException outer = new RuntimeException("outer");
        outer.addSuppressed(new IllegalStateException("first"));
        outer.addSuppressed(new IllegalStateException("second"));
        s("exc.suppressedCount", String.valueOf(outer.getSuppressed().length));
        s("exc.suppressed", outer.getSuppressed()[0].getMessage());
        try {
            throw outer;
        } catch (RuntimeException e) {
            s("exc.rethrown", e.getMessage() + " " + e.getSuppressed().length);
        }
        calls = 0;
        int reached = 0;
        try {
            reached = unbounded();
        } catch (StackOverflowError e) {
            err("exc.overflow", e);
        }
        i("rec.reached", reached);
        p("rec.deepEnough", reached > 1000);
        p("exc.overflowAfter", calls > 1000);
        try {
            int zero = 1 / 0;
            i("exc.division", zero);
        } catch (ArithmeticException e) {
            err("exc.division", e);
        }
        try {
            Object missing = null;
            i("exc.nullDeref", missing.toString().length());
        } catch (NullPointerException e) {
            s("exc.nullDeref", String.valueOf(e.getMessage() == null));
        }
        int[] indices = new int[2];
        try {
            indices[5] = 1;
        } catch (ArrayIndexOutOfBoundsException e) {
            err("exc.bounds", e);
        }
        try {
            throwThrough(50);
        } catch (IllegalStateException e) {
            s("exc.topFrame", e.getStackTrace()[0].getMethodName());
            s("exc.bottomFrame", e.getStackTrace()[e.getStackTrace().length - 1].getMethodName());
            p("exc.sameClass", e.getStackTrace()[0].getClassName().equals(
                e.getStackTrace()[e.getStackTrace().length - 1].getClassName()));
        }
        Throwable bare = new IllegalStateException();
        s("exc.noMessage", String.valueOf(bare.getMessage()));
        Throwable withCause = new RuntimeException(bare);
        p("exc.withCause", withCause.getCause() == bare);
        try {
            Integer parsed = Integer.valueOf("not a number");
            i("exc.parsed", parsed);
        } catch (NumberFormatException e) {
            err("exc.parsed", e);
        }
    }

    static void finallys() {
        i("fin.returns", finallyReturns(10));
        i("fin.returnsZero", finallyReturns(0));
        i("fin.returnsNeg", finallyReturns(-3));
        try {
            finallyThrows(7);
            s("fin.throws", "none");
        } catch (IllegalArgumentException e) {
            err("fin.throws", e);
        }
        i("fin.loop", finallyLoop(10));
        i("fin.loopShort", finallyLoop(2));
        i("fin.loopEmpty", finallyLoop(0));
        i("fin.breaks", finallyBreaks(6));
        s("fin.resources", tryWithResources());
        int guarded = 0;
        for (int round = 0; round < 3; round++) {
            try {
                guarded += finallyReturns(round);
                if (round == 1) {
                    continue;
                }
            } finally {
                guarded += 1000;
            }
        }
        i("fin.guarded", guarded);
        int masked = 0;
        try {
            try {
                masked = 1;
                throw new IllegalStateException("inner");
            } finally {
                masked = 2;
            }
        } catch (IllegalStateException e) {
            masked = 3;
        }
        i("fin.masked", masked);
        int nested = 0;
        try {
            try {
                throw new IllegalArgumentException("first");
            } finally {
                throw new IllegalStateException("second");
            }
        } catch (IllegalStateException e) {
            nested = 1;
            err("fin.nested", e);
        }
        i("fin.nestedKind", nested);
    }

    static void locals() {
        s("loc.checksum", String.valueOf(manyLocals()));
        i("loc.first", firstLocal());
        i("loc.last", lastLocal());
    }

    // Two hundred locals force a large stack frame, which the recursion above does not.
    static int manyLocals() {
        int x0 = 0, x1 = 1, x2 = 2, x3 = 3, x4 = 4, x5 = 5, x6 = 6, x7 = 7;
        int x8 = 8, x9 = 9, x10 = 10, x11 = 11, x12 = 12, x13 = 13, x14 = 14, x15 = 15;
        int x16 = 16, x17 = 17, x18 = 18, x19 = 19, x20 = 20, x21 = 21, x22 = 22, x23 = 23;
        int x24 = 24, x25 = 25, x26 = 26, x27 = 27, x28 = 28, x29 = 29, x30 = 30, x31 = 31;
        int x32 = 32, x33 = 33, x34 = 34, x35 = 35, x36 = 36, x37 = 37, x38 = 38, x39 = 39;
        int x40 = 40, x41 = 41, x42 = 42, x43 = 43, x44 = 44, x45 = 45, x46 = 46, x47 = 47;
        int x48 = 48, x49 = 49, x50 = 50, x51 = 51, x52 = 52, x53 = 53, x54 = 54, x55 = 55;
        int x56 = 56, x57 = 57, x58 = 58, x59 = 59, x60 = 60, x61 = 61, x62 = 62, x63 = 63;
        int x64 = 64, x65 = 65, x66 = 66, x67 = 67, x68 = 68, x69 = 69, x70 = 70, x71 = 71;
        int x72 = 72, x73 = 73, x74 = 74, x75 = 75, x76 = 76, x77 = 77, x78 = 78, x79 = 79;
        int x80 = 80, x81 = 81, x82 = 82, x83 = 83, x84 = 84, x85 = 85, x86 = 86, x87 = 87;
        int x88 = 88, x89 = 89, x90 = 90, x91 = 91, x92 = 92, x93 = 93, x94 = 94, x95 = 95;
        int x96 = 96, x97 = 97, x98 = 98, x99 = 99, x100 = 100, x101 = 101, x102 = 102, x103 = 103;
        int x104 = 104, x105 = 105, x106 = 106, x107 = 107, x108 = 108, x109 = 109, x110 = 110, x111 = 111;
        int x112 = 112, x113 = 113, x114 = 114, x115 = 115, x116 = 116, x117 = 117, x118 = 118, x119 = 119;
        int x120 = 120, x121 = 121, x122 = 122, x123 = 123, x124 = 124, x125 = 125, x126 = 126, x127 = 127;
        int x128 = 128, x129 = 129, x130 = 130, x131 = 131, x132 = 132, x133 = 133, x134 = 134, x135 = 135;
        int x136 = 136, x137 = 137, x138 = 138, x139 = 139, x140 = 140, x141 = 141, x142 = 142, x143 = 143;
        int x144 = 144, x145 = 145, x146 = 146, x147 = 147, x148 = 148, x149 = 149, x150 = 150, x151 = 151;
        int x152 = 152, x153 = 153, x154 = 154, x155 = 155, x156 = 156, x157 = 157, x158 = 158, x159 = 159;
        int x160 = 160, x161 = 161, x162 = 162, x163 = 163, x164 = 164, x165 = 165, x166 = 166, x167 = 167;
        int x168 = 168, x169 = 169, x170 = 170, x171 = 171, x172 = 172, x173 = 173, x174 = 174, x175 = 175;
        int x176 = 176, x177 = 177, x178 = 178, x179 = 179, x180 = 180, x181 = 181, x182 = 182, x183 = 183;
        int x184 = 184, x185 = 185, x186 = 186, x187 = 187, x188 = 188, x189 = 189, x190 = 190, x191 = 191;
        int x192 = 192, x193 = 193, x194 = 194, x195 = 195, x196 = 196, x197 = 197, x198 = 198, x199 = 199;
        int total = x0 + x8 + x16 + x24 + x32 + x40 + x48 + x56 + x64 + x72;
        total += x80 + x88 + x96 + x104 + x112 + x120 + x128 + x136 + x144 + x152;
        total += x160 + x168 + x176 + x184 + x192 + x199 + x7 * 3 + x71 * 5;
        total ^= x199 * 2 + x3 * 7;
        return total;
    }

    static int firstLocal() {
        int a = 1;
        int b = 2;
        int c = 3;
        int d = 4;
        return a + b * 10 + c * 100 + d * 1000;
    }

    static int lastLocal() {
        int total = 0;
        for (int round = 0; round < 4; round++) {
            int inner = round * 3;
            try {
                inner += 1;
                if (round == 2) {
                    continue;
                }
                total += inner;
            } finally {
                total += 10;
            }
        }
        return total;
    }

    static void switches() {
        for (int key = 0; key < 40; key += 7) {
            i("sw.value" + key, bigSwitch(key));
        }
        i("sw.default", bigSwitch(77));
        i("sw.negative", bigSwitch(-4));
        i("sw.large", bigSwitch(1000));
        s("sw.string", String.format(Locale.ROOT, "%s", byName("beta")));
        s("sw.stringDefault", byName("other"));
        s("sw.stringEmpty", byName(""));
        i("sw.inLoop", switchLoop(9));
        i("sw.inLoopZero", switchLoop(0));
        s("sw.enumerated", String.valueOf(MoreNestedGrade.HIGH));
    }

    static enum MoreNestedGrade {
        LOW, MEDIUM, HIGH
    }

    static String byName(String name) {
        switch (name) {
            case "alpha":
                return "1";
            case "beta":
                return "2";
            case "gamma":
                return "3";
            default:
                return "0";
        }
    }

    static int switchLoop(int rounds) {
        int total = 0;
        for (int i = 0; i < rounds; i++) {
            switch (i % 4) {
                case 0:
                    total += 1;
                    break;
                case 1:
                    total += 2;
                    continue;
                case 2:
                    total += 3;
                    break;
                default:
                    total += 4;
            }
            total += 10;
        }
        return total;
    }

    static int bigSwitch(int key) {
        int out;
        switch (key) {
            case 0:
                out = 0;
                break;
            case 7:
                out = 49;
                break;
            case 14:
                out = 196;
                break;
            case 21:
                out = 441;
                break;
            case 28:
                out = 784;
                break;
            case 35:
                out = 1225;
                break;
            default:
                out = -key;
        }
        return out;
    }

    public static void main(String[] args) {
        recursion();
        exceptions();
        finallys();
        locals();
        switches();
    }
}