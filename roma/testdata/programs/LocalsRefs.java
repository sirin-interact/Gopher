// ThreadLocals and reference types. Reference clearing is observed in loops
// over System.gc, but only the final state is printed, so the output does not
// depend on when the garbage collector runs.
import java.lang.ref.Cleaner;
import java.lang.ref.Reference;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.SoftReference;
import java.lang.ref.WeakReference;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.atomic.AtomicInteger;

public class LocalsRefs {
    static final int THREADS = 8;
    static final int GC_ROUNDS = 100;
    static final Cleaner CLEANER = Cleaner.create();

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

    // Runs gc until the referent is gone or the round limit is reached, and
    // reports only whether the condition held at the end.
    static boolean gcUntilCleared(java.util.function.BooleanSupplier condition) {
        for (int i = 0; i < GC_ROUNDS; i++) {
            System.gc();
            if (condition.getAsBoolean()) {
                return true;
            }
        }
        return condition.getAsBoolean();
    }

    public static void main(String[] args) throws Exception {
        threadLocals();
        inheritableThreadLocals();
        workerThreadLocals();
        weakReferences();
        softReferences();
        cleaners();
    }

    static void threadLocals() {
        ThreadLocal<String> plain = new ThreadLocal<>();
        str("tl.get.initial", String.valueOf(plain.get()));
        plain.set("main");
        str("tl.get", plain.get());
        plain.set("main2");
        str("tl.afterSecondSet", plain.get());
        plain.remove();
        str("tl.afterRemove", String.valueOf(plain.get()));

        AtomicInteger initCalls = new AtomicInteger();
        ThreadLocal<String> withInit = new ThreadLocal<>() {
            @Override
            protected String initialValue() {
                initCalls.incrementAndGet();
                return "from-initial";
            }
        };
        str("tl.initialValue", withInit.get());
        str("tl.initialValueStays", withInit.get());
        ii("tl.initCallsAfterTwoGets", initCalls.get());
        withInit.remove();
        str("tl.initialAfterRemove", withInit.get());
        ii("tl.initCallsAfterRemoveGet", initCalls.get());
        withInit.set("set");
        str("tl.afterSet", withInit.get());
        withInit.remove();
        str("tl.initialAgain", withInit.get());
        for (int i = 0; i < 6; i++) {
            plain.set("loop-" + i);
            str("tl.loop." + i, plain.get());
        }
        plain.remove();
        str("tl.loopEnd", String.valueOf(plain.get()));

        ThreadLocal<String> supplied = ThreadLocal.withInitial(() -> "computed-" + 42);
        str("tl.supplied", supplied.get());
        ThreadLocal<Map<String, Integer>> counted = ThreadLocal.withInitial(HashMap::new);
        counted.get().put("a", 1);
        counted.get().put("b", 2);
        ii("tl.mapSize", counted.get().size());
        ii("tl.mapSum", counted.get().get("a") + counted.get().get("b"));
        str("tl.mapKeyA", counted.get().get("a").toString());
        str("tl.mapKeyB", counted.get().get("b").toString());
        str("tl.mapKeyMissing", String.valueOf(counted.get().get("c")));
        counted.remove();
        ii("tl.mapFreshSize", counted.get().size());
        supplied.remove();
        str("tl.suppliedAfterRemove", supplied.get());
    }

