// Exception flow: nested try blocks, suppression, causes and helpful messages.
import java.util.Arrays;
import java.util.List;

public class Exceptions {

    static final class ExceptionsRes implements AutoCloseable {
        final String name;
        final String closeError;

        ExceptionsRes(String name, String closeError) {
            this.name = name;
            this.closeError = closeError;
        }

        public void close() throws Exception {
            System.out.println("close: " + name);
            if (closeError != null) {
                throw new Exception(closeError);
            }
        }
    }

    static final class ExceptionsHolder {
        int value = 7;
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static String report(Throwable t) {
        StringBuilder sb = new StringBuilder();
        sb.append(t.getClass().getName()).append(" ").append(t.getMessage());
        for (Throwable supp : t.getSuppressed()) {
            sb.append(" | suppressed ").append(supp.getClass().getName())
                    .append(" ").append(supp.getMessage());
        }
        return sb.toString();
    }

    static String npeHelper(String v) {
        return v.trim();
    }

    public static void main(String[] args) {
        nestedReturns();
        throwFromFinally();
        suppressedCases();
        multiCatchCases();
        causeChains();
        ownFrameStacks();
        stackOverflowCaught();
        nullPointerMessages();
    }

    static String nested(int mode) {
        try {
            try {
                if (mode == 0) {
                    return "inner-return";
                }
                if (mode == 1) {
                    throw new IllegalStateException("inner");
                }
                if (mode == 2) {
                    throw new ArithmeticException("/ by zero");
                }
                return "inner-normal";
            } catch (IllegalStateException e) {
                if (mode == 3) {
                    throw new NumberFormatException("from " + e.getMessage());
                }
                return "catch-ise:" + e.getMessage();
            } finally {
                System.out.println("finally.inner: mode=" + mode);
            }
        } catch (ArithmeticException e) {
            return "catch-arith:" + e.getMessage();
        } catch (RuntimeException e) {
            return "catch-run:" + e.getClass().getSimpleName();
        } finally {
            System.out.println("finally.outer: mode=" + mode);
            if (mode == 6) {
                return "finally-outer-wins";
            }
        }
    }

    static void nestedReturns() {
        for (int mode = 0; mode <= 6; mode++) {
            s("nested.mode." + mode, nested(mode));
        }
        // A finally block runs while the exception is still in flight.
        try {
            throw new ArithmeticException("swallowed");
        } catch (ArithmeticException e) {
            s("finally.during.throw", "caught:" + e.getMessage());
        } finally {
            s("finally.during.finally", "ran");
        }
    }

    static String finallyThrows() {
        try {
            return "try-return";
        } finally {
            throw new IllegalStateException("finally-throw");
        }
    }

    static String finallyOverThrow() {
        try {
            throw new ArithmeticException("first");
        } catch (ArithmeticException e) {
            throw new NumberFormatException("second");
        } finally {
            throw new IllegalStateException("third");
        }
    }

    static void throwFromFinally() {
        try {
            s("finally.throws", finallyThrows());
        } catch (IllegalStateException e) {
            err("finally.throws", e);
        }
        try {
            s("finally.over", finallyOverThrow());
        } catch (IllegalStateException e) {
            s("finally.over.caught", report(e));
            for (Throwable supp : e.getSuppressed()) {
                s("finally.over.suppressed", supp.getClass().getName() + " " + supp.getMessage());
            }
            s("finally.over.suppressed.count", e.getSuppressed().length);
        }
    }

