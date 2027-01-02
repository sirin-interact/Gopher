// Locals that have to stay alive across calls, across branches that are seldom
// taken and across loops. A register allocator that forgets one of them shows
// up as a wrong number instead of a crash.
import java.util.Locale;

public class JitLive {
    static final int CALLS = 5200;

    interface Body {
        long run(int a);
    }

    interface Wide {
        long run(long p1, long p2, long p3, long p4,
                 double d1, double d2, Object o, int[] arr, String[] strs,
                 int i, byte b, short s);
    }

    static class LiveBox {
        int v;
        long w;

        LiveBox(int v, long w) {
            this.v = v;
            this.w = w;
        }
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    // A call with side effects only through its argument, so that a value that
    // is spilled has to be reloaded after it.
    static long touch(long x) {
        long y = x * 31 + 7;
        return y ^ (y >>> 3);
    }

    static long throwAt(int depth) {
        if (depth <= 0) {
            throw new ArithmeticException("deep " + depth);
        }
        return throwAt(depth - 1) + 1;
    }

    // Runs one function over many arguments and prints the results at the
    // beginning, in the middle and at the end together with the checksum.
    static void drive(String label, Body body) {
        long sum = 0;
        long first = 0;
        long middle = 0;
        long last = 0;
        for (int i = 0; i < CALLS; i++) {
            long r = body.run(i * 5 - 11);
            sum = sum * 31 + r;
            if (i == 0) {
                first = r;
            }
            if (i == CALLS / 2) {
                middle = r;
            }
            last = r;
        }
        out(label + ".first", first);
        out(label + ".middle", middle);
        out(label + ".last", last);
        out(label, sum);
    }

    public static void main(String[] args) {
        drive("live.acrossCall", JitLive::acrossCall);
        drive("live.seldomBranch", JitLive::seldomBranch);
        drive("live.acrossLoops", JitLive::acrossLoops);
        drive("live.afterCatch", JitLive::afterCatch);
        drive("live.freshRefs", JitLive::freshRefs);
        drive("live.floatEdge", JitLive::floatEdge);
        drive("live.nestedCalls", JitLive::nestedCalls);
        drive("live.mixedSlots", JitLive::mixedSlots);
        drive("live.loopAlloc", JitLive::loopAlloc);
        drive("live.overflow", JitLive::overflow);
        wideDrive();
        spotChecks();
        System.out.println("jitlive.done: 1");
    }

    // Twenty locals of every type, some of them only read after two calls.
    static long acrossCall(int a) {
        int i1 = a * 3 + 1;
        int i2 = -a * 7;
        long l1 = 0x123456789L * (a + 1);
        long l2 = l1 ^ (a << 3);
        double d1 = a * 0.5 + 0.25;
        double d2 = a % 4 == 0 ? Double.NaN : a * 2.0;
        float f1 = a * 1.5f;
        float f2 = f1 / (a % 3 == 0 ? 0.0f : 1.0f);
        char c1 = (char) ('a' + (a & 7));
        short s1 = (short) (a + 2);
        byte b1 = (byte) (a * 13);
        boolean z1 = a % 3 == 0;
        String s = "x" + a;
        int[] arr = {i1, i2, a, i1 + i2};
        int[][] grid = {{1, 2, 3}, {4, 5, 6}};
        long[] larr = {l1, l2, 0L};
        double[] darr = {d1, d2, -0.0};
        LiveBox box = new LiveBox(i1, l1);
        String[] words = {"aa", null, "ccc"};
        int k1 = 1;
        int k2 = 2;
        int k3 = 3;
        long acc = 0;
        acc = acc * 31 + touch(i1) + touch(i2);
        acc = acc * 31 + (int) touch(l1) + (int) touch(l2);
        if (a == 4242) {
            d2 = 1.0;
            s = "rare";
            box.w = 99;
        }
        acc = acc * 31 + touch(Double.doubleToRawLongBits(d1));
        acc = acc * 31 + touch(Double.doubleToRawLongBits(d2));
        acc = acc * 31 + touch(Float.floatToRawIntBits(f1));
        acc = acc * 31 + touch(Float.floatToRawIntBits(f2));
        acc = acc * 31 + touch(c1) + touch(s1) + touch(b1);
        acc = acc * 31 + touch(z1 ? 1 : 0);
        acc = acc * 31 + touch(s.length());
        acc = acc * 31 + touch(arr.length + grid[1][2] + (int) larr[2] + darr.length);
        acc = acc * 31 + touch(box.v * 31L + box.w);
        acc = acc * 31 + touch(words[2].length() + (words[1] == null ? 5 : 0));
        acc = acc * 31 + touch(k1 * 100 + k2 * 10 + k3);
        // The loops must not clobber any of the values read afterwards.
        for (int j = 0; j < 3; j++) {
            acc = acc * 31 + touch(j * (i1 + k2));
        }
        acc = acc * 31 + touch(arr[0] + grid[0][1] + (long) larr[0]);
        acc = acc * 31 + touch(darr[2] == -0.0 ? 1 : 0);
        return acc * 31 + touch(box.v + s1);
    }