    static void inheritableThreadLocals() throws Exception {
        InheritableThreadLocal<String> itl = new InheritableThreadLocal<>();
        itl.set("parent");
        String[] seen = new String[2];
        Thread child = new Thread(() -> seen[0] = itl.get());
        child.start();
        child.join();
        str("itl.childSees", seen[0]);

        // The value is copied when the thread starts, so a later parent value
        // must not reach an already started child.
        InheritableThreadLocal<String> snapshot = new InheritableThreadLocal<>();
        String[] earlySeen = new String[1];
        Thread before = new Thread(() -> earlySeen[0] = snapshot.get());
        before.start();
        before.join();
        snapshot.set("later");
        str("itl.snapshotBeforeSet", String.valueOf(earlySeen[0]));

        InheritableThreadLocal<String> mapped = new InheritableThreadLocal<>() {
            @Override
            protected String childValue(String parentValue) {
                return parentValue == null ? null : parentValue + "-child";
            }
        };
        mapped.set("root");
        String[] mappedSeen = new String[1];
        Thread mapper = new Thread(() -> mappedSeen[0] = mapped.get());
        mapper.start();
        mapper.join();
        str("itl.childValueMapped", mappedSeen[0]);

        // Virtual threads copy the inheritable values like platform threads.
        String[] virtualSeen = new String[1];
        Thread virtualChild = Thread.ofVirtual().start(() -> virtualSeen[0] = itl.get());
        virtualChild.join();
        str("itl.virtualChildSees", virtualSeen[0]);

        // A second child sees the same parent value, because both copies are
        // taken from the parent at start.
        String[] secondSeen = new String[1];
        Thread secondChild = new Thread(() -> secondSeen[0] = itl.get());
        secondChild.start();
        secondChild.join();
        str("itl.secondChildSees", secondSeen[0]);
        bl("itl.childrenAgree", seen[0].equals(secondSeen[0]));

        // A child that removes its own copy leaves the parent value alone.
        InheritableThreadLocal<String> removable = new InheritableThreadLocal<>();
        removable.set("keep");
        Thread remover = new Thread(() -> {
            removable.get();
            removable.remove();
        });
        remover.start();
        remover.join();
        str("itl.parentAfterChildRemove", removable.get());
    }

    static void workerThreadLocals() throws Exception {
        InheritableThreadLocal<String> inherited = new InheritableThreadLocal<>();
        inherited.set("pool-age");
        ExecutorService one = Executors.newFixedThreadPool(1);
        try {
            // The value is copied when the pool thread is created, so a later
            // change of the parent value must not reach the task.
            Future<String> warmup = one.submit(() -> inherited.get());
            str("worker.warmupInherited", warmup.get());
            inherited.set("new-parent-value");
            Future<String> afterChange = one.submit(() -> inherited.get());
            str("worker.afterParentChange", afterChange.get());
        } finally {
            one.shutdown();
        }
        ExecutorService pool = Executors.newFixedThreadPool(THREADS);
        try {
            ThreadLocal<String> perThread = new ThreadLocal<>();
            @SuppressWarnings("unchecked")
            Future<String>[] jobs = new Future[THREADS];
            for (int t = 0; t < THREADS; t++) {
                final int id = t;
                jobs[t] = pool.submit(() -> {
                    perThread.set("value-" + id);
                    String own = perThread.get();
                    perThread.remove();
                    return id + ":" + own + ":" + perThread.get();
                });
            }
            for (int t = 0; t < THREADS; t++) {
                str("worker.result." + t, jobs[t].get());
            }
            int idSum = 0;
            for (int t = 0; t < THREADS; t++) {
                idSum += t;
            }
            ii("worker.idSum", idSum);
            // Whatever thread takes the next task, every earlier task removed
            // its value, so a fresh read must see null.
            Future<String> fresh = pool.submit(() -> String.valueOf(perThread.get()));
            str("worker.fresh", fresh.get());
        } finally {
            pool.shutdown();
        }
    }

