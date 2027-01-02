// Atomic classes, LongAdder, field updaters and VarHandle compare-and-set.
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.math.BigInteger;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicIntegerArray;
import java.util.concurrent.atomic.AtomicIntegerFieldUpdater;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicLongFieldUpdater;
import java.util.concurrent.atomic.AtomicMarkableReference;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.atomic.AtomicReferenceArray;
import java.util.concurrent.atomic.AtomicReferenceFieldUpdater;
import java.util.concurrent.atomic.AtomicStampedReference;
import java.util.concurrent.atomic.DoubleAccumulator;
import java.util.concurrent.atomic.DoubleAdder;
import java.util.concurrent.atomic.LongAccumulator;
import java.util.concurrent.atomic.LongAdder;

public class Atomics {
    static volatile int volatileField;
    volatile int intUpdaterField;
    volatile long longUpdaterField;
    volatile String refUpdaterField;
    static int[] casArray = {7, 21, 35, 49};
    static int[] plainArray = {1, 2, 3, 4};
    static final int THREADS = 8;

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) throws Exception {
        booleans();
        ints();
        longs();
        bigIntegers();
        references();
        stampedAndMarkable();
        referenceArrays();
        updaters();
        adders();
        varHandles();
        threadContention();
    }

    static void booleans() {
        AtomicBoolean ab = new AtomicBoolean(false);
        bl("bool.get.initial", ab.get());
        ab.set(true);
        bl("bool.set", ab.get());
        bl("bool.cas.true", ab.compareAndSet(true, false));
        bl("bool.cas.stale", ab.compareAndSet(true, true));
        bl("bool.getAndSet", ab.getAndSet(true));
        ab.lazySet(false);
        bl("bool.lazySet", ab.get());
        bl("bool.weakCas", ab.weakCompareAndSet(false, true));
        bl("bool.final", ab.get());
    }

    static void ints() {
        AtomicInteger ai = new AtomicInteger(10);
        ii("int.get", ai.get());
        ii("int.getAndSet", ai.getAndSet(20));
        ii("int.addAndGet", ai.addAndGet(-5));
        ii("int.getAndAdd", ai.getAndAdd(5));
        ii("int.incrementAndGet", ai.incrementAndGet());
        ii("int.getAndIncrement", ai.getAndIncrement());
        ii("int.decrementAndGet", ai.decrementAndGet());
        bl("int.cas.ok", ai.compareAndSet(21, 22));
        bl("int.cas.stale", ai.compareAndSet(21, 99));
        ii("int.get", ai.get());
        ii("int.getAndAccumulate", ai.getAndAccumulate(100, (a, b) -> a + b));
        ii("int.accumulateAndGet", ai.accumulateAndGet(1, (a, b) -> a + b));
        ii("int.updateAndGet", ai.updateAndGet(a -> a * a));
        ii("int.multiplyAccumulate", ai.accumulateAndGet(3, Math::multiplyExact));
        try {
            ai.accumulateAndGet(1000000, Math::multiplyExact);
            str("int.overflow", "no exception");
        } catch (Throwable t) {
            err("int.overflow", t);
        }
        ii("int.accumulate.big", ai.accumulateAndGet(5, (a, b) -> Math.addExact(a, b)));
    }

    static void longs() {
        AtomicLong al = new AtomicLong(Long.MAX_VALUE);
        ii("long.get", al.get());
        ii("long.addAndGet.overflow", al.addAndGet(1));
        ii("long.getAndAdd", al.getAndAdd(2));
        ii("long.max", al.accumulateAndGet(10, Math::max));
        ii("long.and", al.accumulateAndGet(-1, (a, b) -> a & b));
        ii("long.or", al.accumulateAndGet(2, (a, b) -> a | b));
        ii("long.xor", al.accumulateAndGet(3, (a, b) -> a ^ b));
        ii("long.getAndAccumulate", al.getAndAccumulate(Long.MIN_VALUE, Math::min));
        ii("long.updateAndGet", al.updateAndGet(a -> -a));
        bl("long.cas.ok", al.compareAndSet(Long.MIN_VALUE, -1));
        bl("long.cas.stale", al.compareAndSet(0, 0));
        bl("long.weakCas", al.weakCompareAndSet(-1, 5));
        ii("long.get", al.get());
    }

    static void bigIntegers() {
        // BigInteger values live in an AtomicReference, because the accumulators of
        // AtomicInteger work on plain ints.
        AtomicReference<BigInteger> ar = new AtomicReference<>(BigInteger.valueOf(1L << 40));
        ii("bigint.bitCount", ar.get().bitCount());
        ar.set(BigInteger.ZERO);
        BigInteger one = ar.getAndAccumulate(BigInteger.ONE, BigInteger::add);
        str("bigint.getAndAccumulate", one.toString());
        ii("bigint.accumulateMax", ar.accumulateAndGet(BigInteger.TEN, BigInteger::max).longValue());
        ii("bigint.multiply", ar.updateAndGet(x -> x.multiply(BigInteger.valueOf(7))).longValue());
        ii("bigint.getAndSet", ar.getAndSet(BigInteger.valueOf(9)).longValue());
        bl("bigint.weakCas", ar.weakCompareAndSet(BigInteger.valueOf(9), BigInteger.valueOf(11)));
        ii("bigint.final", ar.get().longValue());
        ii("bigint.accumulateAdd", ar.accumulateAndGet(BigInteger.valueOf(100), BigInteger::add).longValue());
        try {
            ar.updateAndGet(x -> x.add(BigInteger.TEN).divide(BigInteger.ZERO));
            str("bigint.divideExact", "no exception");
        } catch (Throwable t) {
            err("bigint.divide", t);
        }
    }

    static void references() {
        AtomicReference<String> ar = new AtomicReference<>("a");
        str("ref.get", ar.get());
        str("ref.getAndSet", ar.getAndSet("b"));
        bl("ref.cas.ok", ar.compareAndSet("b", "c"));
        bl("ref.cas.stale", ar.compareAndSet("b", "d"));
        bl("ref.weakCas", ar.weakCompareAndSet("c", "e"));
        str("ref.getAndAccumulate", ar.getAndAccumulate("f", (a, b) -> b));
        str("ref.accumulate", ar.accumulateAndGet("g", (a, b) -> a + b));
        str("ref.updateAndGet", ar.updateAndGet(a -> a + a));
        AtomicReference<String> nul = new AtomicReference<>(null);
        str("ref.nullGetAndSet", String.valueOf(nul.getAndSet("x")));
        bl("ref.nullCas", nul.compareAndSet(null, "y"));
        str("ref.get", nul.get());
        AtomicReference<String> same = new AtomicReference<>("s");
        same.set("s");
        bl("ref.cas.identical", same.compareAndSet(same.get(), "t"));
    }

    static void stampedAndMarkable() {
        AtomicStampedReference<int[]> asr = new AtomicStampedReference<>(new int[0], 0);
        ii("stamp.getStamp", asr.getStamp());
        bl("stamp.cas", asr.compareAndSet(asr.getReference(), new int[2], 0, 1));
        ii("stamp.getStamp", asr.getStamp());
        bl("stamp.cas.stale", asr.compareAndSet(asr.getReference(), new int[3], 0, 2));
        ii("stamp.getStamp", asr.getStamp());
        bl("stamp.attemptStamp", asr.attemptStamp(asr.getReference(), 5));
        ii("stamp.getStamp", asr.getStamp());
        asr.set(new int[3], 6);
        ii("stamp.referenceLength", asr.getReference().length);

        AtomicMarkableReference<String> amr = new AtomicMarkableReference<>("u", false);
        bl("mark.isMarked.initial", amr.isMarked());
        boolean[] markHolder = new boolean[1];
        bl("mark.cas", amr.compareAndSet("u", "v", markHolder[0] = false, true));
        bl("mark.isMarked", amr.isMarked());
        str("mark.get", amr.get(markHolder));
        bl("mark.holder", markHolder[0]);
        amr.set("w", false);
        bl("mark.setUnmarked", !amr.isMarked());
        bl("mark.casStale", amr.compareAndSet("w", "x", true, false));
    }

    static void referenceArrays() {
        AtomicReferenceArray<String> aar = new AtomicReferenceArray<>(4);
        ii("aar.length", aar.length());
        aar.set(0, "zero");
        str("aar.get", aar.get(0));
        str("aar.getAndSet", aar.getAndSet(0, "one"));
        str("aar.getAndSet.new", aar.get(0));
        bl("aar.cas.ok", aar.compareAndSet(0, "one", "two"));
        bl("aar.cas.stale", aar.compareAndSet(0, "one", "three"));
        aar.lazySet(1, "lazy");
        str("aar.lazySet", aar.get(1));
        bl("aar.weakCas", aar.weakCompareAndSet(1, "lazy", "lazy2"));
        str("aar.get", aar.get(1));
        aar.set(2, "x");
        str("aar.toString", aar.toString());
        for (int i = 0; i < aar.length(); i++) {
            str("aar.cell." + i, aar.get(i));
        }
        AtomicIntegerArray iaa = new AtomicIntegerArray(3);
        iaa.getAndSet(0, 5);
        iaa.compareAndSet(0, 5, 6);
        iaa.addAndGet(1, -2);
        ii("iaa.sum", iaa.get(0) + iaa.get(1) + iaa.get(2));
        ii("iaa.getAndAdd", iaa.getAndAdd(2, 10));
    }

    static void updaters() {
        AtomicIntegerFieldUpdater<Atomics> iu = AtomicIntegerFieldUpdater.newUpdater(Atomics.class, "intUpdaterField");
        AtomicLongFieldUpdater<Atomics> lu = AtomicLongFieldUpdater.newUpdater(Atomics.class, "longUpdaterField");
        AtomicReferenceFieldUpdater<Atomics, String> ru = AtomicReferenceFieldUpdater.newUpdater(Atomics.class, String.class, "refUpdaterField");
        iu.set(ATOMICS, 40);
        iu.set(ATOMICS, 41);
        ii("iu.get", iu.get(ATOMICS));
        ii("iu.setAndGet", iu.getAndSet(ATOMICS, 42));
        ii("iu.addAndGet", iu.addAndGet(ATOMICS, 8));
        bl("iu.cas.ok", iu.compareAndSet(ATOMICS, 50, 60));
        bl("iu.cas.stale", iu.compareAndSet(ATOMICS, 50, 61));
        ii("iu.updateAndGet", iu.updateAndGet(ATOMICS, x -> x * 2));
        ii("iu.accumulateAndGet", iu.accumulateAndGet(ATOMICS, 5, (a, b) -> a + b));
        ATOMICS.longUpdaterField = 100L;
        lu.set(ATOMICS, 200L);
        ii("lu.getAndAdd", lu.getAndAdd(ATOMICS, 50L));
        ii("lu.max", lu.accumulateAndGet(ATOMICS, 150L, Math::max));
        bl("lu.cas", lu.compareAndSet(ATOMICS, 250L, 251L));
        ATOMICS.refUpdaterField = "r0";
        str("ru.getAndSet", ru.getAndSet(ATOMICS, "r1"));
        bl("ru.cas", ru.compareAndSet(ATOMICS, "r1", "r2"));
        str("ru.updateAndGet", ru.updateAndGet(ATOMICS, s -> s + "!"));
        bl("ru.casNull", ru.compareAndSet(ATOMICS, "r2!", null));
        str("ru.get", String.valueOf(ru.get(ATOMICS)));
    }

    static final Atomics ATOMICS = new Atomics();

    static void adders() throws Exception {
        LongAdder la = new LongAdder();
        la.add(5);
        ii("adder.sum", la.sum());
        la.add(-5);
        ii("adder.sumAgain", la.sum());
        LongAdder sum = new LongAdder();
        LongAccumulator maxAcc = new LongAccumulator(Math::max, Long.MIN_VALUE);
        LongAccumulator xorAcc = new LongAccumulator((a, b) -> a ^ b, 0);
        DoubleAdder da = new DoubleAdder();
        DoubleAccumulator dacc = new DoubleAccumulator(Math::max, Double.NEGATIVE_INFINITY);
        ExecutorService pool = Executors.newFixedThreadPool(THREADS);
        CyclicBarrier start = new CyclicBarrier(THREADS);
        Future<?>[] jobs = new Future<?>[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                // Every thread contributes the same total, so sums do not depend on the interleaving.
                long base = (id + 1) * 1000L;
                for (int i = 0; i < 1000; i++) {
                    sum.add(base);
                    maxAcc.accumulate(base + i);
                    xorAcc.accumulate(i & 7);
                }
                da.add(id + 0.5d);
                dacc.accumulate(id * 1.25d);
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        pool.shutdown();
        long expected = 1000L * 1000L * (THREADS * (THREADS + 1) / 2);
        ii("adder.sumConcurrent", sum.sum());
        ii("adder.sumMatches", sum.sum() == expected ? 1 : 0);
        sum.reset();
        ii("adder.sumAfterReset", sum.sum());
        ii("accumulator.max", maxAcc.get());
        maxAcc.reset();
        ii("accumulator.maxAfterReset", maxAcc.get());
        ii("accumulator.xor", xorAcc.get());
        ii("doubleAdder.sum", (long) (da.sum() * 100.0d));
        ii("doubleAdder.sumScaled", (long) (da.sum() * 100.0d) == ((THREADS - 1) * THREADS / 2 * 100L) + (THREADS * 50L) ? 1 : 0);
        ii("doubleAccumulator.max", (long) (dacc.get() * 100.0d));
        dacc.reset();
        bl("doubleAccumulator.resetIdentity", dacc.get() == Double.NEGATIVE_INFINITY);
    }

    static volatile Object refFieldHolder;

    static void varHandles() throws Exception {
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        VarHandle ivh = lookup.findStaticVarHandle(Atomics.class, "volatileField", int.class);
        VarHandle avh = MethodHandles.arrayElementVarHandle(int[].class);
        VarHandle rh = lookup.findStaticVarHandle(Atomics.class, "refFieldHolder", Object.class);
        ivh.set(100);
        ii("vh.get", (int) ivh.getVolatile());
        ivh.setVolatile(200);
        ii("vh.getOpaque", (int) ivh.getOpaque());
        bl("vh.cas.ok", ivh.compareAndSet(200, 201));
        bl("vh.cas.stale", ivh.compareAndSet(200, 999));
        ii("vh.exchange", (int) ivh.getAndSet(300));
        ii("vh.casExchange.stale", (int) ivh.compareAndExchange(201, 400));
        bl("vh.weakCas", ivh.weakCompareAndSet(300, 301));
        ii("vh.final", (int) ivh.getVolatile());
        ivh.set(1000);
        ii("vh.getAndAdd", (int) ivh.getAndAdd(5));
        ii("vh.getPlain", (int) ivh.get());
        ivh.setOpaque(2000);
        ivh.setRelease(2500);
        ii("vh.getAcquire", (int) ivh.getAcquire());

        avh.set(casArray, 0, 70);
        ii("vh.arrayGet", (int) avh.get(casArray, 1));
        bl("vh.arrayCas", avh.compareAndSet(casArray, 0, 70, 71));
        bl("vh.arrayCas.stale", avh.compareAndSet(casArray, 0, 70, 72));
        ii("vh.arrayGetAndSet", (int) avh.getAndSet(casArray, 2, 80));
        ivh.setRelease(5);
        bl("vh.refCas", rh.compareAndSet(null, "ref0"));
        str("vh.refGet", String.valueOf(rh.getVolatile()));
        bl("vh.refPlainCas", rh.weakCompareAndSetPlain("ref0", "ref1"));

        avh.set(casArray, 3, 7);
        ii("vh.arrayElementGet", (int) avh.get(casArray, 3));
        bl("vh.arrayElementCas", avh.compareAndSet(casArray, 3, 7, 8));
    }

    // Eight threads hammer one variable. Results are checked through sums and
    // counts, which do not depend on the interleaving.
    static void threadContention() throws Exception {
        ExecutorService pool = Executors.newFixedThreadPool(THREADS);
        CyclicBarrier start = new CyclicBarrier(THREADS);
        AtomicInteger shared = new AtomicInteger(0);
        LongAdder la = new LongAdder();
        volatileField = 0;
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        VarHandle ivh = lookup.findStaticVarHandle(Atomics.class, "volatileField", int.class);
        Future<?>[] jobs = new Future<?>[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                for (int i = 0; i < 5000; i++) {
                    shared.incrementAndGet();
                    la.add(id + 1);
                    int v;
                    do {
                        v = (int) ivh.getOpaque();
                    } while (!ivh.compareAndSet(v, v + 1));
                }
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        pool.shutdown();
        ii("threads.shared", shared.get());
        ii("threads.sharedExact", shared.get() == 5000L * THREADS ? 1 : 0);
        ii("threads.adderSum", la.sum());
        ii("threads.adderExact", la.sum() == 5000L * THREADS * (THREADS + 1) / 2 ? 1 : 0);
        // Every loop iteration ends in exactly one successful compare-and-set, so the
        // field holds 5000 * THREADS no matter how the threads interleave.
        ii("threads.vhField", (int) ivh.getVolatile());
        ii("threads.vhExact", (int) ivh.getVolatile() == 5000 * THREADS ? 1 : 0);
    }
}