    // Locals whose only use sits behind a branch that is taken for a few of
    // the arguments and behind one that is never taken.
    static long seldomBranch(int a) {
        long keep1 = 0x9E3779B97F4A7C15L + a;
        long keep2 = keep1 * 3 + a;
        int[] arr = new int[]{a, a + 1};
        int rare = 0;
        int never = 0;
        if (a % 997 == 0) {
            rare = (int) (keep1 >>> 32);
            arr[0] = rare;
        }
        long mid = touch(keep2);
        if (a == 777777) {
            never = 42;
        }
        if (a % 2 == 0) {
            keep2 = keep2 * 31 - mid;
        } else {
            keep2 = keep2 * 31 + mid;
        }
        int h = 0;
        for (int i = 0; i < 4; i++) {
            if (i == 2 && a % 5 == 0) {
                continue;
            }
            h = h * 31 + arr[i % 2] + i;
        }
        return keep1 * 31 + keep2 * 31 + h + rare + never;
    }

    // Locals that a loop keeps alive, where the loop leaves through a break
    // and a continue that only happens for some arguments.
    static long acrossLoops(int a) {
        long l1 = a * 0x10001L;
        long l2 = l1 - 7;
        double d1 = a * 0.75 + 0.125;
        float f1 = a * 2.5f - 1.0f;
        int[] arr = {a, a * 2, a * 3};
        int[] sum = new int[3];
        LiveBox box = new LiveBox(a, l2);
        int i1 = 5;
        int i2 = 9;
        int steps = 0;
        int skips = 0;
        outer:
        for (int i = 0; i < 7; i++) {
            if (i == 3 && a % 6 == 0) {
                skips++;
                continue;
            }
            for (int j = 0; j < 5; j++) {
                steps++;
                if (j == 4 && i == 6) {
                    break outer;
                }
                sum[j % 3] += i * 31 + j + a;
            }
            if (i == 5) {
                box.w = box.w * 31 + steps;
            }
        }
        long acc = 0;
        acc = acc * 31 + l1 + l2;
        acc = acc * 31 + Double.doubleToRawLongBits(d1);
        acc = acc * 31 + Float.floatToRawIntBits(f1);
        acc = acc * 31 + steps + skips;
        for (int k = 0; k < 3; k++) {
            acc = acc * 31 + sum[k] + arr[k];
        }
        acc = acc * 31 + box.v + box.w;
        acc = acc * 31 + touch(i1 * i2);
        return acc;
    }

    // Values that are only read after an exception was caught, including one
    // that arrives from a call two levels up.
    static long afterCatch(int a) {
        long l1 = 0x5F3759DF5F3759DFL - a;
        long l2 = l1 * 31;
        double[] darr = {a * 1.5, Double.NaN, -0.0};
        int[] arr = {a, a + 1};
        LiveBox box = new LiveBox(a, l1);
        int caught = 0;
        long seen = 0;
        for (int i = 0; i < 5; i++) {
            try {
                if (i == 2 || (i == 4 && a % 3 == 0)) {
                    throwAt(2 - i % 3);
                }
                seen = seen * 31 + i;
            } catch (ArithmeticException e) {
                caught++;
                seen = seen * 31 + (e.getMessage() == null ? 0 : e.getMessage().length());
            } finally {
                if (i == 1) {
                    box.v = box.v + 1;
                }
            }
        }
        long acc = 0;
        acc = acc * 31 + caught;
        acc = acc * 31 + seen;
        acc = acc * 31 + l1 + l2;
        acc = acc * 31 + arr[0] + arr[1];
        acc = acc * 31 + Double.doubleToRawLongBits(darr[1]);
        acc = acc * 31 + box.v + box.w;
        return acc;
    }

