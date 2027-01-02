// Calls that a compiler inlines and a runtime has to keep working while the
// code is hot. Every helper runs many thousands of times with changing
// arguments and its results go into one checksum, so a wrong inline shows up
// as a wrong number instead of a crash.

public class JitInline {
    static int rounds = 6000;
    static int[] seed = { 0, 1, -1, 7, -7, 40, 1 << 20, Integer.MAX_VALUE - 3 };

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
        deepChain();
        recursion();
        returns();
        syncThrow();
        constructors();
        accessors();
        initialisers();
        varargs();
        chainReport(1);
        chainReport(-4);
        System.out.println("jitinline.done: 1");
    }

    // Fifteen levels of calls, each one doing a little arithmetic, so that a
    // compiler that inlines only some of them still gets the right number.
    static long deep(int v) {
        return c0(v);
    }

    static long c0(int v) { return c1(v + 1) - 1; }
    static long c1(int v) { return c2(v * 3) + 2; }
    static long c2(int v) { return c3(v - 5) * 2; }
    static long c3(int v) { return c4(v ^ 6) + 3; }
    static long c4(int v) { return c5(v >>> 1) - 4; }
    static long c5(int v) { return c6(v << 2) + 5; }
    static long c6(int v) { return c7(v / 3 + 1) - 6; }
    static long c7(int v) { return c8(v % 7) + 7; }
    static long c8(int v) { return c9(v * 5) - 8; }
    static long c9(int v) { return c10(v + 9); }
    static long c10(int v) { return c11(v - 10) * 3; }
    static long c11(int v) { return c12(v | 11) + 12; }
    static long c12(int v) { return c13(v & 13) - 13; }
    static long c13(int v) { return c14(v + 14); }
    static long c14(int v) { return v * 7 - 15; }

    static void deepChain() {
        long h = 0;
        int n = seed.length;
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % n];
            int b = seed[(call + 3) % n];
            h = h * 31 + deep(a) + deep(b);
            if (call == 0) out("deep.begin", h);
            if (call == rounds / 2) out("deep.middle", h);
        }
        out("deep.final", h);
        for (int i = 0; i < n; i++) {
            int a = seed[i];
            out("deep.sample." + i, deep(a));
        }
    }

    static long fib(int n) {
        return n < 2 ? n : fib(n - 1) + fib(n - 2);
    }

    static long sumDown(int n) {
        return n <= 0 ? 0 : n + sumDown(n - 1);
    }

    static boolean isEven(int n) {
        return n == 0 || isOdd(n - 1);
    }

    static boolean isOdd(int n) {
        return n != 0 && isEven(n - 1);
    }

    static void recursion() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int n = 3 + (call % 10);
            h = h * 31 + fib(n) + sumDown(n) + (isEven(n) ? 2 : 1) + (isOdd(n) ? 4 : 1);
            if (call == 0) out("recursion.begin", h);
            if (call == rounds / 2) out("recursion.middle", h);
        }
        out("recursion.final", h);
        for (int n = 3; n <= 7; n++) {
            out("recursion.fib." + n, fib(n));
            text("recursion.parity." + n, "" + isEven(n) + " " + isOdd(n));
            out("recursion.sum." + n, sumDown(n));
        }
    }

    static int constant(int v) {
        return 42;
    }

    static long longConstant(int v) {
        return 1L << 40;
    }

    static double doubleConstant(double v) {
        return v * 0.5;
    }

    static int through(int a, int b) {
        return a * 31 + b;
    }

    static boolean smaller(int a, int b) {
        return a < b;
    }

    static boolean sameBits(double a, double b) {
        return Double.compare(a, b) == 0;
    }

    static void returns() {
        long h = 0;
        int n = seed.length;
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % n];
            int b = seed[(call + 5) % n];
            h = h * 31 + constant(a) + longConstant(b) + through(a, b)
                    + (smaller(a, b) ? 3 : 1) + (sameBits(doubles[call % 6], 1.5) ? 5 : 2);
            if (call == 0) out("returns.begin", h);
            if (call == rounds / 2) out("returns.middle", h);
        }
        out("returns.final", h);
        text("returns.constant", "" + constant(1) + " " + longConstant(1) + " " + through(2, 3));
        text("returns.compare", "" + smaller(1, 2) + " " + smaller(2, 1) + " " + sameBits(-0.0, 0.0));
        text("returns.bits", Double.toString(doubleConstant(7.0)) + " "
                + Double.toString(doubleConstant(Double.NaN)));
    }

    static double[] doubles = { 1.5, -0.0, 0.0, Double.NaN, Double.POSITIVE_INFINITY, 2.5 };

    // A synchronized method that throws, so that the lock is released by the
    // exception and every later call still works.
    static synchronized int throwing(int v) {
        if (v % 7 == 3) {
            throw new IllegalStateException("third of " + v);
        }
        return v * 2;
    }

    static synchronized long adding(long a, long b) {
        return a + b;
    }

    static int throwsSeen;

    static void syncThrow() {
        long h = 0;
        int n = seed.length;
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % n];
            throwsSeen = 0;
            try {
                h = h * 31 + throwing(a) + adding(a, 3L);
            } catch (IllegalStateException e) {
                throwsSeen++;
                h = h * 31 + 1000 + a;
            }
            if (call == 0) out("sync.begin", h);
            if (call == rounds / 2) out("sync.middle", h);
        }
        out("sync.final", h);
        for (int i = 0; i < 4; i++) {
            int a = seed[i];
            try {
                out("sync.sample." + i, throwing(a));
            } catch (IllegalStateException e) {
                text("sync.sample." + i, e.getClass().getName() + " " + e.getMessage());
            }
        }
    }

    // Constructors that call a method the subclass overrides, so that the
    // order of the initialisation is visible in the recorded numbers.
    static class JitInlineBase {
        final int[] marks;
        final int seedValue;
        int value;

        JitInlineBase(int[] marks, int seedValue) {
            this.marks = marks;
            this.seedValue = seedValue;
            marks[0] = hook();
            value = seedValue;
            marks[1] = make();
            value += 3;
        }

        int hook() {
            return 1;
        }

        int make() {
            return seedValue * 2;
        }
    }

    static class JitInlineSub extends JitInlineBase {
        int extra;

        JitInlineSub(int[] marks, int seedValue) {
            super(marks, seedValue);
            extra = value * 4;
            marks[2] = extra;
            marks[3] = value;
        }

        @Override
        int hook() {
            return 2;
        }

        @Override
        int make() {
            return seedValue * 5;
        }
    }

    static void constructors() {
        long h = 0;
        int[] marks = new int[4];
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % seed.length];
            JitInlineBase built = new JitInlineSub(marks, a);
            h = h * 31 + built.value + marks[0] * 100 + marks[1] * 10 + marks[2];
            if (call == 0) out("ctor.begin", h);
            if (call == rounds / 2) out("ctor.middle", h);
        }
        out("ctor.final", h);
        int[] last = new int[4];
        new JitInlineBase(last, 5);
        text("ctor.base", last[0] + " " + last[1]);
        new JitInlineSub(last, 5);
        text("ctor.sub", last[0] + " " + last[1] + " " + last[2]);
    }

    static class JitInlineBox {
        byte b;
        short s;
        int i;
        long l;
        float f;
        double d;
        char c;
        boolean bool;
        String name;
        Object object;

        void set(byte b, short s, int i, long l, float f, double d, char c,
                boolean bool, String name, Object object) {
            this.b = b;
            this.s = s;
            this.i = i;
            this.l = l;
            this.f = f;
            this.d = d;
            this.c = c;
            this.bool = bool;
            this.name = name;
            this.object = object;
        }
    }

    static void accessors() {
        long h = 0;
        JitInlineBox box = new JitInlineBox();
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % seed.length];
            int b = seed[(call + 4) % seed.length];
            box.set((byte) a, (short) b, a * b, (long) a << 32 | (b & 0xFFFFFFFFL),
                    a / 3.0f, doubles[call % doubles.length], (char) ('a' + (a & 15)),
                    a < b, "v" + a, Long.valueOf(a));
            h = h * 31 + box.b + box.s + box.i + box.l;
            h = h * 31 + Float.floatToIntBits(box.f) + Double.doubleToLongBits(box.d);
            h = h * 31 + box.c + (box.bool ? 7 : 3) + box.name.length() + box.object.hashCode() % 5;
            if (call == 0) out("accessor.begin", h);
            if (call == rounds / 2) out("accessor.middle", h);
        }
        out("accessor.final", h);
        box.set((byte) 5, (short) -9, 1234, Long.MIN_VALUE, -0.0f, Double.NaN, 'z', true, "empty", null);
        text("accessor.values", box.b + " " + box.s + " " + box.i + " " + box.l + " "
                + box.f + " " + box.d + " " + box.c + " " + box.bool + " " + box.name);
    }

    // The static block runs the first time the class is touched, which happens
    // in the middle of the loop below, and its line appears there.
    static class JitInlineLate {
        static final int MARK;
        static int lateValue;

        static {
            MARK = 7;
            lateValue = 100;
            text("late.staticinit", "mark=" + MARK + " value=" + lateValue);
        }

        int first = 11;

        {
            first += 5;
        }

        int read(int v) {
            return MARK + first + lateValue + v;
        }
    }

    static class JitInlineFresh {
        int value = 4;

        {
            value += 7;
        }

        {
            value *= 3;
        }

        int read(int v) {
            return value + v;
        }
    }

    static void initialisers() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % seed.length];
            JitInlineFresh fresh = new JitInlineFresh();
            h = h * 31 + fresh.read(a);
            if (call == 0) out("init.begin", h);
            if (call == rounds / 2 - 1) out("init.beforelate", h);
            if (call == rounds / 2) {
                h = h * 31 + new JitInlineLate().read(a);
                out("late.touch", h);
            }
        }
        out("init.final", h);
        out("init.sample.first", new JitInlineFresh().read(1));
        out("init.sample.last", new JitInlineFresh().read(-3));
        text("init.late", "mark=" + JitInlineLate.MARK + " value=" + JitInlineLate.lateValue);
    }

    static long total(String tag, long... values) {
        long sum = tag.length();
        for (long v : values) {
            sum = sum * 31 + v;
        }
        return sum;
    }

    static int mix(int first, int... rest) {
        int m = first;
        for (int v : rest) {
            m = m * 31 + v;
        }
        return m;
    }

    static void varargs() {
        long h = 0;
        for (int call = 0; call < rounds; call++) {
            int a = seed[call % seed.length];
            int count = call % 5;
            long[] values = new long[count];
            int[] rest = new int[count];
            for (int i = 0; i < count; i++) {
                values[i] = a * 31L + i;
                rest[i] = a - i;
            }
            h = h * 31 + total("v" + a, values) + mix(a, rest) + mix(a);
            if (call == 0) out("varargs.begin", h);
            if (call == rounds / 2) out("varargs.middle", h);
        }
        out("varargs.final", h);
        for (int count = 0; count <= 4; count++) {
            long[] values = new long[count];
            int[] rest = new int[count];
            for (int i = 0; i < count; i++) {
                values[i] = 100L + i;
                rest[i] = 7 - i;
            }
            out("varargs.count." + count, total("tag", values) + mix(3, rest));
        }
    }

    // Every level of the chain on its own line, so that a wrong constant in
    // one level shows up instead of only a wrong sum.
    static void chainReport(int v) {
        int x = v;
        out("chain.0", c0(x));
        out("chain.1", c1(x));
        out("chain.2", c2(x));
        out("chain.3", c3(x));
        out("chain.4", c4(x));
        out("chain.5", c5(x));
        out("chain.6", c6(x));
        out("chain.7", c7(x));
        out("chain.8", c8(x));
        out("chain.9", c9(x));
        out("chain.10", c10(x));
        out("chain.11", c11(x));
        out("chain.12", c12(x));
        out("chain.13", c13(x));
        out("chain.14", c14(x));
    }
}