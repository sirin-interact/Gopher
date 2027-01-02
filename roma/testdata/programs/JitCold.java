// Code that runs for the first time long after the method that contains it has
// already run many thousands of times. Each path is entered once after the
// enclosing method was hot, so that a compiler that compiled the cold part
// away or resolved a constant field too early gets a wrong number.
import java.util.Locale;
import java.util.function.IntUnaryOperator;

public class JitCold {
    static int hotRounds = 20000;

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
        coldPath("class");
        coldPath("static");
        coldPath("string");
        coldPath("throw");
        coldPath("lambda");
        coldPath("enum");
        coldPath("concat");
        coldPath("array");
        coldPath("unknown");
        modeReports();
        reports();
        System.out.println("jitcold.done: 1");
    }

    // The same method is called 20000 times with a hot argument and once with
    // the cold one, so that the cold part is never compiled together with a
    // call that reaches it.
    static String[] hotModes = { "hot", "hot0", "hot1" };

    static void coldPath(String mode) {
        long h = 0;
        for (int call = 0; call < hotRounds; call++) {
            h = h * 31 + cold(hotModes[call % 3]);
            if (call == 0) out("cold." + mode + ".begin", h);
            if (call == hotRounds / 2) out("cold." + mode + ".middle", h);
        }
        out("cold." + mode + ".warm", h);
        out("cold." + mode + ".first", cold(mode));
        out("cold." + mode + ".again", cold(mode));
    }

    static long cold(String mode) {
        if (mode.startsWith("hot")) {
            return mode.length() * 31 + mode.hashCode();
        }
        long h = 0;
        try {
            switch (mode) {
                case "class": h = JitColdLate.value(mode.length()); break;
                case "static": h = JitColdStatic.value(mode); break;
                case "string": h = literal(mode); break;
                case "throw": throw new IllegalArgumentException("late " + mode);
                case "lambda": h = apply(mode); break;
                case "enum": h = stateCase(JitColdState.MIDDLE) + JitColdState.values().length; break;
                case "concat": h = joined(mode); break;
                case "array": h = grid(mode); break;
                default: h = -7;
            }
        } catch (IllegalArgumentException e) {
            h = 1000 + JitColdCatch.value(e.getMessage().length());
            err("cold.caught", e);
        } finally {
            h += JitColdFinally.value(mode.length()) * 7;
        }
        return h;
    }

    // A class that is loaded and initialised only from here.
    static class JitColdLate {
        static final int MARK;
        static int counter;

        static {
            MARK = 11;
            counter = 5;
            text("cold.late.static", "mark=" + MARK + " counter=" + counter);
        }

        static int value(int v) {
            counter += v;
            return MARK * 100 + counter + v;
        }
    }

    // A static field whose initialiser depends on the order of the two fields.
    static class JitColdStatic {
        static int first = computeFirst();
        static int second = first * 2;

        static int computeFirst() {
            text("cold.static.init", "first=" + first + " second=" + second);
            return 3;
        }

        static int value(String s) {
            return first * 10000 + second + s.length();
        }
    }

    static int literal(String mode) {
        // A string constant that no hot call ever mentions.
        String rare = "only-in-the-cold-path";
        long h = rare.length() * 31 + rare.charAt(0);
        return (int) (h % 100003) + mode.length();
    }

    static int apply(String mode) {
        IntUnaryOperator f = v -> v * 3 + mode.length() - 7;
        int h = 0;
        for (int i = 0; i < 5; i++) {
            h = h * 31 + f.applyAsInt(i);
        }
        return h + f.applyAsInt(Integer.MIN_VALUE) % 1000;
    }

    static enum JitColdState { LOW, MIDDLE, HIGH }

    static int stateCase(JitColdState s) {
        switch (s) {
            case LOW: return 1;
            case MIDDLE: return 2;
            case HIGH: return 3;
            default: return 4;
        }
    }

    static int joined(String mode) {
        String built = mode + "-" + 42 + ':' + (3 > 2) + '/' + Double.toString(-0.0);
        return built.length() * 31 + built.hashCode() % 997;
    }

    static int grid(String mode) {
        int[][] rows = new int[3][];
        for (int r = 0; r < rows.length; r++) {
            rows[r] = new int[r + 1];
            for (int c = 0; c < rows[r].length; c++) {
                rows[r][c] = r * 10 + c + mode.length();
            }
        }
        int sum = 0;
        for (int[] row : rows) {
            for (int v : row) {
                sum = sum * 31 + v;
            }
        }
        return sum + rows[2][2];
    }

    // Used only inside the catch block, so that it is loaded while an
    // exception is already being thrown.
    static class JitColdCatch {
        static final int MARK;

        static {
            MARK = 23;
            text("cold.catch.static", "mark=" + MARK);
        }

        static int value(int v) {
            return MARK + v;
        }
    }

    // Used only inside the finally block.
    static class JitColdFinally {
        static final int MARK;

        static {
            MARK = 37;
            text("cold.finally.static", "mark=" + MARK);
        }

        static int value(int v) {
            return MARK + v * 2;
        }
    }

    static String[] allModes = { "class", "static", "string", "throw", "lambda", "enum",
            "concat", "array", "unknown" };

    // The cold result of every mode together with the length of the mode, so
    // that a path that stopped working after the first run shows up.
    static void modeReports() {
        for (int i = 0; i < allModes.length; i++) {
            String mode = allModes[i];
            out("modes." + mode + ".length", mode.length());
            out("modes." + mode + ".value", cold(mode) + mode.length() * 1000);
        }
    }

    static void reports() {
        text("reports.late", "value=" + JitColdLate.value(2) + " counter=" + JitColdLate.counter);
        text("reports.static", "first=" + JitColdStatic.first + " second=" + JitColdStatic.second);
        for (JitColdState s : JitColdState.values()) {
            out("reports.state." + s.name().toLowerCase(Locale.ROOT), stateCase(s));
        }
        text("reports.literal", String.valueOf(literal("ab")));
        text("reports.joined", joined("x") + " " + joined("yy"));
        out("reports.grid", grid("abc"));
        text("reports.lambda", String.valueOf(apply("q")));
        try {
            cold("throw");
        } catch (RuntimeException e) {
            err("reports.caught", e);
        }
    }
}