    static void suppressedCases() {
        // Body fails and both closes fail: body wins, closes are suppressed.
        try (ExceptionsRes a = new ExceptionsRes("a", "a-close");
                ExceptionsRes b = new ExceptionsRes("b", "b-close")) {
            throw new Exception("body");
        } catch (Exception e) {
            s("suppressed.both", report(e));
        }
        // Body is fine, only the second close fails.
        try (ExceptionsRes a = new ExceptionsRes("a", null);
                ExceptionsRes b = new ExceptionsRes("b", "b-close")) {
            s("suppressed.close.only", "body-ok");
        } catch (Exception e) {
            s("suppressed.close.only", report(e));
        }
        // The first close fails after a healthy body, the second is never run.
        try (ExceptionsRes a = new ExceptionsRes("a", "a-close");
                ExceptionsRes b = new ExceptionsRes("b", null)) {
            s("suppressed.first.close", "body-ok");
        } catch (Exception e) {
            s("suppressed.first.close", report(e));
        }
        // Manual suppression keeps insertion order.
        Exception outer = new Exception("outer");
        outer.addSuppressed(new Exception("s1"));
        outer.addSuppressed(new IllegalStateException("s2"));
        s("suppressed.manual", report(outer));
        s("suppressed.manual.count", outer.getSuppressed().length);
        try {
            outer.addSuppressed(outer);
            s("suppressed.self", "no-error");
        } catch (IllegalArgumentException e) {
            err("suppressed.self", e);
        }
        // Nested try-with-resources inside a caught failure.
        try {
            try (ExceptionsRes r = new ExceptionsRes("inner", "inner-close")) {
                throw new IllegalStateException("deep");
            }
        } catch (Exception e) {
            s("suppressed.nested", report(e));
            s("suppressed.nested.close", "close: inner");
        }
        // Resources declared as existing instances.
        ExceptionsRes existing = new ExceptionsRes("existing", null);
        try (ExceptionsRes ignored = existing) {
            s("suppressed.existing", existing.name);
        } catch (Exception e) {
            err("suppressed.existing", e);
        }
        s("suppressed.existing.name", existing.name);
    }

    static String multiCatch(Object input) {
        try {
            return "parsed=" + Integer.valueOf(input.toString());
        } catch (NumberFormatException | NullPointerException e) {
            return "num-or-null:" + e.getClass().getSimpleName();
        } catch (RuntimeException e) {
            return "runtime:" + e.getClass().getSimpleName();
        }
    }

    static void multiCatchCases() {
        s("multicatch.number", multiCatch("42"));
        s("multicatch.words", multiCatch("abc"));
        s("multicatch.null", multiCatch(null));
        s("multicatch.object", multiCatch(new StringBuilder("9")));
        try {
            int[] xs = { 1, 0 };
            int q = xs[0] / xs[1];
            s("multicatch.div", q);
        } catch (ArithmeticException | NullPointerException e) {
            err("multicatch.div", e);
        }
        try {
            Object o = "text";
            Integer n = (Integer) o;
            s("multicatch.cast", n);
        } catch (ClassCastException | IllegalStateException e) {
            err("multicatch.cast", e);
        }
        try {
            String value = null;
            if (value.isEmpty()) {
                s("multicatch.empty", "yes");
            }
        } catch (IllegalArgumentException | NullPointerException | ClassCastException e) {
            err("multicatch.npe", e);
        }
        try {
            Integer.parseInt("2147483648");
            s("multicatch.overflow", "no-error");
        } catch (NumberFormatException e) {
            err("multicatch.overflow", e);
        }
        try {
            Integer.parseInt("");
            s("multicatch.blank", "no-error");
        } catch (NumberFormatException e) {
            err("multicatch.blank", e);
        }
    }

    static void causeChains() {
        Exception root = new java.io.IOException("root", new IllegalStateException("deep"));
        Exception mid = new Exception("mid", root);
        Exception top = new RuntimeException("top", mid);
        int depth = 0;
        for (Throwable c = top; c != null && depth < 10; c = c.getCause()) {
            s("causes.level." + depth, c.getClass().getName() + " " + c.getMessage());
            depth++;
        }
        s("causes.depth", depth);
        s("causes.toString", top.toString());
        s("causes.message", top.getMessage());
        s("causes.root.cause", root.getCause().getClass().getName());
        // A cause can carry suppressed exceptions too.
        root.addSuppressed(new Exception("on-root"));
        s("causes.root.suppressed", report(root));
        Exception self = new Exception("x");
        try {
            self.initCause(self);
            s("causes.self", "no-error");
        } catch (IllegalArgumentException e) {
            err("causes.self", e);
        }
        Exception twice = new Exception("a");
        twice.initCause(new Exception("b"));
        try {
            twice.initCause(new Exception("c"));
            s("causes.twice", "no-error");
        } catch (IllegalArgumentException | IllegalStateException e) {
            err("causes.twice", e);
        }
        Exception bare = new ArithmeticException();
        s("causes.bare.toString", bare.toString());
        s("causes.bare.message", String.valueOf(bare.getMessage()));
        s("causes.bare.cause", String.valueOf(bare.getCause()));
        // initCause after construction without an explicit cause.
        Exception lazy = new Exception("lazy");
        lazy.initCause(new Exception("lazy-cause"));
        s("causes.lazy", report(lazy.getCause()));
    }