    // Arrays and objects that are created between the point where a local is
    // written and the point where it is read.
    static long freshRefs(int a) {
        LiveBox box = new LiveBox(a, 0x515EL * a);
        int[] holder = {a, a * 2};
        long[] lholder = {box.w, box.v};
        int before = holder[0];
        String text = "t" + a;
        int[] made = new int[]{a + before, holder.length};
        long[] madeLongs = new long[2];
        for (int i = 0; i < 2; i++) {
            madeLongs[i] = touch((lholder[i] ^ i) + a);
        }
        LiveBox second = new LiveBox(made[0], madeLongs[1]);
        box.v = second.v + before;
        String upper = text.toUpperCase(Locale.ROOT);
        long acc = 0;
        acc = acc * 31 + box.v + box.w;
        acc = acc * 31 + second.v + second.w;
        acc = acc * 31 + made[0] + made[1];
        acc = acc * 31 + touch(madeLongs[0] + madeLongs[1]);
        acc = acc * 31 + upper.length() + text.length();
        acc = acc * 31 + touch(holder[0] + holder[1]);
        return acc;
    }

    // Float and double values with NaN, negative zero and infinities that stay
    // live across calls.
    static long floatEdge(int a) {
        double nan = Double.NaN;
        double negZero = -0.0;
        double posZero = 0.0;
        double inf = a % 2 == 0 ? Double.POSITIVE_INFINITY : Double.NEGATIVE_INFINITY;
        float fnan = Float.NaN;
        float fnegZero = -0.0f;
        int[] raw = {Double.doubleToRawLongBits(nan) == Double.doubleToRawLongBits(nan) ? 1 : 0,
                Double.doubleToRawLongBits(negZero) == Double.doubleToLongBits(0.0) ? 1 : 0,
                Double.compare(posZero, negZero),
                Double.doubleToRawLongBits(inf) == Double.doubleToRawLongBits(inf * 2.0) ? 1 : 0};
        long mid = touch((long) (nan + 1.0));
        long acc = 0;
        acc = acc * 31 + mid;
        acc = acc * 31 + raw[0] + raw[1] + raw[2] + raw[3];
        acc = acc * 31 + touch((long) Float.floatToRawIntBits(fnan) + Float.floatToRawIntBits(fnegZero));
        acc = acc * 31 + Double.compare(nan, nan) + Double.compare(fnan + 0, fnan);
        // A call between the use of the two zeros must not fold them together.
        long other = touch(Double.doubleToRawLongBits(-negZero * (a + 3)));
        acc = acc * 31 + (other == 0 ? 0 : 1);
        acc = acc * 31 + Double.doubleToRawLongBits(nan / nan);
        return acc;
    }

    static long innerCall(int a) {
        long x = a * 0x2545F4914F6CDD1DL;
        x = touch(x) ^ touch(x + 1);
        return x;
    }

    // Locals that are live across a call which itself makes calls and which
    // sometimes throws.
    static long nestedCalls(int a) {
        long keep1 = a * 0x9E3779B97F4A7C15L;
        long keep2 = keep1 ^ 0x55555555L;
        double keepD = a * 3.5;
        int[] arr = new int[3];
        int fails = 0;
        for (int i = 0; i < 4; i++) {
            try {
                arr[i] = (int) (innerCall(a + i) >>> 32);
                if (i == 3 && a % 4 == 0) {
                    throw new IndexOutOfBoundsException("late " + i);
                }
            } catch (IndexOutOfBoundsException e) {
                fails++;
            }
        }
        long acc = 0;
        acc = acc * 31 + keep1 + keep2;
        acc = acc * 31 + Double.doubleToRawLongBits(keepD + 0.5);
        acc = acc * 31 + fails;
        for (int i = 0; i < 3; i++) {
            acc = acc * 31 + arr[i];
        }
        acc = acc * 31 + touch(innerCall(a));
        return acc;
    }

