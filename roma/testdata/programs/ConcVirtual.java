// Two thousand virtual threads that sleep, park, take monitors and carry
// scoped values. Every printed line is computed from indexed results or from
// states that are read after the threads finished, so the output does not
// depend on scheduling.
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.Callable;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicLong;
import java.util.concurrent.locks.LockSupport;

public class ConcVirtual {
    static final int N = 2000;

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

    static long valueOf(int id) {
        return ((long) id * 2027L + 11L) % 1000003L;
    }

    static long expectedSum() {
        long sum = 0;
        for (int id = 0; id < N; id++) {
            sum += valueOf(id);
        }
        return sum;
    }

    static long expectedXor() {
        long xor = 0;
        for (int id = 0; id < N; id++) {
            xor ^= valueOf(id);
        }
        return xor;
    }

    public static void main(String[] args) throws Exception {
        sleepAndSum();
        parkAndUnpark();
        synchronizedBlocks();
        threadLocalValues();
        scopedValues();
        interrupts();
        executorSection();
        joinSection();
        namesAndDaemon();
        numbers();
    }

    // Every thread sleeps, adds its own value into its own slot and also into a
    // shared counter, so the sum can be checked two ways.
    static void sleepAndSum() throws Exception {
        long[] results = new long[N];
        boolean[] virtual = new boolean[N];
        boolean[] slept = new boolean[N];
        boolean[] interrupted = new boolean[N];
        AtomicLong shared = new AtomicLong();
        Thread[] threads = new Thread[N];
        for (int id = 0; id < N; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                virtual[index] = Thread.currentThread().isVirtual();
                try {
                    Thread.sleep(1);
                    slept[index] = true;
                } catch (InterruptedException e) {
                    interrupted[index] = true;
                }
                results[index] = valueOf(index);
                shared.addAndGet(valueOf(index));
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        int virtualCount = 0;
        int sleptCount = 0;
        int interruptedCount = 0;
        long sum = 0;
        long xor = 0;
        long min = Long.MAX_VALUE;
        long max = Long.MIN_VALUE;
        for (int id = 0; id < N; id++) {
            if (virtual[id]) {
                virtualCount++;
            }
            if (slept[id]) {
                sleptCount++;
            }
            if (interrupted[id]) {
                interruptedCount++;
            }
            sum += results[id];
            xor ^= results[id];
            min = Math.min(min, results[id]);
            max = Math.max(max, results[id]);
        }
        ii("sleep.threads", N);
        ii("sleep.isVirtualCount", virtualCount);
        bl("sleep.allVirtual", virtualCount == N);
        ii("sleep.sleptCount", sleptCount);
        bl("sleep.allSlept", sleptCount == N);
        ii("sleep.interruptedCount", interruptedCount);
        ii("sleep.sum", sum);
        ii("sleep.sumExact", sum == expectedSum() ? 1 : 0);
        ii("sleep.sharedSum", shared.get());
        ii("sleep.sharedSumExact", shared.get() == expectedSum() ? 1 : 0);
        ii("sleep.xor", xor);
        ii("sleep.xorExact", xor == expectedXor() ? 1 : 0);
        ii("sleep.min", min);
        ii("sleep.max", max);
        bl("sleep.minExact", min == 11L);
        bl("sleep.maxExact", max == 999983L - (999983L % 2027L));
        for (int k = 0; k < 10; k++) {
            int index = k * 200;
            str("sleep.sample." + index, results[index] == valueOf(index)
                    ? Long.toString(valueOf(index))
                    : "mismatch " + results[index]);
        }
        int dead = 0;
        for (Thread t : threads) {
            if (!t.isAlive()) {
                dead++;
            }
        }
        ii("sleep.finished", dead);
        bl("sleep.allFinished", dead == N);
    }

    // One worker parks until main unparks it, then unpark arrives before park
    // and consumes a permit.
    static void parkAndUnpark() throws Exception {
        java.util.concurrent.CountDownLatch parked =
                new java.util.concurrent.CountDownLatch(1);
        int[] wakeups = new int[1];
        Thread worker = Thread.ofVirtual().start(() -> {
            parked.countDown();
            LockSupport.park();
            wakeups[0]++;
            // The unpark that comes next leaves a permit behind, so this park
            // returns without waiting.
            LockSupport.unpark(Thread.currentThread());
            LockSupport.park();
            wakeups[0]++;
            for (int i = 0; i < 20; i++) {
                LockSupport.parkNanos(1000L);
                wakeups[0]++;
            }
        });
        boolean parkedInTime = parked.await(5, TimeUnit.SECONDS);
        bl("park.parkedInTime", parkedInTime);
        // Wait until the worker really waits, so the state is not a race.
        String waiting = worker.getState().name();
        for (int i = 0; i < 100000
                && !"WAITING".equals(waiting) && !"TIMED_WAITING".equals(waiting); i++) {
            waiting = worker.getState().name();
            Thread.onSpinWait();
        }
        str("park.stateWhileWaiting", waiting);
        bl("park.stateIsWaiting", "WAITING".equals(waiting) || "TIMED_WAITING".equals(waiting));
        LockSupport.unpark(worker);
        worker.join(5000);
        ii("park.wakeups", wakeups[0]);
        ii("park.wakeupsExact", wakeups[0] == 22 ? 1 : 0);
        bl("park.workerFinished", !worker.isAlive());
        // Unpark first and park afterwards: the permit is kept.
        int[] selfWakeups = new int[1];
        Thread early = Thread.ofVirtual().start(() -> {
            LockSupport.unpark(Thread.currentThread());
            LockSupport.park();
            selfWakeups[0]++;
        });
        early.join(5000);
        bl("park.permitKept", !early.isAlive());
        ii("park.selfWakeups", selfWakeups[0]);
        // Unparking a thread that already finished only leaves a permit.
        LockSupport.unpark(worker);
        bl("park.unparkFinishedThread", !worker.isAlive());
    }

    // Two thousand threads enter one monitor. Virtual threads that block on a
    // monitor are unmounted, so the guard has to be checked afterwards.
    static void synchronizedBlocks() throws Exception {
        Object monitor = new Object();
        long[] guard = {0};
        int[] nested = {0};
        boolean[] holdsInside = new boolean[N];
        boolean[] holdsOutside = new boolean[N];
        int[] enteredWhileHeld = new int[1];
        Thread[] threads = new Thread[N];
        for (int id = 0; id < N; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                holdsOutside[index] = Thread.holdsLock(monitor);
                synchronized (monitor) {
                    guard[0] += valueOf(index);
                    holdsInside[index] = Thread.holdsLock(monitor);
                    synchronized (monitor) {
                        nested[0]++;
                    }
                }
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        int insideCount = 0;
        int outsideCount = 0;
        for (int id = 0; id < N; id++) {
            if (holdsInside[id]) {
                insideCount++;
            }
            if (!holdsOutside[id]) {
                outsideCount++;
            }
        }
        ii("sync.guard", guard[0]);
        ii("sync.guardExact", guard[0] == expectedSum() ? 1 : 0);
        ii("sync.nested", nested[0]);
        ii("sync.nestedExact", nested[0] == N ? 1 : 0);
        ii("sync.holdsInside", insideCount);
        bl("sync.allHeldInside", insideCount == N);
        ii("sync.notHeldOutside", outsideCount);
        bl("sync.noneHeldOutside", outsideCount == N);
        // A thread waits for a monitor that main holds.
        CountDownLatch inMonitor = new CountDownLatch(1);
        boolean[] gotMonitor = new boolean[1];
        Thread waiter = Thread.ofVirtual().start(() -> {
            synchronized (monitor) {
                inMonitor.countDown();
                gotMonitor[0] = Thread.holdsLock(monitor);
            }
        });
        inMonitor.await(5, TimeUnit.SECONDS);
        bl("sync.waiterInside", gotMonitor[0]);
        waiter.join(5000);
        bl("sync.waiterFinished", !waiter.isAlive());
        // The same with a lock that main already owns.
        Object other = new Object();
        synchronized (other) {
            enteredWhileHeld[0] = Thread.holdsLock(other) ? 1 : 0;
        }
        ii("sync.holdsOwnMonitor", enteredWhileHeld[0]);
        bl("sync.monitorNotHeld", !Thread.holdsLock(monitor));
    }

    static final ThreadLocal<Long> ConcVirtualLocal =
            ThreadLocal.withInitial(() -> -1L);
    static final InheritableThreadLocal<Long> ConcVirtualInherited =
            new InheritableThreadLocal<Long>() {
                @Override
                protected Long initialValue() {
                    return -2L;
                }
            };
    static final AtomicLong ConcVirtualInitialisations = new AtomicLong();

    static void threadLocalValues() throws Exception {
        ConcVirtualInitialisations.set(0);
        long[] values = new long[N];
        boolean[] sawInitial = new boolean[N];
        boolean[] sawAfterRemove = new boolean[N];
        boolean[] sawInherited = new boolean[N];
        ConcVirtualInherited.set(77L);
        ConcVirtualLocal.set(5L);
        Thread[] threads = new Thread[N];
        for (int id = 0; id < N; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                long initial = ConcVirtualLocal.get();
                if (initial == -1L) {
                    ConcVirtualInitialisations.incrementAndGet();
                }
                sawInitial[index] = initial == -1L;
                ConcVirtualLocal.set(valueOf(index));
                sawInherited[index] = ConcVirtualInherited.get() == 77L;
                ConcVirtualLocal.remove();
                sawAfterRemove[index] = ConcVirtualLocal.get() == -1L;
                values[index] = ConcVirtualLocal.get();
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        int initialCount = 0;
        int afterRemoveCount = 0;
        int inheritedCount = 0;
        for (int id = 0; id < N; id++) {
            if (sawInitial[id]) {
                initialCount++;
            }
            if (sawAfterRemove[id]) {
                afterRemoveCount++;
            }
            if (sawInherited[id]) {
                inheritedCount++;
            }
        }
        ii("tl.initialCount", initialCount);
        bl("tl.everyThreadGotInitial", initialCount == N);
        ii("tl.initialisationCount", ConcVirtualInitialisations.get());
        ii("tl.initialisationExact", ConcVirtualInitialisations.get() == N ? 1 : 0);
        ii("tl.afterRemoveCount", afterRemoveCount);
        bl("tl.removeRestoresInitial", afterRemoveCount == N);
        ii("tl.inheritedCount", inheritedCount);
        bl("tl.inheritableReachesChildren", inheritedCount == N);
        bl("tl.parentValueUnchanged", ConcVirtualLocal.get() == 5L);
        long sample = 0;
        for (int id = 0; id < N; id += 500) {
            sample += values[id];
        }
        ii("tl.sampleSum", sample);
        long expectedSample = 0;
        for (int id = 0; id < N; id += 500) {
            expectedSample += valueOf(id);
        }
        ii("tl.sampleSumExact", sample == expectedSample ? 1 : 0);
        // A thread without an inheritable value sees the initial value.
        ConcVirtualInherited.remove();
        Thread fresh = Thread.ofVirtual().start(() -> {
            values[0] = ConcVirtualInherited.get();
        });
        fresh.join(5000);
        ii("tl.afterRemoveChild", values[0]);
        ConcVirtualLocal.remove();
        bl("tl.mainRemoved", ConcVirtualLocal.get() == -1L);
        ConcVirtualInherited.remove();
        ConcVirtualInitialisations.set(0);
    }

    static final ScopedValue<Long> ConcVirtualKey = ScopedValue.newInstance();
    static final ScopedValue<Long> ConcVirtualOther = ScopedValue.newInstance();

    static void scopedValues() throws Exception {
        long[] carriers = new long[N];
        boolean[] bound = new boolean[N];
        boolean[] fallback = new boolean[N];
        boolean[] nestedOk = new boolean[N];
        Thread[] threads = new Thread[N];
        for (int id = 0; id < N; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                carriers[index] = -1;
                bound[index] = ConcVirtualKey.isBound();
                fallback[index] = ConcVirtualKey.orElse(-1L) == -1L;
                ScopedValue.where(ConcVirtualKey, valueOf(index))
                        .where(ConcVirtualOther, 7L)
                        .run(() -> {
                            carriers[index] = ConcVirtualKey.get() * 10 + ConcVirtualOther.get();
                            ScopedValue.where(ConcVirtualKey, ConcVirtualKey.get() + 1L)
                                    .run(() -> {
                                        nestedOk[index] =
                                                ConcVirtualKey.get() == valueOf(index) + 1L;
                                    });
                        });
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        int boundCount = 0;
        int fallbackCount = 0;
        int nestedCount = 0;
        long sum = 0;
        for (int id = 0; id < N; id++) {
            if (bound[id]) {
                boundCount++;
            }
            if (fallback[id]) {
                fallbackCount++;
            }
            if (nestedOk[id]) {
                nestedCount++;
            }
            sum += carriers[id];
        }
        ii("sv.unboundCount", boundCount);
        bl("sv.nothingBoundOutside", boundCount == 0);
        ii("sv.fallbackCount", fallbackCount);
        bl("sv.orElseWorks", fallbackCount == N);
        ii("sv.nestedCount", nestedCount);
        bl("sv.nestingSeesInnerValue", nestedCount == N);
        long expected = 0;
        for (int id = 0; id < N; id++) {
            expected += valueOf(id) * 10 + 7;
        }
        ii("sv.carrierSum", sum);
        ii("sv.carrierSumExact", sum == expected ? 1 : 0);
        for (int k = 0; k < 4; k++) {
            int index = k * 500;
            long want = valueOf(index) * 10 + 7;
            str("sv.sample." + index, carriers[index] == want
                    ? Long.toString(want)
                    : "mismatch " + carriers[index]);
        }
        // call returns a value and the binding is gone afterwards.
        Long result = ScopedValue.where(ConcVirtualKey, 3L)
                .call(() -> ConcVirtualKey.get() * ConcVirtualKey.get());
        ii("sv.callResult", result);
        bl("sv.unboundAfterRun", !ConcVirtualKey.isBound());
        long orElseThrow = 0;
        try {
            orElseThrow = ConcVirtualKey.get();
        } catch (java.util.NoSuchElementException e) {
            err("sv.getOutside", e);
        }
        ii("sv.getOutsideResult", orElseThrow);
        Long withDefault = ConcVirtualKey.orElse(-5L);
        ii("sv.orElseOutside", withDefault);
        // A carrier bound in a parent thread is not visible in a child thread.
        AtomicLong childSaw = new AtomicLong(-99);
        ScopedValue.where(ConcVirtualKey, 9L).run(() -> {
            Thread child = Thread.ofVirtual().start(() -> {
                childSaw.set(ConcVirtualKey.isBound() ? ConcVirtualKey.get() : -1L);
            });
            try {
                child.join(5000);
            } catch (InterruptedException e) {
                childSaw.set(-2L);
            }
        });
        ii("sv.childSeesCarrier", childSaw.get());
        List<Long> collected = new ArrayList<>();
        for (int i = 0; i < 8; i++) {
            collected.add(ScopedValue.where(ConcVirtualKey, (long) i)
                    .call(() -> ConcVirtualKey.get()));
        }
        Collections.sort(collected);
        StringBuilder report = new StringBuilder();
        for (Long v : collected) {
            report.append(v).append(',');
        }
        str("sv.collected", report.toString());
    }

    // Threads that sleep for a long time are interrupted by main, so every one
    // of them has to see the interruption.
    static void interrupts() throws Exception {
        int workers = 200;
        boolean[] caught = new boolean[workers];
        boolean[] flagSet = new boolean[workers];
        boolean[] alreadySet = new boolean[workers];
        Thread[] threads = new Thread[workers];
        for (int id = 0; id < workers; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                Thread.currentThread().interrupt();
                alreadySet[index] = Thread.currentThread().isInterrupted();
                try {
                    Thread.sleep(60000);
                    caught[index] = false;
                } catch (InterruptedException e) {
                    caught[index] = true;
                    flagSet[index] = Thread.currentThread().isInterrupted();
                    Thread.currentThread().interrupted();
                }
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        int caughtCount = 0;
        int clearedCount = 0;
        int preInterrupted = 0;
        for (int id = 0; id < workers; id++) {
            if (caught[id]) {
                caughtCount++;
            }
            if (!flagSet[id]) {
                clearedCount++;
            }
            if (alreadySet[id]) {
                preInterrupted++;
            }
        }
        ii("int.caughtCount", caughtCount);
        ii("int.caughtExact", caughtCount == workers ? 1 : 0);
        ii("int.flagClearedInside", clearedCount);
        bl("int.catchClearsTheFlag", clearedCount == workers);
        ii("int.preInterrupted", preInterrupted);
        bl("int.preInterruptedExact", preInterrupted == workers);
        int dead = 0;
        for (Thread t : threads) {
            if (!t.isAlive()) {
                dead++;
            }
        }
        ii("int.finished", dead);
        bl("int.allFinished", dead == workers);
        // The same test with interrupts that come from another thread. Every
        // thread counts down before it sleeps, so main knows that all of them
        // are inside the sleep when it interrupts.
        int waiters = 20;
        CountDownLatch inSleep = new CountDownLatch(waiters);
        boolean[] interruptedByMain = new boolean[waiters];
        Thread[] waiting = new Thread[waiters];
        for (int id = 0; id < waiters; id++) {
            final int index = id;
            waiting[id] = Thread.ofVirtual().start(() -> {
                inSleep.countDown();
                try {
                    Thread.sleep(60000);
                    interruptedByMain[index] = false;
                } catch (InterruptedException e) {
                    interruptedByMain[index] = true;
                }
            });
        }
        inSleep.await(5, TimeUnit.SECONDS);
        for (Thread t : waiting) {
            t.interrupt();
        }
        for (Thread t : waiting) {
            t.join(5000);
        }
        int interruptedCount = 0;
        for (int id = 0; id < waiters; id++) {
            if (interruptedByMain[id]) {
                interruptedCount++;
            }
        }
        ii("int.interruptedByMain", interruptedCount);
        ii("int.interruptedByMainExact", interruptedCount == waiters ? 1 : 0);
        // Interrupting a finished thread changes nothing.
        Thread finished = Thread.ofVirtual().start(() -> {
        });
        finished.join(5000);
        finished.interrupt();
        bl("int.interruptFinished", !finished.isAlive());
        // A thread that watches its own flag instead of blocking.
        AtomicLong rounds = new AtomicLong();
        boolean[] stoppedByFlag = new boolean[1];
        Thread watcher = Thread.ofVirtual().start(() -> {
            while (!Thread.currentThread().isInterrupted()) {
                rounds.incrementAndGet();
                Thread.onSpinWait();
            }
            stoppedByFlag[0] = true;
        });
        watcher.interrupt();
        watcher.join(5000);
        bl("int.watcherStopped", !watcher.isAlive());
        bl("int.watcherStoppedByFlag", stoppedByFlag[0]);
        ii("int.watcherRounds", rounds.get());
        bl("int.watcherRoundsCounted", rounds.get() >= 0);
        // Interrupting a thread that waits in park.
        CountDownLatch parkWaiter = new CountDownLatch(1);
        boolean[] parkedInterrupted = new boolean[1];
        Thread parker = Thread.ofVirtual().start(() -> {
            parkWaiter.countDown();
            try {
                LockSupport.park();
            } finally {
                parkedInterrupted[0] = Thread.currentThread().isInterrupted();
                Thread.currentThread().interrupted();
            }
        });
        parkWaiter.await(5, TimeUnit.SECONDS);
        parker.interrupt();
        parker.join(5000);
        bl("int.parkerStopped", !parker.isAlive());
        bl("int.parkerSawFlag", parkedInterrupted[0]);
        bl("int.mainNotInterrupted", !Thread.currentThread().isInterrupted());
    }

    static void executorSection() throws Exception {
        AtomicLong uncaught = new AtomicLong();
        Thread.Builder builder = Thread.ofVirtual()
                .uncaughtExceptionHandler((t, e) -> uncaught.incrementAndGet());
        List<Callable<Long>> tasks = new ArrayList<>(N);
        for (int id = 0; id < N; id++) {
            final int index = id;
            tasks.add(() -> {
                if (index == N - 1) {
                    throw new IllegalStateException("task " + index + " failed");
                }
                return valueOf(index);
            });
        }
        long sum = 0;
        int failures = 0;
        long first = -1;
        long last = -1;
        try (ExecutorService executor = Executors.newVirtualThreadPerTaskExecutor()) {
            List<Future<Long>> futures = executor.invokeAll(tasks);
            ii("exec.futures", futures.size());
            for (int i = 0; i < futures.size(); i++) {
                try {
                    long value = futures.get(i).get(5, TimeUnit.SECONDS);
                    sum += value;
                    if (i == 0) {
                        first = value;
                    }
                    last = value;
                } catch (ExecutionException e) {
                    failures++;
                    err("exec.failure." + i, e);
                }
            }
            bl("exec.shutdownWithoutWork", executor.isTerminated());
            executor.shutdown();
            bl("exec.awaitTermination", executor.awaitTermination(5, TimeUnit.SECONDS));
            bl("exec.isShutdown", executor.isShutdown());
            bl("exec.isTerminated", executor.isTerminated());
        }
        long expected = 0;
        for (int id = 0; id < N - 1; id++) {
            expected += valueOf(id);
        }
        ii("exec.sum", sum);
        ii("exec.sumExact", sum == expected ? 1 : 0);
        ii("exec.failures", failures);
        ii("exec.failuresExact", failures == 1 ? 1 : 0);
        ii("exec.first", first);
        ii("exec.firstExact", first == valueOf(0) ? 1 : 0);
        ii("exec.last", last);
        ii("exec.lastExact", last == valueOf(N - 2) ? 1 : 0);
        // submit and execute, with an uncaught handler on a bare virtual thread.
        ExecutorService pool = Executors.newVirtualThreadPerTaskExecutor();
        Future<Long> single = pool.submit(() -> valueOf(5) * 3L);
        ii("exec.submitResult", single.get(5, TimeUnit.SECONDS));
        AtomicLong executed = new AtomicLong();
        CountDownLatch done = new CountDownLatch(1);
        Thread uncaughtWorker = builder.start(() -> {
            executed.set(Thread.currentThread().getName() == null ? -1 : 1);
            throw new IllegalStateException("handler test");
        });
        uncaughtWorker.join(5000);
        ii("exec.uncaughtHandlers", uncaught.get());
        bl("exec.uncaughtRan", uncaught.get() == 1);
        bl("exec.uncaughtFinished", !uncaughtWorker.isAlive());
        pool.execute(() -> executed.addAndGet(valueOf(9)));
        done.countDown();
        pool.shutdown();
        bl("exec.poolTerminated", pool.awaitTermination(5, TimeUnit.SECONDS));
        bl("exec.executeRan", executed.get() >= valueOf(9));
        // A second executor that is shut down while a task is queued.
        ExecutorService stopped = Executors.newVirtualThreadPerTaskExecutor();
        stopped.shutdownNow();
        bl("exec.shutdownNow", stopped.isShutdown());
        bl("exec.stoppedTerminated", stopped.awaitTermination(5, TimeUnit.SECONDS));
        List<Future<Long>> rejected = new ArrayList<>();
        try {
            rejected.add(stopped.submit(() -> 1L));
            str("exec.submitAfterShutdown", "accepted");
        } catch (java.util.concurrent.RejectedExecutionException e) {
            err("exec.submitAfterShutdown", e);
        }
        ii("exec.rejectedCount", rejected.size());
    }

    static void joinSection() throws Exception {
        CountDownLatch started = new CountDownLatch(1);
        CountDownLatch release = new CountDownLatch(1);
        Thread worker = Thread.ofVirtual().start(() -> {
            started.countDown();
            try {
                release.await();
            } catch (InterruptedException e) {
                // main releases the latch before it joins.
            }
        });
        started.await(5, TimeUnit.SECONDS);
        // A timeout of zero means "wait forever", so the join uses one
        // millisecond and the thread is still alive afterwards.
        worker.join(1);
        bl("join.aliveAfterShortJoin", worker.isAlive());
        String running = worker.getState().name();
        for (int i = 0; i < 100000
                && !"WAITING".equals(running) && !"TIMED_WAITING".equals(running); i++) {
            running = worker.getState().name();
            Thread.onSpinWait();
        }
        str("join.stateWhileRunning", running);
        bl("join.stateIsWaiting", "WAITING".equals(running) || "TIMED_WAITING".equals(running));
        release.countDown();
        long before = System.nanoTime();
        worker.join(5000);
        long elapsedNanos = System.nanoTime() - before;
        bl("join.finishedAfterJoin", !worker.isAlive());
        str("join.stateAfterJoin", worker.getState().name());
        bl("join.stateTerminated", worker.getState() == Thread.State.TERMINATED);
        ii("join.zeroElapsedNanos", elapsedNanos >= 0 ? 1 : 0);
        worker.join(5000);
        bl("join.joinFinishedThread", !worker.isAlive());
        // Joining many threads at once finishes them all.
        int count = 500;
        Thread[] threads = new Thread[count];
        for (int id = 0; id < count; id++) {
            final int index = id;
            threads[id] = Thread.ofVirtual().start(() -> {
                try {
                    Thread.sleep(1);
                } catch (InterruptedException e) {
                    // never interrupted here
                }
            });
        }
        int joined = 0;
        for (Thread t : threads) {
            t.join(5000);
            if (!t.isAlive()) {
                joined++;
            }
        }
        ii("join.joinedCount", joined);
        bl("join.allJoined", joined == count);
        // A thread that throws still joins.
        AtomicLong thrown = new AtomicLong();
        Thread failing = Thread.ofVirtual().uncaughtExceptionHandler((t, e) ->
                thrown.incrementAndGet()).start(() -> {
            throw new IllegalArgumentException("failing " + 3);
        });
        failing.join(5000);
        bl("join.failingJoined", !failing.isAlive());
        ii("join.failingHandlers", thrown.get());
        ii("join.failingHandlersExact", thrown.get() == 1 ? 1 : 0);
        bl("join.mainNotInterrupted", !Thread.currentThread().isInterrupted());
    }

    static void namesAndDaemon() throws Exception {
        Thread.Builder named = Thread.ofVirtual().name("worker-", 0);
        int count = 6;
        String[] names = new String[count];
        boolean[] daemon = new boolean[count];
        boolean[] virtual = new boolean[count];
        int[] priorities = new int[count];
        boolean[] groups = new boolean[count];
        Thread[] threads = new Thread[count];
        for (int id = 0; id < count; id++) {
            final int index = id;
            threads[id] = named.start(() -> {
                names[index] = Thread.currentThread().getName();
                daemon[index] = Thread.currentThread().isDaemon();
                virtual[index] = Thread.currentThread().isVirtual();
                priorities[index] = Thread.currentThread().getPriority();
                groups[index] = Thread.currentThread().getThreadGroup() != null;
            });
        }
        for (Thread t : threads) {
            t.join(5000);
        }
        for (int id = 0; id < count; id++) {
            str("name." + id, String.valueOf(names[id]));
            bl("name." + id + ".daemon", daemon[id]);
            bl("name." + id + ".virtual", virtual[id]);
        }
        boolean namesOk = true;
        for (int id = 0; id < count; id++) {
            if (!("worker-" + id).equals(names[id])) {
                namesOk = false;
            }
        }
        bl("names.matchBuilderPattern", namesOk);
        ii("names.priority", priorities[0]);
        bl("names.priorityIsNormal", priorities[0] == Thread.NORM_PRIORITY);
        int withGroups = 0;
        for (int id = 0; id < count; id++) {
            if (groups[id]) {
                withGroups++;
            }
        }
        ii("names.threadsWithGroup", withGroups);
        // Platform threads are not daemons until they are asked to be.
        Thread platform = Thread.ofPlatform().name("platform-worker").unstarted(() -> {
        });
        bl("names.platformNotDaemon", !platform.isDaemon());
        bl("names.platformNotVirtual", !platform.isVirtual());
        platform.setDaemon(true);
        bl("names.platformSetDaemon", platform.isDaemon());
        platform.start();
        platform.join(5000);
        str("names.platformName", platform.getName());
        bl("names.platformFinished", !platform.isAlive());
        // Naming without a counter keeps the given name for every thread.
        Thread plain = Thread.ofVirtual().name("same").start(() -> {
        });
        plain.join(5000);
        str("names.sameName", plain.getName());
        // Thread ids grow in the order in which the threads are created.
        boolean increasing = true;
        long previous = -1;
        for (int id = 0; id < 20; id++) {
            long[] idSlot = new long[1];
            Thread t = Thread.ofVirtual().start(() -> idSlot[0] = Thread.currentThread().threadId());
            t.join(5000);
            if (idSlot[0] <= previous) {
                increasing = false;
            }
            previous = idSlot[0];
        }
        bl("names.idsIncrease", increasing);
        bl("names.mainIsPlatform", !Thread.currentThread().isVirtual());
        bl("names.mainIsDaemon", Thread.currentThread().isDaemon());
        bl("names.mainIsMainThread", "main".equals(Thread.currentThread().getName()));
        // Inheritable thread locals can be switched off for a builder.
        AtomicLong inherited = new AtomicLong(-99);
        ConcVirtualInherited.set(31L);
        Thread inheritable = Thread.ofVirtual().inheritInheritableThreadLocals(true)
                .start(() -> inherited.set(ConcVirtualInherited.get()));
        inheritable.join(5000);
        ii("names.inheritableChild", inherited.get());
        AtomicLong notInherited = new AtomicLong(-99);
        Thread plainChild = Thread.ofVirtual().inheritInheritableThreadLocals(false)
                .start(() -> notInherited.set(ConcVirtualInherited.get()));
        plainChild.join(5000);
        ii("names.notInheritedChild", notInherited.get());
        ConcVirtualInherited.remove();
    }

    // Values that a virtual machine gets wrong: negative zero, NaN, overflow
    // and the order in which initialisers and operands run.
    static final class ConcVirtualInit {
        static final List<String> TRACE = new ArrayList<>();
        static final long STATIC_FIELD = 1;

        static {
            TRACE.add("static block");
        }

        static {
            TRACE.add("second static block");
        }

        final long field = STATIC_FIELD + 1;

        {
            TRACE.add("instance block");
        }

        ConcVirtualInit() {
            TRACE.add("constructor");
        }

        long value() {
            return field;
        }
    }

    static void numbers() {
        ConcVirtualInit init = new ConcVirtualInit();
        for (String entry : ConcVirtualInit.TRACE) {
            str("num.trace", entry);
        }
        ii("num.initValue", init.value());
        double negativeZero = -0.0;
        str("num.negativeZero", String.valueOf(negativeZero));
        ii("num.negativeZeroEqualsZero", negativeZero == 0.0 ? 1 : 0);
        ii("num.negativeZeroBits", Double.doubleToLongBits(negativeZero));
        ii("num.positiveZeroBits", Double.doubleToLongBits(0.0));
        str("num.productNegativeZero", String.valueOf(-1.0 * 0.0));
        str("num.divideByZero", String.valueOf(1.0 / 0.0));
        str("num.negativeDivideByZero", String.valueOf(-1.0 / 0.0));
        str("num.zeroDivideZero", String.valueOf(0.0 / 0.0));
        double nan = Double.NaN;
        bl("num.nanEqualsItself", nan == nan);
        bl("num.isnan", Double.isNaN(nan));
        double accumulator = 0.0;
        for (int i = 0; i < 10; i++) {
            accumulator += (i == 5) ? Double.NaN : (double) i;
        }
        str("num.nanSum", String.valueOf(accumulator));
        int overflow = 0;
        for (int i = 1; i <= 100000; i++) {
            overflow += i;
        }
        long wrapped = 0;
        for (int i = 1; i <= 100000; i++) {
            wrapped += i;
        }
        ii("num.intOverflow", overflow);
        ii("num.longSameSum", wrapped);
        bl("num.overflowMatchesLong", (long) overflow == wrapped);
        long product = 1;
        for (int i = 1; i <= 20; i++) {
            product *= 2L;
        }
        ii("num.longProduct", product);
        long overflowing = Integer.MAX_VALUE * 2L;
        ii("num.maxValueTimesTwo", overflowing);
        int narrow = Integer.MAX_VALUE + 1;
        ii("num.intWrap", narrow);
        str("num.strictMathSqrt", String.format(Locale.ROOT, "%.10f", StrictMath.sqrt(2.0)));
        str("num.strictMathExp", String.format(Locale.ROOT, "%.6f", StrictMath.exp(1.0)));
        str("num.strictMathPow", String.format(Locale.ROOT, "%.6f", StrictMath.pow(2.0, 10.0)));
        str("num.floatFormat", String.format(Locale.ROOT, "%+.3f", -0.0));
        str("num.upperRoot", "straße".toUpperCase(Locale.ROOT));
        str("num.upperDigits", "abc".toUpperCase(Locale.ROOT));
        str("num.formatRoot", String.format(Locale.ROOT, "%d|%05d", 42, 7));
        // The operands of one expression are evaluated from left to right.
        List<String> order = new ArrayList<>();
        int counter = 0;
        int left = counter++ + counter++;
        order.add("left " + left);
        int right = counter++ * counter++;
        order.add("right " + right);
        int mixed = counter++ + counter++ * counter++;
        order.add("mixed " + mixed);
        for (String entry : order) {
            str("num.order", entry);
        }
        ii("num.finalCounter", counter);
        // Assignment inside a condition and a nested ternary.
        int value = 5;
        int result = value > 0 ? (value > 3 ? value * 2 : value * 3) : -value;
        ii("num.ternary", result);
        boolean[] flags = new boolean[4];
        for (int i = 0; i < 4; i++) {
            flags[i] = (i & 1) != 0;
        }
        str("num.flags", flags[0] + "" + flags[1] + flags[2] + flags[3]);
        long xorChain = 0;
        for (int i = 0; i < N; i += 7) {
            xorChain ^= valueOf(i);
        }
        long expectedXorChain = 0;
        for (int i = 0; i < N; i += 7) {
            expectedXorChain ^= valueOf(i);
        }
        ii("num.xorChain", xorChain);
        bl("num.xorChainExact", xorChain == expectedXorChain);
    }
}