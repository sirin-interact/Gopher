// Method handles and variable handles: lookup, finders, adapters and the
// access modes of VarHandle on fields and arrays.
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.invoke.VarHandle;
import java.util.EnumSet;
import java.util.Locale;
import java.util.Set;
import java.util.function.BiConsumer;
import java.util.function.BinaryOperator;
import java.util.function.Function;
import java.util.function.Supplier;
import java.util.stream.Collector;
import java.util.stream.Stream;

public class Handles {
    static int staticSum(int a, int b) {
        return a + b;
    }

    static int staticMul(int a, int b) {
        return a * b;
    }

    static int throwsAri() {
        throw new ArithmeticException("ari");
    }

    static int fallback(Throwable t) {
        return -1;
    }


    static int doubleIt(int x) {
        return x * 2;
    }

    static int tripleIt(int x) {
        return x * 3;
    }

    static StringBuilder joinBuilder(StringBuilder acc, String... parts) {
        for (String part : parts) {
            acc.append(part);
        }
        return acc;
    }

    static String shout(String s) {
        return s.toUpperCase(Locale.ROOT) + "!";
    }

    static class HandlesBox {
        final int value;

        HandlesBox(int v) {
            value = v;
        }

        int get() {
            return value;
        }

        int add(int d) {
            return value + d;
        }

        int addMul(int a, int d) {
            return value + a * d;
        }
    }

    static volatile int counter;
    static int plain;

