// Atomic classes, field updaters, VarHandle access modes and two hand written
// lock free structures. Contended results are reduced to sums, counts and
// sorted copies, which do not depend on the interleaving of the threads.
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CyclicBarrier;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicIntegerArray;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.atomic.AtomicLongArray;
import java.util.concurrent.atomic.AtomicLongFieldUpdater;
import java.util.concurrent.atomic.AtomicReferenceFieldUpdater;
import java.util.concurrent.atomic.AtomicStampedReference;
import java.util.concurrent.atomic.LongAdder;
import java.util.concurrent.atomic.LongAccumulator;
import java.util.function.Supplier;

public class ConcAtomics {
    static final int THREADS = 4;
    static volatile int sharedField;
    static volatile long sharedLongField;
    volatile int instanceField;
    volatile long instanceLong;
    volatile String refField;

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

    static String sortedStrings(List<String> values) {
        List<String> copy = new ArrayList<>(values);
        Collections.sort(copy);
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < copy.size(); i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(copy.get(i));
        }
        return sb.toString();
    }

    static String sortedNumbers(long[] values) {
        long[] copy = values.clone();
        Arrays.sort(copy);
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < copy.length; i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(String.format(Locale.ROOT, "%d", copy[i]));
        }
        return sb.toString();
    }

    public static void main(String[] args) throws Exception {
        ints();
        longArrays();
        updaters();
        stamped();
        ExecutorService pool = Executors.newFixedThreadPool(THREADS);
        try {
            adders(pool);
            concurrentMap(pool);
            treiberStack(pool);
            msQueue(pool);
        } finally {
            pool.shutdown();
        }
        varHandles();
        byteViews();
    }

    static void ints() {
        AtomicInteger ai = new AtomicInteger(7);
        ii("int.get", ai.get());
        ii("int.getAndSet", ai.getAndSet(9));
        ii("int.getAndAdd", ai.getAndAdd(-3));
        ii("int.addAndGet", ai.addAndGet(4));
        bl("int.cas.stale", ai.compareAndSet(0, 100));
        bl("int.cas.fresh", ai.compareAndSet(10, 3));
        ii("int.updateAndGet", ai.updateAndGet(v -> v * 3));
        ii("int.accumulateAndGet", ai.accumulateAndGet(5, (a, b) -> a - b));
        ii("int.getAndAccumulate", ai.getAndAccumulate(2, (a, b) -> a * b));
        ii("int.incrementAndGet", ai.incrementAndGet());
        ii("int.decrementAndGet", ai.decrementAndGet());
        bl("int.weakCas", ai.weakCompareAndSet(2, 200));
        ii("int.lazySet", ai.get());
        AtomicInteger overflow = new AtomicInteger(Integer.MAX_VALUE);
        ii("overflow.value", overflow.get());
        ii("overflow.incremented", overflow.incrementAndGet());
        ii("overflow.wrapped", overflow.get() == Integer.MIN_VALUE ? 1 : 0);
        ii("overflow.multiply", 1000 * 1000 * 1000);
        ii("overflow.addAndGetLong", new AtomicLong(Integer.MAX_VALUE).addAndGet(1L));
        AtomicIntegerArray aia = new AtomicIntegerArray(new int[] {1, 2, 3});
        ii("intArray.length", aia.length());
        ii("intArray.get", aia.get(1));
        aia.set(1, 9);
        ii("intArray.set", aia.get(1));
        bl("intArray.cas", aia.compareAndSet(1, 9, 11));
        ii("intArray.getAndSet", aia.getAndSet(0, 12));
        ii("intArray.accumulate", aia.accumulateAndGet(2, 4, (a, b) -> a + b));
        ii("intArray.addThenGet", aia.addAndGet(2, 5));
        aia.lazySet(2, 30);
        ii("intArray.lazySet", aia.get(2));
        try {
            aia.get(5);
            str("intArray.outOfBounds", "returned");
        } catch (Throwable t) {
            err("intArray.outOfBounds", t);
        }
    }

    static void longArrays() {
        AtomicLongArray ala = new AtomicLongArray(4);
        ala.set(0, 10L);
        ala.lazySet(1, 20L);
        ala.set(3, Long.MAX_VALUE);
        ii("longArray.length", ala.length());
        ii("longArray.get0", ala.get(0));
        ii("longArray.get1", ala.get(1));
        ii("longArray.sum", ala.get(0) + ala.get(1) + ala.get(2) + ala.get(3));
        bl("longArray.cas", ala.compareAndSet(0, 10L, 12L));
        bl("longArray.cas.stale", ala.compareAndSet(0, 10L, 99L));
        ii("longArray.getAndAdd", ala.getAndAdd(0, 8L));
        ii("longArray.getAndSet", ala.getAndSet(1, -5L));
        ii("longArray.accumulate", ala.accumulateAndGet(2, 7L, (a, b) -> a * b));
        ala.set(3, ala.get(3) + 1L);
        ii("longArray.overflowWrapped", ala.get(3) == Long.MIN_VALUE ? 1 : 0);
        long[] copy = new long[ala.length()];
        ala.lazySet(2, 1L);
        for (int i = 0; i < copy.length; i++) {
            copy[i] = ala.get(i);
        }
        str("longArray.copy", sortedNumbers(copy));
        ii("longArray.sumAfter", copy[0] + copy[1] + copy[2] + copy[3]);
    }

    static void updaters() {
        AtomicReferenceFieldUpdater<ConcAtomics, String> refUp =
                AtomicReferenceFieldUpdater.newUpdater(ConcAtomics.class, String.class, "refField");
        ConcAtomics owner = new ConcAtomics();
        bl("refUp.casFromNull", refUp.compareAndSet(owner, null, "a"));
        str("refUp.get", refUp.get(owner));
        bl("refUp.cas.stale", refUp.compareAndSet(owner, "b", "c"));
        str("refUp.getAndSet", refUp.getAndSet(owner, "d"));
        str("refUp.getAfter", refUp.get(owner));
        refUp.set(owner, null);
        bl("refUp.setNull", refUp.get(owner) == null);

        AtomicLongFieldUpdater<ConcAtomics> longUp =
                AtomicLongFieldUpdater.newUpdater(ConcAtomics.class, "instanceLong");
        longUp.set(owner, 5L);
        bl("longUp.cas", longUp.compareAndSet(owner, 5L, 6L));
        ii("longUp.get", longUp.get(owner));
        ii("longUp.getAndAdd", longUp.getAndAdd(owner, 4L));
        ii("longUp.getAndSet", longUp.getAndSet(owner, -1L));
        longUp.lazySet(owner, 3L);
        ii("longUp.lazySet", longUp.get(owner));

        // The updater checks the field type when it is created, not when used.
        try {
            AtomicLongFieldUpdater<ConcAtomics> badType =
                    AtomicLongFieldUpdater.newUpdater(ConcAtomics.class, "instanceField");
            badType.set(owner, 1L);
            str("updater.wrongType", "returned");
        } catch (Throwable t) {
            err("updater.wrongType", t);
        }
        try {
            AtomicReferenceFieldUpdater.newUpdater(ConcAtomics.class, Long.class, "refField");
            str("updater.wrongUpdaterClass", "returned");
        } catch (Throwable t) {
            err("updater.wrongUpdaterClass", t);
        }
    }

    static void stamped() {
        AtomicStampedReference<String> asr =
                new AtomicStampedReference<>("zero", 0);
        int[] stamp = new int[1];
        String value = asr.get(stamp);
        str("stamped.get", value);
        ii("stamped.stamp", stamp[0]);
        bl("stamped.cas.stale", asr.compareAndSet("zero", "one", 5, 3));
        bl("stamped.cas.fresh", asr.compareAndSet("zero", "one", 0, 1));
        value = asr.get(stamp);
        str("stamped.afterCas", value);
        ii("stamped.afterCasStamp", stamp[0]);
        asr.set("two", 9);
        ii("stamped.stampAfterSet", asr.getStamp());
        str("stamped.valueAfterSet", asr.getReference());
        bl("stamped.casWithStaleStamp", asr.compareAndSet("two", "three", 9, 10));
        bl("stamped.attempted", asr.compareAndSet("zero", "x", 0, 1));
        bl("stamped.repeated", asr.compareAndSet("one", "y", 1, 1));
        ii("stamped.finalStamp", asr.getStamp());
        str("stamped.finalValue", asr.getReference());
        AtomicStampedReference<Long> counters = new AtomicStampedReference<>(0L, 0);
        int[] attempt = new int[1];
        for (int i = 0; i < 20; i++) {
            Long current = counters.get(attempt);
            counters.compareAndSet(current, current + 1L, attempt[0], attempt[0] + 1);
        }
        ii("stamped.loopValue", counters.getReference());
        ii("stamped.loopStamp", counters.getStamp());
    }

    static void adders(ExecutorService pool) throws Exception {
        LongAdder adder = new LongAdder();
        adder.add(5);
        adder.add(7);
        adder.increment();
        ii("adder.sum", adder.sum());
        adder.reset();
        ii("adder.sumAfterReset", adder.sum());
        LongAccumulator sumAcc = new LongAccumulator(Long::sum, 0L);
        sumAcc.accumulate(3);
        sumAcc.accumulate(4);
        ii("accumulator.sum", sumAcc.get());
        LongAccumulator maxAcc = new LongAccumulator(Math::max, Long.MIN_VALUE);
        maxAcc.accumulate(-2);
        maxAcc.accumulate(-9);
        ii("accumulator.max", maxAcc.get());
        maxAcc.reset();
        bl("accumulator.identity", maxAcc.get() == Long.MIN_VALUE);
        LongAccumulator scaled = new LongAccumulator((a, b) -> a * 2L, 1L);
        scaled.accumulate(5);
        ii("accumulator.scaled", scaled.get());
        ii("accumulator.thenAdd", scaled.get() + 1L);
        CyclicBarrier start = new CyclicBarrier(THREADS);
        LongAdder shared = new LongAdder();
        LongAccumulator sharedAcc = new LongAccumulator(Long::max, Long.MIN_VALUE);
        Future<?>[] jobs = new Future<?>[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                for (int i = 0; i < 1000; i++) {
                    shared.add(id + 1);
                    sharedAcc.accumulate(id * 10L);
                }
                return null;
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        ii("adder.contendedSum", shared.sum());
        ii("adder.contendedExact", shared.sum() == 1000L * THREADS * (THREADS + 1) / 2 ? 1 : 0);
        ii("accumulator.contendedMax", sharedAcc.get());
        sharedAcc.reset();
        ii("accumulator.contendedReset", sharedAcc.get() == Long.MIN_VALUE ? 1 : 0);
    }

    static void varHandles() throws Exception {
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        VarHandle ivh = lookup.findStaticVarHandle(ConcAtomics.class, "sharedField", int.class);
        VarHandle lvh = lookup.findStaticVarHandle(ConcAtomics.class, "sharedLongField", long.class);
        ConcAtomics owner = new ConcAtomics();
        VarHandle fh = lookup.findVarHandle(ConcAtomics.class, "instanceField", int.class);
        VarHandle rh = lookup.findVarHandle(ConcAtomics.class, "refField", String.class);
        int[] array = {1, 2, 3, 4};
        VarHandle avh = MethodHandles.arrayElementVarHandle(int[].class);
        String[] refArray = {"p", "q"};
        VarHandle ravh = MethodHandles.arrayElementVarHandle(String[].class);
        long[] longArray = {10L, 20L};
        VarHandle lavh = MethodHandles.arrayElementVarHandle(long[].class);

        ivh.set(11);
        ii("vh.set.get", (int) ivh.get());
        ivh.setVolatile(12);
        ii("vh.getVolatile", (int) ivh.getVolatile());
        ivh.setOpaque(13);
        ii("vh.getOpaque", (int) ivh.getOpaque());
        ivh.setRelease(14);
        ii("vh.getAcquire", (int) ivh.getAcquire());
        ivh.setVolatile(15);
        ii("vh.getAndSet", (int) ivh.getAndSet(16));
        ii("vh.getAndAdd", (int) ivh.getAndAdd(4));
        ii("vh.casExchange.stale", (int) ivh.compareAndExchange(16, 40));
        bl("vh.cas.stale", ivh.compareAndSet(0, 100));
        bl("vh.cas.fresh", ivh.compareAndSet(20, 21));
        bl("vh.weakCas", ivh.weakCompareAndSet(21, 22));
        ivh.setVolatile(23);
        bl("vh.weakCasPlain", ivh.weakCompareAndSetPlain(23, 24));
        ii("vh.finalValue", (int) ivh.getVolatile());

        lvh.setVolatile(7L);
        ii("vh.longGet", (long) lvh.getVolatile());
        bl("vh.longCas", lvh.compareAndSet(7L, 8L));
        ii("vh.longExchange", (long) lvh.getAndSet(9L));
        ii("vh.longAdd", (long) lvh.getAndAdd(3L));

        // An instance field handle takes the receiver as its first argument.
        fh.setVolatile(owner, 1);
        ii("vh.fieldGet", (int) fh.getVolatile(owner));
        fh.setOpaque(owner, 2);
        ii("vh.fieldOpaque", (int) fh.getOpaque(owner));
        bl("vh.fieldCas", fh.compareAndSet(owner, 2, 3));
        ii("vh.fieldExchange", (int) fh.getAndSet(owner, 4));
        bl("vh.fieldWeakCas", fh.weakCompareAndSet(owner, 4, 5));
        fh.setRelease(owner, 6);
        ii("vh.fieldAfterAcquire", (int) fh.getAcquire(owner));

        bl("vh.refCas", rh.compareAndSet(owner, null, "first"));
        str("vh.refGet", String.valueOf(rh.getVolatile(owner)));
        str("vh.refExchange", String.valueOf(rh.getAndSet(owner, "second")));
        rh.setRelease(owner, "third");
        str("vh.refAcquire", String.valueOf(rh.getAcquire(owner)));
        bl("vh.refWeakCas", rh.weakCompareAndSet(owner, "third", "fourth"));

        avh.set(array, 0, 7);
        ii("vh.arrayGet", (int) avh.get(array, 1));
        bl("vh.arrayCas", avh.compareAndSet(array, 0, 7, 8));
        bl("vh.arrayCas.stale", avh.compareAndSet(array, 0, 7, 9));
        ii("vh.arrayExchange", (int) avh.getAndSet(array, 2, 20));
        ii("vh.arrayAdd", (int) avh.getAndAdd(array, 3, 5));
        avh.setVolatile(array, 1, 30);
        ii("vh.arrayVolatile", (int) avh.getVolatile(array, 1));
        bl("vh.arrayWeakCas", avh.weakCompareAndSet(array, 3, 10, 11));

        lavh.set(longArray, 0, 55L);
        ii("vh.longArrayGet", (long) lavh.getVolatile(longArray, 0));
        bl("vh.longArrayCas", lavh.compareAndSet(longArray, 1, 20L, 21L));

        ravh.set(refArray, 0, "x");
        str("vh.refArrayGet", String.valueOf(ravh.getVolatile(refArray, 0)));
        str("vh.refArrayExchange", String.valueOf(ravh.getAndSet(refArray, 1, "y")));

        // A VarHandle for a field of the wrong type cannot be found.
        try {
            lookup.findStaticVarHandle(ConcAtomics.class, "sharedField", long.class);
            str("vh.wrongType", "returned");
        } catch (Throwable t) {
            err("vh.wrongType", t);
        }
        try {
            VarHandle wrong = lookup.findVarHandle(ConcAtomics.class, "refField", int.class);
            wrong.getVolatile(owner);
            str("vh.wrongFieldType", "returned");
        } catch (Throwable t) {
            err("vh.wrongFieldType", t);
        }
    }

    // Every mode of a byte array view is probed on its own, because an
    // implementation may refuse a mode with an unchecked exception.
    static void probe(String label, Supplier<Long> action) {
        try {
            ii(label, action.get());
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static void byteViews() {
        byte[] bytes = new byte[32];
        VarHandle big = MethodHandles.byteArrayViewVarHandle(int[].class, ByteOrder.BIG_ENDIAN);
        VarHandle little = MethodHandles.byteArrayViewVarHandle(int[].class, ByteOrder.LITTLE_ENDIAN);
        VarHandle shorts = MethodHandles.byteArrayViewVarHandle(short[].class, ByteOrder.BIG_ENDIAN);
        VarHandle chars = MethodHandles.byteArrayViewVarHandle(char[].class, ByteOrder.BIG_ENDIAN);
        VarHandle floats = MethodHandles.byteArrayViewVarHandle(float[].class, ByteOrder.BIG_ENDIAN);
        VarHandle longs = MethodHandles.byteArrayViewVarHandle(long[].class, ByteOrder.BIG_ENDIAN);
        probe("bytes.plainSet", () -> {
            big.set(bytes, 0, 0x01020304);
            return 1L;
        });
        probe("bytes.bigGet", () -> (long) big.get(bytes, 0));
        probe("bytes.littleGet", () -> (long) little.get(bytes, 0));
        probe("bytes.orderDiffers", () -> big.get(bytes, 0) == little.get(bytes, 0) ? 1L : 0L);
        probe("bytes.cas", () -> big.compareAndSet(bytes, 4, 0, 7) ? 1L : 0L);
        probe("bytes.casResult", () -> (long) big.get(bytes, 4));
        probe("bytes.getAndSet", () -> (long) big.getAndSet(bytes, 8, 11));
        probe("bytes.getAndAdd", () -> (long) big.getAndAdd(bytes, 12, 13));
        probe("bytes.weakCas", () -> big.weakCompareAndSet(bytes, 16, 0, 1) ? 1L : 0L);
        probe("bytes.casExchange", () -> (long) big.compareAndExchange(bytes, 20, 21));
        probe("bytes.volatileGet", () -> (long) big.getVolatile(bytes, 24));
        probe("bytes.acquireGet", () -> (long) big.getAcquire(bytes, 24));
        probe("bytes.shortGet", () -> (long) shorts.get(bytes, 0));
        probe("bytes.shortCas", () -> shorts.compareAndSet(bytes, 2, 0, 5) ? 1L : 0L);
        probe("bytes.charGet", () -> (long) chars.get(bytes, 26));
        probe("bytes.floatBits", () -> {
            floats.set(bytes, 4, 1.5f);
            return (long) Float.floatToIntBits((float) floats.get(bytes, 4));
        });
        // A NaN loses its payload when it passes through floatToIntBits.
        probe("bytes.nanBits", () -> {
            floats.set(bytes, 4, Float.intBitsToFloat(0x7f800001));
            return (long) Float.floatToIntBits((float) floats.get(bytes, 4));
        });
        probe("bytes.negativeZero", () -> {
            floats.set(bytes, 4, -0.0f);
            return (long) Float.floatToIntBits((float) floats.get(bytes, 4));
        });
        probe("bytes.longSet", () -> {
            longs.set(bytes, 0, 0x0102030405060708L);
            return (long) longs.get(bytes, 0);
        });
        probe("bytes.longSecond", () -> (long) longs.get(bytes, 8));
        probe("bytes.longCas", () -> longs.compareAndSet(bytes, 0, 0x0102030405060708L, -1L) ? 1L : 0L);
        probe("bytes.rawFirst", () -> (long) bytes[0]);
        probe("bytes.rawLast", () -> (long) bytes[31]);
        probe("bytes.doubleView", () -> {
            MethodHandles.byteArrayViewVarHandle(double[].class, ByteOrder.BIG_ENDIAN);
            return 1L;
        });
    }

    // The order of a ConcurrentHashMap is not fixed, so the values are summed
    // in a fixed order chosen by the sorted keys.
    static long mapSum(ConcurrentHashMap<String, Long> map) {
        List<String> keys = new ArrayList<>(map.keySet());
        Collections.sort(keys);
        long total = 0;
        for (String key : keys) {
            total += map.get(key);
        }
        return total;
    }

    static void concurrentMap(ExecutorService pool) throws Exception {
        ConcurrentHashMap<String, Long> map = new ConcurrentHashMap<>();
        map.put("b", 2L);
        map.put("a", 1L);
        map.put("c", 3L);
        ii("map.size", map.size());
        map.compute("d", (k, v) -> v == null ? 40L : v + 1L);
        map.compute("b", (k, v) -> v * 10L);
        map.computeIfAbsent("e", k -> 50L);
        map.computeIfPresent("a", (k, v) -> v + 5L);
        map.replace("c", 3L, 30L);
        map.merge("f", 6L, Long::sum);
        ii("map.sizeAfterCompute", map.size());
        str("map.keys", sortedStrings(new ArrayList<>(map.keySet())));
        long[] values = new long[map.size()];
        int i = 0;
        for (String key : new ArrayList<>(map.keySet())) {
            values[i++] = map.get(key);
        }
        str("map.valuesSorted", sortedNumbers(values));
        ii("map.sumOfLongs", mapSum(map));
        ii("map.reduceValues", map.reduceValues(0L, Long::sum));
        Long keyLengths = map.reduceKeys(0L, (String k) -> (long) k.length(), (Long a, Long b) -> a + b);
        ii("map.reduceKeys", keyLengths);
        ii("map.mappingCount", map.mappingCount());
        ii("map.getMissing", map.get("missing") == null ? 1 : 0);
        map.remove("f", 6L);
        ii("map.sizeAfterRemove", map.size());

        CyclicBarrier start = new CyclicBarrier(THREADS);
        ConcurrentHashMap<String, Long> counts = new ConcurrentHashMap<>();
        Future<?>[] jobs = new Future<?>[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                for (int n = 0; n < 200; n++) {
                    String key = "k" + (n % 3);
                    counts.compute(key, (k, v) -> v == null ? 1L : v + 1L);
                    counts.merge("merged", (id + 1) * (n + 1L), Long::sum);
                }
                return null;
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        str("map.threadKeys", sortedStrings(new ArrayList<>(counts.keySet())));
        long[] perKey = new long[counts.size()];
        i = 0;
        for (String key : new ArrayList<>(counts.keySet())) {
            perKey[i++] = counts.get(key);
        }
        Arrays.sort(perKey);
        str("map.perKey", sortedNumbers(perKey));
        ii("map.threadSum", mapSum(counts));
        ii("map.threadSumExpected", mapSum(counts) == 2400L + 201000L ? 1 : 0);
        ii("map.merged", counts.get("merged"));
        // Each thread adds (id + 1) * (n + 1) two hundred times.
        ii("map.mergedExpected", counts.get("merged") == 10L * 20100L ? 1 : 0);
    }

    static final class ConcAtomicsNode {
        final long value;
        ConcAtomicsNode next;

        ConcAtomicsNode(long value, ConcAtomicsNode next) {
            this.value = value;
            this.next = next;
        }
    }

    static final class ConcAtomicsStack {
        private final AtomicReferenceFieldUpdater<ConcAtomicsStack, ConcAtomicsNode> head =
                AtomicReferenceFieldUpdater.newUpdater(ConcAtomicsStack.class,
                        ConcAtomicsNode.class, "top");
        private volatile ConcAtomicsNode top;

        boolean push(ConcAtomicsNode node) {
            while (true) {
                ConcAtomicsNode observed = top;
                node.next = observed;
                if (head.compareAndSet(this, observed, node)) {
                    return true;
                }
            }
        }

        // A node that is pushed again after being popped cannot be told apart
        // here, so only counts and sums are printed, never the order.
        ConcAtomicsNode pop() {
            while (true) {
                ConcAtomicsNode observed = top;
                if (observed == null) {
                    return null;
                }
                if (head.compareAndSet(this, observed, observed.next)) {
                    return observed;
                }
            }
        }

        int size() {
            int count = 0;
            for (ConcAtomicsNode node = top; node != null; node = node.next) {
                count++;
            }
            return count;
        }

        ConcAtomicsNode peek() {
            return top;
        }
    }

    // Michael and Scott queue: the tail is advanced by compare and set and the
    // head is moved by the thread that reads the item.
    static final class ConcAtomicsQueue {
        private final AtomicReferenceFieldUpdater<ConcAtomicsQueue, ConcAtomicsNode> headUp =
                AtomicReferenceFieldUpdater.newUpdater(ConcAtomicsQueue.class,
                        ConcAtomicsNode.class, "headNode");
        private final AtomicReferenceFieldUpdater<ConcAtomicsQueue, ConcAtomicsNode> tailUp =
                AtomicReferenceFieldUpdater.newUpdater(ConcAtomicsQueue.class,
                        ConcAtomicsNode.class, "tailNode");
        private volatile ConcAtomicsNode headNode;
        private volatile ConcAtomicsNode tailNode;

        ConcAtomicsQueue() {
            ConcAtomicsNode sentinel = new ConcAtomicsNode(0L, null);
            headNode = sentinel;
            tailNode = sentinel;
        }

        void put(long value) {
            ConcAtomicsNode node = new ConcAtomicsNode(value, null);
            while (true) {
                ConcAtomicsNode last = tailNode;
                ConcAtomicsNode next = last.next;
                if (last != tailNode) {
                    continue;
                }
                if (next == null) {
                    if (tailUp.compareAndSet(this, last, node)) {
                        // The item is linked only after the tail moved, so a
                        // concurrent reader helps with this write.
                        last.next = node;
                        return;
                    }
                } else {
                    tailUp.compareAndSet(this, last, next);
                }
            }
        }

        Long take() {
            while (true) {
                ConcAtomicsNode first = headNode;
                ConcAtomicsNode last = tailNode;
                ConcAtomicsNode next = first.next;
                if (first == last) {
                    if (next == null) {
                        return null;
                    }
                    tailUp.compareAndSet(this, last, next);
                } else if (next == null) {
                    // The enqueuer linked the tail but not the item yet.
                    continue;
                } else if (headUp.compareAndSet(this, first, next)) {
                    return next.value;
                }
            }
        }
    }

    static void msQueue(ExecutorService pool) throws Exception {
        CyclicBarrier start = new CyclicBarrier(THREADS);
        ConcAtomicsQueue queue = new ConcAtomicsQueue();
        AtomicInteger enqueued = new AtomicInteger();
        Future<?>[] jobs = new Future<?>[THREADS];
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                for (int n = 0; n < 250; n++) {
                    queue.put(id * 10000L + n);
                    enqueued.incrementAndGet();
                }
                return null;
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        ii("queue.enqueued", enqueued.get());
        long[] drained = new long[THREADS * 250];
        int count = 0;
        Long value;
        while ((value = queue.take()) != null) {
            drained[count++] = value;
        }
        ii("queue.drained", count);
        long sum = 0;
        for (int n = 0; n < count; n++) {
            sum += drained[n];
        }
        long expected = 0;
        for (int id = 0; id < THREADS; id++) {
            for (int n = 0; n < 250; n++) {
                expected += id * 10000L + n;
            }
        }
        ii("queue.sum", sum);
        ii("queue.sumMatches", sum == expected ? 1 : 0);
        ii("queue.takeOnEmpty", queue.take() == null ? 1 : 0);
        ConcAtomicsQueue single = new ConcAtomicsQueue();
        StringBuilder fifo = new StringBuilder();
        for (int i = 1; i <= 5; i++) {
            single.put(i);
        }
        for (int i = 0; i < 5; i++) {
            fifo.append(single.take());
        }
        str("queue.fifo", fifo.toString());
        single.put(7);
        single.take();
        single.put(8);
        str("queue.fifoAfterGaps", String.valueOf(single.take()));
    }

    static void treiberStack(ExecutorService pool) throws Exception {
        CyclicBarrier start = new CyclicBarrier(THREADS);
        AtomicInteger pushed = new AtomicInteger();
        long[] pushedValues = new long[THREADS * 100];
        int[] written = new int[THREADS];
        Future<?>[] jobs = new Future<?>[THREADS];
        ConcAtomicsStack stack = new ConcAtomicsStack();
        for (int t = 0; t < THREADS; t++) {
            final int id = t;
            jobs[t] = pool.submit(() -> {
                try {
                    start.await();
                } catch (Exception e) {
                    throw new RuntimeException(e);
                }
                int at = written[id];
                for (int n = 0; n < 100; n++) {
                    long v = id * 1000L + n;
                    pushedValues[at + n] = v;
                    stack.push(new ConcAtomicsNode(v, null));
                    pushed.incrementAndGet();
                }
                written[id] = at + 100;
                return null;
            });
        }
        for (Future<?> j : jobs) {
            j.get();
        }
        ii("stack.pushed", pushed.get());
        ii("stack.depthAfterPush", stack.size());
        long[] popped = new long[THREADS * 100];
        int count = 0;
        ConcAtomicsNode node;
        while ((node = stack.pop()) != null) {
            popped[count++] = node.value;
        }
        ii("stack.popped", count);
        ii("stack.poppedExactly", count == pushed.get() ? 1 : 0);
        long sum = 0;
        for (int n = 0; n < count; n++) {
            sum += popped[n];
        }
        long expected = 0;
        for (int id = 0; id < THREADS; id++) {
            for (int n = 0; n < 100; n++) {
                expected += id * 1000L + n;
            }
        }
        ii("stack.poppedSum", sum);
        ii("stack.sumMatches", sum == expected ? 1 : 0);
        ii("stack.emptyAfter", stack.size());
        ii("stack.popOnEmpty", stack.pop() == null ? 1 : 0);
    }
}