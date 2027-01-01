// Labels, break and continue with try and finally.
public class Loops {
    // Non-final fields, so that javac cannot fold the limits into constants.
    static int limit = 5;
    static int zero = 0;
    static int big = 40;
    static String marker = "none";

    static int i(String label, int value) {
        System.out.println(label + ": " + value);
        return value;
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        plainFor();
        whileLoops();
        doWhileLoops();
        labelledBreak();
        labelledContinue();
        continueOuter();
        nestedLabels();
        labelledBreakInFinally();
        s("break.return", breakWithReturn());
        i("break.finally", finallyOverrides());
        returnInTryFinally();
        rethrownInLoop();
        tryWithResources();
        tryFinallyInLoop();
        switchInLoop();
        enhancedLoops();
        moreControl();
        System.out.println("loops.done: 1");
    }

    static void plainFor() {
        int sum = 0;
        for (int k = 0; k < limit; k++) {
            sum += k;
        }
        i("for.sum", sum);
        for (int k = 0; k < limit; k++) {
            if (k == 2) {
                continue;
            }
            i("for.skip", k);
        }
        for (int k = 0; k < big; k++) {
            if (k > 2) {
                break;
            }
            i("for.cut", k);
        }
        for (int k = limit; k > 0; k--) {
            if (k == 3) {
                continue;
            }
            i("for.down", k);
        }
        int runs = 0;
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                if (j == 2) {
                    continue;
                }
                runs++;
            }
        }
        i("for.nested.count", runs);
        int skipped = 0;
        for (int k = 0; k < limit; k++) {
            skipped = skipped + 0;
        }
        i("for.empty", skipped);
        int backwards = 0;
        for (int k = zero; k >= -limit; k--) {
            backwards += k;
        }
        i("for.negative", backwards);
    }

    static void whileLoops() {
        int k = 0;
        while (k < limit) {
            k++;
            i("while.step", k);
        }
        int n = limit;
        while (n > 0) {
            n--;
            if (n == 2) {
                continue;
            }
            i("while.continue", n);
        }
        int m = big;
        while (true) {
            m--;
            if (m == 0) {
                break;
            }
            if (m > limit) {
                continue;
            }
            if (m == 3) {
                break;
            }
        }
        i("while.broke.at", m);
        int empty = 0;
        while (empty > 0) {
            empty++;
        }
        i("while.never", empty);
        int count = 0;
        while (count < limit) {
            count++;
            if (count == 4) {
                break;
            }
        }
        i("while.broke", count);
    }

    static void doWhileLoops() {
        int k = 0;
        do {
            k++;
        } while (k < limit);
        i("do.while", k);
        int n = 0;
        do {
            n++;
            if (n == 2) {
                continue;
            }
            i("do.continue", n);
        } while (n < limit);
        int m = 0;
        do {
            m++;
            if (m == 3) {
                break;
            }
        } while (m < big);
        i("do.break", m);
        int once = 7;
        do {
            once++;
        } while (false);
        i("do.once", once);
        int never = 1;
        do {
            never++;
        } while (never > limit);
        i("do.never", never);
    }

    static void labelledBreak() {
        outer:
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                if (j == 2) {
                    break outer;
                }
                i("label.break", k * limit + j);
            }
        }
        int total = 0;
        first:
        for (int k = 0; k < limit; k++) {
            second:
            for (int j = 0; j < limit; j++) {
                if (k == 2 && j == 2) {
                    break first;
                }
                if (j == 3) {
                    continue second;
                }
                total++;
            }
        }
        i("label.double", total);
        third:
        for (int k = 0; k < limit; k++) {
            break third;
        }
        i("label.firstIteration", 1);
        for (int k = 0; k < zero; k++) {
            outer:
            for (int j = 0; j < limit; j++) {
                break outer;
            }
        }
        i("label.outerLoop", 1);
    }

    static void labelledContinue() {
        int count = 0;
        rows:
        for (int k = 0; k < limit; k++) {
            cols:
            for (int j = 0; j < limit; j++) {
                if (k == 2) {
                    continue cols;
                }
                if (j == 2) {
                    continue rows;
                }
                count++;
            }
        }
        i("label.continue", count);
        int even = 0;
        skipOdd:
        for (int k = 0; k < big; k++) {
            if (k % 2 == 1) {
                continue skipOdd;
            }
            even += k;
        }
        i("label.even.sum", even);
        int found = -1;
        search:
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                if (k + j == 4) {
                    found = k * limit + j;
                    break search;
                }
            }
        }
        i("label.found", found);
    }

    static void continueOuter() {
        int rows = 0;
        outerRows:
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                if (j == 1) {
                    continue outerRows;
                }
                rows += k;
            }
        }
        i("label.rows", rows);
        int kept = 0;
        keep:
        for (int k = 0; k < big; k++) {
            if (k > limit) {
                break keep;
            }
            if (k == 3) {
                continue keep;
            }
            kept += k;
        }
        i("label.kept", kept);
    }

    static void nestedLabels() {
        int hits = 0;
        level1:
        for (int a = 0; a < limit; a++) {
            level2:
            for (int b = 0; b < limit; b++) {
                level3:
                for (int c = 0; c < limit; c++) {
                    if (a + b + c == 3) {
                        hits++;
                        continue level1;
                    }
                    if (b == c) {
                        continue level3;
                    }
                    if (a == 1) {
                        continue level2;
                    }
                }
            }
        }
        i("label.three.levels", hits);
    }

    static void labelledBreakInFinally() {
        for (int k = 0; k < limit; k++) {
            try {
                if (k == 2) {
                    break;
                }
                i("finally.try", k);
            } finally {
                i("finally.run", k);
            }
        }
        int total = 0;
        outer:
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                try {
                    if (j == 1) {
                        continue outer;
                    }
                    if (k == 3) {
                        break outer;
                    }
                    total++;
                } finally {
                    marker = "k" + k + "j" + j;
                }
            }
        }
        i("finally.total", total);
        s("finally.marker", marker);
        for (int k = 0; k < limit; k++) {
            try {
                continue;
            } finally {
                i("finally.continue", k);
            }
        }
        for (int k = 0; k < limit; k++) {
            try {
                if (k == 1) {
                    break;
                }
            } finally {
                try {
                    i("finally.nested", k);
                } finally {
                    marker = "inner";
                }
            }
        }
        s("finally.nested.marker", marker);
        for (int k = 0; k < limit; k++) {
            try {
                try {
                    if (k == 2) {
                        break;
                    }
                } finally {
                    i("finally.inner", k);
                }
            } finally {
                i("finally.outer", k);
            }
        }
        int kept = 0;
        keep:
        for (int k = 0; k < limit; k++) {
            try {
                if (k == 2) {
                    continue keep;
                }
                kept += k;
            } finally {
                i("finally.keep", k);
            }
        }
        i("finally.kept", kept);
    }

    static String breakWithReturn() {
        for (int k = 0; k < limit; k++) {
            try {
                if (k == 2) {
                    break;
                }
            } finally {
                return "returnFromFinally:" + k;
            }
        }
        return "noBreak";
    }

    static int finallyOverrides() {
        int[] result = new int[2];
        for (int k = 0; k < 3; k++) {
            try {
                result[0] = 1;
                return result[0];
            } finally {
                result[0] = 2;
                result[1] = result[0];
            }
        }
        return result[1];
    }

    static void finallyOverridesAll() {
        int[] result = new int[4];
        try {
            result[0] = 1;
            throw new IllegalStateException("from try");
        } catch (IllegalStateException e) {
            result[1] = 2;
        } finally {
            result[0] = 3;
        }
        i("override.catch.then.finally", result[0]);
        i("override.catch.ran", result[1]);
    }

    static void returnInTryFinally() {
        finallyOverridesAll();
        i("override.returned", finallyOverrides());
        for (int k = 0; k < 3; k++) {
            s("return.try." + k, first(k));
            s("return.finally." + k, second(k));
        }
    }

    static String first(int value) {
        try {
            if (value == 1) {
                throw new IllegalArgumentException("thrown");
            }
            return "normal";
        } catch (IllegalArgumentException e) {
            return "caught:" + e.getMessage();
        } finally {
            if (value == 2) {
                return "finallyWins";
            }
        }
    }

    static String second(int value) {
        try {
            return "tryResult";
        } finally {
            i("finally.side", value);
        }
    }

    static void exceptionInTryFinally() {
        int[] seen = new int[3];
        try {
            seen[0] = 1;
            throw new IllegalStateException("mid");
        } catch (RuntimeException e) {
            seen[1] = 2;
            throw e;
        } finally {
            seen[2] = 3;
        }
    }

    static void rethrownInLoop() {
        for (int k = 0; k < limit; k++) {
            try {
                exceptionInTryFinally();
            } catch (RuntimeException e) {
                i("rethrown.loop." + k, e.getMessage().length());
            } finally {
                marker = "loop" + k;
            }
        }
        s("rethrown.marker", marker);
        for (int k = 0; k < 2; k++) {
            try {
                try {
                    if (k == 0) {
                        throw new ArithmeticException("inner");
                    }
                } finally {
                    marker = "inner";
                }
            } catch (ArithmeticException e) {
                i("rethrown.caught", k);
            }
        }
        try {
            exceptionInTryFinally();
        } catch (IllegalStateException e) {
            err("rethrown.uncaught", e);
        }
    }

    static void tryWithResources() {
        try (SwitchesLike res = new SwitchesLike("first")) {
            i("resource.first", res.read());
        } catch (Throwable t) {
            err("resource.first", t);
        }
        try (SwitchesLike a = new SwitchesLike("a"); SwitchesLike b = new SwitchesLike("b")) {
            i("resource.two", a.read() + b.read());
        } catch (Throwable t) {
            err("resource.two", t);
        }
        try (SwitchesLike res = new SwitchesLike("body")) {
            throw new IllegalStateException("in body");
        } catch (Throwable t) {
            err("resource.throwing", t);
        }
        for (int k = 0; k < limit; k++) {
            try (SwitchesLike res = new SwitchesLike("loop")) {
                i("resource.loop", k);
            } catch (Throwable t) {
                err("resource.loop", t);
            }
        }
    }

    static void tryFinallyInLoop() {
        for (int k = 0; k < limit; k++) {
            try {
                if (k == 2) {
                    int[] bad = new int[2];
                    i("resource.bounds", bad[5]);
                }
            } catch (ArrayIndexOutOfBoundsException e) {
                i("resource.caught", k);
            } finally {
                i("resource.finally", k);
            }
        }
        int done = 0;
        for (int k = 0; k < limit; k++) {
            try {
                done++;
                if (k == 3) {
                    throw new ArithmeticException("four");
                }
            } catch (ArithmeticException e) {
                i("resource.arith", done);
            } finally {
                done += 10;
            }
        }
        i("resource.final", done);
    }

    static void switchInLoop() {
        outer:
        for (int k = 0; k < limit; k++) {
            switch (k) {
                case 1:
                    continue;
                case 2:
                    break;
                case 3:
                    continue outer;
                default:
                    break outer;
            }
        }
        for (int k = 0; k < limit; k++) {
            int inner = 0;
            while (true) {
                switch (inner) {
                    case 0:
                        inner++;
                        continue;
                    default:
                        break;
                }
                break;
            }
            i("loop.switch.inner", inner);
        }
    }

    static void enhancedLoops() {
        int[] values = {1, 2, 3, 4, 5};
        int sum = 0;
        for (int value : values) {
            if (value == 3) {
                continue;
            }
            sum += value;
        }
        i("foreach.sum", sum);
        int pairs = 0;
        for (int value : values) {
            if (value > 3) {
                break;
            }
            pairs++;
        }
        i("foreach.pairs", pairs);
        int[][] grid = {{1, 2}, {}, {3}};
        int cells = 0;
        for (int[] row : grid) {
            for (int cell : row) {
                cells += cell;
            }
        }
        i("foreach.grid", cells);
        int empty = 0;
        for (int value : new int[0]) {
            empty++;
        }
        i("foreach.empty", empty);
        outer:
        for (int[] row : grid) {
            for (int cell : row) {
                if (cell == 2) {
                    continue outer;
                }
                if (cell == 3) {
                    break;
                }
                i("foreach.cell", cell);
            }
        }
        for (int k = 0; k < 2; k++) {
            try {
                for (int value : values) {
                    if (value == 4) {
                        break;
                    }
                    i("foreach.try", value);
                }
            } finally {
                marker = "row" + k;
            }
        }
        s("foreach.marker", marker);
        String[] names = {"a", "", "c"};
        for (String name : names) {
            try {
                if (name.isEmpty()) {
                    continue;
                }
                i("foreach.string", name.length());
            } finally {
                marker = name;
            }
        }
        s("foreach.last", marker);
        for (int value : values) {
            for (int other : values) {
                if (value * other > 6) {
                    continue;
                }
                if (value == 3) {
                    break;
                }
            }
        }
        i("foreach.nested.done", 1);
        int[] missing = null;
        try {
            for (int value : missing) {
                i("foreach.null", value);
            }
        } catch (Throwable t) {
            err("foreach.null", t);
        }
    }

    static void moreControl() {
        outer:
        for (int k = 0; k < limit; k++) {
            int j = 0;
            while (j < limit) {
                j++;
                if (j == 2) {
                    continue outer;
                }
                if (k + j == 4) {
                    break outer;
                }
            }
        }
        i("control.nested", 1);
        int total = 0;
        for (int k = 0; k < limit; k++) {
            for (int j = 0; j < limit; j++) {
                if (j == 2) {
                    total += 100;
                    break;
                }
                total += 1;
            }
            total += 1000;
        }
        i("control.total", total);
        int guarded = 0;
        for (int k = 0; k < big; k++) {
            try {
                if (k % 3 == 0) {
                    continue;
                }
                if (k > limit) {
                    break;
                }
                guarded += k;
            } finally {
                total++;
            }
        }
        i("control.guarded", guarded);
        i("control.total.after", total);
        int nested = 0;
        for (int a = 0; a < 3; a++) {
            for (int b = 0; b < 3; b++) {
                for (int c = 0; c < 3; c++) {
                    if (c == 2) {
                        continue;
                    }
                    if (b == 1 && a == 1) {
                        continue;
                    }
                    nested++;
                }
            }
        }
        i("control.four", nested);
        int shortCircuit = 0;
        int k = 0;
        while (k < limit && (shortCircuit = shortCircuit + 1) < limit) {
            k++;
        }
        i("control.condition", shortCircuit);
        i("control.index", k);
        int labelled = 0;
        rows:
        while (labelled < limit) {
            labelled++;
            int cols = 0;
            while (true) {
                cols++;
                if (cols == 2) {
                    continue rows;
                }
                break;
            }
        }
        i("control.while.label", labelled);
        int thrown = 0;
        for (int n = 0; n < 3; n++) {
            try {
                if (n == 1) {
                    throw new NullPointerException("null body");
                }
                thrown++;
            } catch (NullPointerException e) {
                thrown += 10;
            } finally {
                thrown += 100;
            }
        }
        i("control.throwing", thrown);
    }

    static class SwitchesLike implements AutoCloseable {
        private final String name;
        private boolean closed;

        SwitchesLike(String name) {
            this.name = name;
        }

        int read() {
            return name.length();
        }

        public void close() {
            marker = name + ":closed";
            if (closed) {
                throw new IllegalStateException("closed twice");
            }
            closed = true;
        }
    }
}