    static void weakReferences() {
        ReferenceQueue<Object> queue = new ReferenceQueue<>();
        Object target = new Object();
        ReferenceQueue<Object> pairedQueue = new ReferenceQueue<>();
        WeakReference<Object> weak = new WeakReference<>(target, queue);
        WeakReference<Object> paired = new WeakReference<>(target, pairedQueue);
        bl("weak.aliveWithStrong", weak.get() == target);
        bl("weak.pairedSameReferent", paired.get() == target);
        bl("weak.notEnqueued", !weak.isEnqueued());
        target = null;
        boolean cleared = gcUntilCleared(() -> weak.isEnqueued() && paired.isEnqueued());
        ii("weak.cleared", cleared ? 1 : 0);
        bl("weak.getNull", weak.get() == null);
        bl("weak.equalsItself", weak.equals(weak));
        Reference<? extends Object> polled = queue.poll();
        bl("weak.queuedSame", polled == weak);
        bl("weak.queueEmpty", queue.poll() == null);
        bl("weak.pairedClearedToo", paired.get() == null);
        bl("weak.pairedInPairedQueue", pairedQueue.poll() == paired);

        // Several references enqueued together keep their registration order.
        ReferenceQueue<Object> batch = new ReferenceQueue<>();
        WeakReference<Object>[] refs = new WeakReference[4];
        for (int i = 0; i < refs.length; i++) {
            refs[i] = new WeakReference<>(new Object(), batch);
        }
        gcUntilCleared(() -> {
            int enqueued = 0;
            while (batch.poll() != null) {
                enqueued++;
            }
            return enqueued == refs.length;
        });
        int enqueuedTotal = 0;
        while (batch.poll() != null) {
            enqueuedTotal++;
        }
        ii("weak.batchEnqueued", enqueuedTotal);
        for (int i = 0; i < refs.length; i++) {
            bl("weak.batchRef." + i + ".isEnqueued", refs[i].isEnqueued());
        }
        bl("weak.batchQueueDrained", batch.poll() == null);

        WeakReference<Object> noQueue = new WeakReference<>(new Object());
        bl("weak.noQueueAlive", noQueue.get() != null);
        bl("weak.noQueueNotEnqueued", !noQueue.isEnqueued());
    }

    static void softReferences() {
        ReferenceQueue<Object> queue = new ReferenceQueue<>();
        SoftReference<String> soft = new SoftReference<>("soft-value", queue);
        String strong = soft.get();
        for (int i = 0; i < 5; i++) {
            System.gc();
        }
        bl("soft.aliveWithStrong", soft.get() != null);
        str("soft.valueWithStrong", soft.get());
        bl("soft.strongPointsToValue", strong.equals("soft-value"));

        // clear() is deterministic, clearing under memory pressure is not.
        bl("soft.notEnqueuedBeforeClear", !soft.isEnqueued());
        soft.clear();
        bl("soft.isEnqueued", soft.isEnqueued());
        bl("soft.getAfterClear", soft.get() == null);
        str("soft.getAgainAfterClear", String.valueOf(soft.get()));
        bl("soft.equalsItself", soft.equals(soft));
        Reference<? extends Object> polled = queue.poll();
        bl("soft.queuedSame", polled == soft);

        SoftReference<String> reachable = new SoftReference<>("still-there");
        String keep = reachable.get();
        System.gc();
        System.gc();
        bl("soft.reachableWithStrong", reachable.get() != null);
        str("soft.reachableValue", reachable.get());
    }

    static void cleaners() {
        boolean[] cleaned = {false};
        int[] cleanCount = {0};
        Object registered = new Object();
        Cleaner.Cleanable cleanable = CLEANER.register(registered, () -> {
            cleaned[0] = true;
            cleanCount[0]++;
        });
        bl("cleaner.notCleanedYet", !cleaned[0]);
        cleanable.clean();
        cleanable.clean();
        bl("cleaner.cleanRunsOnce", cleaned[0] && cleanCount[0] == 1);
        bl("cleaner.notCleanableAgain", cleanCount[0] == 1);

        // A second target waits for the collector to notice it is phantom reachable.
        boolean[] gcCleaned = {false};
        int[] gcCount = {0};
        Object doomed = new Object();
        Cleaner.Cleanable doomedCleanable = CLEANER.register(doomed, () -> {
            gcCleaned[0] = true;
            gcCount[0]++;
        });
        doomed = null;
        boolean done = gcUntilCleared(() -> gcCleaned[0]);
        ii("cleaner.gcCleaned", done ? 1 : 0);
        ii("cleaner.gcCount", gcCount[0]);
        bl("cleaner.doomedCleanableUsed", doomedCleanable != null);

        int[] manualCount = {0};
        Cleaner.Cleanable manual = CLEANER.register(new LocalsRefPayload(), () -> manualCount[0]++);
        manual.clean();
        manual.clean();
        ii("cleaner.manualCount", manualCount[0]);
    }

    // Payload for the manual cleaning case.
    static final class LocalsRefPayload {
        LocalsRefPayload() {
        }
    }
}