    // Thirty locals of mixed types, most of them read only at the very end.
    static long mixedSlots(int a) {
        int a1 = a;
        int a2 = a + 1;
        int a3 = a - 2;
        long b1 = 0x0123456789ABCDEFL + a;
        long b2 = b1 * 31;
        long b3 = ~b2;
        double c1 = a * 0.25;
        double c2 = c1 * 3;
        float d1 = a * 0.125f;
        float d2 = d1 * 3;
        short e1 = (short) a;
        short e2 = (short) (a + 100);
        byte f1 = (byte) (a + 60);
        byte f2 = (byte) (a - 60);
        char g1 = (char) ('0' + (a & 9));
        char g2 = (char) (g1 + 1);
        boolean h1 = a % 2 == 0;
        boolean h2 = a > 0;
        int[] arr1 = {a1, a2};
        int[] arr2 = {a3, a1};
        long[] arr3 = {b1, b2, b3};
        double[] arr4 = {c1, c2};
        float[] arr5 = {d1, d2};
        String s1 = "s" + a;
        String s2 = s1 + "!";
        LiveBox box = new LiveBox(a1, b1);
        int i1 = 3;
        int i2 = 7;
        int i3 = 11;
        for (int i = 0; i < 3; i++) {
            a2 += i;
            b3 ^= i;
        }
        long acc = 0;
        acc = acc * 31 + a1 + a2 + a3;
        acc = acc * 31 + b1 + b2 + b3;
        acc = acc * 31 + Double.doubleToRawLongBits(c1 + c2);
        acc = acc * 31 + Float.floatToRawIntBits(d1 + d2);
        acc = acc * 31 + e1 + e2 + f1 + f2 + g1 + g2;
        acc = acc * 31 + (h1 ? 1 : 0) + (h2 ? 2 : 0);
        acc = acc * 31 + arr1[0] + arr1[1] + arr2[0] + arr2[1];
        acc = acc * 31 + arr3[0] + arr3[1] + arr3[2];
        acc = acc * 31 + Double.doubleToRawLongBits(arr4[0] + arr4[1]);
        acc = acc * 31 + Float.floatToRawIntBits(arr5[0] + arr5[1]);
        acc = acc * 31 + s1.length() + s2.length();
        acc = acc * 31 + box.v + box.w;
        acc = acc * 31 + i1 * 100 + i2 * 10 + i3;
        return acc;
    }

    // Locals that survive a loop in which new arrays and objects are made.
    static long loopAlloc(int a) {
        long keep = 0x7FEF3C2D1A09B87CL + a;
        int keepI = a * 3;
        double keepD = a * 0.5;
        LiveBox keepB = new LiveBox(keepI, keep);
        long acc = 0;
        for (int i = 0; i < 6; i++) {
            int[] local = new int[]{i, i + keepI, a};
            long[] longs = new long[]{keep * i, local[0]};
            LiveBox box = new LiveBox(local[1], longs[1]);
            acc = acc * 31 + touch(local[0] + local[1] + local[2]);
            acc = acc * 31 + touch(longs[0] ^ longs[1]);
            if (i == 4) {
                keepB.v = box.v;
                acc = acc * 31 + 77;
            }
            acc = acc * 31 + box.v + box.w;
        }
        acc = acc * 31 + keep + keepI;
        acc = acc * 31 + keepB.v + keepB.w;
        acc = acc * 31 + Double.doubleToRawLongBits(keepD);
        return acc;
    }

    // Wrapping of every integer type and of the float widening.
    static long overflow(int a) {
        byte b = (byte) (a * 100);
        short s = (short) (a * 1000);
        char c = (char) ('a' + a);
        int i = a * 46341;
        int iMax = Integer.MAX_VALUE - Math.abs(a);
        long l = (long) i * 46341L;
        int shifted = 1 << (Math.abs(a) % 32);
        long acc = 0;
        acc = acc * 31 + b;
        acc = acc * 31 + s;
        acc = acc * 31 + c;
        acc = acc * 31 + i;
        acc = acc * 31 + iMax + (iMax / (a == 0 ? 1 : a));
        acc = acc * 31 + l + (l >>> 40);
        acc = acc * 31 + shifted + (shifted * 1 << (Math.abs(a) % 32));
        acc = acc * 31 + (int) (float) iMax + (int) (long) Long.MIN_VALUE;
        acc = acc * 31 + Integer.MIN_VALUE / -1 + (Integer.MIN_VALUE % -3);
        return acc;
    }

