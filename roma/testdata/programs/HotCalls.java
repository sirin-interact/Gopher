// Virtual, interface, static and recursive calls, exercised by many small calls.
public class HotCalls {
    static final int CALLS = 20000;
    static final int STEP = 4000;
    static final int RARE = 15000;

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    interface HotCallsIface {
        long call(int n);
    }

    interface HotCallsFn {
        long apply(int n);
    }

    static class HotCallsBase implements HotCallsIface {
        public long call(int n) {
            return n * 3L + 1L;
        }

        long shared(int n) { // subclass overrides and calls super
            return n + 100;
        }
    }

    static class HotCallsA extends HotCallsBase {
        @Override
        public long call(int n) {
            return n * 5L + 2L;
        }
    }

    static class HotCallsB extends HotCallsBase {
        @Override
        public long call(int n) {
            return n * 7L + 3L;
        }

        @Override
        long shared(int n) {
            return super.shared(n) * 2L - n;
        }
    }

    static class HotCallsC extends HotCallsBase {
        @Override
        public long call(int n) {
            return n * 11L + 4L;
        }
    }

    static class HotCallsD extends HotCallsBase {
        public long call(int n) {
            return n * 13L + 5L;
        }
    }

    static class HotCallsE extends HotCallsBase {
        public long call(int n) {
            return n * 17L + 6L;
        }
    }

    static class HotCallsF extends HotCallsBase {
        public long call(int n) {
            return n * 19L + 7L;
        }
    }

    static class HotCallsG extends HotCallsBase {
        public long call(int n) {
            return n * 23L + 8L;
        }
    }

    static class HotCallsH extends HotCallsBase {
        public long call(int n) {
            return n * 29L + 9L;
        }
    }

    // Loaded late: same shape, but a different body than everything before it.
    static class HotCallsLate implements HotCallsIface {
        public long call(int n) {
            return n * 31L + 7777L;
        }
    }

    static class HotCallsUtil {
        static long stat(int n) {
            return n * 37L - 3L;
        }

        private long priv(int n) {
            return stat(n) ^ 0x5A5AL;
        }

        long viaPriv(int n) {
            return priv(n);
        }
    }

    public static void main(String[] args) {
        HotCallsIface[] one = { new HotCallsA() };
        HotCallsIface[] two = { new HotCallsA(), new HotCallsB() };
        HotCallsIface[] three = { new HotCallsB(), new HotCallsC(), new HotCallsD() };
        HotCallsIface[] eight = { new HotCallsA(), new HotCallsB(), new HotCallsC(), new HotCallsD(),
                new HotCallsE(), new HotCallsF(), new HotCallsG(), new HotCallsH() };
        direct();
        receivers("calls.base", new HotCallsIface[] { new HotCallsBase() });
        receivers("calls.one", one);
        receivers("calls.two", two);
        receivers("calls.three", three);
        receivers("calls.eight", eight);
        lateSwap();
        superCalls();
        staticAndPrivate();
        deepChain();
        recursion();
        twelveArgs();
        lambdas();
        handles();
    }

    static void direct() {
        p("calls.iface.count", 8);
        p("calls.base.first", new HotCallsBase().call(5));
        p("calls.a.first", new HotCallsA().call(5));
        p("calls.h.first", new HotCallsH().call(5));
        p("calls.late.first", new HotCallsLate().call(5));
        p("calls.util.first", new HotCallsUtil().viaPriv(5));
        p("calls.chain.first", chain0(5));
        p("calls.rec.first", hotRec(7, 3));
    }

