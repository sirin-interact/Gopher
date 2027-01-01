// Lambdas: captures, nesting, recursion through fields, generic and
// serializable functional interfaces, and composition.
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.ObjectInputStream;
import java.io.ObjectOutputStream;
import java.io.Serializable;
import java.util.Locale;
import java.util.function.Function;
import java.util.function.IntUnaryOperator;

public class Lambdas {
    interface LambdasIntOp {
        int apply(int x);
    }

    interface LambdasGeneric<A, B> {
        B apply(A a);

        default <C> LambdasGeneric<A, C> andThen(LambdasGeneric<B, C> after) {
            return a -> after.apply(apply(a));
        }

        default <C> LambdasGeneric<C, B> compose(LambdasGeneric<C, A> before) {
            return c -> apply(before.apply(c));
        }
    }

    interface LambdasSerializable extends Serializable {
        int op(int x);
    }

    interface LambdasFib {
        long fib(long n);
    }

    interface LambdasMakeOp {
        LambdasIntOp make(int base);
    }

    interface LambdasSupplier<T> {
        T get();
    }

    static LambdasFib fibField;
    static int counter;
    static int fieldMult = 100;

    static void p(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void ps(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void pb(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void pf(String label, double value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        capturePrimitives();
        captureObjects();
        captureArraysAndThis();
        nestedLambdas();
        recursionThroughField();
        genericInterfaces();
        serializableLambdas();
        composition();
        edgeCases();
    }

    static void capturePrimitives() {
        int x;
        x = 2; // one assignment keeps the local effectively final
        long big = -9223372036854775808L;
        double nan = Double.NaN;
        double negZero = -0.0;
        boolean flag = true;
        char letter = 'q';
        LambdasIntOp readX = v -> v + x;
        ps("capture.int.eff", String.valueOf(readX.apply(5)));
        ps("capture.long.min", String.valueOf(readX.apply(0)));
        LambdasSupplier<Long> readBig = () -> big;
        p("capture.long.value", readBig.get());
        LambdasSupplier<Double> readNan = () -> nan;
        ps("capture.double.nan", String.valueOf(readNan.get()));
        LambdasSupplier<Double> readNeg = () -> negZero;
        ps("capture.double.negzero", String.valueOf(readNeg.get()));
        LambdasSupplier<Boolean> readFlag = () -> flag;
        pb("capture.boolean", readFlag.get());
        LambdasSupplier<Character> readChar = () -> letter;
        ch("capture.char", readChar.get());
        String text = null;
        LambdasSupplier<String> readNull = () -> text;
        ps("capture.null", String.valueOf(readNull.get()));
        int zero = 0;
        LambdasSupplier<Integer> box = () -> zero;
        p("capture.box.zero", box.get());
        long sum = 0;
        for (int i = 0; i < 5; i++) {
            sum += i; // sum is reassigned in the loop, so lambdas must not capture it
        }
        p("capture.loopsum.not.captured", sum);
        final int seven = 7;
        LambdasIntOp sevenAdder = v -> v + seven;
        p("capture.final.add", sevenAdder.apply(35));
    }

    static void ch(String label, char value) {
        System.out.println(label + ": " + (int) value + " '" + value + "'");
    }

    static void captureObjects() {
        String prefix = "pre>";
        StringBuilder sb = new StringBuilder("init");
        LambdasIntOp appender = v -> {
            sb.append(prefix).append(v);
            return sb.length();
        };
        p("capture.builder.len", appender.apply(9));
        ps("capture.builder.text", sb.toString());
        Integer boxed = 5;
        LambdasSupplier<Integer> sameRef = () -> boxed;
        pb("capture.object.same", sameRef.get() == boxed);
        p("capture.object.value", sameRef.get());
        Object[] arr = new Object[2];
        arr[0] = "a";
        LambdasSupplier<Object> readArr = () -> arr[0];
        ps("capture.array.elem", String.valueOf(readArr.get()));
        arr[0] = "b";
        ps("capture.array.after", String.valueOf(readArr.get()));
        String captured;
        captured = "value" + "!"; // one assignment keeps it effectively final
        LambdasSupplier<String> later = () -> captured;
        ps("capture.reassigned.once", later.get());
    }

    static LambdasIntOp fieldReader() {
        return v -> v + fieldMult;
    }

    static void captureArraysAndThis() {
        int[] data = {1, 2, 3};
        LambdasIntOp adder = v -> {
            data[0] += v;
            return data[0];
        };
        p("capture.array.mutate.first", adder.apply(10));
        data[0] = 100;
        p("capture.array.mutate.second", adder.apply(5));
        p("capture.array.outer", data[0]);
        counter = 0;
        fieldMult = 40;
        LambdasIntOp reader = fieldReader();
        p("capture.this.first", reader.apply(2));
        fieldMult = 41;
        p("capture.this.second", reader.apply(2));
        counter = 7;
        fieldMult = 100;
        LambdasIntOp staticReader = v -> v + counter;
        p("capture.static.first", staticReader.apply(1));
        counter = 8;
        p("capture.static.second", staticReader.apply(1));
    }

    static void nestedLambdas() {
        LambdasMakeOp outer = base -> {
            int local = base * 2;
            return v -> v + local;
        };
        LambdasIntOp made = outer.make(10);
        p("nested.made.apply", made.apply(5));
        LambdasIntOp again = outer.make(3);
        p("nested.made.second", again.apply(1));
        p("nested.first.unaffected", made.apply(5));
        LambdasSupplier<LambdasSupplier<Integer>> deep = () -> () -> 42;
        p("nested.deep.inner", deep.get().get());
        LambdasSupplier<LambdasSupplier<Integer>> shared = () -> deep.get();
        p("nested.shared.inner", shared.get().get());
    }

    static void recursionThroughField() {
        LambdasFib fib = n -> n < 2 ? n : fibField.fib(n - 1) + fibField.fib(n - 2);
        fibField = fib;
        p("recursion.fib.10", fibField.fib(10));
        p("recursion.fib.20", fibField.fib(20));
        p("recursion.fib.25", fibField.fib(25));
        long fa = 0;
        long fb = 1;
        for (int i = 0; i < 93; i++) {
            long next = fa + fb; // the same recurrence, iteratively
            fa = fb;
            fb = next;
        }
        p("recursion.fib.iter.93", fb); // overflows and wraps negative
        p("recursion.fib.iter.93.minus", fa);
        factField = n -> n <= 1 ? 1 : n * factField.apply(n - 1);
        p("recursion.fact.1", factField.apply(1));
        p("recursion.fact.10", factField.apply(10));
        p("recursion.fact.12", factField.apply(12));
        p("recursion.fact.13", factField.apply(13)); // 13! overflows an int
        staticLongs = 0;
        LambdasSupplier<Long> acc = () -> {
            staticLongs += 1;
            return staticLongs;
        };
        p("recursion.acc.1", acc.get());
        p("recursion.acc.2", acc.get());
        p("recursion.acc.final", staticLongs);
    }

    static LambdasIntOp factField;
    static long staticLongs;

    static void genericInterfaces() {
        LambdasGeneric<String, Integer> length = s -> s.length();
        p("generic.length.hello", length.apply("hello"));
        p("generic.length.empty", length.apply(""));
        LambdasGeneric<Integer, String> tag = i -> "#" + i;
        ps("generic.tag", tag.apply(7));
        LambdasGeneric<String, String> upper = s -> s.toUpperCase(Locale.ROOT);
        p("generic.upper", upper.apply("mixed Case").length());
        ps("generic.upper.value", upper.apply("mixed Case"));
        LambdasGeneric<Object, Object> id = o -> o;
        pb("generic.identity", id.apply("x") == "x");
        LambdasGeneric<String, String> chained = length.andThen(tag);
        ps("generic.chain", chained.apply("abcd"));
        LambdasGeneric<String, String> composed = tag.compose(length);
        ps("generic.compose", composed.apply("ab"));
        int[] counts = {1, 2, 3};
        LambdasGeneric<int[], Integer> total = a -> {
            int sum = 0;
            for (int v : a) {
                sum += v;
            }
            return sum;
        };
        p("generic.array.sum", total.apply(counts));
        LambdasGeneric<String[], Integer> words = a -> a.length;
        p("generic.strings.len", words.apply(new String[] {"a", "b", "c"}));
    }

    static void serializableLambdas() {
        int mult = 3;
        String suffix = "!";
        LambdasSerializable op = x -> x * mult + 5;
        boolean isSer = op instanceof Serializable;
        pb("serializable.instanceof", isSer);
        byte[] bytes = roundTrip(op);
        LambdasSerializable back = deserialize(bytes);
        p("serializable.roundtrip", back.op(10));
        p("serializable.roundtrip.negative", back.op(-4));
        LambdasSerializable other = x -> x * mult + 5;
        byte[] again = roundTrip(other);
        p("serializable.second.equal.len", again.length);
        p("serializable.same.result", deserialize(again).op(10));
        LambdasSerializable nullCap = x -> {
            String local = suffix;
            return local.length() + x;
        };
        p("serializable.captured", deserialize(roundTrip(nullCap)).op(0));
        p("serializable.bytes.length", bytes.length);
    }

    static byte[] roundTrip(LambdasSerializable op) {
        try {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            ObjectOutputStream oos = new ObjectOutputStream(out);
            oos.writeObject(op);
            oos.close();
            return out.toByteArray();
        } catch (Exception e) {
            err("serializable.write", e);
            return new byte[0];
        }
    }

    static LambdasSerializable deserialize(byte[] bytes) {
        try {
            ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(bytes));
            Object o = ois.readObject();
            ois.close();
            return (LambdasSerializable) o;
        } catch (Exception e) {
            err("serializable.read", e);
            return x -> -1;
        }
    }

    static void composition() {
        LambdasGeneric<Integer, Integer> add1 = x -> x + 1;
        LambdasGeneric<Integer, Integer> times2 = x -> x * 2;
        LambdasGeneric<Integer, String> str = x -> "v" + x;
        LambdasGeneric<Integer, String> pipeline = add1.andThen(times2).andThen(str);
        ps("compose.pipeline.5", pipeline.apply(5));
        ps("compose.pipeline.0", pipeline.apply(0));
        ps("compose.pipeline.neg", pipeline.apply(-3));
        LambdasGeneric<String, Integer> length = s -> s.length();
        LambdasGeneric<String, String> exc = s -> s + s;
        LambdasGeneric<String, Integer> both = exc.andThen(length);
        p("compose.andThen", both.apply("ab"));
        p("compose.reverse", length.compose((String s) -> s + s).apply("ab"));
        IntUnaryOperator op = v -> v + 3;
        p("jdk.andThen", op.andThen(v -> v * 10).applyAsInt(4));
        p("jdk.compose", op.compose(v -> v * 10).applyAsInt(4));
        IntUnaryOperator identity = IntUnaryOperator.identity();
        p("jdk.identity", identity.applyAsInt(9));
        p("jdk.identity.neg", identity.applyAsInt(-9));
        Function<String, String> f = s -> s.trim();
        Function<String, String> g = s -> s.replace(" ", "_");
        Function<String, String> combined = f.andThen(g);
        ps("jdk.combine", combined.apply("  a b  "));
        Function<Integer, Integer> idFun = Function.identity();
        Function<Integer, Integer> twice = idFun.andThen(v -> v * 2);
        p("jdk.identity.andThen", twice.apply(21));
        LambdasGeneric<Integer, Integer> square = x -> x * x;
        p("compose.square", square.andThen(x -> x + 1).apply(6));
        p("compose.square.neg", square.compose((Integer x) -> x + 1).apply(-6));
    }

    static void edgeCases() {
        LambdasSerializable shadow = mult -> mult * 2; // parameter shadows the field
        p("edge.shadow.param", shadow.op(4));
        p("edge.field.unused", fieldMult);
        LambdasIntOp throwing = x -> {
            throw new ArithmeticException("/ by zero");
        };
        try {
            throwing.apply(1);
        } catch (ArithmeticException e) {
            err("edge.throw", e);
        }
        LambdasIntOp nullResult = x -> null == null ? 0 : 1;
        p("edge.ternary", nullResult.apply(0));
        LambdasIntOp unused = x -> 0;
        p("edge.unused.param", unused.apply(999));
        counter = 0;
        LambdasSupplier<Integer> read = () -> counter;
        p("edge.before", read.get());
        counter = 5;
        p("edge.during", read.get());
        LambdasMakeOp chain = b -> v -> {
            int w = v + b;
            return w * 2;
        };
        p("edge.chain", chain.make(1).apply(2));
        p("edge.chain.zero", chain.make(0).apply(2));
        LambdasIntOp overflow = x -> x + Integer.MAX_VALUE;
        p("edge.overflow", overflow.apply(1));
        p("edge.overflow.neg", overflow.apply(-2));
        int[] seen = new int[3];
        LambdasIntOp record = i -> {
            seen[i] = i * i;
            return seen[i];
        };
        record.apply(0);
        record.apply(2);
        p("edge.state.0", seen[0]);
        p("edge.state.1", seen[1]);
        p("edge.state.2", seen[2]);
    }
}