    // A call site with more than ten slots of parameters, all of them live
    // across the call.
    static long wideCall(long p1, long p2, long p3, long p4,
                         double d1, double d2, Object o, int[] arr, String[] strs,
                         int i, byte b, short s) {
        LiveBox box = (LiveBox) o;
        long acc = 0;
        acc = acc * 31 + p1 + p2 + p3 + p4;
        acc = acc * 31 + Double.doubleToRawLongBits(d1 + d2);
        acc = acc * 31 + (box == null ? 0 : box.v + box.w);
        acc = acc * 31 + (arr == null ? 0 : arr.length) + (strs == null ? 0 : strs.length);
        acc = acc * 31 + i + b + s;
        return acc;
    }

    static void wideDrive() {
        Wide wide = JitLive::wideCall;
        long sum = 0;
        long first = 0;
        long middle = 0;
        long last = 0;
        for (int i = 0; i < CALLS; i++) {
            int a = i * 5 - 11;
            LiveBox box = new LiveBox(a, 0x515EL * a);
            int[] arr = {a, a + 1};
            String[] strs = {"aa", null};
            long r = wide.run(0x11L * a, 0x22L - a, 0x33L * a, 0x44L ^ a,
                    a * 1.5, a * 2.5, box, arr, strs, a, (byte) a, (short) a);
            sum = sum * 31 + r;
            if (i == 0) {
                first = r;
            }
            if (i == CALLS / 2) {
                middle = r;
            }
            last = r;
        }
        out("live.wide.first", first);
        out("live.wide.middle", middle);
        out("live.wide.last", last);
        out("live.wide", sum);
    }

    // Single runs whose results are printed in full, so that a wrong value can
    // be told apart from a wrong checksum.
    static void spotChecks() {
        int[] args = {0, CALLS / 2, CALLS - 1};
        for (int k = 0; k < args.length; k++) {
            int a = args[k];
            String tag = k == 0 ? "start" : (k == 1 ? "mid" : "end");
            out("live.spot." + tag + ".acrossCall", acrossCall(a));
            out("live.spot." + tag + ".acrossLoops", acrossLoops(a));
            out("live.spot." + tag + ".afterCatch", afterCatch(a));
            out("live.spot." + tag + ".mixedSlots", mixedSlots(a));
            out("live.spot." + tag + ".floatEdge", floatEdge(a));
            out("live.spot." + tag + ".nestedCalls", nestedCalls(a));
            out("live.spot." + tag + ".freshRefs", freshRefs(a));
            out("live.spot." + tag + ".loopAlloc", loopAlloc(a));
            out("live.spot." + tag + ".seldomBranch", seldomBranch(a));
            out("live.spot." + tag + ".overflow", overflow(a));
            LiveBox box = new LiveBox(a, 0x515EL * a);
            int[] arr = {a, a + 1};
            String[] strs = {"aa", null};
            out("live.spot." + tag + ".wide", wideCall(0x11L * a, 0x22L - a, 0x33L * a, 0x44L ^ a,
                    a * 1.5, a * 2.5, box, arr, strs, a, (byte) a, (short) a));
        }
        out("live.spot.rareBranch997", seldomBranch(997 * 3));
        out("live.spot.rareBranchOdd", seldomBranch(4242));
        out("live.spot.loopAlloc4", loopAlloc(4));
        out("live.spot.overflowBig", overflow(1234567));
        out("live.spot.freshRefs", freshRefs(-7));
        try {
            throwAt(3);
        } catch (Throwable t) {
            err("live.spot.throw", t);
        }
        text("live.spot.format", String.format(Locale.ROOT, "%d/%d/%d", args[0], args[1], args[2]));
    }
}