    static void receivers(String label, HotCallsIface[] rec) {
        long h = 5L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + rec[n % rec.length].call(n);
            if ((n + 1) % STEP == 0) {
                p(label + ".c" + ((n + 1) / STEP), h);
            }
        }
        p(label + ".f", h);
    }

    static void lateSwap() {
        HotCallsIface[] rec = { new HotCallsBase(), new HotCallsBase(), new HotCallsBase(),
                new HotCallsBase(), new HotCallsBase() };
        long h = 29L;
        for (int n = 0; n < CALLS; n++) {
            if (n == RARE) { // slot 4 now runs a body no earlier call ever saw
                rec[4] = new HotCallsLate();
            }
            h = h * 31 + rec[n % rec.length].call(n);
            if ((n + 1) % STEP == 0) {
                p("calls.late.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.late.f", h);
    }

    static void superCalls() {
        HotCallsBase b = new HotCallsB();
        long h = 31L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + b.shared(n);
            if ((n + 1) % STEP == 0) {
                p("calls.super.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.super.f", h);
    }

    static void staticAndPrivate() {
        HotCallsUtil u = new HotCallsUtil();
        long h = 37L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + HotCallsUtil.stat(n) + u.viaPriv(n);
            if ((n + 1) % STEP == 0) {
                p("calls.priv.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.priv.f", h);
    }

    static long chain0(int n) {
        return chain1(n) + 1L;
    }

    static long chain1(int n) {
        return chain2(n) + 2L;
    }

    static long chain2(int n) {
        return chain3(n) + 3L;
    }

    static long chain3(int n) {
        return chain4(n) + 4L;
    }

    static long chain4(int n) {
        return chain5(n) + 5L;
    }

    static long chain5(int n) {
        return chain6(n) + 6L;
    }

    static long chain6(int n) {
        return chain7(n) + 7L;
    }

    static long chain7(int n) {
        return chain8(n) + 8L;
    }

    static long chain8(int n) {
        return chain9(n) + 9L;
    }

    static long chain9(int n) {
        return n * 41L - 17L;
    }

    static void deepChain() {
        long h = 41L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + chain0(n);
            if ((n + 1) % STEP == 0) {
                p("calls.chain.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.chain.f", h);
    }

    static int hotRec(int depth, int n) {
        if (depth == 0) {
            return n;
        }
        return n + hotRec(depth - 1, n * 3 - 1);
    }

    static void recursion() {
        long h = 43L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotRec(1 + (n & 15), n); // depth varies with the argument
            if ((n + 1) % STEP == 0) {
                p("calls.rec.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.rec.f", h);
    }

    static long hotTwelve(int a, long b, float c, double d, char e, byte f,
            short g, boolean h, Object o, String s, int[] arr, long k) {
        long t = a + b + (long) c + (long) d + e + f + g + (h ? 1 : 0) + ((int[]) o)[0]
                + s.length() + arr[0] + k;
        return t * 31L + (a ^ (int) b) + arr.length;
    }

    static void twelveArgs() {
        int[] one = { 3 };
        long h = 47L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + hotTwelve(n, n * 1000L, n * 0.5f, n * 1.25, (char) ('a' + (n & 15)),
                    (byte) n, (short) (n * 7), (n & 1) == 0, one, "s" + (n & 7), one, n * 31L);
            if ((n + 1) % STEP == 0) {
                p("calls.twelve.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.twelve.f", h);
    }

    static void lambdas() {
        HotCallsFn[] fns = { n -> n * 2L, n -> (long) n + 1L, n -> n * n * 3L - 5L, n -> -n + 77L };
        long h = 53L;
        for (int n = 0; n < CALLS; n++) {
            h = h * 31 + fns[n & 3].apply(n); // several call sites share one shape
            if ((n + 1) % STEP == 0) {
                p("calls.lambda.c" + ((n + 1) / STEP), h);
            }
        }
        p("calls.lambda.f", h);
    }

    static long handleTarget(long a, int b) {
        return a * 59L - b;
    }

    long instanceTarget(long a) { // a normal instance method for the field handle
        return a * 61L;
    }

    static final java.lang.invoke.MethodHandle MH_STATIC =
            HotCalls.handlesStatic();

    private static java.lang.invoke.MethodHandle handlesStatic() {
        try {
            return java.lang.invoke.MethodHandles.lookup().findStatic(HotCalls.class,
                    "handleTarget", java.lang.invoke.MethodType.methodType(long.class, long.class, int.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private final java.lang.invoke.MethodHandle mhField;

    HotCalls() {
        try {
            mhField = java.lang.invoke.MethodHandles.lookup().findVirtual(HotCalls.class,
                    "instanceTarget", java.lang.invoke.MethodType.methodType(long.class, long.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    static void handles() {
        HotCalls self = new HotCalls();
        java.lang.invoke.MethodHandle mhField = self.mhField;
        long h = 59L;
        try {
            for (int n = 0; n < CALLS; n++) {
                h = h * 31 + (long) MH_STATIC.invokeExact((long) n, n & 255); // invokeExact
                h = h * 31 + (Long) MH_STATIC.invoke((long) n, n & 255); // invoke boxes
                h = h * 31 + (Long) mhField.invoke(self, (long) n * 3L);
                if ((n + 1) % STEP == 0) {
                    p("calls.mh.c" + ((n + 1) / STEP), h);
                }
            }
        } catch (Throwable t) { // invoke declares Throwable even when it cannot throw
            p("calls.mh.error", 1);
        }
        p("calls.mh.f", h);
    }
}