    static RuntimeException makeFailure() {
        return new RuntimeException("made");
    }

    static String describeFrame(StackTraceElement f) {
        return f.getClassName() + "#" + f.getMethodName() + ":" + f.getLineNumber();
    }

    static void ownFrameStacks() {
        StackTraceElement[] all = Thread.currentThread().getStackTrace();
        for (StackTraceElement f : all) {
            if (f.getClassName().equals("Exceptions")) {
                s("frames.thread", describeFrame(f));
            }
        }
        s("frames.thread.count", Arrays.stream(all).filter(f -> f.getClassName().equals("Exceptions")).count());
        try {
            throw makeFailure();
        } catch (RuntimeException e) {
            StackTraceElement[] st = e.getStackTrace();
            for (int k = 0; k < Math.min(4, st.length); k++) {
                s("frames.exc." + k, describeFrame(st[k]));
            }
        }
        RuntimeException made = makeFailure();
        s("frames.make.line", made.getStackTrace()[0].getLineNumber() > 0);
        s("frames.make.class", made.getStackTrace()[0].getClassName());
        // StackWalker reports the same frames with declaring class and line.
        List<String> walked = StackWalker.getInstance()
                .walk(frames -> frames.map(f -> f.getMethodName() + ":" + f.getLineNumber()).toList());
        s("frames.walker.count", walked.size());
        s("frames.walker.top", walked.get(0));
        s("frames.walker.second", walked.size() > 1 ? walked.get(1) : "short");
    }

    static int recurse(int n) {
        return recurse(n + 1);
    }

    static void stackOverflowCaught() {
        try {
            recurse(0);
            s("soverflow.result", "no-error");
        } catch (StackOverflowError e) {
            s("soverflow.class", e.getClass().getName());
            s("soverflow.message", String.valueOf(e.getMessage()));
            StackTraceElement[] st = e.getStackTrace();
            s("soverflow.frames.empty", st.length == 0);
            if (st.length > 0) {
                s("soverflow.top", describeFrame(st[0]));
                s("soverflow.top.own", st[0].getClassName().equals("Exceptions"));
                s("soverflow.top.line", st[0].getLineNumber());
            }
        }
        // The program keeps going after the error was caught.
        s("soverflow.continued", 6 * 7);
        s("soverflow.still.running", Math.max(3, 9));
    }

    static void nullPointerMessages() {
        try {
            String text = null;
            s("npe.call", text.length());
        } catch (NullPointerException e) {
            err("npe.call", e);
        }
        try {
            ExceptionsHolder holder = null;
            s("npe.field.read", holder.value);
        } catch (NullPointerException e) {
            err("npe.field.read", e);
        }
        try {
            ExceptionsHolder holder = null;
            holder.value = 3;
            s("npe.field.write", holder.value);
        } catch (NullPointerException e) {
            err("npe.field.write", e);
        }
        try {
            int[] xs = null;
            s("npe.array.length", xs.length);
        } catch (NullPointerException e) {
            err("npe.array.length", e);
        }
        try {
            int[] xs = null;
            s("npe.array.read", xs[0]);
        } catch (NullPointerException e) {
            err("npe.array.read", e);
        }
        try {
            Object o = null;
            s("npe.object.toString", o.toString());
        } catch (NullPointerException e) {
            err("npe.object.toString", e);
        }
        try {
            s("npe.helper", npeHelper(null));
        } catch (NullPointerException e) {
            err("npe.helper", e);
        }
        try {
            String key = null;
            String verdict = switch (key) {
                case "a" -> "a";
                default -> "d";
            };
            s("npe.switch", verdict);
        } catch (NullPointerException e) {
            err("npe.switch", e);
        }
        try {
            String a = null;
            String b = "x";
            s("npe.binary", a.equals(b));
        } catch (NullPointerException e) {
            err("npe.binary", e);
        }
        // An NPE without a message still has a helpful toString.
        NullPointerException bare = new NullPointerException();
        s("npe.bare.toString", bare.toString());
        s("npe.bare.message", String.valueOf(bare.getMessage()));
    }
}