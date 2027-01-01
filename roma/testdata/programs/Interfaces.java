import java.util.Arrays;
import java.util.Comparator;
import java.util.Locale;
import java.util.concurrent.Callable;
import java.util.function.LongBinaryOperator;

/** Default, static and private interface methods, diamonds and lambdas. */
public class Interfaces {
    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        basicDefaults();
        diamonds();
        staticAndPrivate();
        functional();
        functionalMore();
        inheritedStatic();
        diamondChains();
        classVersusDefault();
        genericInterface();
        defaultExceptions();
        interfaceTypes();
    }

    interface InterfacesGreeter {
        String NAME = "greeter";

        String greet(String who);

        default String excited(String who) {
            return greet(who).toUpperCase(Locale.ROOT) + "!";
        }

        default String both(String who) {
            return greet(who) + "/" + greet(who.toUpperCase(Locale.ROOT));
        }
    }

    static class InterfacesLoud implements InterfacesGreeter {
        @Override
        public String greet(String who) {
            return "hi " + who;
        }
    }

    static class InterfacesQuiet implements InterfacesGreeter {
        @Override
        public String greet(String who) {
            return who;
        }

        @Override
        public String excited(String who) {
            return InterfacesGreeter.super.excited(who);
        }
    }

    static void basicDefaults() {
        InterfacesGreeter loud = new InterfacesLoud();
        InterfacesGreeter quiet = new InterfacesQuiet();
        s("basic.greet", loud.greet("ada"));
        s("basic.excited", loud.excited("ada"));
        s("basic.excitedQuiet", quiet.excited("bob"));
        s("basic.name", InterfacesGreeter.NAME);
        s("basic.both", loud.both("eve"));
        s("basic.empty", loud.greet(""));
        s("basic.defaultOverride", quiet.excited("z") + "|" + loud.excited("z"));
        i("basic.greeterCount", InterfacesLoud.class.getDeclaredMethods().length);
    }

    interface InterfacesLeft {
        default String which() {
            return "left";
        }

        default String twice() {
            return which() + which();
        }

        String leftOnly();
    }

    interface InterfacesRight {
        default String which() {
            return "right";
        }

        int rightOnly();
    }

    static class InterfacesConflict implements InterfacesLeft, InterfacesRight {
        @Override
        public String which() {
            return "chosen";
        }

        @Override
        public String leftOnly() {
            return "L";
        }

        @Override
        public int rightOnly() {
            return 2;
        }
    }

    static class InterfacesSolved implements InterfacesLeft, InterfacesRight {
        @Override
        public String leftOnly() {
            return "S";
        }

        @Override
        public int rightOnly() {
            return 3;
        }

        @Override
        public String which() {
            return InterfacesRight.super.which() + "+" + InterfacesLeft.super.which();
        }
    }

    // A subinterface default hides the one it inherits.
    interface InterfacesMid extends InterfacesLeft {
        @Override
        default String which() {
            return "mid";
        }
    }

    static class InterfacesMidImpl implements InterfacesMid {
        @Override
        public String leftOnly() {
            return "M";
        }
    }

    static class InterfacesExplicit implements InterfacesLeft {
        @Override
        public String leftOnly() {
            return "E";
        }

        @Override
        public String which() {
            return InterfacesLeft.super.which() + "!";
        }
    }

    static void diamonds() {
        InterfacesConflict conflict = new InterfacesConflict();
        s("diamond.conflictLeft", conflict.leftOnly());
        i("diamond.conflictRight", conflict.rightOnly());
        s("diamond.conflict", conflict.which());
        s("diamond.conflictTwice", conflict.twice());
        InterfacesSolved solved = new InterfacesSolved();
        s("diamond.solved", solved.which());
        s("diamond.twiceSolved", solved.twice());
        InterfacesMidImpl mid = new InterfacesMidImpl();
        s("diamond.mid", mid.which());
        s("diamond.midTwice", mid.twice());
        InterfacesExplicit explicit = new InterfacesExplicit();
        s("diamond.explicit", explicit.which());
        s("diamond.explicitTwice", explicit.twice());
        InterfacesLeft asLeft = solved;
        s("diamond.throughLeft", asLeft.which());
    }

    interface InterfacesCounter {
        int start = 10;

        private int bump(int value) {
            return value + 1;
        }

        private static String label() {
            return "counter";
        }

        default int count() {
            return bump(bump(start));
        }

        static int identity(int value) {
            return value;
        }
    }

    static class InterfacesCounterImpl implements InterfacesCounter {
        @Override
        public int count() {
            return start * 2;
        }

        String describe() {
            return InterfacesCounter.identity(count()) + " is " + InterfacesCounter.label();
        }
    }

    static void staticAndPrivate() {
        InterfacesCounterImpl impl = new InterfacesCounterImpl();
        i("static.count", impl.count());
        s("static.describe", impl.describe());
        i("static.inheritedDefault", new InterfacesCounter() {}.count());
        i("static.identityMin", InterfacesCounter.identity(Integer.MIN_VALUE));
    }

    static void inheritedStatic() {
        s("staticExtends.name", InterfacesExtender.NAME);
        s("staticExtends.describe", InterfacesExtender.describe());
        s("staticExtends.impl", new InterfacesExtenderImpl().shout("x"));
    }

    interface InterfacesNamed {
        String NAME = "named";

        default String shout(String who) {
            return who + " " + NAME;
        }

        static String describe() {
            return "named describe";
        }
    }

    interface InterfacesExtender extends InterfacesNamed {
        static String describe() {
            return InterfacesNamed.describe() + " + extender";
        }
    }

    static class InterfacesExtenderImpl implements InterfacesExtender {
    }

    interface InterfacesOp {
        long apply(long a, long b);
    }

    static class InterfacesAccumulator {
        private long total;

        InterfacesOp op;

        InterfacesAccumulator(InterfacesOp op) {
            this.op = op;
        }

        void add(long value) {
            total = op.apply(total, value);
        }

        long total() {
            return total;
        }
    }

    static void functional() {
        InterfacesOp add = (a, b) -> a + b;
        InterfacesOp multiply = (a, b) -> {
            long r = a * b;
            return r;
        };
        InterfacesAccumulator acc = new InterfacesAccumulator(add);
        for (int k = 1; k <= 10; k++) {
            acc.add(k);
        }
        l("func.sum", acc.total());
        InterfacesAccumulator product = new InterfacesAccumulator(multiply);
        product.add(2);
        product.add(3);
        product.add(4);
        l("func.product", product.total());
        product.op = (a, b) -> Long.compare(a, b);
        l("func.compare", product.total());
        final int[] captured = { 5 };
        InterfacesOp offset = (a, b) -> a + b + captured[0];
        product.op = offset;
        product.add(100);
        l("func.captured", product.total());
        captured[0] = 7;
        l("func.capturedLater", offset.apply(0, 1));
        InterfacesOp doubled = (a, b) -> add.apply(a, b) * 2;
        l("func.composed", doubled.apply(3, 4));
        LongBinaryOperator plus = (a, b) -> a + b;
        java.util.function.LongUnaryOperator timesTwo = x -> x * 2;
        l("func.reused", timesTwo.applyAsLong(plus.applyAsLong(3, 4)));
        l("func.reusedMin", timesTwo.applyAsLong(Long.MIN_VALUE));
        Comparator<String> byLength = Comparator.comparingInt(String::length);
        String[] words = { "pear", "fig", "banana", "kiwi" };
        Arrays.sort(words, byLength.thenComparing(Comparator.naturalOrder()));
        s("func.sorted", Arrays.toString(words));
        Callable<String> task = () -> "task ran";
        try {
            s("func.callable", task.call());
        } catch (Exception e) {
            err("func.callable", e);
        }
        Runnable run = () -> i("func.runnable", 1);
        run.run();
        InterfacesOp overflow = (a, b) -> a * b;
        l("func.overflow", overflow.apply(1L << 40, 1L << 40));
    }

    interface InterfacesA {
        default String v() {
            return "A";
        }
    }

    interface InterfacesB extends InterfacesA {
        @Override
        default String v() {
            return "B";
        }
    }

    interface InterfacesC extends InterfacesA {
        @Override
        default String v() {
            return "C";
        }
    }

    static class InterfacesChain implements InterfacesB, InterfacesC {
        @Override
        public String v() {
            return InterfacesB.super.v() + "/" + InterfacesC.super.v();
        }
    }

    interface InterfacesZ {
        default String v() {
            return "Z";
        }
    }

    static class InterfacesOnlyB implements InterfacesA, InterfacesZ {
        @Override
        public String v() {
            return "chosen";
        }

        String viaSuper() {
            return InterfacesA.super.v();
        }
    }

    static void diamondChains() {
        InterfacesChain chain = new InterfacesChain();
        s("chain.resolved", chain.v());
        InterfacesA asA = chain;
        s("chain.throughA", asA.v());
        InterfacesOnlyB only = new InterfacesOnlyB();
        s("chain.onlyA", only.v());
        s("chain.onlyASuper", only.viaSuper());
        p("chain.isA", only instanceof InterfacesA);
        p("chain.isZ", only instanceof InterfacesZ);
        p("chain.isAFromZ", ((Object) only) instanceof InterfacesA);
        s("chain.zOwn", new InterfacesZ() { }.v());
    }

    interface InterfacesFactory {
        Object create(String name);

        default String describe(String name) {
            Object made = create(name);
            return name + " -> " + made.getClass().getSimpleName() + " " + made;
        }
    }

    interface InterfacesPrinter {
        void print(String label, Object value);
    }

    static void functionalMore() {
        InterfacesFactory factory = InterfacesImpl::build;
        s("funcMore.factory", factory.describe("first"));
        s("funcMore.factoryEmpty", factory.describe(""));
        InterfacesFactory anonymous = name -> Integer.valueOf(name.length());
        s("funcMore.lengthFactory", anonymous.describe("abcd"));
        InterfacesPrinter printer = (label, value) -> s("funcMore.printed", label + "=" + value);
        printer.print("a", 1);
        printer.print("b", null);
        Integer[] numbers = { 5, 3, 5, 1 };
        Arrays.sort(numbers, Comparator.reverseOrder());
        s("funcMore.reverse", Arrays.toString(numbers));
        String[] mixed = { "b", "", "A", "a" };
        Arrays.sort(mixed, String.CASE_INSENSITIVE_ORDER);
        s("funcMore.caseInsensitive", Arrays.toString(mixed));
        StringBuilder builder = new StringBuilder();
        InterfacesPrinter concat = (label, value) -> builder.append(label).append(value);
        concat.print("x", 1);
        concat.print("y", 2);
        s("funcMore.builder", builder.toString());
        s("funcMore.factoryClass", factory.getClass().getName().startsWith("Interfaces") ? "named" : "lambda");
        i("funcMore.identityLength", ((Object) anonymous).getClass().getName().length() > 0 ? 1 : 0);
    }

    static class InterfacesImpl {
        static Object build(String name) {
            return "[" + name + "]";
        }
    }

    interface InterfacesHasDefault {
        default String value() {
            return "interface default";
        }
    }

    static class InterfacesHasOwn extends InterfacesImpl implements InterfacesHasDefault {
        public String value() {
            return "class method";
        }
    }

    static void classVersusDefault() {
        InterfacesHasDefault impl = new InterfacesHasOwn();
        s("versus.throughInterface", impl.value());
        s("versus.throughClass", new InterfacesHasOwn().value());
        InterfacesHasDefault plain = new InterfacesHasDefault() {
        };
        s("versus.anonymous", plain.value());
    }

    interface InterfacesBox<T> {
        T content();

        default String show() {
            return "box(" + content() + ")";
        }
    }

    static void genericInterface() {
        InterfacesBox<String> text = () -> "text";
        InterfacesBox<Integer> number = () -> Integer.valueOf(3);
        s("generic.text", text.show());
        s("generic.number", number.show());
        s("generic.empty", ((InterfacesBox<String>) () -> "").show());
        InterfacesBox<Object> nested = () -> new String[] { "a", "b" };
        p("generic.isArray", nested.content() instanceof String[]);
        InterfacesBox<String>[] holders = new InterfacesBox[] { text, number };
        s("generic.holders", holders[0].show() + "|" + holders[1].show());
    }

    interface InterfacesParser {
        default int parse(String text) {
            if (text.isEmpty()) {
                throw new NumberFormatException("empty string");
            }
            try {
                return Integer.parseInt(text);
            } catch (NumberFormatException e) {
                throw new NumberFormatException("bad " + text);
            }
        }

        default int parsed(String text) {
            try {
                return parse(text);
            } catch (NumberFormatException e) {
                return -1;
            }
        }
    }

    static void defaultExceptions() {
        InterfacesParser parser = new InterfacesParser() {
        };
        i("defaults.parsedOk", parser.parsed("42"));
        i("defaults.parsedEmpty", parser.parsed(""));
        i("defaults.parsedBad", parser.parsed("x"));
        i("defaults.parsedMax", parser.parsed(String.valueOf(Integer.MAX_VALUE)));
        i("defaults.parsedOverflow", parser.parsed("99999999999"));
        try {
            i("defaults.parse", parser.parse("7"));
        } catch (NumberFormatException e) {
            err("defaults.parse", e);
        }
        try {
            parser.parse("");
            i("defaults.thrown", 0);
        } catch (NumberFormatException e) {
            err("defaults.thrown", e);
        }
        i("defaults.neg", parser.parsed("-5"));
    }

    static void interfaceTypes() {
        InterfacesOp[] ops = { (a, b) -> a + b, (a, b) -> a - b, (a, b) -> a % b, null };
        for (int k = 0; k < ops.length - 1; k++) {
            l("types.op" + k, ops[k].apply(17, 5));
        }
        p("types.isNull", ops[3] == null);
        Object boxed = ops[0];
        p("types.instanceOfOp", boxed instanceof InterfacesOp);
        p("types.instanceOfRunnable", boxed instanceof Runnable);
        InterfacesGreeter[] greeters = { new InterfacesLoud(), new InterfacesQuiet() };
        for (int k = 0; k < greeters.length; k++) {
            s("types.greeter" + k, greeters[k].excited("q"));
        }
        s("types.classNames", boxed.getClass().getName().contains("$") ? "synthetic" : "named");
    }
}