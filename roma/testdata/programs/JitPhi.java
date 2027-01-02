// Loops whose phi nodes have to merge the right values: variables that trade
// their values, variables that only one branch changes, loops that may run zero
// times and values that leave the loop. Every function runs many times with a
// changing argument and its results go into one checksum.
import java.util.Locale;

public class JitPhi {
    static final int CALLS = 5200;

    interface Body {
        long run(int a);
    }

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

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
        drive("phi.swapPair", JitPhi::swapPair);
        drive("phi.swapMixed", JitPhi::swapMixed);
        drive("phi.rotateThree", JitPhi::rotateThree);
        drive("phi.rotateFour", JitPhi::rotateFour);
        drive("phi.rotateSix", JitPhi::rotateSix);
        drive("phi.rotateEight", JitPhi::rotateEight);
        drive("phi.oneBranch", JitPhi::oneBranch);
        drive("phi.twoLoops", JitPhi::twoLoops);
        drive("phi.afterLoop", JitPhi::afterLoop);
        drive("phi.zeroOneMany", JitPhi::zeroOneMany);
        drive("phi.nestedTernary", JitPhi::nestedTernary);
        drive("phi.continueBreak", JitPhi::continueBreak);
        drive("phi.nestedSwap", JitPhi::nestedSwap);
        drive("phi.ternaryLoop", JitPhi::ternaryLoop);
        drive("phi.rotateRefs", JitPhi::rotateRefs);
        spotChecks();
        System.out.println("jitphi.done: 1");
    }

    // Two values that trade places every round, like a, b = b, a + b.
    static long swapPair(int a) {
        long x = 1 + (a & 3);
        long y = 2 + (a & 7);
        int rounds = 3 + Math.abs(a % 17);
        for (int i = 0; i < rounds; i++) {
            long next = x + y;
            x = y;
            y = next;
        }
        return x * 31 + y + rounds;
    }

    // The same trade with values of different types, where one side has to be
    // converted before it can be stored in the other one.
    static long swapMixed(int a) {
        int i1 = 3 + Math.abs(a % 11);
        long l1 = 5L + Math.abs(a);
        float f1 = 1.5f + Math.abs(a % 7);
        double d1 = 2.25 + Math.abs(a % 5);
        String s1 = "p" + i1;
        int rounds = 2 + Math.abs(a % 9);
        for (int r = 0; r < rounds; r++) {
            int ni = (int) l1;
            long nl = (long) (f1 * 2);
            float nf = (float) (d1 * 0.5);
            double nd = (i1 + 1) * 1.25;
            String ns = s1 + r;
            i1 = ni;
            l1 = nl;
            f1 = nf;
            d1 = nd;
            s1 = ns;
        }
        return i1 * 31 + l1 * 31 + Float.floatToRawIntBits(f1) + Double.doubleToRawLongBits(d1)
                + s1.length() + rounds;
    }

    // A rotation of three values, where every round moves each value to another
    // one of the three places.
    static long rotateThree(int a) {
        long p = 1 + Math.abs(a % 5);
        long q = 2 + Math.abs(a % 7);
        long r = 3 + Math.abs(a % 11);
        int rounds = Math.abs(a % 13);
        for (int i = 0; i < rounds; i++) {
            long t = p;
            p = q;
            q = r;
            r = t;
        }
        return p * 31 + q * 31 + r * 31 + rounds;
    }

    // A rotation of four values with an extra value that follows the same order.
    static long rotateFour(int a) {
        int p = 1 + Math.abs(a % 5);
        int q = 2 + Math.abs(a % 7);
        int r = 3 + Math.abs(a % 11);
        int s = 4 + Math.abs(a % 13);
        int rounds = Math.abs(a % 6);
        for (int i = 0; i < rounds; i++) {
            int t = p;
            p = q;
            q = r;
            r = s;
            s = t;
        }
        return p * 31 + q * 31 + r * 31 + s * 31 + rounds;
    }

    // Six values of mixed types that rotate in reverse order.
    static long rotateSix(int a) {
        long p = 1L + Math.abs(a % 5);
        long q = 2L + Math.abs(a % 7);
        double d = 3.5 + Math.abs(a % 3);
        double e = 4.5 + Math.abs(a % 4);
        int f = 5 + Math.abs(a % 6);
        int g = 6 + Math.abs(a % 8);
        int rounds = Math.abs(a % 9);
        for (int i = 0; i < rounds; i++) {
            long tp = p;
            long tq = q;
            double td = d;
            double te = e;
            int tf = f;
            int tg = g;
            p = tg;
            q = tf;
            d = te;
            e = td;
            f = (int) tq;
            g = (int) tp;
        }
        return p * 31 + q * 31 + Double.doubleToRawLongBits(d) + Double.doubleToRawLongBits(e)
                + f * 31 + g * 31 + rounds;
    }

    // Eight values that rotate by three places, so that the phis of one round
    // depend on the phis of the same round.
    static long rotateEight(int a) {
        int[] v = {1, 2, 3, 4, 5, 6, 7, 8};
        for (int k = 0; k < v.length; k++) {
            v[k] = v[k] + Math.abs(a % 5) * k;
        }
        int shift = 1 + Math.abs(a % 3);
        int rounds = Math.abs(a % 7);
        for (int i = 0; i < rounds; i++) {
            for (int k = 0; k < v.length; k++) {
                int from = (k + shift) % v.length;
                int old = v[from];
                v[from] = v[k];
                v[k] = old;
            }
        }
        long acc = 0;
        for (int k = 0; k < v.length; k++) {
            acc = acc * 31 + v[k];
        }
        return acc + shift + rounds;
    }

    // A variable that only one branch of the loop body changes and that is read
    // after the loop.
    static long oneBranch(int a) {
        long keep = 7 + Math.abs(a % 6);
        int visits = 0;
        for (int i = 0; i < 9; i++) {
            if (i % 3 == 0) {
                keep = keep * 31 + i;
            } else if (i % 3 == 1) {
                visits++;
            }
        }
        long other = 0;
        for (int i = 0; i < 7; i++) {
            if (i == 4 && a % 2 == 0) {
                other = other * 31 + keep;
            }
        }
        return keep * 31 + visits * 31 + other;
    }

    // Two loops one after the other that work on the same variables.
    static long twoLoops(int a) {
        long acc = Math.abs(a % 9) + 1;
        int steps = 0;
        for (int i = 0; i < 5; i++) {
            acc = acc * 31 + i;
            steps += i;
        }
        for (int i = 0; i < 6; i++) {
            acc = acc * 31 - i;
            steps -= i;
            if (acc == 0) {
                acc = acc + 1;
            }
        }
        return acc * 31 + steps;
    }

    // The loop variable itself and the values it produced, read after the loop.
    static long afterLoop(int a) {
        int limit = Math.abs(a % 10);
        long sum = 0;
        int i = 0;
        for (; i < limit; i++) {
            sum = sum * 31 + i;
        }
        long acc = sum * 31 + i + limit;
        int j = 0;
        while (j < limit) {
            j++;
        }
        acc = acc * 31 + j;
        int k = 0;
        do {
            k += 2;
        } while (k < limit);
        acc = acc * 31 + k;
        return acc;
    }

    // Loops with a trip count of zero, of one and of many, all in one function.
    static long zeroOneMany(int a) {
        int kind = Math.abs(a % 3);
        long acc = 0;
        int runs = 0;
        for (int start = kind - 1; start <= kind + 1; start++) {
            int count = 0;
            for (int i = start; i < start + kind; i++) {
                count++;
                acc = acc * 31 + i;
            }
            runs += count;
            acc = acc * 31 + count;
        }
        return acc * 31 + runs + kind;
    }

    // Conditional expressions written inside of each other.
    static long nestedTernary(int a) {
        int b = Math.abs(a % 4);
        int c = Math.abs(a % 7);
        int v = b == 0 ? (c == 0 ? 100 : c == 1 ? 200 : 300)
                : b == 1 ? (c < 3 ? 11 : 12)
                : b == 2 ? (c > 5 ? 21 : c == 5 ? 22 : 23)
                : (c % 2 == 0 ? 31 : 32);
        long w = a < 0 ? (a == Integer.MIN_VALUE ? Long.MIN_VALUE : -a)
                : a > 1000 ? 1000L : a;
        int x = a % 2 == 0 ? (a % 3 == 0 ? (a % 5 == 0 ? 1 : 2) : 3) : 4;
        return v * 31 + w * 31 + x * 31 + (v == 0 ? 0 : 1);
    }

    // A loop with a continue and a break that leave through two phis.
    static long continueBreak(int a) {
        int limit = 4 + Math.abs(a % 9);
        long acc = 0;
        int skipped = 0;
        for (int i = 0; i < limit; i++) {
            if (i % 4 == 2) {
                skipped++;
                continue;
            }
            acc = acc * 31 + i;
            if (i == limit - 2 && a % 5 == 0) {
                break;
            }
            acc = acc * 31 + skipped;
        }
        return acc * 31 + skipped + limit;
    }

    // Two variables that swap in a nested loop, where the inner loop changes
    // only one of them.
    static long nestedSwap(int a) {
        long x = 1 + Math.abs(a % 5);
        long y = 1 + Math.abs(a % 6);
        for (int i = 0; i < 3; i++) {
            for (int j = 0; j < 2 + Math.abs(a % 3); j++) {
                long t = x + y;
                x = y;
                y = t;
            }
            y = y * 31 - x;
        }
        return x * 31 + y;
    }

    // A loop whose body is a conditional expression that changes the loop
    // counter in one arm only.
    static long ternaryLoop(int a) {
        int i = 0;
        long acc = Math.abs(a % 7) + 1;
        while (i < 8) {
            acc = acc * 31 + (i % 2 == 0 ? i + 1 : i * 2);
            i = i % 3 == 0 ? i + 2 : i + 1;
        }
        return acc * 31 + i;
    }

    // A rotation where the values are references and arrays, so that the phi
    // nodes have reference types.
    static long rotateRefs(int a) {
        String p = "aa" + Math.abs(a % 3);
        int[] q = {Math.abs(a % 4)};
        long[] r = {Math.abs(a % 5)};
        int rounds = Math.abs(a % 8);
        for (int i = 0; i < rounds; i++) {
            String tp = p;
            int[] tq = q;
            long[] tr = r;
            p = tq.length + "x";
            q = new int[]{(int) (tr[0] + 1)};
            r = new long[]{tp.length() + rounds};
            q[0] = tq[0] + (int) tr[0];
        }
        return p.length() * 31 + q[0] * 31 + r[0] * 31 + rounds;
    }

    // Single runs whose results are printed next to the ones of the driven
    // loops, so that a wrong value can be told apart from a wrong checksum.
    static void spotChecks() {
        int[] args = {0, CALLS / 2, CALLS - 1};
        for (int k = 0; k < args.length; k++) {
            int a = args[k];
            String tag = k == 0 ? "start" : (k == 1 ? "mid" : "end");
            out("phi.spot." + tag + ".swapPair", swapPair(a));
            out("phi.spot." + tag + ".swapMixed", swapMixed(a));
            out("phi.spot." + tag + ".rotateThree", rotateThree(a));
            out("phi.spot." + tag + ".rotateFour", rotateFour(a));
            out("phi.spot." + tag + ".rotateSix", rotateSix(a));
            out("phi.spot." + tag + ".rotateEight", rotateEight(a));
            out("phi.spot." + tag + ".oneBranch", oneBranch(a));
            out("phi.spot." + tag + ".twoLoops", twoLoops(a));
            out("phi.spot." + tag + ".afterLoop", afterLoop(a));
            out("phi.spot." + tag + ".zeroOneMany", zeroOneMany(a));
            out("phi.spot." + tag + ".nestedTernary", nestedTernary(a));
            out("phi.spot." + tag + ".continueBreak", continueBreak(a));
            out("phi.spot." + tag + ".nestedSwap", nestedSwap(a));
            out("phi.spot." + tag + ".ternaryLoop", ternaryLoop(a));
            out("phi.spot." + tag + ".rotateRefs", rotateRefs(a));
        }
        text("phi.spot.format", String.format(Locale.ROOT, "%d-%d-%d", args[0], args[1], args[2]));
    }
}