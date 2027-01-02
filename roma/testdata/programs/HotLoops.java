// Loops that a compiler still has to translate while they run. Every loop
// body is called many times with a different argument and its results go into
// one checksum, so a wrong loop shows up as a wrong number instead of a crash.
import java.util.Locale;

public class HotLoops {
    // Non-final fields, so that javac cannot fold the bounds into constants.
    static int rounds = 200000;
    static int small = 40;
    static int late = 15000;
    static int calls = 28000;
    static String mode = "sum";
    static int counter = 0;

    static void out(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void text(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface Body {
        long run(int arg);
    }

    // Drives one loop body through the calls where a running compiler rebuilds
    // it and prints the checksum in steps of 4000 calls, so that a loop that
    // turns wrong after recompilation is visible in the middle.
    static void drive(String label, Body body) {
        long h = 0;
        for (int call = 0; call < calls; call++) {
            h = h * 31 + body.run(call);
            if (call % 4000 == 0) {
                out(label, h);
            }
        }
        out(label + ".final", h);
    }

    public static void main(String[] args) {
        bigLabelledLoops();
        drive("hot.typed", HotLoops::typedCounters);
        drive("hot.nested", HotLoops::nestedExits);
        drive("hot.catch", HotLoops::loopsInCatch);
        drive("hot.finally", HotLoops::loopsInFinally);
        drive("hot.while", HotLoops::whileEffects);
        drive("hot.switchdense", HotLoops::switchDense);
        drive("hot.switchsparse", HotLoops::switchSparse);
        drive("hot.switchstring", HotLoops::switchStrings);
        drive("hot.morph", HotLoops::morph);
        latePaths();
        System.out.println("hotloops.done: 1");
    }

    // One call whose loops go round 200,000 times, with labels, continues and
    // breaks, and a second nest whose inner loop runs 202,500 times.
    static void bigLabelledLoops() {
        long acc = 0;
        long outerRounds = 0;
        long innerWork = 0;
        long cut = 0;
        outer:
        for (int i = 0; i < rounds; i++) {
            outerRounds++;
            acc = acc * 31 + i;
            if (i == 7) {
                continue outer;
            }
            middle:
            for (int j = 0; j < 3; j++) {
                for (int k = 0; k < small; k++) {
                    if (k == 2) {
                        continue middle;
                    }
                    if (k == small - 2) {
                        cut++;
                        break middle;
                    }
                    innerWork++;
                }
            }
        }
        out("hot.big.outerRounds", outerRounds);
        out("hot.big.acc", acc);
        out("hot.big.innerWork", innerWork);
        out("hot.big.cut", cut);
        long grid = 0;
        int side = 450;
        for (int r = 0; r < side; r++) {
            for (int c = 0; c < side; c++) {
                grid = grid * 31 + (r ^ c);
            }
        }
        out("hot.big.grid", grid);
        int n = 10;
        long down = 0;
        while (n > 0) {
            n -= 3;
            down = down * 31 + n;
        }
        out("hot.big.whileDown", down);
    }

    // Loop counters of every type, including one that runs over the byte limit.
    static long typedCounters(int call) {
        long h = 0;
        for (int i = 0; i < 8; i++) {
            h = h * 31 + i;
        }
        for (long l = -3L; l < 5L; l++) {
            h = h * 31 + l;
        }
        for (short s = -3; s < 5; s++) {
            h = h * 31 + s;
        }
        for (char c = 'a'; c <= 'd'; c++) {
            h = h * 31 + c;
        }
        byte b = 120;
        int wrapped = 0;
        do {
            wrapped++;
            b++;
        } while (b != 0); // starts again after the byte limit
        h = h * 31 + wrapped;
        for (float f = 0.5f; f < 3.0f; f += 0.5f) {
            h = h * 31 + Float.floatToRawIntBits(f);
        }
        for (double d = 0.25; d < 2.0; d += 0.25) {
            h = h * 31 + Double.doubleToRawLongBits(d);
        }
        h = h * 31 + Double.doubleToRawLongBits(-0.0 * (call % 2 == 0 ? 1.0 : -1.0));
        double nan = Double.NaN;
        h = h * 31 + (nan != nan ? 1 : 0);
        boolean go = true;
        int rounds2 = 0;
        while (go) {
            rounds2++;
            go = rounds2 < 5;
        }
        h = h * 31 + rounds2;
        return h;
    }

    // Nested labelled loops with continues that skip single cells and a break
    // that leaves more than one level, where the break only runs late.
    static long nestedExits(int call) {
        long h = 0;
        int rows = 0;
        int skipped = 0;
        rowsLoop:
        for (int r = 0; r < small; r++) {
            if (r == 3) {
                continue rowsLoop;
            }
            for (int c = 0; c < small; c++) {
                if (c == 2) {
                    skipped++;
                    continue;
                }
                if (c == small - 1 && call >= late) {
                    break rowsLoop;
                }
                rows++;
                h = h * 31 + (r * small + c);
            }
        }
        h = h * 31 + rows;
        h = h * 31 + skipped;
        return h * 31 + (call >= late ? 17 : 19);
    }

    // Loops inside a catch block, with an exception thrown in the middle.
    static long loopsInCatch(int call) {
        long h = 0;
        for (int i = 0; i < small; i++) {
            try {
                for (int j = 0; j < 3; j++) {
                    h = h * 31 + j;
                    if (j == 1 && (i % 5 == 0 || call >= late)) {
                        throw new IllegalStateException("at " + i);
                    }
                }
            } catch (IllegalStateException e) {
                for (int k = 0; k < 4; k++) {
                    h = h * 31 + k;
                }
                h = h * 31 + e.getMessage().length();
            }
        }
        return h;
    }

    // Loops inside a finally block, with a division that fails and a return
    // that leaves through the finally.
    static long loopsInFinally(int call) {
        long h = 0;
        int[] data = new int[4];
        for (int i = 0; i < small; i++) {
            try {
                data[i % 4] = 100 / i; // i == 0 divides by zero
                h = h * 31 + data[i % 4];
            } catch (ArithmeticException e) {
                h = h * 31 + 7;
            } finally {
                for (int k = 0; k < 2; k++) {
                    h = h * 31 + (data[k] & 1);
                }
                if (i == 1 && call >= late) {
                    return h * 31 + 5;
                }
            }
        }
        return h;
    }

    static boolean take() {
        counter++;
        return counter % 7 != 0;
    }

    // A while loop whose test and whose body both change the state.
    static long whileEffects(int call) {
        long h = 0;
        counter = call;
        int guard = 0;
        while (take() && guard < small) {
            guard++;
            h = h * 31 + guard;
            counter += 3;
        }
        h = h * 31 + guard;
        h = h * 31 + counter;
        int n = small;
        do {
            n -= 2;
            h = h * 31 + n;
            if ((n & 1) == 0) {
                continue;
            }
        } while (n > 0);
        return h;
    }

    // A dense switch inside a loop, with a continue that leaves the switch.
    static long switchDense(int call) {
        long h = 0;
        for (int i = 0; i < small; i++) {
            int v = (call + i) % 6;
            switch (v) {
                case 0:
                    h = h * 31 + 100;
                    break;
                case 1:
                case 2:
                    h = h * 31 + 200;
                    break;
                case 3:
                    h = h * 31 + 300;
                    continue;
                case 4:
                    h = h * 31 + 400;
                    break;
                default:
                    h = h * 31 + 500;
                    break;
            }
            h = h * 31 + v;
        }
        return h * 31 + Integer.MAX_VALUE % 6;
    }

    // A sparse switch inside a loop, on the edges of the int range.
    static long switchSparse(int call) {
        long h = 0;
        int[] keys = {0, 1, 97, 1000, 65536, Integer.MIN_VALUE, Integer.MAX_VALUE, -7};
        for (int i = 0; i < small; i++) {
            int key = keys[(call + i) % keys.length];
            switch (key) {
                case 0 -> h = h * 31 + 1;
                case 1 -> h = h * 31 + 2;
                case 97, 1000 -> h = h * 31 + 3;
                case 65536 -> h = h * 31 + 4;
                case Integer.MIN_VALUE -> h = h * 31 + 5;
                case Integer.MAX_VALUE -> h = h * 31 + 6;
                default -> h = h * 31 + 7;
            }
            h = h * 31 + key;
        }
        return h;
    }

    // A switch over strings, with null and the empty string among the labels.
    static long switchStrings(int call) {
        long h = 0;
        String[] names = {"", "a", "bb", "ccc", null};
        for (int i = 0; i < small; i++) {
            String s = names[(call + i) % names.length];
            switch (s) {
                case null -> h = h * 31 + 0;
                case "" -> h = h * 31 + 1;
                case "a" -> h = h * 31 + 2;
                case "bb", "ccc" -> h = h * 31 + 3;
                default -> h = h * 31 + 4;
            }
        }
        if (call >= late) {
            h = h * 31 + "zzz".toUpperCase(Locale.ROOT).length();
        }
        return h;
    }

    // A loop whose work changes in the middle, from one kind to another.
    static long morph(int call) {
        long h = 0;
        int phase = call % 2;
        for (int i = 0; i < small; i++) {
            if (i == small / 2) {
                phase = 1 - phase;
                mode = phase == 0 ? "sum" : "reverse";
            }
            if (phase == 0) {
                h = h * 31 + i * 3;
            } else {
                h = h * 31 + Integer.reverse(i);
            }
        }
        h = h * 31 + ("sum".equals(mode) ? 1 : 2);
        return h;
    }

    static void thrower(int depth) {
        if (depth <= 0) {
            throw new ArithmeticException("deep " + depth);
        }
        thrower(depth - 1);
    }

    // The paths that only run once the counters are warm.
    static void latePaths() {
        text("hot.rare.typed", String.valueOf(typedCounters(late)));
        text("hot.rare.nested", String.valueOf(nestedExits(late)));
        text("hot.rare.string", String.valueOf(switchStrings(late)));
        text("hot.rare.morph", String.valueOf(morph(late)));
        try {
            thrower(3);
        } catch (Throwable t) {
            err("hot.rare.throw", t);
        }
        text("hot.rare.mode", mode);
        text("hot.rare.format", String.format(Locale.ROOT, "%d/%d", late, calls));
    }
}