    static final MethodHandles.Lookup LOOK = MethodHandles.lookup();

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void ps(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void pb(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) throws Throwable {
        findSection();
        bindSection();
        asTypeSection();
        collectorSection();
        spreaderSection();
        insertDropSection();
        filterSection();
        guardSection();
        catchSection();
        permuteSection();
        varHandleFields();
        varHandleArrays();
        loopSection();
    }

    static MethodHandle find(String name, MethodType type) throws NoSuchMethodException, IllegalAccessException {
        try {
            return LOOK.findStatic(Handles.class, name, type);
        } catch (NoSuchMethodException e) {
            err("find.missing." + name, e);
            throw e;
        }
    }

    static void findSection() throws Throwable {
        pb("lookup.same", LOOK.lookupClass() == Handles.class);
        ps("lookup.name", LOOK.lookupClass().getSimpleName());
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        ps("type.sum", sum.type().toString());
        p("find.invoke", sum.invoke(2, 3));
        p("find.exact", (int) sum.invokeExact(2, 3));
        p("find.invoke.narrow", sum.invoke((byte) 2, (short) 3));
        MethodHandle boxGet = LOOK.findVirtual(HandlesBox.class, "get", MethodType.methodType(int.class));
        HandlesBox box = new HandlesBox(41);
        p("find.virtual", (int) boxGet.invokeExact(box));
        p("find.virtual.invoke", boxGet.invoke(box));
        MethodHandle add = LOOK.findVirtual(HandlesBox.class, "add", MethodType.methodType(int.class, int.class));
        p("find.virtual.add", (int) add.invokeExact(box, 1));
        MethodHandle getter = LOOK.findGetter(HandlesBox.class, "value", int.class);
        p("find.getter", (int) getter.invokeExact(box));
        MethodHandle staticGetter = LOOK.findStaticGetter(Handles.class, "counter", int.class);
        counter = 6;
        p("find.staticgetter", (int) staticGetter.invokeExact());
        MethodHandle ctor = LOOK.findConstructor(HandlesBox.class, MethodType.methodType(void.class, int.class));
        HandlesBox made = (HandlesBox) ctor.invoke(9);
        p("find.ctor", made.get());
        MethodHandle privCtor = LOOK.findConstructor(HandlesBox.class, MethodType.methodType(void.class, int.class));
        ps("find.ctor.type", privCtor.type().toString());
        MethodHandle multi = LOOK.findVirtual(HandlesBox.class, "addMul", MethodType.methodType(int.class, int.class, int.class));
        p("find.multi", (int) multi.invokeExact(box, 3, 4));
        try {
            sum.invokeExact(2.5, 3);
        } catch (Throwable t) {
            err("find.exact.bad", t);
        }
    }

    static void bindSection() throws Throwable {
        MethodHandle add = LOOK.findVirtual(HandlesBox.class, "add", MethodType.methodType(int.class, int.class));
        HandlesBox box = new HandlesBox(10);
        MethodHandle bound = add.bindTo(box);
        p("bind.bound.add", (int) bound.invokeExact(5));
        ps("bind.bound.type", bound.type().toString());
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle partial = MethodHandles.insertArguments(sum, 0, 10);
        p("bind.partial", (int) partial.invokeExact(5));
        MethodHandle full = MethodHandles.insertArguments(sum, 0, 0, 100);
        p("bind.full", (int) full.invokeExact());
        MethodHandle mul = find("staticMul", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle boundMul = MethodHandles.insertArguments(mul, 0, 7);
        p("bind.partial.neg", (int) boundMul.invokeExact(-3));
        p("bind.two", (int) bound.invokeExact(0));
        MethodHandle boxGet = LOOK.findVirtual(HandlesBox.class, "get", MethodType.methodType(int.class));
        MethodHandle boundGet = boxGet.bindTo(box);
        p("bind.get", (int) boundGet.invokeExact());
        p("bind.get.bound", boundGet.type().parameterCount());
    }

    static void asTypeSection() throws Throwable {
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle cast = sum.asType(MethodType.methodType(int.class, int.class, int.class));
        p("astype.cast", (int) cast.invokeExact(4, 5));
        MethodHandle boxed = sum.asType(MethodType.methodType(Integer.class, Integer.class, Integer.class));
        p("astype.boxed", (Integer) boxed.invokeExact(Integer.valueOf(6), Integer.valueOf(7)));
        try {
            MethodHandle wide = sum.asType(MethodType.methodType(long.class, long.class, long.class));
            p("astype.widen", (long) wide.invokeExact(3L, 4L));
        } catch (Throwable t) {
            err("astype.widen", t);
        }
        try {
            MethodHandle mixed = sum.asType(MethodType.methodType(int.class, long.class, int.class));
            p("astype.mixed", (int) mixed.invokeExact(1L, 2));
        } catch (Throwable t) {
            err("astype.mixed", t);
        }
        MethodHandle toObj = sum.asType(MethodType.methodType(Object.class, int.class, int.class));
        p("astype.object", toObj.invokeExact(1, 1));
        MethodHandle fromObj = sum.asType(MethodType.methodType(int.class, Object.class, Object.class));
        p("astype.fromobject", (int) fromObj.invokeExact((Object) Integer.valueOf(8), (Object) Integer.valueOf(9)));
        try {
            MethodHandle bad = sum.asType(MethodType.methodType(String.class, int.class, int.class));
            p("astype.bad", bad.invokeExact(1, 2));
        } catch (Throwable t) {
            err("astype.bad", t);
        }
        try {
            MethodHandle narrow = sum.asType(MethodType.methodType(int.class, double.class, int.class));
            p("astype.narrow", narrow.invokeExact(1.5, 2));
        } catch (Throwable t) {
            err("astype.narrow", t);
        }
    }

    static void collectorSection() throws Throwable {
        MethodHandle mh = LOOK.findStatic(Handles.class, "joinBuilder",
                MethodType.methodType(StringBuilder.class, StringBuilder.class, String[].class));
        MethodHandle acc = mh.asCollector(String[].class, 1);
        MethodHandle acc2 = mh.asCollector(1, String[].class, 1);
        ps("collector.acc.type", acc.type().toString());
        Collector<String, StringBuilder, String> col = new Collector<>() {
            @Override
            public Supplier<StringBuilder> supplier() {
                return StringBuilder::new;
            }

            @Override
            public BiConsumer<StringBuilder, String> accumulator() {
                return acc::invoke;
            }

            @Override
            public BinaryOperator<StringBuilder> combiner() {
                return mh::invoke;
            }

            @Override
            public Function<StringBuilder, String> finisher() {
                return StringBuilder::toString;
            }

            @Override
            public Set<Characteristics> characteristics() {
                return EnumSet.noneOf(Characteristics.class);
            }
        };
        String joined = Stream.of("a", "b", "c").collect(col);
        ps("collector.joined", joined);
        ps("collector.empty", Stream.<String>of().collect(col));
        ps("collector.combiner", mh.invoke(new StringBuilder("x"), new String[] {"y"}).toString());
        p("collector.supplier.len", col.supplier().get().length());
        StringBuilder direct = (StringBuilder) acc2.invoke(new StringBuilder("z"), "y");
        ps("collector.acc2", direct.toString());
        MethodHandle shout = LOOK.findStatic(Handles.class, "shout",
                MethodType.methodType(String.class, String.class));
        ps("collector.finisher", (String) shout.invokeExact(joined));
    }

    static void spreaderSection() throws Throwable {
        MethodHandle mul = find("staticMul", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle spread = mul.asSpreader(int[].class, 2);
        ps("spreader.type", spread.type().toString());
        p("spreader.mul", (int) spread.invokeExact(new int[] {3, 4}));
        p("spreader.mul.neg", (int) spread.invokeExact(new int[] {-3, 4}));
        p("spreader.mul.zero", (int) spread.invokeExact(new int[] {0, 7}));
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        try {
            MethodHandle spreadSum = sum.asSpreader(long[].class, 2);
            p("spreader.long", (int) spreadSum.invokeExact(new long[] {5L, 6L}));
        } catch (Throwable t) {
            err("spreader.long", t);
        }
    }

    static void insertDropSection() throws Throwable {
        MethodHandle mul = find("staticMul", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle ins = MethodHandles.insertArguments(mul, 1, 2);
        ps("insert.type", ins.type().toString());
        p("insert.mid", (int) ins.invokeExact(3));
        p("insert.mid.neg", (int) ins.invokeExact(-3));
        MethodHandle insFront = MethodHandles.insertArguments(mul, 0, 5);
        p("insert.front", (int) insFront.invokeExact(4));
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle pad = MethodHandles.dropArguments(sum, 1, int.class);
        ps("drop.type", pad.type().toString());
        p("drop.pad", (int) pad.invokeExact(1, 2, 3)); // the padded slot is skipped
        p("drop.pad2", (int) pad.invokeExact(7, 8, 9));
        MethodHandle addMul = LOOK.findVirtual(HandlesBox.class, "addMul",
                MethodType.methodType(int.class, int.class, int.class));
        HandlesBox box = new HandlesBox(10);
        MethodHandle padMul = MethodHandles.dropArguments(addMul, 1, int.class);
        p("drop.padmul", (int) padMul.invokeExact(box, 2, 3, 4));
        MethodHandle padEnd = MethodHandles.dropArguments(addMul, 3, int.class, int.class);
        ps("drop.end.type", padEnd.type().toString());
        p("drop.end", (int) padEnd.invokeExact(box, 2, 3, 0, 0));
    }

    static void filterSection() throws Throwable {
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle even = LOOK.findStatic(Handles.class, "isEven",
                MethodType.methodType(boolean.class, int.class));
        MethodHandle filtered = MethodHandles.filterReturnValue(sum, even);
        pb("filter.even", (boolean) filtered.invokeExact(2, 4)); // the filter sees 6 and answers
        pb("filter.odd", (boolean) filtered.invokeExact(2, 3));
        pb("filter.zero", (boolean) filtered.invokeExact(0, 0));
        MethodHandle throwing = LOOK.findStatic(Handles.class, "boom",
                MethodType.methodType(boolean.class, int.class));
        MethodHandle filtered2 = MethodHandles.filterReturnValue(sum, throwing);
        try {
            filtered2.invokeExact(1, 1);
        } catch (Throwable t) {
            err("filter.throwing", t);
        }
    }

    static boolean isEven(int x) {
        return x % 2 == 0;
    }

    static boolean boom(int x) {
        throw new IllegalStateException("boom " + x);
    }

    static boolean testNoArg() {
        return useFirstFlag;
    }

    static int targetA() {
        return 111;
    }

    static int targetB() {
        return 222;
    }

    static boolean useFirstFlag;

    static void guardSection() throws Throwable {
        MethodHandle test = LOOK.findStatic(Handles.class, "isEven", MethodType.methodType(boolean.class, int.class));
        MethodHandle dt = LOOK.findStatic(Handles.class, "doubleIt", MethodType.methodType(int.class, int.class));
        MethodHandle tt = LOOK.findStatic(Handles.class, "tripleIt", MethodType.methodType(int.class, int.class));
        MethodHandle guarded = MethodHandles.guardWithTest(test, dt, tt);
        ps("guard.type", guarded.type().toString());
        p("guard.even", (int) guarded.invokeExact(4));
        p("guard.odd", (int) guarded.invokeExact(3));
        p("guard.zero", (int) guarded.invokeExact(0));
        p("guard.neg", (int) guarded.invokeExact(-3));
        MethodHandle t0 = LOOK.findStatic(Handles.class, "testNoArg", MethodType.methodType(boolean.class));
        MethodHandle a0 = LOOK.findStatic(Handles.class, "targetA", MethodType.methodType(int.class));
        MethodHandle b0 = LOOK.findStatic(Handles.class, "targetB", MethodType.methodType(int.class));
        MethodHandle g0 = MethodHandles.guardWithTest(t0, a0, b0);
        useFirstFlag = false;
        p("guard.flag.false", (int) g0.invokeExact());
        useFirstFlag = true;
        p("guard.flag.true", (int) g0.invokeExact());
    }

    static void catchSection() throws Throwable {
        MethodHandle ari = LOOK.findStatic(Handles.class, "throwsAri", MethodType.methodType(int.class));
        MethodHandle handler = LOOK.findStatic(Handles.class, "fallback",
                MethodType.methodType(int.class, Throwable.class));
        MethodHandle caught = MethodHandles.catchException(ari, ArithmeticException.class, handler);
        ps("catch.type", caught.type().toString());
        p("catch.caught", (int) caught.invokeExact());
        MethodHandle wrongType = MethodHandles.catchException(ari, java.io.IOException.class, handler);
        try {
            p("catch.wrongtype", (int) wrongType.invokeExact());
        } catch (Throwable t) {
            err("catch.wrongtype", t);
        }
        MethodHandle multi = MethodHandles.catchException(ari, Throwable.class, handler);
        p("catch.multi", (int) multi.invokeExact());
    }

    static void permuteSection() throws Throwable {
        MethodHandle addMul = LOOK.findVirtual(HandlesBox.class, "addMul",
                MethodType.methodType(int.class, int.class, int.class));
        HandlesBox box = new HandlesBox(10);
        MethodHandle perm = MethodHandles.permuteArguments(addMul,
                MethodType.methodType(int.class, int.class, HandlesBox.class, int.class), 1, 0, 2);
        ps("permute.type", perm.type().toString());
        p("permute.invoke", (int) perm.invokeExact(5, box, 2));
        MethodHandle swap = MethodHandles.permuteArguments(addMul,
                MethodType.methodType(int.class, HandlesBox.class, int.class, int.class), 0, 2, 1);
        p("permute.swap", (int) swap.invokeExact(box, 3, 4));
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        MethodHandle reversed = MethodHandles.permuteArguments(sum,
                MethodType.methodType(int.class, int.class, int.class), 1, 0);
        p("permute.reversed", (int) reversed.invokeExact(3, 4));
    }

    static void varHandleFields() throws NoSuchFieldException, IllegalAccessException {
        VarHandle vh = LOOK.findStaticVarHandle(Handles.class, "counter", int.class);
        counter = 5;
        p("vh.get", vh.get());
        p("vh.getVolatile", vh.getVolatile());
        vh.set(7);
        p("vh.set", counter);
        vh.setVolatile(9);
        p("vh.setVolatile", counter);
        p("vh.getOpaque", vh.getOpaque());
        vh.setOpaque(11);
        p("vh.setOpaque", counter);
        p("vh.getAcquire", vh.getAcquire());
        vh.setRelease(13);
        p("vh.setRelease", counter);
        pb("vh.cas.win", vh.compareAndSet(13, 20));
        p("vh.cas.win.value", counter);
        pb("vh.cas.lose", vh.compareAndSet(13, 20));
        p("vh.cas.lose.value", counter);
        p("vh.casExchange.old", vh.compareAndExchange(20, 30));
        p("vh.casExchange.value", counter);
        p("vh.getAndAdd", vh.getAndAdd(5));
        p("vh.getAndAdd.value", counter);
        p("vh.getAndSet", vh.getAndSet(1));
        p("vh.getAndSet.value", counter);
        VarHandle plainVh = LOOK.findStaticVarHandle(Handles.class, "plain", int.class);
        plain = 3;
        p("vh.plain.get", plainVh.get());
        plainVh.set(4);
        p("vh.plain.set", plain);
        pb("vh.plain.cas", plainVh.compareAndSet(4, 8));
        p("vh.plain.cas.value", plain);
        pb("vh.plain.cas.lose", plainVh.compareAndSet(4, 9));
        p("vh.plain.cas.lose.value", plain);
        VarHandle fv = LOOK.findVarHandle(HandlesBox.class, "value", int.class);
        HandlesBox fb = new HandlesBox(5);
        p("vh.final.get", (int) fv.get(fb));
        try {
            fv.set(fb, 6);
        } catch (Throwable t) {
            err("vh.final.set", t);
        }
        try {
            pb("vh.final.cas", fv.compareAndSet(fb, 5, 6));
        } catch (Throwable t) {
            err("vh.final.cas", t);
        }
        p("vh.final.get.after", (int) fv.get(fb));
    }

    static void varHandleArrays() {
        VarHandle ih = MethodHandles.arrayElementVarHandle(int[].class);
        int[] a = {1, 2, 3};
        p("vha.get", ih.get(a, 1));
        ih.set(a, 0, 9);
        p("vha.set", a[0]);
        pb("vha.cas.win", ih.compareAndSet(a, 1, 2, 22));
        p("vha.cas.win.value", a[1]);
        pb("vha.cas.lose", ih.compareAndSet(a, 1, 2, 23));
        p("vha.cas.lose.value", a[1]);
        p("vha.casExchange.old", ih.compareAndExchange(a, 2, 3, 33));
        p("vha.casExchange.value", a[2]);
        p("vha.getAndAdd", ih.getAndAdd(a, 0, 5));
        p("vha.getAndAdd.value", a[0]);
        p("vha.getAndSet", ih.getAndSet(a, 0, 77));
        p("vha.getAndSet.value", a[0]);
        p("vha.length", a.length);
        p("vha.length.empty", new int[0].length);
        try {
            ih.get(a, 10);
        } catch (Throwable t) {
            err("vha.oob", t);
        }
        try {
            ih.set(a, -1, 1);
        } catch (Throwable t) {
            err("vha.neg", t);
        }
        VarHandle oh = MethodHandles.arrayElementVarHandle(Object[].class);
        Object[] objs = {"a", null};
        ps("vha.obj.get", (String) oh.get(objs, 0));
        p("vha.obj.null", oh.get(objs, 1) == null ? 0 : 1);
        oh.set(objs, 0, Integer.valueOf(2));
        p("vha.obj.set", objs[0]);
        pb("vha.obj.cas", oh.compareAndSet(objs, 0, Integer.valueOf(2), "z"));
        ps("vha.obj.cas.value", (String) objs[0]);
        try {
            VarHandle bh = MethodHandles.arrayElementVarHandle(boolean[].class);
            boolean[] flags = {true, false};
            p("vha.bool.default", (Boolean) bh.get(new boolean[1], 0) ? 1 : 0);
            bh.set(flags, 0, false);
            p("vha.bool.set", flags[0] ? 1 : 0);
            pb("vha.bool.cas", bh.compareAndSet(flags, 0, false, true));
            p("vha.bool.cas.value", flags[0] ? 1 : 0);
        } catch (Throwable t) {
            err("vha.bool", t);
        }
    }

    static void loopSection() throws Throwable {
        MethodHandle sum = find("staticSum", MethodType.methodType(int.class, int.class, int.class));
        int acc = 0;
        for (int i = 0; i < 1000; i++) {
            acc += (int) sum.invokeExact(i, i);
        }
        p("loop.sum", acc);
        MethodHandle boxGet = LOOK.findVirtual(HandlesBox.class, "get", MethodType.methodType(int.class));
        HandlesBox[] boxes = new HandlesBox[10];
        for (int i = 0; i < boxes.length; i++) {
            boxes[i] = new HandlesBox(i);
        }
        long total = 0;
        for (HandlesBox b : boxes) {
            total += (int) boxGet.invokeExact(b);
        }
        p("loop.virtual", total);
        int odd = 0;
        for (int i = 1; i < 100; i += 2) {
            odd += (int) sum.invokeExact(i, 1);
        }
        p("loop.odd", odd);
        MethodHandle mul = find("staticMul", MethodType.methodType(int.class, int.class, int.class));
        long product = 1;
        for (int i = 1; i <= 5; i++) {
            product *= (int) mul.invokeExact((int) product, i);
        }
        p("loop.product", product);
        VarHandle ih = MethodHandles.arrayElementVarHandle(int[].class);
        int[] data = new int[50];
        for (int i = 0; i < data.length; i++) {
            ih.set(data, i, i * i);
        }
        long squares = 0;
        for (int i = 0; i < data.length; i++) {
            squares += (int) ih.get(data, i);
        }
        p("loop.vh.squares", squares);
    }
}